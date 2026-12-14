package session

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

// Watch calls changed synchronously on initial connection, reconnection and
// invalidation. Notifications may coalesce; read a fresh snapshot after each.
func Watch(ctx context.Context, target string, changed func()) error {
	return watch(ctx, target, changed, nil, 0)
}

// WatchConnection also reports remote disconnects and, like the live event
// stream, periodically invalidates local snapshots even without another edit.
// The first change after a disconnect signals a fresh connection.
func WatchConnection(ctx context.Context, target string, changed, disconnected func()) error {
	return watch(ctx, target, changed, disconnected, 15*time.Second)
}

func watch(ctx context.Context, target string, changed, disconnected func(), localHeartbeat time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !Remote(target) {
		return watchLocal(ctx, target, changed, localHeartbeat)
	}
	base, err := sessionURL(target)
	if err != nil {
		return err
	}
	var retrying bool
	notify := func() {
		retrying = false
		changed()
	}
	for {
		if err := watchStream(ctx, base+"/api/events", notify); err != nil {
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
func watchStream(ctx context.Context, endpoint string, changed func()) error {
	stream, cancel := context.WithCancel(ctx)
	defer cancel()
	timer := time.AfterFunc(requestTimeout, cancel)
	defer timer.Stop()
	req, err := http.NewRequestWithContext(stream, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := client.Do(req)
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
		return responseError(resp)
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

// Compare contents, not timestamps. Reuse the store's safe sidecar reader
// without relocating every anchor on every poll.
type localState struct {
	source [sha256.Size]byte
	file   review.File
}

func readState(path string) (localState, error) {
	doc, err := document.Read(path)
	if err != nil {
		return localState{}, err
	}
	file, err := review.Load(path)
	if err != nil {
		return localState{}, err
	}
	return localState{sha256.Sum256(doc.Markdown), file}, nil
}

func watchLocal(ctx context.Context, path string, changed func(), heartbeat time.Duration) error {
	last, err := readState(path)
	if err != nil {
		return err
	}
	notified := time.Now()
	changed()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var failed time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			current, err := readState(path)
			if err != nil {
				// An editor save can briefly remove or truncate either file.
				if failed.IsZero() {
					failed = now
					changed()
				} else if now.Sub(failed) >= time.Second {
					return err
				}
				continue
			}
			// A separate snapshot read can see a save that starts and ends
			// between polls. The server provides its own per-stream heartbeat.
			due := heartbeat > 0 && now.Sub(notified) >= heartbeat
			if due || !failed.IsZero() || current.source != last.source || !reflect.DeepEqual(current.file, last.file) {
				last, failed, notified = current, time.Time{}, now
				changed()
			}
		}
	}
}
