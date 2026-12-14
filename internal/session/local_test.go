//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func localDocument(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLocalReviewAcrossEdits(t *testing.T) {
	const source = "λ λ\r\n"
	path := localDocument(t, source)
	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	doc := document.Snapshot{Markdown: []byte(source)}
	if v.Path != "notes.md" || v.Markdown != source || v.Revision != doc.Revision() || v.HTML != "" ||
		v.DocumentID != "" || v.Threads == nil || len(v.Threads) != 0 {
		t.Fatalf("unexpected initial view: %+v", v)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("view initialized the review: %v", err)
	}
	zero := 0
	first, err := LocalApply(path, Action{Op: "highlight", Quote: "λ", Start: &zero, Author: "Jo", Revision: v.Revision})
	if err != nil {
		t.Fatal(err)
	}
	h := first.Thread
	if first.DocumentID == "" || first.Revision != v.Revision || h == nil || h.Messages == nil || len(h.Messages) != 0 ||
		h.Location.Start == nil || *h.Location.Start != 0 || h.Location.End == nil || *h.Location.End != 2 {
		t.Fatalf("unexpected highlight: %+v, %+v", first, h)
	}
	const body = "  keep this\r\n"
	reply := Action{Op: "reply", ID: h.ID, Body: body, Author: "Sam", Revision: v.Revision}
	if _, err := LocalApply(path, reply); err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApply(path, Action{Op: "resolve", ID: h.ID}); err != nil {
		t.Fatal(err)
	}
	const edited = "λ new text\r\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApply(path, Action{Op: "reopen", ID: h.ID, Revision: v.Revision}); !errors.Is(err, ErrStale) || strings.Contains(err.Error(), path) {
		t.Fatalf("expected public revision conflict, got %v", err)
	}
	current, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	if current.DocumentID != first.DocumentID || current.Markdown != edited || current.Revision == first.Revision ||
		len(current.Threads) != 1 || current.Threads[0].Location.State != "detached" || current.Threads[0].Status != "resolved" {
		t.Fatalf("lost resolution or guessed the surviving copy: %+v", current)
	}
	fixed, err := LocalApply(path, Action{Op: "reattach", ID: h.ID, Quote: "new", Revision: current.Revision})
	if err != nil {
		t.Fatal(err)
	}
	th := fixed.Thread
	if th == nil || th.ID != h.ID || th.OriginalQuote != "λ" || th.Status != "resolved" || th.Anchor.Revision != current.Revision ||
		th.Location.Start == nil || *th.Location.Start != 3 || len(th.Messages) != 1 || th.Messages[0].Author != "Sam" || th.Messages[0].Body != body {
		t.Fatalf("bad reattachment: %+v", th)
	}
	stored, err := review.Load(path)
	if err != nil || stored.DocumentID != first.DocumentID || len(stored.Threads) != 1 || stored.Threads[0].Anchor != th.Anchor {
		t.Fatalf("inconsistent stored review: %+v, %v", stored, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != edited {
		t.Fatalf("changed Markdown: %q, %v", data, err)
	}
}

func TestFirstCommentGuardsInitialization(t *testing.T) {
	path := localDocument(t, "passage")
	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	a := Action{
		Op: "comment", Quote: "passage", Author: "Jo", Body: "which?", Revision: v.Revision,
		ExpectedDocumentID: &v.DocumentID,
	}
	// Both writers saw no review. Only the first to acquire the lock may
	// initialize it, even though the Markdown revision never changes.
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := LocalApply(path, a)
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if second == nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrStale) {
		t.Fatalf("want one successful write and one conflict, got %v and %v", first, second)
	}
	current, err := review.Load(path)
	if err != nil || current.Version != 1 || current.DocumentID == "" || len(current.Threads) != 1 {
		t.Fatalf("first comment: %+v, %v", current, err)
	}

	// A missing sidecar cannot satisfy an expectation from an earlier review.
	a.ExpectedDocumentID = &current.DocumentID
	if err := os.Remove(path + ".doct.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApply(path, a); !errors.Is(err, ErrStale) {
		t.Fatalf("removed review: %v", err)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale comment reinitialized the review: %v", err)
	}
}

