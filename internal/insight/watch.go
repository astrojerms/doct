package insight

import (
	"context"
	"errors"

	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

// Watch delivers the initial snapshot (or missed changes) and then a delta
// per distinct snapshot. Session invalidations may coalesce; a reconnect or
// heartbeat triggers a fresh read but never replays an unchanged snapshot.
func Watch(ctx context.Context, target, since string, send func(Delta) error) error {
	return watch(ctx, "", since, send, func(ctx context.Context, changed func(session.View, error)) error {
		return session.WatchViews(ctx, target, func(v session.View, err error) {
			v.Path = target
			changed(v, err)
		})
	})
}

// WatchBound resumes only against the selected review. The bound subscription
// validates the live instance and supplies its own root-relative path label.
func WatchBound(ctx context.Context, doc *workspace.Document, since string, send func(Delta) error) error {
	return watch(ctx, doc.DocumentID(), since, send, doc.Watch)
}

func watch(ctx context.Context, documentID, since string, send func(Delta) error, subscribe func(context.Context, func(session.View, error)) error) error {
	previous, err := decode(since, documentID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	err = subscribe(ctx, func(v session.View, err error) {
		if err != nil {
			if errors.Is(err, workspace.ErrDisconnected) {
				// The next connection will supply a fresh checked view.
				return
			}
			cancel(err)
			return
		}
		d, current, err := previous.compare(v)
		if err != nil {
			cancel(err)
			return
		}
		if d.Cursor == since {
			return
		}
		if err := send(d); err != nil {
			cancel(err)
			return
		}
		since, previous = d.Cursor, current
	})
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}
