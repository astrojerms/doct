//go:build darwin || linux

package session

import (
	"bytes"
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

func TestStoredImageMustMatchOriginalReference(t *testing.T) {
	store, path := boundReview(t, project.Adjacent)
	const source = "<!-- id: first -->\n![One](a.svg)\n\n<!-- id: second -->\n![Two](b.svg)\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := LocalView(path)
	if err != nil || len(v.Artifacts) != 2 {
		t.Fatalf("expected two images: %+v, %v", v.Artifacts, err)
	}
	a := Action{Op: "comment", Author: "Lee", Body: "This one?", ExpectedDocumentID: &v.DocumentID, Revision: v.Revision, Target: v.Artifacts[0].Target}
	r, err := LocalApply(path, a)
	if err != nil {
		t.Fatal(err)
	}
	f, err := review.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	f.Threads[0].Target = v.Artifacts[1].Target
	bad, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", bad, 0600); err != nil {
		t.Fatal(err)
	}
	access := review.Access{Role: "reader", Name: "Sam", DocumentID: store.DocumentID()}
	meta := Presentation{ReviewID: rand.Text(), Title: "Plan", Author: "Ada"}
	for name, read := range map[string]func() (View, error){
		"local":            func() (View, error) { return LocalView(path) },
		"protected source": func() (View, error) { return LocalThreadsAs(path, ThreadFilter{SourceOnly: true}, access) },
		"workspace counts": func() (View, error) { return BoundCatalogViewAs(store, "list", access) },
		"presentation":     func() (View, error) { return PresentedView(store, review.Access{}, meta) },
	} {
		if v, err := read(); err == nil || v.Markdown != "" || v.DocumentID != "" || len(v.Threads) != 0 {
			t.Errorf("%s exposed mismatched evidence: %+v, %v", name, v.Threads, err)
		}
	}
	reply := Action{Op: "reply", ID: r.Thread.ID, Author: "Jo", Body: "Yes"}
	if _, err := BoundApplyAs(store, reply, review.Access{}); err == nil {
		t.Error("workspace replied to the wrong image")
	}
	if _, err := LocalApply(path, reply); err == nil {
		t.Error("local reply accepted inconsistent evidence")
	}
	if data, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(data, bad) {
		t.Fatalf("changed the invalid review: %v", err)
	}
}

func TestPresentationImagePlacementDoesNotExtendToWorkspace(t *testing.T) {
	store, path := boundReview(t, project.Adjacent)
	if err := os.WriteFile(path, []byte("![Plan](panel.svg)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	images := grantedPanel(t, "#123456")
	access := review.Access{Role: "open", DocumentID: store.DocumentID()}
	meta := Presentation{ReviewID: rand.Text(), Title: "Plan", Author: "Ada"}
	v, err := PresentedViewWithAssets(store, access, meta, images)
	if err != nil {
		t.Fatal(err)
	}
	a := regionComment(t, v)
	if _, err := BoundApplyAs(store, a, access); !errors.Is(err, ErrStale) {
		t.Fatalf("workspace implicitly granted an image: %v", err)
	}
	if _, err := BoundApplyWithAssets(store, a, access, images); err != nil {
		t.Fatal(err)
	}
	unverified, err := BoundViewAs(store, access)
	if err != nil || len(unverified.Threads) != 1 || unverified.Artifacts[0].Image.SHA256 != "" || unverified.Threads[0].Location.State != "detached" || unverified.Threads[0].Location.Reason == "" {
		t.Fatalf("image evidence escaped presentation: %+v, %v", unverified, err)
	}
	v, err = PresentedViewWithAssets(store, access, meta, images)
	if err != nil || v.Threads[0].Location.State != "attached" || v.Threads[0].Target != a.Target {
		t.Fatalf("presentation lost placement: %+v, %v", v, err)
	}
	th := v.Threads[0]
	reply := Action{Op: "reply", ID: th.ID, Author: "Sam", Body: "Yes", Revision: v.Revision, Guard: th.Controls[0].Guard}
	got, err := BoundReplyWithAssets(store, reply, access, images)
	if err != nil || got.Thread.Target != a.Target || got.Thread.Location.State != "attached" || len(got.Thread.Messages) != 2 {
		t.Fatalf("bound answer: %+v, %v", got, err)
	}
	if _, err := BoundReplyWithAssets(store, reply, access, images); !errors.Is(err, ErrStale) {
		t.Fatalf("replied with a stale guard: %v", err)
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
