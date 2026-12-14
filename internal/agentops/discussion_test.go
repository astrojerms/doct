package agentops

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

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
