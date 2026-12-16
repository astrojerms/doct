package agentops

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func inspectedReply(r ReviewResult) Request {
	return Request{Op: "reply", ID: r.Thread.ID, Author: "lee", Body: "  literal\r\nreply\n",
		Revision: r.Revision, Guard: r.Thread.Controls[0].Guard}
}

func TestGuardedReplyRacingWriters(t *testing.T) {
	path := draft(t, "first and second")
	post := Request{Op: "comment", Quote: "first", Author: "jo", Body: "Which?"}
	first := execute(t, path, post).(ReviewResult)
	post.Quote = "second"
	other := execute(t, path, post).(ReviewResult)
	execute(t, path, inspectedReply(other))

	// An unrelated write may win the lock without invalidating either
	// contender. Only the winner on this thread can use its original guard.
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := Execute(t.Context(), path, inspectedReply(first))
			results <- err
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, session.ErrStale) {
		t.Fatalf("expected one success and one stale reply, got %v and %v", a, b)
	}
	for _, r := range []ReviewResult{first, other} {
		thread := execute(t, path, Request{Op: "thread", ID: r.Thread.ID}).(ReviewResult).Thread
		if len(thread.Messages) != 2 || thread.Messages[1].Body != inspectedReply(r).Body || thread.Messages[1].Author != "lee" {
			t.Fatalf("lost or duplicate reply: %+v", thread.Messages)
		}
	}
}

