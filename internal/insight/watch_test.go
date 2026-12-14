package insight_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/session"
)

func TestWatchLocalReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var events []insight.Delta
	err := insight.Watch(ctx, path, "", func(d insight.Delta) error {
		events = append(events, d)
		switch len(events) {
		case 1:
			return os.WriteFile(path, []byte("two"), 0600)
		case 2:
			_, err := session.LocalApply(path, session.Action{Op: "comment", Quote: "two", Body: "check", Author: "agent"})
			return err
		default:
			cancel()
			return nil
		}
	})
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("local review writes require directory locking")
	}
	if !errors.Is(err, context.Canceled) || len(events) != 3 {
		t.Fatalf("events: %+v, %v", events, err)
	}
	for i, text := range []string{"one", "two"} {
		d := events[i]
		if d.Path != path || len(d.Sections) != 1 || d.Sections[0].Markdown != text || len(d.Threads) != 0 {
			t.Fatalf("event %d: %+v", i, d)
		}
	}
	d := events[2]
	if len(d.Sections) != 0 || len(d.Threads) != 1 || d.Threads[0].Messages[0].Body != "check" || d.Revision != events[1].Revision {
		t.Fatalf("discussion event: %+v", d)
	}
}

func TestWatchLocalReturnsToSavedCursor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plan.md")
		write := func(text string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write("stable")
		before := changes(t, view("stable"), "")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var events []insight.Delta
		done := make(chan error, 1)
		go func() {
			done <- insight.Watch(ctx, path, before.Cursor, func(d insight.Delta) error {
				events = append(events, d)
				return nil
			})
		}()
		synctest.Wait()
		for _, text := range []string{"", "stable", "stable"} {
			write(text)
			time.Sleep(time.Second)
			synctest.Wait()
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if len(events) != 2 || events[0].Cursor == before.Cursor || events[1].Cursor != before.Cursor ||
			len(events[1].Sections) != 1 || events[1].Sections[0].Markdown != "stable" {
			t.Fatalf("expected a truncation and one restoration: %+v", events)
		}
	})
}

func TestWatchLocalReportsFailedPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plan.md")
		if err := os.WriteFile(path, []byte("stable"), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		calls := 0
		err := insight.Watch(ctx, path, "", func(d insight.Delta) error {
			calls++
			return os.Remove(path)
		})
		if !errors.Is(err, os.ErrNotExist) || calls != 1 {
			t.Fatalf("expected a read error after the initial snapshot, got %d events and %v", calls, err)
		}
	})
}

func TestWatchReconnectSkipsUnchangedNotifications(t *testing.T) {
	var connections atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/events":
			connections.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: connected\n\ndata: heartbeat\n\n")
		case "/api/document":
			v := view("# Same\n# Before\n")
			if connections.Load() > 1 {
				v = view("# Same\n# After\n")
			}
			json.NewEncoder(w).Encode(v)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	before := changes(t, view("# Same\n# Before\n"), "")
	stop := errors.New("output closed")
	var got []insight.Delta
	err := insight.Watch(ctx, server.URL, before.Cursor, func(d insight.Delta) error {
		got = append(got, d)
		return stop
	})
	if !errors.Is(err, stop) || connections.Load() != 2 || len(got) != 1 || len(got[0].Sections) != 1 ||
		got[0].Sections[0].Markdown != "# After\n" || len(got[0].RemovedSections) != 1 || got[0].RemovedSections[0] != before.Sections[1].ID {
		t.Fatalf("reconnect: %+v, %v", got, err)
	}
}

func TestWatchAdvancesCursorAfterCatchUp(t *testing.T) {
	// Three invalidations: the initial read catches up, the next is a
	// heartbeat, and the third reflects another edit to the same section.
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/events" {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: connected\n\ndata: heartbeat\n\ndata: changed\n\n")
			return
		}
		source := "# One\nnow\n# Two\n"
		if reads.Add(1) >= 3 {
			source = "# One\nlater\n# Two\n"
		}
		json.NewEncoder(w).Encode(view(source))
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	before := changes(t, view("# One\nthen\n# Two\n"), "")
	var texts []string
	err := insight.Watch(ctx, server.URL, before.Cursor, func(d insight.Delta) error {
		if len(d.Sections) != 1 {
			t.Fatalf("expected just the changed section, got %+v", d)
		}
		texts = append(texts, d.Sections[0].Markdown)
		if len(texts) == 2 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || len(texts) != 2 || texts[0] != "# One\nnow\n" || texts[1] != "# One\nlater\n" {
		t.Fatalf("events: %q, %v", texts, err)
	}
}

func TestWatchRejectsBadCursorAndReadFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.md")
	unexpected := func(d insight.Delta) error { t.Fatalf("unexpected event: %+v", d); return nil }
	if err := insight.Watch(t.Context(), path, "broken", unexpected); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected cursor error before subscribing, got %v", err)
	}
	if err := insight.Watch(t.Context(), path, "", unexpected); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected input error, got %v", err)
	}
}
