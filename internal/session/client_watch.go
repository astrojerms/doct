package session

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"reflect"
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
		ctx, cancel := context.WithCancelCause(ctx)
		defer cancel(nil)
		err = s.watch(ctx, func() {
			v, err := s.readView(ctx)
			if errors.Is(err, ErrAccess) {
				cancel(err)
				return
			}
			changed(v, err)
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
		changed(s.view(ThreadFilter{}, review.Access{}), nil)
	}, 0)
}

// WatchConnection also reports remote disconnects and, like the live event
// stream, periodically invalidates local snapshots even without another edit.
// The first change after a disconnect signals a fresh connection.
func WatchConnection(ctx context.Context, target string, changed, disconnected func()) error {
	return watch(ctx, target, changed, disconnected, 15*time.Second)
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
	return s.watch(ctx, changed, disconnected)
}

func (s remoteSession) watch(ctx context.Context, changed, disconnected func()) error {
	var retrying bool
	notify := func() {
		retrying = false
		changed()
	}
	for {
		if err := s.watchStream(ctx, notify); err != nil {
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
func (s remoteSession) watchStream(ctx context.Context, changed func()) error {
	stream, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(requestTimeout, cancel)
	defer timer.Stop()
	resp, err := s.send(stream, http.MethodGet, "/api/events", "text/event-stream", nil)
	if err != nil {
		var dns *net.DNSError
		var addr *net.AddrError
		var op *net.OpError
		switch {
		case errors.As(err, &dns) && dns.IsNotFound, errors.As(err, &addr):
			return err
		case stream.Err() != nil, errors.As(err, &op), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return nil
		default:
			return err
		}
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
	for scanner.Scan() {
		if stream.Err() != nil {
			return nil
		}
		// An idle server sends a refresh notification every 15 seconds.
		timer.Reset(45 * time.Second)
		line := scanner.Text()
		if line == "" {
			if data && !custom {
				changed()
			}
			data, custom = false, false
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		switch field {
		case "data":
			data = true
		case "event":
			value = strings.TrimPrefix(value, " ")
			custom = value != "" && value != "message"
		}
	}
	if errors.Is(scanner.Err(), bufio.ErrTooLong) {
		return scanner.Err()
	}
	return nil
}

// Compare contents without locating anchors on unchanged polls. Keep only
// the revision and review for comparison, not the previous Markdown bytes.
func watchLocal(ctx context.Context, path string, changed func(localSnapshot, error), heartbeat time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	initial, err := readLocalSnapshot(path)
	if err != nil {
		return err
	}
	revision, file := initial.revision, initial.file
	notified := time.Now()
	changed(initial, nil)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var failed time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			current, err := readLocalSnapshot(path)
			if err != nil {
				// An editor save can briefly remove or truncate either file.
				if failed.IsZero() {
					failed = now
					changed(localSnapshot{}, err)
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
				changed(current, nil)
			}
		}
	}
}