func TestGuardedReplyBindsHistorySelectionAndReview(t *testing.T) {
	for _, change := range []string{"undo", "retarget", "hidden", "review", "source", "proposal"} {
		t.Run(change, func(t *testing.T) {
			path := draft(t, "word word")
			r := execute(t, path, Request{Op: "comment", Quote: "word", Start: new(int), Author: "jo", Body: "original"}).(ReviewResult)
			q := inspectedReply(r)
			read := func(name string) []byte {
				t.Helper()
				b, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			sidecar := path + ".doct.json"
			switch change {
			case "undo":
				m := r.Thread.Controls[1]
				edited := execute(t, path, Request{Op: "edit", ID: m.ID, Guard: m.Guard, Body: "corrected"}).(ReviewResult)
				m = edited.Thread.Controls[1]
				execute(t, path, Request{Op: "undo", ID: m.ID, Guard: m.Guard, Undo: m.Undo})
			case "retarget":
				second := len("word ")
				execute(t, path, Request{Op: "reattach", ID: q.ID, Quote: "word", Start: &second})
			case "hidden":
				execute(t, path, Request{Op: "delete-thread", ID: q.ID, Guard: q.Guard})
			case "review":
				changed := bytes.Replace(read(sidecar), []byte(r.DocumentID), []byte("another-review"), 1)
				if err := os.WriteFile(sidecar, changed, 0600); err != nil {
					t.Fatal(err)
				}
			case "source":
				if err := os.WriteFile(path, []byte("word word\n"), 0600); err != nil {
					t.Fatal(err)
				}
			case "proposal":
				execute(t, path, Request{Op: "suggest", ID: q.ID, Author: "sam", Replacement: "other"})
			}
			source, reviewBytes := read(path), read(sidecar)
			if result, err := Execute(t.Context(), path, q); !errors.Is(err, session.ErrStale) || result != nil || strings.Contains(err.Error(), "original") {
				t.Fatalf("expected stale reply without discussion details, got %+v, %v", result, err)
			}
			if !bytes.Equal(source, read(path)) || !bytes.Equal(reviewBytes, read(sidecar)) {
				t.Fatal("rejected reply changed the review pair")
			}
		})
	}
}

func TestGuardedReplyBeforePublication(t *testing.T) {
	for _, change := range []string{"source", "acceptance", "sync"} {
		t.Run(change, func(t *testing.T) {
			path := draft(t, "before")
			r := execute(t, path, Request{Op: "highlight", Author: "jo", Quote: "before"}).(ReviewResult)
			q := inspectedReply(r)
			sidecar := path + ".doct.json"
			before, err := os.ReadFile(sidecar)
			if err != nil {
				t.Fatal(err)
			}
			name, data := path+".doct.txn", []byte("interrupted")
			switch change {
			case "source":
				name, data = path, []byte("during")
			case "sync":
				data = review.SyncMarker("sync", "parent", path)
			}
			// Interleave after loading the review under lock, so the initial
			// pending check and source snapshot both passed.
			q.Access.Observe = func(_ time.Time, _ string, _ error) {
				if err := os.WriteFile(name, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err = Execute(t.Context(), path, q)
			if err == nil || change == "source" && !errors.Is(err, session.ErrStale) ||
				change == "sync" && !errors.Is(err, review.ErrSyncPending) ||
				change == "acceptance" && !strings.Contains(err.Error(), "interrupted acceptance") {
				t.Fatalf("unexpected publication outcome: %v", err)
			}
			if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, data) {
				t.Fatalf("lost intervening change: %s, %v", got, err)
			}
			if got, err := os.ReadFile(sidecar); err != nil || !bytes.Equal(got, before) {
				t.Fatalf("published interrupted reply: %s, %v", got, err)
			}
		})
	}
}

func TestGuardedReplyUnverifiedRegion(t *testing.T) {
	path := draft(t, "![diagram](wire.svg)\n")
	post := regionComment(t, path)
	r := execute(t, path, post).(ReviewResult)
	q := inspectedReply(r)
	for _, role := range []string{"reader", "commenter", "open", "editor"} {
		scoped := q
		scoped.Access = review.Access{Name: "jo", Role: role}
		if _, err := Execute(t.Context(), path, scoped); !errors.Is(err, session.ErrDenied) {
			t.Fatalf("guard accepted non-file authority %q: %v", role, err)
		}
	}
	missing := q
	missing.Revision = ""
	if _, err := Execute(t.Context(), path, missing); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("accepted missing revision: %v", err)
	}
	got := execute(t, path, q).(ReviewResult)
	th := got.Thread
	if got.Path != path || got.Revision != r.Revision || got.DocumentID != r.DocumentID || th.ID != q.ID ||
		th.Target != post.Target || th.Anchor != r.Thread.Anchor || th.Location.State != "detached" ||
		len(th.Messages) != 2 || th.Messages[1].Body != q.Body || th.Controls[0].Guard == q.Guard {
		t.Fatalf("reply lost evidence or implied an image grant: %+v", got)
	}
}

func TestPurgeRequiresItsOwnCurrentPreview(t *testing.T) {
	path := draft(t, "a passage")
	first := execute(t, path, Request{Op: "comment", Author: "jo", Quote: "passage", Body: "private-first"}).(ReviewResult)
	message := first.Thread.Controls[1]
	edit := Request{Op: "edit", ID: message.ID, Guard: message.Guard, Body: "private-second"}
	changed := execute(t, path, edit).(ReviewResult)
	message = changed.Thread.Controls[1]
	preview := Request{Op: "purge", ID: message.ID}
	read := func() []byte {
		t.Helper()
		data, err := os.ReadFile(path + ".doct.json")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := read()
	p := execute(t, path, preview).(PurgeResult)
	data, err := json.Marshal(p)
	if err != nil || bytes.Contains(data, []byte("private-")) || p.Purged || p.Guard == "" || p.Guard == message.Guard || p.Warning == "" ||
		p.Scope != "message" || p.ID != message.ID || p.ThreadID != first.Thread.ID || p.DocumentID != first.DocumentID {
		t.Fatalf("unexpected preview: %s, %v", data, err)
	}
	confirm := Request{Op: "purge", ID: p.ID, Guard: p.Guard}
	for _, q := range []Request{preview, confirm} {
		if _, err := Execute(t.Context(), "http://localhost:7331", q); err == nil || !strings.Contains(err.Error(), "local file") {
			t.Fatalf("purge should refuse a URL: %v", err)
		}
		q.Access = review.Access{Role: "editor", Name: "jo"}
		if _, err := Execute(t.Context(), path, q); !errors.Is(err, session.ErrDenied) {
			t.Fatalf("exposed purge to an editor: %v", err)
		}
	}
	stale := func(q Request) {
		t.Helper()
		if _, err := Execute(t.Context(), path, q); !errors.Is(err, session.ErrStale) {
			t.Fatalf("expected stale purge: %v", err)
		}
	}
	stale(Request{Op: "purge", ID: message.ID, Guard: message.Guard})
	if err := os.WriteFile(path, []byte("a changed passage"), 0600); err != nil {
		t.Fatal(err)
	}
	stale(confirm)
	if !bytes.Equal(before, read()) {
		t.Fatal("preview or denied purge changed review bytes")
	}
	p = execute(t, path, preview).(PurgeResult)
	confirm.Guard = p.Guard
	edit.Body, edit.Guard = "current", message.Guard
	execute(t, path, edit)
	stale(confirm)
	if got := read(); !bytes.Contains(got, []byte("private-first")) || !bytes.Contains(got, []byte("private-second")) {
		t.Fatal("stale confirmation discarded a retained version")
	}
	confirm.Guard = execute(t, path, preview).(PurgeResult).Guard
	result := execute(t, path, confirm).(PurgeResult)
	if !result.Purged || result.ID != message.ID || result.Guard != "" {
		t.Fatalf("unexpected receipt: %+v", result)
	}
	stale(confirm)
	if got := read(); bytes.Contains(got, []byte("private-")) || !bytes.Contains(got, []byte("current")) {
		t.Fatal("purge did not discard precisely the retained versions")
	}
}

func TestTrashIdentifiesOnlyWholeThreadPurge(t *testing.T) {
	path := draft(t, "a passage")
	first := execute(t, path, Request{Op: "comment", Author: "jo", Quote: "passage", Body: "private-opener"}).(ReviewResult)
	msg := first.Thread.Controls[1]
	withdrawn := execute(t, path, Request{Op: "delete", ID: msg.ID, Guard: msg.Guard}).(ReviewResult)
	thread := withdrawn.Thread.Controls[0]
	child := execute(t, path, Request{Op: "purge", ID: msg.ID}).(PurgeResult)
	hidden := execute(t, path, Request{Op: "delete-thread", ID: thread.ID, Guard: thread.Guard}).(ReviewResult)
	trash := execute(t, path, Request{Op: "trash"}).(TrashResult)
	if hidden.Thread != nil || len(trash.Trash) != 1 || trash.Trash[0].ID != thread.ID || trash.Trash[0].Undo == "" || !trash.Trash[0].Purge {
		t.Fatalf("unexpected delete or trash: %+v, %+v", hidden, trash)
	}
	p := execute(t, path, Request{Op: "purge", ID: thread.ID}).(PurgeResult)
	if p.Scope != "thread" || p.ID != thread.ID || p.ThreadID != "" || p.Guard == "" || p.Guard == trash.Trash[0].Guard {
		t.Fatalf("unexpected thread preview: %+v", p)
	}
	for _, q := range []Request{
		{Op: "purge", ID: msg.ID},
		{Op: "purge", ID: msg.ID, Guard: child.Guard},
		{Op: "purge", ID: thread.ID, Guard: child.Guard},
	} {
		if _, err := Execute(t.Context(), path, q); err == nil {
			t.Fatalf("accepted hidden or expanded scope: %+v", q)
		}
	}
	execute(t, path, Request{Op: "purge", ID: thread.ID, Guard: p.Guard})
	if trash := execute(t, path, Request{Op: "trash"}).(TrashResult); trash.Trash == nil || len(trash.Trash) != 0 {
		t.Fatalf("expected empty trash: %+v", trash)
	}
	if data, err := os.ReadFile(path + ".doct.json"); err != nil || bytes.Contains(data, []byte("private-opener")) {
		t.Fatalf("purge retained a deleted child's recovery: %v", err)
	}
}
