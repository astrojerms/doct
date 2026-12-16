package session

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

const localViewHeartbeat = 15 * time.Second

// WatchLocalReview reports the identity from each single-file read before
// coalescing notifications, including a failed initial read. The start time
// lets the listener disregard observations older than a new participation.
func WatchLocalReview(ctx context.Context, path string, observe func(time.Time, string, error), changed func()) error {
	return pollLocal(ctx, func() (localSnapshot, error) {
		started := time.Now()
		s, err := readLocalSnapshot(path, nil)
		observe(started, s.file.DocumentID, err)
		return s, err
	}, func(localSnapshot, error) error {
		changed()
		return nil
	}, 0, nil)
}

// WatchBound sends only invalidations. Even an idle subscription must stop
// when the grant, configuration or actual review is no longer valid.
func WatchBound(ctx context.Context, store *review.Store, access review.Access, changed func()) error {
	return watchBound(ctx, store, access, 0, nil, func(s localSnapshot) error {
		if err := checkAccess(access, s.file.DocumentID); err != nil {
			return err
		}
		changed()
		return nil
	})
}

// WatchBoundViews projects each change and periodically reconciles independent
// reads. Contention interrupts the view until the next verified snapshot;
// permission or binding loss ends the watch.
func WatchBoundViews(ctx context.Context, store *review.Store, access review.Access, changed func(View, error)) error {
	interrupted := func() { changed(View{}, ErrSnapshotInterrupted) }
	return watchBound(ctx, store, access, localViewHeartbeat, interrupted, func(s localSnapshot) error {
		v, err := s.boundView(ThreadFilter{}, access)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		changed(v, nil)
		return nil
	})
}

func watchBound(ctx context.Context, store *review.Store, access review.Access, heartbeat time.Duration, interrupted func(), changed func(localSnapshot) error) error {
	return pollLocal(ctx, func() (localSnapshot, error) {
		return readBoundSnapshot(store, access, nil)
	}, func(s localSnapshot, err error) error {
		if err != nil {
			return err
		}
		return changed(s)
	}, heartbeat, interrupted)
}

func watchLocal(ctx context.Context, path string, changed func(localSnapshot, error), heartbeat time.Duration) error {
	return pollLocal(ctx, func() (localSnapshot, error) {
		return readLocalSnapshot(path, nil)
	}, func(s localSnapshot, err error) error {
		changed(s, err)
		return nil
	}, heartbeat, nil)
}

// Compare contents without locating anchors on unchanged polls. Keep only
// the revision and review for comparison, not the previous Markdown bytes.
func pollLocal(ctx context.Context, read func() (localSnapshot, error), changed func(localSnapshot, error) error, heartbeat time.Duration, interrupted func()) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var revision string
	var file review.File
	var failed, notified time.Time
	var busy bool
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := read()
		if err := ctx.Err(); err != nil {
			return err
		}
		now := time.Now()
		due := heartbeat > 0 && now.Sub(notified) >= heartbeat
		switch {
		case errors.Is(err, review.ErrBusy):
			// No invalidation or data until a fresh poll succeeds. Notify
			// view subscribers only once, even if the first read is busy.
			if !busy && interrupted != nil {
				interrupted()
			}
			busy = true
		case err != nil:
			// A single-file editor save can briefly remove or truncate
			// either file. Bound subscriptions instead fail immediately.
			if notified.IsZero() {
				return err
			}
			if failed.IsZero() {
				failed = now
				if err := changed(localSnapshot{}, err); err != nil {
					return err
				}
			} else if now.Sub(failed) >= time.Second {
				return err
			}
		case busy || notified.IsZero() || due || !failed.IsZero() || current.revision != revision || !reflect.DeepEqual(current.file, file):
			// Even unchanged contents must reconcile a paused view or a
			// separate read that saw a save between polls.
			busy = false
			revision, file = current.revision, current.file
			failed, notified = time.Time{}, now
			if err := changed(current, nil); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
