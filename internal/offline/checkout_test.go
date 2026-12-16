//go:build darwin || linux

package offline

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func checkoutMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func checkoutRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	checkoutMust(t, err)
	return data
}

func TestCheckoutPortableProjection(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	checkoutMust(t, err)
	hub := root + "/draft.markdown"
	doc := document.Snapshot{Path: hub, Markdown: []byte("Review Café.\r\nNo newline")}
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "Café", nil)
	checkoutMust(t, err)
	f := review.NewFile()
	thread, err := f.Add(a, "Ada", "original private message")
	checkoutMust(t, err)
	c := f.Controls(thread, review.Access{})[1]
	_, err = f.Manage("edit", c.ID, c.Guard, "", "visible correction", review.Access{})
	checkoutMust(t, err)
	data, err := json.Marshal(f)
	checkoutMust(t, err)
	if !bytes.Contains(data, []byte("original private message")) {
		t.Fatal("missing original undo history")
	}
	planWrite(t, hub, string(doc.Markdown))
	planWrite(t, hub+".doct.json", string(data))
	dir := root + "/departure"
	r, err := Checkout(hub, dir)
	checkoutMust(t, err)
	if r.Work != dir+"/draft.markdown" || r.DocumentID != f.DocumentID || !bytes.Equal(checkoutRead(t, r.Work), doc.Markdown) || !bytes.Equal(checkoutRead(t, hub+".doct.json"), data) {
		t.Fatal("checkout altered a binding, source or hub history")
	}
	before := wantPreview(t, r.Work, hub, "unchanged", "none")
	// Copy, not rename: even the private directory and seal get new inodes.
	returned := root + "/returned"
	err = filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		target := filepath.Join(returned, rel)
		if entry.IsDir() {
			if info.Mode() != os.ModeDir|0700 {
				t.Fatalf("non-private directory %s", rel)
			}
			return os.Mkdir(target, 0700)
		}
		if info.Mode() != 0600 {
			t.Fatalf("non-private file %s", rel)
		}
		contents := checkoutRead(t, name)
		if bytes.Contains(contents, []byte("original private message")) {
			t.Fatalf("hub recovery leaked into %s", rel)
		}
		if rel == statePath || name == r.Work+".doct.json" {
			if !bytes.Contains(contents, []byte("visible correction")) {
				t.Fatalf("missing shared comment in %s", rel)
			}
		}
		return os.WriteFile(target, contents, 0600)
	})
	checkoutMust(t, err)
	work := returned + "/draft.markdown"
	if after := wantPreview(t, work, hub, "unchanged", "none"); after.Plan == before.Plan {
		t.Fatal("moved checkout retained an old plan")
	}
	planWrite(t, work, "Review Café.\r\nNew text")
	wantPreview(t, work, hub, "ready", "none")
}

func teamDirectory(t *testing.T, dir string) {
	t.Helper()
	checkoutMust(t, os.Chmod(dir, os.ModeSetgid|0770))
	info, err := os.Stat(dir)
	checkoutMust(t, err)
	if info.Mode()&os.ModeSetgid == 0 {
		t.Skip("filesystem does not support setgid directories")
	}
}

func TestCheckoutSetgidParent(t *testing.T) {
	_, hub := planFixture(t, "draft\n")
	parent := filepath.Dir(hub)
	teamDirectory(t, parent)
	dir := filepath.Join(parent, "away")
	out, err := Checkout(hub, dir)
	checkoutMust(t, err)
	for _, path := range []string{dir, filepath.Join(dir, stateDir)} {
		info, err := os.Stat(path)
		checkoutMust(t, err)
		if info.Mode() != os.ModeDir|0700 {
			t.Fatalf("checkout directory %s: %v", path, info.Mode())
		}
	}
	wantPreview(t, out.Work, hub, "unchanged", "none")
}

func TestPublicationSetgidHub(t *testing.T) {
	x := newInterruptCase(t)
	dir := filepath.Dir(x.hub)
	teamDirectory(t, dir)
	x.crash(t, "apply", "journal")
	var j journal
	checkoutMust(t, j.decode(checkoutRead(t, filepath.Join(filepath.Dir(x.work), journalPath))))
	stage := filepath.Dir(filepath.Join(dir, j.Operation.Hub.Markdown.Name))
	info, err := os.Stat(stage)
	checkoutMust(t, err)
	if info.Mode() != os.ModeDir|0700 {
		t.Fatalf("retained stage: %v", info.Mode())
	}

	// Never normalize an existing recovery directory, even when only
	// the inherited bit differs from the required private mode.
	checkoutMust(t, os.Chmod(stage, os.ModeSetgid|0700))
	if _, err := Recover(x.work, x.hub); !errors.Is(err, ErrPending) {
		t.Fatalf("accepted unsafe existing stage: %v", err)
	}
	info, err = os.Stat(stage)
	checkoutMust(t, err)
	if info.Mode() != os.ModeDir|os.ModeSetgid|0700 {
		t.Fatalf("modified existing stage: %v", info.Mode())
	}
	checkoutMust(t, os.Chmod(stage, 0700))
	x.recover(t, "recovered")
	x.checkComplete(t)
	info, err = os.Stat(dir)
	checkoutMust(t, err)
	if info.Mode() != os.ModeDir|os.ModeSetgid|0770 {
		t.Fatalf("changed team permissions: %v", info.Mode())
	}
	entries, err := os.ReadDir(dir)
	checkoutMust(t, err)
	if len(entries) != 2 {
		t.Fatalf("unexpected files after recovery: %v", entries)
	}
}

