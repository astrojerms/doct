//go:build linux || darwin

package portable

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestPortableRejectsWrongOriginalReference(t *testing.T) {
	t.Chdir(t.TempDir())
	const source = "<!-- id: first -->\n![Panel](a.svg)\n\n<!-- id: second -->\n![Panel](a.svg)\n"
	const path = "plan.md"
	doc := document.Snapshot{Path: path, Markdown: []byte(source)}
	idx := artifact.Build(path, doc.Markdown, nil)
	first, second := idx.Entries()[0].Target, idx.Entries()[1].Target
	a, err := idx.Select(first, doc.Revision())
	if err != nil {
		t.Fatal(err)
	}
	f := review.NewFile()
	th, err := f.AddTarget(a, first, "Sam", "Why here?")
	if err != nil {
		t.Fatal(err)
	}
	th.Target = second // Same exact quote and path, different named reference.
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, source)
	put(t, path+sidecar, string(data))
	put(t, "bad.doct", string(archive(t,
		member{manifestName, `{"version":1,"document":"plan.md","assets":[],"discussions":true}`, 0600},
		member{"files/plan.md", source, 0600},
		member{"files/plan.md.doct.json", string(data), 0600},
	)))
	if err := Pack(path, "broken.doct", nil, true); err == nil {
		t.Error("packed a mismatched image reference")
	}
	if err := Unpack("bad.doct", "broken"); err == nil {
		t.Error("imported a mismatched image reference")
	}
	wantAbsent(t, "broken.doct")
	wantAbsent(t, "broken")
}

func TestPortableArtifactDiscussions(t *testing.T) {
	imageDir(t)
	const path = "notes/plan.md"
	const image = "img/map.svg"
	const source = "Café\r\n\r\n![Panel](img/map.svg)\r\n\r\n" +
		"| Part | State |\r\n| --- | --- |\r\n| A | Ready |\r\n\r\n" +
		"```mermaid\r\nflowchart LR\r\nA --> B\r\n```\r\n"
	const private = "\r\n```mermaid\r\nflowchart LR\r\nPrivateNode --> Gone\r\n```\r\n"
	put(t, path, source+private)
	doc, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	images, err := Images(path, []string{image})
	if err != nil {
		t.Fatal(err)
	}
	idx := artifact.Build(path, doc.Markdown, images)
	entries := idx.Entries()
	if len(entries) != 4 || entries[0].Image.Path != image || entries[1].Kind != "table" ||
		len(entries[2].Elements) == 0 || len(entries[3].Elements) == 0 {
		t.Fatalf("missing artifact choices: %+v", entries)
	}
	region := artifact.Target{Kind: "region", Artifact: entries[0].Target.Artifact, Image: entries[0].Image,
		Rect: artifact.Rect{X: 5000, Width: 5000, Height: 5000}}
	f := review.NewFile()
	req := review.Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID, Instance: "live",
		Revision: doc.Revision(), SubmissionID: "operation-number-1", Author: "Sam",
	}
	for _, target := range []artifact.Target{region, entries[1].Target, entries[2].Elements[0].Target, entries[3].Elements[0].Target} {
		a, err := idx.Select(target, req.Revision)
		if err != nil {
			t.Fatal(err)
		}
		req.Comments = append(req.Comments, review.DraftComment{Start: a.Start, Quote: a.Quote, Body: "Why here?", Target: target})
	}
	req.Comments[3].Body = "private message"
	if _, _, err := f.SubmitWithAssets(doc, req, func(int) (string, int) { return "preamble", 0 }, images); err != nil {
		t.Fatal(err)
	}
	if err := f.Threads[0].Reply("Lee", "Look at the corner"); err != nil {
		t.Fatal(err)
	}
	c := f.Controls(&f.Threads[3], review.Access{})[0]
	if _, err := f.Manage("delete-thread", c.ID, c.Guard, "", "", review.Access{}); err != nil {
		t.Fatal(err)
	}
	put(t, path, source)
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path+sidecar, string(raw))
	if err := Pack(path, "shared.doct", []string{image}, true); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path+sidecar, string(raw))
	z, err := zip.OpenReader("shared.doct")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, entry := range z.File {
		data, err := fs.ReadFile(z, entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("PrivateNode")) || bytes.Contains(data, []byte("private message")) {
			t.Fatalf("deleted artifact leaked into %s", entry.Name)
		}
	}
	if err := Unpack("shared.doct", "received"); err != nil {
		t.Fatal(err)
	}
	const copyPath = "received/plan.md"
	wantFile(t, copyPath, source)
	wantFile(t, "received/"+image, wire)
	shared, err := review.Load(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	if shared.Version != 5 || shared.DocumentID != f.DocumentID || !reflect.DeepEqual(shared.Threads, f.Threads) ||
		!reflect.DeepEqual(shared.Deliveries, f.Deliveries) || len(shared.Trash(review.Access{})) != 0 {
		t.Fatal("lost original selections or delivery evidence, or inherited private recovery")
	}
	current := []byte(source)
	if loc := artifact.Build(copyPath, current, nil).Locate(shared.Threads[0].Target); loc.State != "detached" || loc.Start != nil || loc.End != nil {
		t.Fatalf("archive conferred a grant: %+v", loc)
	}
	granted, err := Images(copyPath, []string{image})
	if err != nil {
		t.Fatal(err)
	}
	if loc := artifact.Build(copyPath, current, granted).Locate(shared.Threads[0].Target); loc.State != "attached" {
		t.Fatalf("explicitly granted original bytes did not verify: %+v", loc)
	}
	result, err := session.LocalApply(copyPath, session.Action{Op: "reply", ID: shared.Threads[0].ID, Author: "Jo", Body: "Found it"})
	if err != nil || result.Thread == nil || result.Thread.Target != region || len(result.Thread.Messages) != 3 || result.Thread.Messages[2].Body != "Found it" {
		t.Fatalf("cannot continue region discussion without a grant: %+v, %v", result, err)
	}

	// A reference in either file gives Pack no authority to follow it.
	if err := os.Remove("notes/" + image); err != nil {
		t.Fatal(err)
	}
	if err := Pack(path, "no-image.doct", nil, true); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("no-image.doct", "no-image"); err != nil {
		t.Fatal(err)
	}
	wantAbsent(t, "no-image/"+image)
	if _, err := review.Load("no-image/plan.md"); err != nil {
		t.Fatal(err)
	}

	// A well-formed but substituted rectangle disagrees with its delivery.
	f.Threads[0].Target.Rect.Width--
	bad, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path+sidecar, string(bad))
	put(t, "bad.doct", string(archive(t,
		member{manifestName, `{"version":1,"document":"plan.md","assets":[],"discussions":true}`, 0600},
		member{"files/plan.md", source, 0600},
		member{"files/plan.md.doct.json", string(bad), 0600},
	)))
	if err := Pack(path, "broken.doct", nil, true); err == nil {
		t.Fatal("packed a substituted selection")
	}
	if err := Unpack("bad.doct", "broken"); err == nil {
		t.Fatal("imported a substituted selection")
	}
	wantAbsent(t, "broken.doct")
	wantAbsent(t, "broken")
}
