//go:build darwin || linux

package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
)

func TestPresentationBoundSnapshot(t *testing.T) {
	store, path := boundReview(t, project.Adjacent)
	access := review.Access{Role: "open", DocumentID: store.DocumentID()}
	meta := Presentation{ReviewID: rand.Text(), Title: "Plan", Author: "Ada", Cursor: 12, Finished: true}
	v, err := PresentedView(store, access, meta)
	if err != nil || v.Path != "notes.md" || v.Markdown != "one worker" || v.DocumentID != store.DocumentID() ||
		v.Presentation == nil || v.Presentation.Cursor != 0 || v.Presentation.Finished || v.Actor != nil {
		t.Fatalf("initial snapshot: %+v, %v", v, err)
	}
	req := review.Submission{ReviewID: meta.ReviewID, DocumentID: v.DocumentID, Revision: v.Revision,
		Instance: rand.Text(), SubmissionID: rand.Text(), Author: "Jo",
		Comments: []review.DraftComment{{Quote: "one", Body: "Why?"}}}
	publish := func() {
		t.Helper()
		err := store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
			_, write, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
			return write, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	publish()
	v, err = PresentedView(store, access, meta)
	if err != nil || v.Presentation == nil || v.Presentation.Cursor != 1 || v.Presentation.Finished ||
		len(v.Threads) != 1 || v.Threads[0].Messages[0].Author != "Jo" || v.Presentation.Author != "Ada" {
		t.Fatalf("submission and discussion diverged: %+v, %v", v, err)
	}
	req.SubmissionID, req.Comments, req.Finish = rand.Text(), nil, true
	publish()
	v, err = PresentedView(store, access, meta)
	if err != nil || v.Presentation == nil || v.Presentation.Cursor != 2 || !v.Presentation.Finished {
		t.Fatalf("lost finish: %+v, %v", v, err)
	}
	meta.ReviewID = rand.Text()
	other, err := PresentedView(store, access, meta)
	if err != nil || other.Presentation == nil || other.Presentation.Cursor != 0 || other.Presentation.Finished || len(other.Threads) != 1 {
		t.Fatalf("submission state leaked between presentations: %+v, %v", other, err)
	}
	ordinary, err := BoundViewAs(store, access)
	if err != nil || ordinary.Presentation != nil || len(ordinary.Threads) != 1 {
		t.Fatalf("ordinary review entered presentation mode: %+v, %v", ordinary, err)
	}
	for _, denied := range []review.Access{{Role: "open", DocumentID: "other"}, {Role: "open", Active: func() bool { return false }}} {
		if v, err := PresentedView(store, denied, meta); !errors.Is(err, ErrAccess) || v.Presentation != nil || v.Markdown != "" {
			t.Fatalf("disclosed unauthorized presentation: %+v, %v", v, err)
		}
	}
	data, err := json.Marshal(review.NewFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	if v, err := PresentedView(store, access, meta); err == nil || v.Presentation != nil || v.Markdown != "" {
		t.Fatalf("substituted review exposed: %+v, %v", v, err)
	}
}

func TestPresentationReplyRequiresInspectedDiscussion(t *testing.T) {
	store, _ := boundReview(t, project.Adjacent)
	access := review.Access{Role: "commenter", Name: "Jo"}
	r, err := BoundApplyAs(store, Action{Op: "comment", Quote: "worker", Body: "Why?"}, access)
	if err != nil {
		t.Fatal(err)
	}
	a := Action{Op: "reply", ID: r.Thread.ID, Guard: r.Thread.Controls[0].Guard, Body: "Because", Revision: r.Revision}
	if _, err := BoundApplyAs(store, a, access); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ordinary reply accepted a guard: %v", err)
	}
	stale := a
	stale.Revision = "changed"
	if _, err := BoundReplyAs(store, stale, access); !errors.Is(err, ErrStale) {
		t.Fatalf("reply ignored source change: %v", err)
	}
	if _, err := BoundReplyAs(store, a, access); err != nil {
		t.Fatal(err)
	}
	if _, err := BoundReplyAs(store, a, access); !errors.Is(err, ErrStale) {
		t.Fatalf("reused guard after reply: %v", err)
	}
	v, err := BoundViewAs(store, access)
	if err != nil || len(v.Threads) != 1 || len(v.Threads[0].Messages) != 2 || v.Threads[0].Messages[1].Body != a.Body {
		t.Fatalf("guarded reply duplicated or lost: %+v, %v", v, err)
	}
}
