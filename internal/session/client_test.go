package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

func TestClientStaleWriteIsNeverRetried(t *testing.T) {
	var reads, writes atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/document":
			reads.Add(1)
			fmt.Fprint(w, `{"revision":"before","threads":[]}`)
		case "/api/threads":
			var a session.Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
				t.Error(err)
			}
			n := writes.Add(1)
			if n == 1 && a.Revision != "explicit" || n == 2 && a.Revision != "before" {
				t.Errorf("write %d: unexpected guard %q", n, a.Revision)
			}
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"error":"stale revision: current Markdown revision is after"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	for _, rev := range []string{"explicit", ""} {
		_, err := session.Apply(t.Context(), s.URL, session.Action{Op: "init", Revision: rev})
		if !errors.Is(err, session.ErrStale) || !strings.Contains(err.Error(), "after") {
			t.Fatalf("guard %q: expected stale error with new revision, got %v", rev, err)
		}
	}
	if reads.Load() != 1 || writes.Load() != 2 {
		t.Fatalf("want only one implicit guard read and two writes; got %d and %d", reads.Load(), writes.Load())
	}
}

func TestClientDoesNotForwardDiscussion(t *testing.T) {
	var forwarded atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/threads" {
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		forwarded.Store(true)
	}))
	defer s.Close()
	_, err := session.Apply(t.Context(), s.URL, session.Action{
		Op: "reply", ID: "x", Body: "private", Author: "Ada", Revision: "current",
	})
	if err == nil || forwarded.Load() {
		t.Fatalf("unexpected redirect: forwarded=%v, error=%v", forwarded.Load(), err)
	}
}

func TestWatchReconnectsAndConsumesCompleteMessages(t *testing.T) {
	var connections atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		if connections.Add(1) == 1 {
			fmt.Fprint(w, ": heartbeat\n\nevent: ignored\ndata: custom\n\ndata: first\ndata: part two\n\ndata: incomplete")
			return // Simulate losing the stream in the middle of an event.
		}
		fmt.Fprint(w, "data: connected\r\n\r\nevent: message\ndata: changed\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var observed []int32
	err := session.Watch(ctx, s.URL+"/", func() {
		observed = append(observed, connections.Load())
		if len(observed) == 3 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(observed, []int32{1, 2, 2}) {
		t.Fatalf("expected initial, reconnect and change then cancellation; got %v, %v", observed, err)
	}
}

func TestWatchReportsPermanentErrors(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error":"access denied"}`)
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := session.Watch(ctx, s.URL, func() { t.Error("unexpected notification") })
	if err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("expected server's denial, got %v", err)
	}
}

func TestWatchLocalChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("one")
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	var step int
	err := session.Watch(ctx, path, func() {
		step++
		view, err := session.Read(ctx, path)
		switch step {
		case 1:
			if err != nil || view.Markdown != "one" {
				t.Fatalf("initial document: %+v, %v", view, err)
			}
			write("two")
		case 2:
			if err != nil || view.Markdown != "two" {
				t.Fatalf("changed document: %+v, %v", view, err)
			}
			if _, err := session.Apply(ctx, path, session.Action{Op: "highlight", Quote: "two", Author: "Ada"}); err != nil {
				t.Fatal(err)
			}
		case 3:
			if err != nil || len(view.Threads) != 1 || view.Threads[0].Anchor.Quote != "two" {
				t.Fatalf("changed review: %+v, %v", view, err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		case 4:
			if !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected transient read failure, got %v", err)
			}
			write("two")
		case 5:
			if err != nil || view.Markdown != "two" {
				t.Fatalf("restored document: %+v, %v", view, err)
			}
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || step != 5 {
		t.Fatalf("watch ended at step %d: %v", step, err)
	}
}
