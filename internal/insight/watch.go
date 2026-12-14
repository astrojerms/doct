package insight

import (
	"context"

	"github.com/astrojerms/doct/internal/session"
)

// Watch delivers the initial snapshot (or missed changes) and then a delta
// per distinct snapshot. Session invalidations may coalesce; a reconnect or
// heartbeat triggers a fresh read but never replays an unchanged snapshot.
func Watch(ctx context.Context, target, since string, send func(Delta) error) error {
	previous, err := decode(since)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	err = session.Watch(ctx, target, func() {
		v, err := session.Read(ctx, target)
		if err != nil {
			cancel(err)
			return
		}
		v.Path = target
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
