//go:build linux || darwin

package e2e

import (
	"archive/zip"
	"encoding/base64"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRevisionBoundaryBinding(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "EarlierPrivateDesign\n")
	contains(t, d.reject(t, "checkpoint", path), "doct init")
	d.check(t, false)
	d.ok(t, "init", path)
	old := d.checkpoint(t)
	review := d.contents(t, path+".doct.json")
	// An external rename-on-save preserves access, not pending intent.
	d.writeFixture(t, "replacement", "Published\n")
	if err := os.Rename(filepath.Join(d.dir, "replacement"), filepath.Join(d.dir, path)); err != nil {
		t.Fatal(err)
	}
	original := d.revisions(t)
	d.checkVersion(t, old.ID, old.Revision, "EarlierPrivateDesign\n")
	alias := filepath.Join(localProjectDir(t), "alias")
	if err := os.Symlink(d.dir, alias); err != nil {
		t.Fatal(err)
	}
	exclude(t, d.reject(t, "show", filepath.Join(alias, path), "current"), "Published")
	if err := os.Link(filepath.Join(d.dir, path), filepath.Join(d.dir, "linked.md")); err != nil {
		t.Fatal(err)
	}
	exclude(t, d.reject(t, "show", path, old.ID), "EarlierPrivateDesign")
	if err := os.Remove(filepath.Join(d.dir, "linked.md")); err != nil {
		t.Fatal(err)
	}
	guard := d.previewRestore(t, old.ID).Guard
	separate := func(name string) {
		t.Helper()
		listing := decode[revisionList](t, d.ok(t, "history", name, "--json"))
		if len(listing.Entries) != 0 || listing.Directory == original.Directory {
			t.Fatalf("%s inherited earlier history: %+v", name, listing)
		}
		exclude(t, d.reject(t, "show", name, old.ID), "EarlierPrivateDesign")
		d.ok(t, "checkpoint", name)
		exclude(t, d.reject(t, "restore", name, old.ID, "--confirm", guard), "EarlierPrivateDesign")
		if d.contents(t, name) != "Published\n" {
			t.Fatal("restore crossed bindings")
		}
	}
	// Change one part of the binding at a time, keeping the source identical.
	d.writeFixture(t, "other.md", "Published\n")
	d.writeFixture(t, "other.md.doct.json", review)
	separate("other.md")
	if err := os.Remove(filepath.Join(d.dir, path+".doct.json")); err != nil {
		t.Fatal(err)
	}
	d.ok(t, "init", path)
	separate(path)
	d.writeFixture(t, path+".doct.json", review)
	moved := filepath.Join(localProjectDir(t), "original")
	if err := os.Rename(d.dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.dir, 0700); err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, path, "Published\n")
	d.writeFixture(t, path+".doct.json", review)
	separate(path)
	if err := os.Rename(d.dir, moved+"-copy"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, d.dir); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.revisions(t), original) {
		t.Fatal("checkpointing another binding changed the original history")
	}
}

func TestRevisionBoundaryPrivateCopies(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "PrivatePrototype\n\n![Sketch](removed.png)\n")
	png := planPNG(t, 7)
	d.writeFixture(t, "removed.png", png)
	d.ok(t, "init", path)
	old := d.checkpoint(t, "--asset", "removed.png")
	d.edit(t, "Published plan\n")
	id := d.json(t, "comment", path, "--quote", "plan", "--body", "Public question", "--json").Thread.ID
	before := d.revisions(t)
	private := []string{"PrivatePrototype", "removed.png", png, base64.StdEncoding.EncodeToString([]byte(png)), old.ID, old.Revision, before.Directory}
	for _, dest := range []string{path + ".doct.txn", filepath.Join(before.Directory, "copy.html")} {
		d.reject(t, "compare", path, old.ID, "current", "--html", "-o", dest)
	}
	d.absentLocal(t, path+".doct.txn")
	(draft{dir: before.Directory}).absentLocal(t, "copy.html")
	// Unsafe private storage must not leak source or stop ordinary reading.
	if err := os.Chmod(before.Directory, 0755); err != nil {
		t.Fatal(err)
	}
	exclude(t, d.reject(t, "show", path, old.ID), "PrivatePrototype", png)
	d.reject(t, "checkpoint", path)
	if d.ok(t, "read", path) != d.source {
		t.Fatal("ordinary source access depended on history permissions")
	}
	if err := os.Chmod(before.Directory, 0700); err != nil {
		t.Fatal(err)
	}

	d.ok(t, "export", path, "--html", "--with-discussions", "-o", "public.html")
	page := d.contents(t, "public.html")
	contains(t, page, "Published", "Public question")
	exclude(t, page, private...)
	d.ok(t, "pack", path, "--with-discussions", "-o", "public.doct")
	z, err := zip.OpenReader(filepath.Join(d.dir, "public.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, file := range z.File {
		data, err := fs.ReadFile(z, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		exclude(t, file.Name, private...)
		exclude(t, string(data), private...)
	}
	d.ok(t, "unpack", "public.doct", "-o", "received")
	recipient := draft{dir: filepath.Join(d.dir, "received")}
	if recipient.contents(t, path) != d.source || len(recipient.revisions(t).Entries) != 0 {
		t.Fatal("unpacking imported another source or its history")
	}
	sidecar := path + ".doct.json"
	d.writeFixture(t, "base", d.contents(t, sidecar))
	d.ok(t, "reply", path, id, "--body", "Sender reply")
	recipient.ok(t, "reply", path, id, "--body", "Recipient reply")
	d.ok(t, "merge", "base", sidecar, filepath.Join("received", sidecar))
	merged := d.contents(t, sidecar)
	contains(t, merged, "Sender reply", "Recipient reply")
	exclude(t, merged, private...)
	if !reflect.DeepEqual(d.revisions(t), before) || len(recipient.revisions(t).Entries) != 0 {
		t.Fatal("sharing or merging changed private history")
	}
}

func TestRevisionBoundaryManagedPresentation(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "Private original")
	d.ok(t, "init", path)
	old := d.checkpoint(t)
	d.edit(t, "Public answer")
	before := d.revisions(t)
	p := startPresentation(t, d, "", "present", path, "--temporary", "--title", "Answer")
	exclude(t, p.request(t, "/api/document", nil, 200), "Private original", old.ID, before.Directory)
	p.stop(t)
	// Even when inactive or selected from a different profile, a managed
	// source and its initialized review are not an editable local pair.
	for _, op := range []string{"history", "checkpoint", "edit"} {
		d.reject(t, op, p.Path)
	}
	d.reject(t, "show", p.Path, "current")
	t.Run("alternate profile", func(t *testing.T) {
		isolatePresentation(t)
		d.reject(t, "checkpoint", p.Path)
	})
	promoted := saved(p).promote(t, d, "answer")
	list := decode[revisionList](t, d.ok(t, "history", promoted.Path, "--json"))
	if list.DocumentID != p.DocumentID || len(list.Entries) != 0 || d.ok(t, "read", promoted.Path) != d.source {
		t.Fatal("promotion changed the scratch pair or transferred private history")
	}
	d.ok(t, "checkpoint", promoted.Path)
	if !reflect.DeepEqual(d.revisions(t), before) {
		t.Fatal("promotion or checkpointing a promoted copy changed original history")
	}
}

