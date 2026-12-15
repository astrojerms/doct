package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/review"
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

func TestClientGuardsManagementWithoutReplaying(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	var reads, writes atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/document":
			reads.Add(1)
			fmt.Fprint(w, `{"instance":"current","revision":"today","trash":[{"id":"t","guard":"fresh","undo":"newer"}]}`)
		case "/api/threads":
			var a session.Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
				t.Error(err)
			}
			switch writes.Add(1) {
			case 1:
				if a.Instance != "current" || a.Revision != "selected" || a.Guard != "original" || a.Op != "delete-thread" {
					t.Errorf("incorrect open-session preconditions: %+v", a)
				}
				fmt.Fprint(w, `{"document_id":"d","revision":"selected"}`)
			case 2:
				if a.Instance != "displayed" || a.Revision != "today" || a.Guard != "old" || a.Undo != "chosen" || a.Op != "undo" {
					t.Errorf("silently replaced undo intent: %+v", a)
				}
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"error":"target changed"}`)
			case 3:
				w.WriteHeader(http.StatusForbidden)
			default:
				t.Error("unexpected write")
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	ctx := t.Context()
	r, err := session.Apply(ctx, s.URL, session.Action{Op: "delete-thread", ID: "t", Revision: "selected", Guard: "original"})
	if err != nil || r.Thread != nil || r.DocumentID != "d" {
		t.Fatalf("thread deletion: %+v, %v", r, err)
	}
	undo := session.Action{Op: "undo", ID: "t", Instance: "displayed", Guard: "old", Undo: "chosen"}
	if _, err := session.Apply(ctx, s.URL, undo); !errors.Is(err, session.ErrStale) {
		t.Fatalf("expected conflict: %v", err)
	}
	undo.Revision = "today"
	if _, err := session.Apply(ctx, s.URL, undo); !errors.Is(err, session.ErrDenied) || errors.Is(err, session.ErrAccess) {
		t.Fatalf("moderation refusal should not terminate the session: %v", err)
	}
	for _, action := range []session.Action{
		{Op: "purge", ID: "t", Guard: "old"},
		{Op: "delete-thread", ID: "t"},
		{Op: "undo", ID: "t", Guard: "old"},
	} {
		if _, err := session.Apply(ctx, s.URL, action); err == nil {
			t.Fatalf("accepted malformed or local-only %s", action.Op)
		}
	}
	if reads.Load() != 2 || writes.Load() != 3 {
		t.Fatalf("unexpected request or replay: %d reads, %d writes", reads.Load(), writes.Load())
	}
}

func TestMessageLinkUsesExactVisibleIdentity(t *testing.T) {
	const doc, thread, id = "doc&+", "thread?=", "é /#&id=other"
	v := session.View{DocumentID: doc, Threads: []session.Thread{{Thread: review.Thread{
		ID:       thread,
		Messages: []review.Message{{ID: "first", Body: "duplicate"}, {ID: id, Body: "duplicate"}, {ID: "gone", Deleted: true}},
	}}}}
	fragment, err := v.MessageLink("/private/path", id)
	if err != nil || !strings.HasPrefix(fragment, "#message?") {
		t.Fatalf("portable fragment %q: %v", fragment, err)
	}
	q, err := url.ParseQuery(strings.TrimPrefix(fragment, "#message?"))
	if err != nil || len(q) != 3 || q.Get("document") != doc || q.Get("thread") != thread || q.Get("id") != id {
		t.Fatalf("wrong message identity: %v, %v", q, err)
	}
	const origin = "https://review.example:8543"
	for _, target := range []string{origin, origin + "/"} {
		link, err := v.MessageLink(target, id)
		if err != nil || link != origin+"/"+fragment {
			t.Fatalf("live link %q: %v", link, err)
		}
	}
	for _, target := range []string{"https://user:secret@review.example", origin + "?secret", origin + "/private", origin + "#secret"} {
		if link, err := v.MessageLink(target, id); link != "" || err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe session root included in link or diagnostic")
		}
	}
	for _, targetID := range []string{"gone", "missing", thread} {
		if link, err := v.MessageLink(origin, targetID); link != "" || err == nil {
			t.Fatal("linked an unavailable message")
		}
	}
}

func TestClientDoesNotForwardDiscussion(t *testing.T) {
	var reads, writes atomic.Int32
	var forwarded atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/document" {
			reads.Add(1)
			fmt.Fprint(w, `{"revision":"current","threads":[]}`)
			return
		}
		if r.URL.Path == "/api/threads" {
			writes.Add(1)
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
			return
		}
		forwarded.Store(true)
	}))
	defer s.Close()
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	// A named origin cannot be a presentation. A numeric loopback target
	// with an explicit instance already has all its preconditions too.
	for i, tc := range []struct {
		target, instance string
		reads            int32
	}{
		{"http://localhost:" + u.Port(), "", 0},
		{s.URL, "displayed", 0},
		{s.URL, "", 1},
	} {
		_, err := session.Apply(t.Context(), tc.target, session.Action{
			Op: "reply", ID: "x", Body: "private", Author: "Ada", Revision: "current", Instance: tc.instance,
		})
		if err == nil || forwarded.Load() || reads.Load() != tc.reads || writes.Load() != int32(i+1) {
			t.Fatalf("unexpected redirect or discovery for %+v: forwarded=%v, reads=%d, writes=%d, error=%v", tc, forwarded.Load(), reads.Load(), writes.Load(), err)
		}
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