func TestLocalRejectsInvalidActions(t *testing.T) {
	path := localDocument(t, "éaaa")
	created, err := LocalApply(path, Action{Op: "comment", Quote: "é", Author: "Jo", Body: "Question?"})
	if err != nil {
		t.Fatal(err)
	}
	id := created.Thread.ID
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	for _, a := range []Action{
		{Op: "unknown", ID: id},
		{Op: "init", ID: id},
		{Op: "init", ExpectedDocumentID: &created.DocumentID},
		{Op: "resolve", ID: id, ExpectedDocumentID: &created.DocumentID},
		{Op: "delete-thread", ID: id, Guard: created.Thread.Controls[0].Guard, ExpectedDocumentID: &created.DocumentID},
		{Op: "highlight", Quote: "é"},
		{Op: "highlight", Quote: "é", Body: "not a comment", Author: "Jo"},
		{Op: "comment", Quote: "é", Author: "Jo"},
		{Op: "comment", Quote: "é", Body: " \t", Author: "Jo"},
		{Op: "reply", ID: id, Body: "answer", Author: " "},
		{Op: "reply", ID: id, Body: "answer", Author: "Sam", Quote: "é"},
		{Op: "resolve", ID: id, Author: "Jo"},
		{Op: "resolve", ID: id, Start: &zero},
		{Op: "resolve", ID: "unknown"},
		{Op: "reopen"},
		{Op: "reattach", ID: id, Quote: "aa", Start: &zero},
		{Op: "reattach", ID: id, Quote: "aa"},
		{Op: "reply", ID: id, Author: "Sam", Body: "answer", Guard: "unexpected"},
		{Op: "resolve", ID: id, Undo: "unexpected"},
		{Op: "delete", ID: created.Thread.Messages[0].ID},
		{Op: "undo", ID: id, Guard: "current"},
		{Op: "delete-thread", ID: id, Guard: "current", Undo: "unexpected"},
		{Op: "unhighlight", ID: id, Guard: "current", Start: &zero},
		{Op: "edit", ID: created.Thread.Messages[0].ID, Guard: "current", Body: " \t"},
		{Op: "edit", ID: created.Thread.Messages[0].ID, Guard: "current", Body: "answer", Author: "Jo"},
		{Op: "purge", ID: id, Guard: "current", Body: "unexpected"},
	} {
		_, err := LocalApply(path, a)
		if !errors.Is(err, ErrInvalid) || strings.Contains(err.Error(), path) {
			t.Fatalf("%+v: expected public action error, got %v", a, err)
		}
		if a.Quote == "aa" && a.Start == nil && !strings.Contains(err.Error(), "[2 3]") {
			t.Errorf("missing ambiguous byte starts: %v", err)
		}
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rejected action changed the review: %v", err)
	}
}

func TestLocalStorageErrorsArePrivate(t *testing.T) {
	path := localDocument(t, "passage")
	if err := os.WriteFile(path+".doct.json", []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := LocalApply(path, Action{Op: "init"})
	if err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, ErrStale) {
		t.Fatalf("expected private storage error, got %v", err)
	}
	if _, err := LocalView(path); err == nil {
		t.Fatal("served an unreadable review as empty")
	}
}

