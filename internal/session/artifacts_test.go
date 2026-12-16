//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/review"
)

const drawing = "# Café\r\n\r\n```mermaid\r\nflowchart LR\r\n%% id: dispatch\r\nA[Run] --> B[Run]\r\n```\r\n"

func nodeComment(t *testing.T, v View) Action {
	t.Helper()
	if len(v.Artifacts) != 1 {
		t.Fatalf("missing unique drawing: %+v", v.Artifacts)
	}
	for _, m := range v.Artifacts[0].Elements {
		if m.Kind == "node" && m.Key == "B" && !m.Target.IsZero() {
			return Action{Op: "comment", Author: "Lee", Body: "Which step?", Revision: v.Revision,
				ExpectedDocumentID: &v.DocumentID, Instance: v.Instance, Target: m.Target}
		}
	}
	t.Fatal("no choice for B")
	return Action{}
}

func TestArtifactCommentPreconditionsAndAuthority(t *testing.T) {
	path := localDocument(t, drawing)
	v, err := LocalThreadsAs(path, ThreadFilter{SourceOnly: true}, review.Access{})
	if err != nil {
		t.Fatal(err)
	}
	a := nodeComment(t, v)
	for _, mutate := range []func(*Action){
		func(b *Action) { b.Revision = "" },
		func(b *Action) { b.ExpectedDocumentID = nil },
		func(b *Action) { b.Start = new(int) },
		func(b *Action) { b.Quote = "B[Run]" },
		func(b *Action) { b.Body = " " },
		func(b *Action) { b.ID = "thread" },
		func(b *Action) { b.Target.Rect.Width = 10 },
		func(b *Action) { b.Op = "highlight"; b.Body = "" },
		func(b *Action) { b.Op = "reply"; b.ID = "thread" },
		func(b *Action) { b.Op = "assign"; b.ID = "thread"; b.Assignee = "jo"; b.Body, b.Author = "", "" },
	} {
		bad := a
		mutate(&bad)
		if _, err := LocalApply(path, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid selection %+v: %v", bad, err)
		}
	}
	for _, mutate := range []func(*Action){
		func(b *Action) { b.Revision = "previous" },
		func(b *Action) { b.Target.Element = "C" },
		func(b *Action) { b.Target.Artifact.Key = "id:another" },
	} {
		bad := a
		mutate(&bad)
		if _, err := LocalApply(path, bad); !errors.Is(err, ErrStale) {
			t.Fatalf("stale selection %+v: %v", bad, err)
		}
	}
	if _, err := LocalApplyAs(path, a, review.Access{Role: "reader", Name: "jo"}); !errors.Is(err, ErrDenied) {
		t.Fatalf("reader posted a typed comment: %v", err)
	}
	owner := review.Access{Role: "commenter", Name: "jo", Key: bytes.Repeat([]byte("j"), 32)}
	revoked := owner
	active := true
	revoked.Active = func() bool { ok := active; active = false; return ok }
	if _, err := LocalApplyAs(path, a, revoked); !errors.Is(err, ErrAccess) {
		t.Fatalf("revoked before publication: %v", err)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid comment initialized a review: %v", err)
	}
	r, err := LocalApplyAs(path, a, owner)
	if err != nil || r.Thread == nil || r.Thread.Target != a.Target || r.Thread.Author != owner.Name || !r.Thread.Controls[1].Manage {
		t.Fatalf("lost authority or selection: %+v, %v", r.Thread, err)
	}
	if _, err := LocalApplyAs(path, a, owner); !errors.Is(err, ErrStale) {
		t.Fatalf("a second writer reused the uninitialized review: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != drawing {
		t.Fatalf("comment changed source: %v", err)
	}
}

func TestArtifactAndTextRemainIndependent(t *testing.T) {
	path := localDocument(t, drawing)
	const statement = "A[Run] --> B[Run]"
	text, err := LocalApply(path, Action{Op: "comment", Author: "Lee", Body: "Text?", Quote: statement})
	if err != nil {
		t.Fatal(err)
	}
	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	a := nodeComment(t, v)
	r, err := LocalApply(path, a)
	if err != nil {
		t.Fatal(err)
	}
	th := r.Thread
	if th.Anchor.Start != strings.Index(drawing, statement) || th.Anchor.Quote != statement || th.CurrentQuote != statement || th.Anchor.Revision != v.Revision {
		t.Fatalf("not original UTF-8 bytes: %+v", th)
	}
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Action{
		{Op: "reattach", ID: th.ID, Quote: statement},
		{Op: "request", ID: th.ID, Author: "jo", Body: "Approve?", Assignee: "lee", Guard: th.Controls[0].Guard},
		{Op: "suggest", ID: th.ID, Author: "jo", Replacement: new(string), Guard: th.Controls[0].Guard},
	} {
		if _, err := LocalApply(path, bad); err == nil {
			t.Fatalf("accepted %s on an artifact", bad.Op)
		}
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("refused operation altered the sidecar: %v", err)
	}
	// The unrelated text thread's inspected guard still permits an edit proposal.
	if _, err := LocalApply(path, Action{Op: "suggest", ID: text.Thread.ID, Author: "jo", Replacement: new(string), Guard: text.Thread.Controls[0].Guard}); err != nil {
		t.Fatal(err)
	}
	moved := strings.ReplaceAll(drawing, "B[Run]", "B[Wrapped up]")
	moved = "Intro.\r\n\r\n" + strings.Replace(moved, "LR", "TD", 1)
	if err := os.WriteFile(path, []byte(moved), 0600); err != nil {
		t.Fatal(err)
	}
	v, err = LocalThreadsAs(path, ThreadFilter{ID: th.ID}, review.Access{})
	if err != nil || len(v.Threads) != 1 {
		t.Fatalf("moved: %+v, %v", v, err)
	}
	current := v.Threads[0]
	const changed = "A[Run] --> B[Wrapped up]"
	if current.Target != a.Target || current.Anchor != th.Anchor || current.CurrentQuote != changed || current.Location.State != "attached" ||
		*current.Location.Start != strings.Index(moved, changed) || *current.Location.End != strings.Index(moved, changed)+len(changed) || current.Controls[0].Guard != th.Controls[0].Guard {
		t.Fatalf("changed meaning or reused old range: %+v", current)
	}
	// Keep the exact same statement in a different drawing. A reply still
	// addresses the old discussion, never the surviving text.
	if err := os.WriteFile(path, []byte(strings.Replace(drawing, "dispatch", "other", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	replied, err := LocalApply(path, Action{Op: "reply", ID: th.ID, Author: "Sam", Body: "This step moved"})
	if err != nil {
		t.Fatal(err)
	}
	got := replied.Thread
	if got.ID != th.ID || got.Target != a.Target || got.Anchor != th.Anchor || got.Location.State != "detached" || got.Location.Reason == "" || got.Location.Start != nil || got.Location.End != nil || got.CurrentQuote != "" || len(got.Messages) != 2 {
		t.Fatalf("followed a label instead of the parent: %+v", got)
	}
}

func grantedPanel(t *testing.T, color string) asset.Set {
	t.Helper()
	img, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect x="1" y="2" width="50" height="30" fill="` + color + `"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return asset.Set{"panel.svg": img}
}

func regionComment(t *testing.T, v View) Action {
	t.Helper()
	if len(v.Artifacts) != 1 || v.Artifacts[0].Image.SHA256 == "" {
		t.Fatalf("missing granted image: %+v", v.Artifacts)
	}
	e := v.Artifacts[0]
	return Action{Op: "comment", Author: "Lee", Body: "Top right?", Revision: v.Revision, Instance: v.Instance, ExpectedDocumentID: &v.DocumentID,
		Target: artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: artifact.Rect{X: 5000, Width: 5000, Height: 5000}}}
}

func TestCommentOnMultilineImage(t *testing.T) {
	const quote = "![Status:\n    - Running\n    - Retrying](panel.svg)"
	const prefix = "Café\n\n"
	images := grantedPanel(t, "#102030")
	for _, kind := range []string{"artifact", "region"} {
		t.Run(kind, func(t *testing.T) {
			path := localDocument(t, prefix+quote+"\n")
			v, err := ReadWithAssets(t.Context(), path, images)
			if err != nil {
				t.Fatal(err)
			}
			a := regionComment(t, v)
			e := v.Artifacts[0]
			if e.Start != len(prefix) || e.End != len(prefix)+len(quote) || e.Target.IsZero() || e.Image.Path != "panel.svg" {
				t.Fatalf("wrong image evidence: %+v", e)
			}
			if kind == "artifact" {
				a.Target = e.Target
			}
			r, err := ApplyWithAssets(t.Context(), path, a, images)
			if err != nil {
				t.Fatal(err)
			}
			th := r.Thread
			if th.Target != a.Target || th.Location.State != "attached" || th.Anchor.Start != len(prefix) ||
				th.Anchor.Quote != quote || th.CurrentQuote != quote || th.Anchor.Revision != v.Revision {
				t.Fatalf("lost original image selection: %+v", th)
			}
		})
	}
}

func TestRegionGrantIsNotASelectionCapability(t *testing.T) {
	path := localDocument(t, "![Plan](panel.svg)\n")
	images, other := grantedPanel(t, "#102030"), grantedPanel(t, "#102031")
	v, err := ReadWithAssets(t.Context(), path, images)
	if err != nil {
		t.Fatal(err)
	}
	a := regionComment(t, v)
	for _, grants := range []asset.Set{nil, other} {
		if _, err := ApplyWithAssets(t.Context(), path, a, grants); !errors.Is(err, ErrStale) {
			t.Fatalf("accepted stale image: %v", err)
		}
	}
	r, err := ApplyWithAssets(t.Context(), path, a, images)
	if err != nil || r.Thread.Target != a.Target || r.Thread.Location.State != "attached" {
		t.Fatalf("creation: %+v, %v", r, err)
	}
	for _, tc := range []struct {
		grants asset.Set
		reason string
	}{{nil, "unverified"}, {other, "changed"}, {images, ""}} {
		v, err := ReadThreadsWithAssets(t.Context(), path, ThreadFilter{ID: r.Thread.ID}, tc.grants)
		if err != nil || len(v.Threads) != 1 || v.Revision != a.Revision {
			t.Fatalf("image refresh: %+v, %v", v, err)
		}
		th := v.Threads[0]
		if th.Target != a.Target || !strings.Contains(th.Location.Reason, tc.reason) || (th.Location.State == "attached") != (tc.reason == "") || (th.CurrentQuote != "") != (tc.reason == "") {
			t.Fatalf("got %+v for %q", th, tc.reason)
		}
	}
}
