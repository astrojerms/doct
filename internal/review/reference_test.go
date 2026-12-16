package review

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
)

// Fixed wire examples, including Go JSON escaping, omitted fields and a
// region's complete image evidence. Whitespace in opaque IDs is significant.
func TestReferenceV1(t *testing.T) {
	md := []byte("Café <&> and <&>\r\n")
	start := 14
	a, err := anchor.Select(md, digest(md), "<&>", &start)
	if err != nil {
		t.Fatal(err)
	}
	text := NewFile()
	text.DocumentID = "review:ü \n"
	th, err := text.Add(a, "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	th.ID = "thread:\"A&B\"\x00"
	region := regionReview(t)
	region.DocumentID, region.Threads[0].ID = "panel", "area"
	for _, tc := range []struct {
		file File
		want string
	}{
		{text, "doct:v1:b849fc17a6a18ec0d13a1578861722aac5780cc643e511dfcbf7365b4f7f3d4e:" +
			"8092f5686c222b82dcc249515ec411c78a82799fa36e305b0906b094b8a4287a:" +
			"f2ec30b8518d6ef54695a48b85054c3f7dcd2bcc03894fb0c9982f188e69a803"},
		{region, "doct:v1:320e00e73a7d24a9a44cde87e98d150e10e72b05ccffb74e7332354fdd85c5e5:" +
			"65ca31dc2c62f89e44e9b67e8e537440269a99222d5e9b4a6238166a1ae990b1:" +
			"562a01d150524013e7edf34cb1539a1c3997bf8a943d535fd103f395cc466c79"},
	} {
		f := reloadDiscussion(t, tc.file)
		th := &f.Threads[0]
		rev := th.Anchor.Revision
		if got, err := Reference(f.DocumentID, rev, th); err != nil || got != tc.want {
			t.Fatalf("reference for %q = %q, %v; want %q", th.ID, got, err, tc.want)
		}
		ref, err := ParseReference(tc.want)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ref.Find(&f, rev); err != nil || got != th {
			t.Fatalf("failed to identify %q in local copy: %v", th.ID, err)
		}
	}
}

func TestParseReferenceRejectsNoncanonicalTokens(t *testing.T) {
	d := strings.Repeat("a", 64)
	valid := "doct:v1:" + d + ":" + d + ":" + d
	for _, bad := range []string{
		"", " " + valid, valid + "\n", "`" + valid + "`", "https://example.org/" + valid,
		valid + "; echo secret", valid + ":" + d, valid[:len(valid)-1], valid + "0",
		strings.Replace(valid, "v1", "v2", 1), strings.Replace(valid, "doct", "DOCT", 1),
		strings.Replace(valid, "a:", ":a", 1), strings.Replace(valid, "a:", "aa", 1),
		strings.Replace(valid, d, strings.ToUpper(d), 1), strings.Replace(valid, "a:a", "a:g", 1),
		valid[:len(valid)-1] + "\x00", valid[:len(valid)-1] + "\xff",
	} {
		if _, err := ParseReference(bad); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("parsing %q: %v", bad, err)
		}
	}
}

func selectedReference(t *testing.T, f *File, revision string, th *Thread) ThreadReference {
	t.Helper()
	token, err := Reference(f.DocumentID, revision, th)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := ParseReference(token)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func TestReferenceFollowsCurrentDiscussion(t *testing.T) {
	f := managementFixture(t)
	// The first thread shares the chosen selection but not its identity.
	th, err := f.Add(f.Threads[0].Anchor, "Lee", "old opener")
	if err != nil {
		t.Fatal(err)
	}
	rev := digest([]byte("a later revision without the quote\r\n"))
	ref := selectedReference(t, &f, rev, th)
	if err := th.Reply("Ada", "today's reply"); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "edit", f.Controls(th, Access{})[1], "corrected")
	localChange(t, &f, "unhighlight", f.Controls(th, Access{})[0], "")
	th.SetResolved(true)
	f = reloadDiscussion(t, f)
	th = &f.Threads[1]
	if got, err := ref.Find(&f, rev); err != nil || got != th || got.Status != "resolved" || got.Messages[0].Body != "corrected" || got.Messages[1].Body != "today's reply" {
		t.Fatalf("did not return current discussion: %+v, %v", got, err)
	}
	if got, err := ref.Find(&f, th.Anchor.Revision); got != nil || err == nil {
		t.Fatal("accepted the original anchor revision instead of the referenced Markdown")
	}
	other := f
	other.DocumentID += " "
	if got, err := ref.Find(&other, rev); got != nil || err == nil {
		t.Fatal("matched a different document with the same source and thread")
	}
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	if got, err := ref.Find(&f, rev); got != nil || err == nil {
		t.Fatal("selected a hidden or substitute discussion")
	}
	if token, err := Reference(f.DocumentID, rev, th); token != "" || err == nil {
		t.Fatal("generated a reference for a deleted thread")
	}
}

