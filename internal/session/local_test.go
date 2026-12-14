//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
