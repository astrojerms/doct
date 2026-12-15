package session

import (
	"context"
	"reflect"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

const localViewHeartbeat = 15 * time.Second

// WatchBound sends only invalidations. Even an idle subscription must stop
// when the grant, configuration or actual review is no longer valid.
func WatchBound(ctx context.Context, store *review.Store, access review.Access, changed func()) error {
	return watchBound(ctx, store, access, 0, func(s localSnapshot) error {
		if err := checkAccess(access, s.file.DocumentID); err != nil {
			return err
		}
		changed()
		return nil
	})
}

// WatchBoundViews projects each change and periodically reconciles independent
// reads. A failed check ends the watch, never switching to a replacement review.
func WatchBoundViews(ctx context.Context, store *review.Store, access review.Access, changed func(View, error)) error {
	return watchBound(ctx, store, access, localViewHeartbeat, func(s localSnapshot) error {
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

func watchBound(ctx context.Context, store *review.Store, access review.Access, heartbeat time.Duration, changed func(localSnapshot) error) error {
	return pollLocal(ctx, func() (localSnapshot, error) {
		return readBoundSnapshot(store, access)
	}, func(s localSnapshot, err error) error {
		if err != nil {
			return err
		}
		return changed(s)
	}, heartbeat)
}

func watchLocal(ctx context.Context, path string, changed func(localSnapshot, error), heartbeat time.Duration) error {
	return pollLocal(ctx, func() (localSnapshot, error) {
		return readLocalSnapshot(path)
	}, func(s localSnapshot, err error) error {
		changed(s, err)
		return nil
	}, heartbeat)
}

// Compare contents without locating anchors on unchanged polls. Keep only
// the revision and review for comparison, not the previous Markdown bytes.
func pollLocal(ctx context.Context, read func() (localSnapshot, error), changed func(localSnapshot, error) error, heartbeat time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	initial, err := read()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	revision, file := initial.revision, initial.file
	notified := time.Now()
	if err := changed(initial, nil); err != nil {
		return err
	}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var failed time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			current, err := read()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				// A single-file editor save can briefly remove or truncate
				// either file. Bound subscriptions instead fail immediately.
				if failed.IsZero() {
					failed = now
					if err := changed(localSnapshot{}, err); err != nil {
						return err
					}
				} else if now.Sub(failed) >= time.Second {
					return err
				}
				continue
			}
			// A separate snapshot read can see a save that starts and ends
			// between polls. The server provides its own per-stream heartbeat.
			due := heartbeat > 0 && now.Sub(notified) >= heartbeat
			if due || !failed.IsZero() || current.revision != revision || !reflect.DeepEqual(current.file, file) {
				revision, file = current.revision, current.file
				failed, notified = time.Time{}, now
				if err := changed(current, nil); err != nil {
					return err
				}
			}
		}
	}
}
