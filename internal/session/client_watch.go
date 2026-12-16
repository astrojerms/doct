package session

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

// Watch calls changed synchronously on initial connection, reconnection and
// invalidation. Notifications may coalesce; read a fresh snapshot after each.
func Watch(ctx context.Context, target string, changed func()) error {
	return watch(ctx, target, changed, nil, 0)
}

// WatchViews delivers the snapshot that triggered each local notification.
// A remote event is an invalidation, so fetch a fresh view on each event.
func WatchViews(ctx context.Context, target string, changed func(View, error)) error {
	if Remote(target) {
		s, err := remoteFor(target)
		if err != nil {
			return err
		}
		// Keep event and snapshot credentials together across reconnects.
		// A denied refresh ends the watch even if the stream remains open.
		err = s.watch(ctx, func(string) error {
			v, err := s.readView(ctx)
			if errors.Is(err, ErrAccess) {
				return err
			}
			changed(v, err)
			return nil
		}, nil)
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return err
	}
	return watchLocal(ctx, target, func(s localSnapshot, err error) {
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			changed(View{}, err)
			return
		}
		changed(s.view(ThreadFilter{}, review.Access{}, nil), nil)
	}, 0)
}

// WatchConnection also reports remote disconnects and, like the live event
// stream, periodically invalidates local snapshots even without another edit.
// The first change after a disconnect signals a fresh connection.
func WatchConnection(ctx context.Context, target string, changed, disconnected func()) error {
	return watch(ctx, target, changed, disconnected, localViewHeartbeat)
}

func watch(ctx context.Context, target string, changed, disconnected func(), localHeartbeat time.Duration) error {
	if !Remote(target) {
		return watchLocal(ctx, target, func(localSnapshot, error) { changed() }, localHeartbeat)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := remoteFor(target)
	if err != nil {
		return err
	}
	return s.watch(ctx, func(string) error {
		changed()
		return nil
	}, disconnected)
}

func (s remoteSession) watch(ctx context.Context, changed func(string) error, disconnected func()) error {
	var retrying bool
	notify := func(instance string) error {
		if err := changed(instance); err != nil {
			return err
		}
		retrying = false
		return nil
	}
	for {
		// A failed event-triggered read also opens a gap. Reconnect for
		// another initial invalidation, not just the next change.
		if err := s.watchStream(ctx, notify); err != nil && !errors.Is(err, ErrSnapshotInterrupted) {
			return err
		}
		if !retrying && disconnected != nil && ctx.Err() == nil {
			retrying = true
			disconnected()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// A nil return requests a reconnect. The server starts every stream with a
// data message, closing the gap between the previous read and subscription.
func (s remoteSession) watchStream(ctx context.Context, changed func(string) error) error {
	stream, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(requestTimeout, cancel)
	defer timer.Stop()
	resp, err := s.send(stream, http.MethodGet, "/api/events", "text/event-stream", nil)
	if err != nil {
		if interrupted(err) || errors.Is(err, io.EOF) || stream.Err() != nil && errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return nil
	default:
		return s.responseError(resp)
	}
	typ, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || typ != "text/event-stream" {
		return errors.New("expected a session event stream")
	}
	scanner := bufio.NewScanner(resp.Body)
	var data, custom bool
	var payload string
	for scanner.Scan() {
		if stream.Err() != nil {
			return nil
		}
		// An idle server sends a refresh notification every 15 seconds.
		if !s.workspace {
			timer.Reset(45 * time.Second)
		}
		line := scanner.Text()
		if line == "" {
			// Scan can return a partial final line on a dropped connection.
			// Validate only complete events, before triggering any read.
			var instance string
			if data && s.workspace {
				instance, err = s.eventInstance(payload)
				if err != nil {
					return err
				}
			}
			if data && !custom {
				if s.workspace {
					timer.Reset(45 * time.Second)
				}
				if err := changed(instance); err != nil {
					return err
				}
			}
			data, custom, payload = false, false, ""
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		switch field {
		case "data":
			if s.workspace {
				// Workspace events are a single JSON data line. Reject an
				// ambiguous or substituted invalidation before any refresh.
				if data {
					return ErrAccess
				}
				payload = value
			}
			data = true
		case "event":
			value = strings.TrimPrefix(value, " ")
			custom = value != "" && value != "message"
		}
	}
	if err := scanner.Err(); err != nil && stream.Err() == nil && !interrupted(err) {
		return errors.New("invalid session event stream")
	}
	return nil
}
