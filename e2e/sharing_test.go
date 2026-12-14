package e2e

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func (d draft) writeFixture(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(d.dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func requireUnpack(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("unpacking requires exclusive directory rename")
	}
}

func TestSharingPackage(t *testing.T) {
	requireUnpack(t)
	const image = "media/chart.png"
	const data = "\x89PNG\r\n\x1a\n\x00\xff"
	d := newDraft(t, "# Café\r\n\r\n![Chart](media/chart.png)  \r\n[Data](table.csv) [Private](notes.txt)")
	if err := os.Mkdir(filepath.Join(d.dir, "media"), 0700); err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, image, data)
	d.writeFixture(t, "table.csv", "A,B\r\n1,2\r\n")
	d.writeFixture(t, "notes.txt", "not for distribution")
	const note = "PrivateReviewMessage"
	initial := d.json(t, "comment", path, "--quote", "Chart", "--body", note, "--json")
	id := initial.Thread.ID
	d.ok(t, "assign", path, id, "--to", "Sam")
	change := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "Graph", "--json"))
	review := d.contents(t, path+".doct.json")

	// Package from outside the document directory. Neither following links nor
	// discovering a sidecar makes those files part of a default distribution.
	work := draft{dir: t.TempDir()}
	source := filepath.Join(d.dir, path)
	work.ok(t, "pack", source, "-o", "plain.doct")
	z, err := zip.OpenReader(filepath.Join(work.dir, "plain.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	manifest, err := fs.ReadFile(z, "manifest.json")
	if err != nil || len(z.File) != 2 || bytes.Contains(manifest, []byte(note)) || bytes.Contains(manifest, []byte(initial.DocumentID)) {
		t.Fatalf("expected only a public manifest and source, got %d entries, manifest %q (%v)", len(z.File), manifest, err)
	}
	work.ok(t, "unpack", "plain.doct", "-o", "plain")
	plain := draft{dir: filepath.Join(work.dir, "plain")}
	if plain.contents(t, path) != d.source || plain.json(t, "threads", path, "--json").DocumentID != "" {
		t.Fatal("default package changed the document or included discussions")
	}
	for _, name := range []string{image, "table.csv", "notes.txt"} {
		if _, err := os.Lstat(filepath.Join(plain.dir, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected asset %q in plain package (%v)", name, err)
		}
	}

	work.ok(t, "pack", source, "-o", "review.doct", "--asset", image, "--asset", "table.csv", "--with-discussions")
	work.ok(t, "unpack", "review.doct", "-o", "review copy")
	recipient := draft{dir: filepath.Join(work.dir, "review copy")}
	for _, name := range []string{path, image, "table.csv"} {
		if recipient.contents(t, name) != d.contents(t, name) {
			t.Errorf("changed bytes of %q during round trip", name)
		}
	}
	if _, err := os.Lstat(filepath.Join(recipient.dir, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("unexpected unselected asset (%v)", err)
	}
	got := decode[struct {
		DocumentID string `json:"document_id"`
		Revision   string
		Thread     agentThread
	}](t, recipient.ok(t, "thread", path, id, "--json"))
	th := got.Thread
	th.attached(t, strings.Index(d.source, "Chart"), "Chart")
	if got.DocumentID != initial.DocumentID || got.Revision != initial.Revision || th.ID != id || th.Assignee != "Sam" ||
		!slices.Equal(th.Messages, initial.Thread.Messages) || !slices.Equal(th.Suggestions, []suggestion{change.Suggestion}) {
		t.Fatalf("lost review history in transit: %+v", got)
	}
	recipient.ok(t, "reply", path, id, "--body", "Received.")
	work.reject(t, "unpack", "review.doct", "-o", "review copy")
	if replies := recipient.json(t, "thread", path, id, "--json").Thread.Messages; len(replies) != 2 || replies[1].Body != "Received." {
		t.Fatalf("unpack overwrote the recipient's discussion: %+v", replies)
	}
	if d.contents(t, path) != d.source || d.contents(t, path+".doct.json") != review {
		t.Fatal("sharing changed the original document or discussion")
	}
}

func TestSharingUnsafePackage(t *testing.T) {
	requireUnpack(t)
	// Include a real source before the invalid asset. Unpacking must not
	// publish even that first file or let the asset escape the destination.
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range []struct{ name, body string }{
		{"manifest.json", `{"version":1,"document":"plan.md","assets":["../outside"],"discussions":false}`},
		{"files/plan.md", "# Plan"},
		{"files/../outside", "overwritten"},
	} {
		f, err := w.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	d := draft{dir: t.TempDir()}
	d.writeFixture(t, "unsafe.doct", buf.String())
	d.writeFixture(t, "outside", "original")
	if err := os.Mkdir(filepath.Join(d.dir, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, "src/plan.md", "# Plan")
	d.reject(t, "pack", "src/plan.md", "--asset", "../outside", "-o", "bad.doct")
	d.reject(t, "unpack", "unsafe.doct", "-o", "out")
	if entries, err := os.ReadDir(d.dir); err != nil || len(entries) != 3 || d.contents(t, "outside") != "original" {
		t.Fatalf("unsafe package operation changed destination or left files: %v (%v)", entries, err)
	}
}

func TestSharingOfflineExport(t *testing.T) {
	const removed = "OldConfidentialPassage"
	const message = "PrivateFeedback"
	d := newDraft(t, "# PublicHeading\n\n"+removed)
	first := d.json(t, "comment", path, "--quote", removed, "--body", message, "--author", "PrivateReviewer", "--json")
	d.ok(t, "reply", path, first.Thread.ID, "--body", "FollowUp</script><img src=x onerror=alert(1)>")
	d.ok(t, "resolve", path, first.Thread.ID)
	d.edit(t, "# PublicHeading\n\nCurrentText")
	review := d.contents(t, path+".doct.json")
	work := draft{dir: t.TempDir()}
	source := filepath.Join(d.dir, path)
	work.ok(t, "export", source, "--html", "-o", "public.html")
	plain := work.contents(t, "public.html")
	contains(t, plain, "PublicHeading", "CurrentText")
	for _, private := range []string{removed, message, "PrivateReviewer", "FollowUp", first.Thread.ID, first.DocumentID} {
		if strings.Contains(plain, private) {
			t.Errorf("default export disclosed %q", private)
		}
	}
	work.reject(t, "export", source, "--html", "-o", "public.html", "--with-discussions")
	if work.contents(t, "public.html") != plain {
		t.Fatal("export overwrote an existing public file")
	}
	work.ok(t, "export", source, "--html", "-o", "review.html", "--with-discussions")
	shared := work.contents(t, "review.html")
	contains(t, shared, "PublicHeading", "CurrentText", removed, message, "PrivateReviewer", "FollowUp")
	contains(t, strings.ToLower(shared), "resolved", "detached")
	if strings.Contains(shared, "<img src=x") {
		t.Fatal("export interpreted a discussion message as markup")
	}
	d.check(t, true)
	if d.contents(t, path+".doct.json") != review {
		t.Fatal("export modified the review")
	}
}

func TestSharingDamagedReview(t *testing.T) {
	d := newDraft(t, "# StillReadable")
	d.writeFixture(t, path+".doct.json", `{"version":1,"threads":[`)
	d.rejectUpdate(t, "pack", path, "-o", "review.doct", "--with-discussions")
	d.rejectUpdate(t, "export", path, "--html", "-o", "review.html", "--with-discussions")
	d.ok(t, "pack", path, "-o", "plain.doct")
	d.ok(t, "export", path, "--html", "-o", "plain.html")
	contains(t, d.contents(t, "plain.html"), "StillReadable")
	original := d.contents(t, "plain.doct")
	d.reject(t, "pack", path, "-o", "plain.doct", "--asset", "plain.html")
	if d.contents(t, "plain.doct") != original {
		t.Fatal("pack replaced an existing archive")
	}
}