func TestReferenceReattachmentIsNotAGuard(t *testing.T) {
	md := []byte("worker and worker")
	rev := digest(md)
	at := func(start int) anchor.Anchor {
		a, err := anchor.Select(md, rev, "worker", &start)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	f := NewFile()
	th, err := f.Add(at(0), "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	ref := selectedReference(t, &f, rev, th)
	guard := f.Project(Access{}).ThreadGuard(th)
	if err := f.Reattach(th, at(11)); err != nil {
		t.Fatal(err)
	}
	if got, err := ref.Find(&f, rev); got != nil || err == nil {
		t.Fatal("followed the other occurrence on identical Markdown")
	}
	if err := f.Reattach(th, at(0)); err != nil {
		t.Fatal(err)
	}
	if got, err := ref.Find(&f, rev); err != nil || got != th || f.Project(Access{}).ThreadGuard(th) == guard {
		t.Fatal("returning to the same selection must restore the reference but not the write guard")
	}
}

func TestReferenceBindsStoredEvidence(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	rev := digest([]byte("current Markdown"))
	ref := selectedReference(t, &f, rev, th)
	for name, change := range map[string]func(*Thread){
		"original quote":  func(v *Thread) { v.OriginalQuote += "!" },
		"stored quote":    func(v *Thread) { v.Anchor.Quote += "!" },
		"stored revision": func(v *Thread) { v.Anchor.Revision = rev },
		"before":          func(v *Thread) { v.Anchor.Before-- },
		"after":           func(v *Thread) { v.Anchor.After-- },
		"context":         func(v *Thread) { v.Anchor.Context = strings.Repeat("0", 64) },
	} {
		candidate := f
		candidate.Threads = []Thread{*th}
		change(&candidate.Threads[0])
		if got, err := ref.Find(&candidate, rev); err == nil || got != nil {
			t.Errorf("ignored changed %s", name)
		}
	}
}

func TestReferenceBindsTypedSelection(t *testing.T) {
	f := regionReview(t)
	th := &f.Threads[0]
	rev := th.Anchor.Revision
	ref := selectedReference(t, &f, rev, th)
	original := th.Target
	for _, change := range []func(*artifact.Target){
		func(v *artifact.Target) { v.Rect.X = 5000 },
		func(v *artifact.Target) { v.Image.SHA256 = strings.Repeat("e", 64) },
		func(v *artifact.Target) { *v = artifact.Target{Kind: "artifact", Artifact: v.Artifact} },
		func(v *artifact.Target) { *v = artifact.Target{} },
	} {
		th.Target = original
		change(&th.Target)
		if got, err := ref.Find(&f, rev); err == nil || got != nil {
			t.Errorf("accepted substitute for the original region: %+v", th.Target)
		}
	}

	md := []byte("```mermaid\ngraph LR\nA --> B --> C\n```\n")
	idx := artifact.Build("design.md", md, nil)
	var edges []artifact.Target
	for _, e := range idx.Entries()[0].Elements {
		if e.Kind == "edge" {
			edges = append(edges, e.Target)
		}
	}
	rev = digest(md)
	a, err := idx.Select(edges[0], rev)
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.ValidateOriginal(edges[1], a); err != nil {
		t.Fatalf("expected two edges sharing one anchor: %v", err)
	}
	f = NewFile()
	th, err = f.AddTarget(a, edges[0], "Ada", "which connection?")
	if err != nil {
		t.Fatal(err)
	}
	ref = selectedReference(t, &f, rev, th)
	th.Target = edges[1]
	if got, err := ref.Find(&f, rev); err == nil || got != nil {
		t.Fatal("matched another edge with the same quote, range and parent")
	}
}
