package insight_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/session"
)

func TestWatchReviewEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "plan.md")
		if err := os.WriteFile(path, []byte("stable source"), 0600); err != nil {
			t.Fatal(err)
		}
		apply := func(a session.Action) session.Result {
			t.Helper()
			r, err := session.LocalApply(path, a)
			if errors.Is(err, errors.ErrUnsupported) {
				t.Skip("local review writes require directory locking")
			}
			if err != nil {
				t.Fatalf("%s: %v", a.Op, err)
			}
			return r
		}
		snapshot := func() session.View {
			t.Helper()
			v, err := session.LocalView(path)
			if err != nil {
				t.Fatal(err)
			}
			// Changes and Watch report the caller's target, not LocalView's basename.
			v.Path = path
			return v
		}
		thread := apply(session.Action{Op: "highlight", Author: "Sam", Quote: "stable"}).Thread
		initial := changes(t, snapshot(), "")
		question := apply(session.Action{Op: "request", ID: thread.ID, Author: "Sam", Assignee: "Jo", Body: "private question"})
		requestID := question.Thread.Messages[0].ID
		answer := session.Action{Op: "approve", ID: requestID, Revision: question.Revision, Author: "Jo", Body: "private evidence"}
		responseID := apply(answer).Thread.Messages[1].ID

		// Start after the answer, with the cursor from before the question.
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
		observe := func(visible bool) session.View {
			t.Helper()
			time.Sleep(time.Second)
			synctest.Wait()
			v := snapshot()
			d := changes(t, v, since)
			if len(events) != 1 || !reflect.DeepEqual(events[0], d) || d.Revision != initial.Revision || len(d.Sections) != 0 {
				t.Fatalf("watch and changes disagree on discussion-only update: %+v / %+v", events, d)
			}
			events = nil
			since = d.Cursor
			raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(since, "v1."))
			if err != nil || bytes.Contains(raw, []byte("private ")) {
				t.Fatalf("invalid cursor or review content in cursor: %v", err)
			}
			summary, notices := session.Summary(v), session.Notifications(v, "Sam")
			if !visible {
				data, err := json.Marshal(d)
				if err != nil || bytes.Contains(data, []byte("private ")) || len(d.Threads)+len(summary)+len(notices) != 0 || !slices.Equal(d.RemovedThreads, []string{thread.ID}) {
					t.Fatalf("hidden review evidence escaped deletion: %s, %v", data, err)
				}
				return v
			}
			if len(d.Threads) != 1 || len(d.Threads[0].Messages) != 2 || len(summary) != 1 || len(summary[0].Approvals) != 1 ||
				len(notices) != 1 || !slices.Equal(notices[0].Items, []session.Notification{{Reason: "response", MessageID: responseID, RequestID: requestID, Author: "Jo", Outcome: "approve"}}) {
				t.Fatalf("missing or duplicate answer: %+v / %+v / %+v", d, summary, notices)
			}
			q, a := d.Threads[0].Messages[0], d.Threads[0].Messages[1]
			if q.ID != requestID || q.Request == nil || q.Request.Revision != question.Revision || a.ID != responseID || a.Response == nil || a.Response.RequestID != q.ID || summary[0].Approvals[0].ResponseID != a.ID {
				t.Fatal("lost reviewed revision or identity")
			}
			return v
		}
		unchanged := func() session.View {
			t.Helper()
			time.Sleep(time.Second)
			synctest.Wait()
			v := snapshot()
			if d := changes(t, v, since); d.Cursor != since || len(d.Threads) != 0 || len(events) != 0 {
				t.Fatalf("replayed an unchanged discussion: %+v / %+v", d, events)
			}
			return v
		}
		observe(true)
		apply(answer)
		current := unchanged()
		apply(session.Action{Op: "delete-thread", ID: thread.ID, Guard: current.Threads[0].Controls[0].Guard})
		hidden := observe(false)
		c := hidden.Trash[0]
		apply(session.Action{Op: "undo", ID: thread.ID, Guard: c.Guard, Undo: c.Undo})
		current = observe(true)
		apply(session.Action{Op: "delete-thread", ID: thread.ID, Guard: current.Threads[0].Controls[0].Guard})
		hidden = observe(false)
		apply(session.Action{Op: "purge", ID: thread.ID, Guard: hidden.Trash[0].Guard})
		purged := unchanged()
		if len(purged.Trash)+len(session.Summary(purged))+len(session.Notifications(purged, "Sam")) != 0 {
			t.Fatal("purged review reappeared in current activity")
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}