func TestVerifiedContributionAndModeration(t *testing.T) {
	path := localDocument(t, "passage")
	owner := review.Access{Role: "commenter", Name: "Sam", Key: bytes.Repeat([]byte("s"), 32)}
	opened, err := LocalApplyAs(path, Action{Op: "comment", Author: "Forged", Quote: "passage", Body: "opener"}, owner)
	if err != nil {
		t.Fatal(err)
	}
	thread := opened.Thread
	if thread.Author != owner.Name || thread.Messages[0].Author != owner.Name || !thread.Controls[1].Manage {
		t.Fatal("opening comment was not attributed to its verified creator")
	}
	const private = "private-before-moderation"
	replied, err := LocalApplyAs(path, Action{Op: "reply", ID: thread.ID, Body: private}, owner)
	if err != nil {
		t.Fatal(err)
	}
	reply := replied.Thread.Messages[1]
	control := replied.Thread.Controls[2]
	if reply.Author != owner.Name || control.ID != reply.ID || !control.Manage || control.Purge {
		t.Fatal("incorrect reply ownership or authority")
	}
	edit := Action{Op: "edit", ID: reply.ID, Guard: control.Guard, Body: "correction", Revision: opened.Revision}
	for _, other := range []review.Access{
		{Role: "reader", Name: owner.Name, Key: owner.Key},
		{Role: "commenter", Name: owner.Name},
		{Role: "commenter", Name: owner.Name, Key: bytes.Repeat([]byte("x"), 32)},
	} {
		v, err := LocalThreadsAs(path, ThreadFilter{ID: thread.ID}, other)
		if err != nil {
			t.Fatal(err)
		}
		if c, ok := v.Control(reply.ID); !ok || c.Manage || c.Purge || c.Undo != "" {
			t.Fatal("a name match granted message management")
		}
		if _, err := LocalApplyAs(path, edit, other); !errors.Is(err, ErrDenied) {
			t.Fatalf("unverified author could edit: %v", err)
		}
	}
	inactive := owner
	inactive.Active = func() bool { return false }
	if _, err := LocalApplyAs(path, edit, inactive); !errors.Is(err, ErrAccess) {
		t.Fatalf("revoked login: %v", err)
	}
	editor := review.Access{Name: "Lee", Role: "editor", Key: bytes.Repeat([]byte("l"), 32)}
	edited, err := LocalApplyAs(path, edit, editor)
	if err != nil {
		t.Fatal(err)
	}
	got := edited.Thread.Messages[1]
	if got.Author != owner.Name || got.EditedBy != editor.Name || got.EditedAt == nil || got.Body != edit.Body {
		t.Fatal("moderation did not distinguish original author from editor")
	}
	if _, err := LocalApplyAs(path, edit, editor); !errors.Is(err, ErrStale) {
		t.Fatalf("same-revision stale edit: %v", err)
	}
	latest := edited.Thread.Controls[2]
	if latest.Purge || latest.Undo == "" || latest.Guard == control.Guard {
		t.Fatal("wrong controls after moderation")
	}
	v, err := LocalViewAs(path, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, public := range []any{v, edited} {
		data, err := json.Marshal(public)
		if err != nil || bytes.Contains(data, []byte(private)) || bytes.Contains(data, editor.Key) {
			t.Fatal("projected moderation included retained data")
		}
	}
	if c, ok := v.Control(reply.ID); !ok || c.Undo != "" {
		t.Fatal("owner offered undo of moderator's action")
	}
	undo := Action{Op: "undo", ID: reply.ID, Guard: latest.Guard, Undo: latest.Undo}
	if _, err := LocalApplyAs(path, undo, owner); !errors.Is(err, ErrDenied) {
		t.Fatalf("owner attempted to undo moderation: %v", err)
	}
	for _, access := range []review.Access{editor, {Role: "open"}} {
		if _, err := LocalApplyAs(path, Action{Op: "purge", ID: reply.ID, Guard: latest.Guard}, access); !errors.Is(err, ErrDenied) {
			t.Fatalf("%s attempted to purge: %v", access.Role, err)
		}
	}
	restored, err := LocalApplyAs(path, undo, editor)
	if err != nil || restored.Thread.Messages[1].Body != private {
		t.Fatalf("restore authorized edit: %v", err)
	}
	if _, err := LocalApplyAs(path, edit, editor); !errors.Is(err, ErrStale) {
		t.Fatalf("restored body must not revive the old guard: %v", err)
	}
}

func TestThreadGuardsAndExplicitReattachment(t *testing.T) {
	path := localDocument(t, "first second")
	initial, err := LocalApply(path, Action{Op: "highlight", Quote: "first", Author: "Lee"})
	if err != nil {
		t.Fatal(err)
	}
	id := initial.Thread.ID
	removal, err := LocalApply(path, Action{Op: "unhighlight", ID: id, Guard: initial.Thread.Controls[0].Guard})
	if err != nil || !removal.Thread.Unhighlighted || removal.Thread.Location.State != "attached" {
		t.Fatalf("unhighlight lost placement: %v", err)
	}
	c := removal.Thread.Controls[0]
	restore := Action{Op: "undo", ID: id, Guard: c.Guard, Undo: c.Undo}
	if _, err := LocalApply(path, Action{Op: "reply", ID: id, Body: "why?", Author: "Sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := LocalApply(path, Action{Op: "delete-thread", ID: id, Guard: c.Guard}); !errors.Is(err, ErrStale) {
		t.Fatalf("deletion with an unseen reply: %v", err)
	}
	fixed, err := LocalApply(path, Action{Op: "reattach", ID: id, Quote: "second"})
	if err != nil || fixed.Thread.Unhighlighted || fixed.Thread.Anchor.Quote != "second" ||
		fixed.Thread.Controls[0].Undo != "" || len(fixed.Thread.Messages) != 1 {
		t.Fatalf("reattach failed to supersede mark removal: %v", err)
	}
	if _, err := LocalApply(path, restore); !errors.Is(err, ErrStale) {
		t.Fatalf("old removal still reversible: %v", err)
	}
}

func TestWatchViewsCurrentDiscussionOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := localDocument(t, "passage")
		const private = "withdrawn-during-watch"
		initial, err := LocalApply(path, Action{Op: "comment", Quote: "passage", Author: "Jo", Body: private})
		if err != nil {
			t.Fatal(err)
		}
		thread, message := initial.Thread.ID, initial.Thread.Messages[0].ID
		ctx, stop := context.WithTimeout(t.Context(), 3*time.Second)
		defer stop()
		step := 0
		err = WatchViews(ctx, path, func(v View, err error) {
			if err != nil {
				t.Fatal(err)
			}
			step++
			if step > 1 {
				data, err := json.Marshal(v)
				if err != nil || bytes.Contains(data, []byte(private)) {
					t.Fatal("retained body in watch snapshot")
				}
				if _, err := v.MessageLink(path, message); err == nil {
					t.Fatal("link to withdrawn message")
				}
			}
			var action Action
			switch step {
			case 1:
				c, ok := v.Control(message)
				if !ok || c.Guard == "" {
					t.Fatal("missing message guard")
				}
				action = Action{Op: "delete", ID: message, Guard: c.Guard}
			case 2, 4:
				c, ok := v.Control(thread)
				if !ok || len(v.Trash) != 0 || !v.Threads[0].Messages[0].Deleted {
					t.Fatal("withdrawn slot lost across thread restoration")
				}
				action = Action{Op: "delete-thread", ID: thread, Guard: c.Guard}
			case 3, 5:
				c, ok := v.Control(thread)
				if !ok || len(v.Threads) != 0 || !c.Purge || c.Undo == "" {
					t.Fatal("unexpected deleted thread projection")
				}
				reader, err := LocalViewAs(path, review.Access{Role: "reader"})
				if err != nil || len(reader.Trash) != 0 || len(reader.Threads) != 0 {
					t.Fatalf("reader saw deleted thread: %v", err)
				}
				action = Action{Op: "undo", ID: thread, Guard: c.Guard, Undo: c.Undo}
				if step == 5 {
					action = Action{Op: "purge", ID: thread, Guard: c.Guard}
				}
			case 6:
				if len(v.Trash) != 0 || len(v.Threads) != 0 {
					t.Fatal("purged discussion remained available")
				}
				stop()
				return
			}
			result, err := LocalApply(path, action)
			if err != nil || result.Revision != initial.Revision {
				t.Fatalf("step %d: %v", step, err)
			}
			if (result.Thread == nil) != (action.Op == "delete-thread" || action.Op == "purge") {
				t.Fatalf("wrong result visibility after %s", action.Op)
			}
		})
		if !errors.Is(err, context.Canceled) || step != 6 {
			t.Fatalf("watch ended after step %d: %v", step, err)
		}
	})
}