func TestRejectedStageLeavesNoPlaintext(t *testing.T) {
	_, hub := planFixture(t, "before\n")
	err := withHub(hub, func(p *pair) error {
		// Stage writes ordinary permission bits only. A mismatched mode
		// must fail the retention check without abandoning the file.
		var candidate retained
		err := candidate.stage(p, []byte("unpublished"), os.ModeSetgid|0600)
		if !errors.Is(err, errEvidence) {
			t.Fatalf("unexpected retention result: %v", err)
		}
		if err := p.Root.CheckEntries(".", p.Name, p.Name+".doct.json"); err != nil {
			t.Fatal("rejected stage left plaintext in hub")
		}
		if candidate.present() {
			t.Fatal("failed retention registered an uncommitted stage")
		}
		return nil
	})
	checkoutMust(t, err)
}

func TestInterruptedBaseStageCleanup(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "work-review")
	workDir := filepath.Dir(x.work)
	stages := func() []string {
		t.Helper()
		names, err := filepath.Glob(filepath.Join(workDir, ".doct-*"))
		checkoutMust(t, err)
		return names
	}
	before := stages()
	err := withPairs(x.work, x.hub, true, func(work, hub *pair) error {
		state, err := loadState(work, hub)
		checkoutMust(t, err)
		record, err := checkoutFile(work.Root, journalPath, maxHeader)
		checkoutMust(t, err)
		tx := publication{work: work, hub: hub, state: state, record: &record}
		checkoutMust(t, tx.j.decode(record.Data))
		checkoutMust(t, tx.j.Operation.Next.open(work.Root, false))
		// Recovery needs a discussion-only base after an external save.
		// Lose access to the journal before it can register the new stage.
		tx.j.Interrupted = true
		dir := filepath.Join(workDir, stateDir)
		checkoutMust(t, os.Chmod(dir, 0500))
		defer func() { checkoutMust(t, os.Chmod(dir, 0700)) }()
		if err := tx.advance(); err != nil {
			return err
		}
		t.Fatal("advanced base without journal authority")
		return nil
	})
	if err == nil || !slices.Equal(before, stages()) {
		t.Fatalf("failed journal write left untracked recovery data: %v", err)
	}
	x.recover(t, "recovered")
	x.checkComplete(t)
}

func TestCheckoutDestinationAndBinding(t *testing.T) {
	work, hub := planFixture(t, "opening\n")
	root := filepath.Dir(filepath.Dir(work))
	checkoutMust(t, os.Symlink(filepath.Dir(hub), root+"/alias"))
	for _, dest := range []string{root + "/alias/../bad", root + "/missing/bad", root + "/.doct-sync", root + "/.doct-checkout", filepath.Dir(work)} {
		if _, err := Checkout(hub, dest); err == nil {
			t.Fatalf("accepted %s", dest)
		}
	}
	if _, err := os.Stat(root + "/bad"); !os.IsNotExist(err) {
		t.Fatal("created checkout by cleaning away link")
	}
	if _, err := Checkout(work, root+"/nested"); err == nil {
		t.Fatal("adopted checkout as a hub")
	}
	// A complete copy of the hub moved back onto its old path is not the
	// original directory, even when the source and review are identical.
	dir := filepath.Dir(hub)
	checkoutMust(t, os.Rename(dir, dir+".away"))
	checkoutMust(t, os.Mkdir(dir, 0700))
	for _, suffix := range []string{"", ".doct.json"} {
		planWrite(t, hub+suffix, string(checkoutRead(t, work+suffix)))
	}
	if _, err := Preview(work, hub); err == nil {
		t.Fatal("accepted replacement hub directory")
	}
	checkoutMust(t, os.Rename(dir, dir+".copy"))
	checkoutMust(t, os.Rename(dir+".away", dir))
	wantPreview(t, work, hub, "unchanged", "none")
}
