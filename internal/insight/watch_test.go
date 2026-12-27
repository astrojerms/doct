package insight_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/agentops"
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

func TestWatchDiscussionHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		t.Chdir(t.TempDir())
		const path = "plan.md"
		if err := os.WriteFile(path, []byte("stable source"), 0600); err != nil {
			t.Fatal(err)
		}
		apply := func(a session.Action) session.Result {
			t.Helper()
			result, err := session.LocalApply(path, a)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip("local review writes require directory locking")
			}
			if err != nil {
				t.Fatalf("%s: %v", a.Op, err)
			}
			return result
		}
		snapshot := func() session.View {
			t.Helper()
			v, err := session.LocalView(path)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		thread := apply(session.Action{Op: "comment", Quote: "stable", Body: "visible opener", Author: "Sam"}).Thread
		reply := apply(session.Action{Op: "reply", ID: thread.ID, Body: "superseded-private", Author: "Jo"}).Thread.Messages[1]
		apply(session.Action{Op: "comment", Quote: "source", Body: "unrelated", Author: "Lee"})
		initial := changes(t, snapshot(), "")
		manage := func(op, id, body string) {
			t.Helper()
			c, ok := snapshot().Control(id)
			if !ok {
				t.Fatalf("missing control for %s", op)
			}
			action := session.Action{Op: op, ID: id, Body: body, Guard: c.Guard}
			if op == "undo" {
				action.Undo = c.Undo
			}
			apply(action)
		}
		// The first edit precedes subscription: catch up, then keep following
		// the same review without ever changing the source revision.
		manage("edit", reply.ID, "corrected-private")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var events []insight.Delta
		done := make(chan error, 1)
		go func() {
			done <- insight.Watch(ctx, path, initial.Cursor, func(d insight.Delta) error {
				events = append(events, d)
				return nil
			})
		}()

		since := initial.Cursor
		check := func(op string) insight.Delta {
			t.Helper()
			synctest.Wait()
			d := changes(t, snapshot(), since)
			if len(events) != 1 || !reflect.DeepEqual(events[0], d) || d.Revision != initial.Revision || len(d.Sections) != 0 {
				t.Fatalf("%s: watch and changes disagree or include unrelated changes: %+v / %+v", op, events, d)
			}
			events = nil
			since = d.Cursor
			raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(since, "v1."))
			if err != nil || bytes.Contains(raw, []byte("-private")) || bytes.Contains(raw, []byte("visible opener")) {
				t.Fatalf("%s: cursor contains discussion or is invalid: %v", op, err)
			}
			data, err := json.Marshal(d)
			if err != nil || bytes.Contains(data, []byte("superseded-private")) || op != "edit" && bytes.Contains(data, []byte("corrected-private")) {
				t.Fatalf("%s: change contains retained text or could not be encoded: %v", op, err)
			}
			if op == "delete-thread" {
				if !slices.Equal(d.RemovedThreads, []string{thread.ID}) || len(d.Threads) != 0 || bytes.Contains(data, []byte("visible opener")) {
					t.Fatal("deleted thread was not reported by removed ID alone")
				}
			} else if len(d.RemovedThreads) != 0 || len(d.Threads) != 1 || d.Threads[0].ID != thread.ID {
				t.Fatalf("%s: expected only the current discussion", op)
			}
			return d
		}
		edited := check("edit").Threads[0].Messages[1]
		if edited.ID != reply.ID || edited.Body != "corrected-private" || edited.EditedAt == nil || edited.EditedBy == "" {
			t.Fatal("missed edit in catch-up")
		}
		for _, step := range []struct{ op, id string }{
			{"delete", reply.ID}, {"unhighlight", thread.ID}, {"delete-thread", thread.ID},
			{"undo", thread.ID}, {"purge", reply.ID},
		} {
			manage(step.op, step.id, "")
			time.Sleep(time.Second)
			d := check(step.op)
			if step.op == "delete-thread" {
				continue
			}
			current := d.Threads[0]
			m := current.Messages[1]
			if current.Unhighlighted != (step.op != "delete") || !m.Deleted || m.Body != "" || m.ID != reply.ID {
				t.Fatalf("%s: wrong mark or withdrawn slot", step.op)
			}
			c := current.Controls[2]
			if c.ID != reply.ID || (c.Undo != "") != (step.op != "purge") || c.Purge != (step.op != "purge") {
				t.Fatalf("%s: stale recovery controls", step.op)
			}
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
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

func TestWatchRemoteHTMLSourceChange(t *testing.T) {
	const before = "# Literal heading\r\n<p>Café</p>"
	const after = "# Other literal heading\r\n<p>Café</p>"
	var edited atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: connected\n\n")
		case "/api/document":
			source := before
			if edited.Load() {
				source = after
			}
			v := view(source)
			v.Path = "plan.HTM"
			json.NewEncoder(w).Encode(v)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	check := func(d insight.Delta, source string) {
		t.Helper()
		if d.Path != server.URL || d.Revision != view(source).Revision || len(d.Sections) != 1 || len(d.RemovedSections) != 0 {
			t.Fatalf("wrong source delta: %+v", d)
		}
		s := d.Sections[0]
		if s.Heading != "" || s.Level != 0 || s.Start != 0 || s.End != len(source) || s.Markdown != source {
			t.Fatalf("wrong HTML region: %+v", s)
		}
	}
	result, err := agentops.Execute(ctx, server.URL, agentops.Request{Op: "changes"})
	if err != nil {
		t.Fatal(err)
	}
	initial := result.(insight.Delta)
	check(initial, before)
	edited.Store(true)
	stop := errors.New("done")
	err = insight.Watch(ctx, server.URL, initial.Cursor, func(d insight.Delta) error {
		check(d, after)
		if d.Cursor == initial.Cursor || d.Sections[0].ID != initial.Sections[0].ID {
			t.Fatalf("HTML edit did not advance the same region: %+v", d)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatalf("watch did not resume after HTML edit: %v", err)
	}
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