func TestRevisionBoundaryWriters(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "Keep zero.\n")
	d.ok(t, "init", path)
	old := d.checkpoint(t)
	d.edit(t, "Keep one.\n")
	first := d.json(t, "highlight", path, "--quote", "one", "--json")
	id := first.Thread.ID
	s := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "two", "--json")).Suggestion
	other := d.json(t, "highlight", path, "--quote", "Keep", "--json").Thread.ID
	guard := d.detail(t, path, id).control(t, id).Guard
	preview := d.previewRestore(t, old.ID)
	confirm := []string{"restore", path, old.ID, "--confirm", preview.Guard, "--json"}
	before := d.contents(t, path+".doct.json")
	const journal = path + ".doct.txn"
	partial := `{"suggestion_id":"` + s.ID
	d.writeFixture(t, journal, partial)
	d.reject(t, confirm...)
	d.reject(t, "checkpoint", path)
	if d.contents(t, journal) != partial || d.contents(t, path) != d.source || d.contents(t, path+".doct.json") != before || len(d.revisions(t).Entries) != 1 {
		t.Fatal("a revision write disturbed interrupted acceptance")
	}
	if err := os.Remove(filepath.Join(d.dir, journal)); err != nil {
		t.Fatal(err)
	}

	// Both contenders have valid intent against the same version. A reply
	// on an independent thread can commit first or observe a stale source.
	args := [][]string{
		confirm,
		{"accept", path, s.ID, "--guard", guard, "--revision", first.Revision, "--json"},
		{"reply", path, other, "--body", "Independent reply", "--revision", first.Revision, "--json"},
	}
	start := make(chan struct{})
	var writers sync.WaitGroup
	var won [3]bool
	for i, argv := range args {
		writers.Go(func() {
			<-start
			out, stderr, err := d.run(t, argv...)
			won[i] = err == nil
			if err == nil && (out == "" || stderr != "") || err != nil && (out != "" || strings.TrimSpace(stderr) == "") {
				t.Errorf("%s: stdout %q stderr %q (%v)", argv[0], out, stderr, err)
			}
		})
	}
	close(start)
	writers.Wait()
	if won[0] == won[1] {
		t.Fatalf("expected exactly one source writer, got %v", won)
	}
	replies := d.detail(t, path, other).Messages
	if won[2] && (len(replies) != 1 || replies[0].Body != "Independent reply") || !won[2] && len(replies) != 0 {
		t.Fatalf("reply outcome %v disagrees with review: %+v", won[2], replies)
	}
	entries := d.revisions(t).Entries
	status := d.detail(t, path, id).Suggestions[0].Status
	if won[0] {
		if d.contents(t, path) != "Keep zero.\n" || status != "pending" || len(entries) != 3 || entries[1].Revision != first.Revision || entries[2].RestoredFrom != old.ID {
			t.Fatalf("restore lost work: status %s, history %+v", status, entries)
		}
	} else if d.contents(t, path) != "Keep two.\n" || status != "accepted" || len(entries) != 1 || entries[0].ID != old.ID {
		t.Fatalf("acceptance overwritten or captured: status %s, history %+v", status, entries)
	}
	d.absentLocal(t, journal)
}
