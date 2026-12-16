//go:build linux || darwin

package e2e

import (
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const syncSidecar = path + ".doct.json"

func syncPath(d draft) string { return filepath.Join(d.dir, path) }

type boundaryReceipt struct {
	Work, Hub, State, Plan string
	DocumentID             string `json:"document_id"`
	Conflicts              []struct{ ID string }
}

func boundarySync(t *testing.T, d draft, state string, private []string, args ...string) boundaryReceipt {
	t.Helper()
	out := d.ok(t, append(append([]string{"sync"}, args...), "--json")...)
	exclude(t, out, private...)
	r := decode[boundaryReceipt](t, out)
	if r.State != state || r.DocumentID == "" || args[0] == "preview" && r.Plan == "" || state == "conflicts" && len(r.Conflicts) != 1 {
		t.Fatalf("expected %s receipt, got %+v", state, r)
	}
	return r
}

func boundaryCheckout(t *testing.T, hub draft, private ...string) draft {
	t.Helper()
	work := draft{dir: filepath.Join(localProjectDir(t), "off site"), source: hub.source}
	r := boundarySync(t, hub, "checkout", private, "checkout", path, work.dir)
	if r.Work != syncPath(work) || r.Hub != syncPath(hub) || work.contents(t, path) != hub.source || r.DocumentID != work.json(t, "threads", path, "--json").DocumentID {
		t.Fatal("checkout did not return the working pair and original endpoints")
	}
	return work
}

type boundaryEntry struct {
	mode fs.FileMode
	data string
}

// Include the base, reminder, any leftover staging files and ordinary reviews.
// A refusal must not publish even the compatible part of an exchange.
func boundaryFiles(t *testing.T, dirs ...draft) map[string]boundaryEntry {
	t.Helper()
	files := make(map[string]boundaryEntry)
	for _, d := range dirs {
		err := filepath.WalkDir(d.dir, func(name string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			entry := boundaryEntry{mode: info.Mode()}
			if entry.mode.IsRegular() {
				data, err := os.ReadFile(name)
				if err != nil {
					return err
				}
				entry.data = string(data)
			}
			files[name] = entry
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func rejectBoundary(t *testing.T, work, hub draft, private []string, args ...string) string {
	t.Helper()
	before := boundaryFiles(t, work, hub)
	msg := work.reject(t, append([]string{"sync", args[0], path, syncPath(hub)}, args[1:]...)...)
	exclude(t, msg, private...)
	if !maps.Equal(before, boundaryFiles(t, work, hub)) {
		t.Fatalf("refused %s changed a pair or checkout evidence", args[0])
	}
	return msg
}

func TestSyncBoundaryCheckout(t *testing.T) {
	isolatePresentation(t)
	d := newDraft(t, "OnlyThisReview\n")
	reject := func(hub string) {
		t.Helper()
		exclude(t, d.reject(t, "sync", "checkout", hub, "away", "--json"), "OnlyThisReview")
		d.absentLocal(t, "away")
	}
	reject(path)
	d.check(t, false)
	d.ok(t, "init", path)
	before := d.contents(t, syncSidecar)
	d.reject(t, "sync", "checkout", path, ".")
	d.check(t, true)
	if d.contents(t, syncSidecar) != before {
		t.Fatal("checkout changed the hub")
	}
	d.writeFixture(t, path+".doct.txn", `{"suggestion_id":`)
	reject(path)
	if d.contents(t, path+".doct.txn") != `{"suggestion_id":` {
		t.Fatal("damaged outstanding acceptance")
	}
	if err := os.Remove(syncPath(d) + ".doct.txn"); err != nil {
		t.Fatal(err)
	}
	d.writeFixture(t, "copy.html", d.source)
	d.writeFixture(t, "copy.html.doct.json", before)
	reject("copy.html")
	if err := os.Symlink(d.dir, filepath.Join(d.dir, "alias")); err != nil {
		t.Fatal(err)
	}
	reject(filepath.Join("alias", path))
	if err := os.Link(syncPath(d), filepath.Join(d.dir, "linked.md")); err != nil {
		t.Fatal(err)
	}
	reject(path)

	p := newLocalProject(t)
	p.setStorage(t, "project")
	p.move(t, p.plan, localPlan, "project")
	reject(filepath.Join(p.dir, localPlan))
	p.absentLocal(t, localPlan+".doct.json")
	managed := sessionProject(t)
	managed.edit(t, "OnlyThisReview\n")
	managed.ok(t, "init", path)
	presentation := startPresentation(t, managed, "", "present", path, "--temporary", "--title", "Review")
	presentation.stop(t)
	reject(presentation.Path)
}

func TestSyncBoundaryReturn(t *testing.T) {
	isolatePresentation(t)
	hub := newDraft(t, "OldVersion\n")
	hub.ok(t, "init", path)
	old := hub.checkpoint(t)
	hub.edit(t, "Title\nPlan\nEnd")
	work := boundaryCheckout(t, hub, "OldVersion", old.ID)
	if len(work.revisions(t).Entries) != 0 {
		t.Fatal("checkout imported source history")
	}
	work.edit(t, "Title\nPlan\nOfflineEnd")
	id := work.json(t, "comment", path, "--quote", "Plan", "--body", "OfflineNote", "--json").Thread.ID
	first := boundarySync(t, work, "ready", nil, "preview", path, syncPath(hub))

	// Return every byte to new files, not just another name for the same inodes.
	returned := draft{dir: localProjectDir(t), source: work.source}
	if err := os.CopyFS(returned.dir, os.DirFS(work.dir)); err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(returned.dir, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return os.Chmod(name, 0700)
		}
		return os.Chmod(name, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	rejectBoundary(t, returned, hub, []string{"OfflineNote"}, "apply", "--plan", first.Plan)
	if err := os.RemoveAll(work.dir); err != nil {
		t.Fatal(err)
	}
	hub.source = "NewTitle\nPlan\nEnd"
	hub.writeFixture(t, "save", hub.source)
	if err := os.Rename(filepath.Join(hub.dir, "save"), syncPath(hub)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(syncPath(hub), 0640); err != nil {
		t.Fatal(err)
	}
	before := boundaryFiles(t, returned, hub)
	plan := boundarySync(t, returned, "ready", nil, "preview", path, syncPath(hub))
	if plan.Work != syncPath(returned) || !maps.Equal(before, boundaryFiles(t, returned, hub)) || len(hub.revisions(t).Entries) != 1 || len(returned.revisions(t).Entries) != 0 {
		t.Fatal("preview wrote files, recorded history or retained the old endpoint")
	}
	boundarySync(t, returned, "applied", nil, "apply", path, syncPath(hub), "--plan", plan.Plan)
	const merged = "NewTitle\nPlan\nOfflineEnd"
	for _, d := range []draft{hub, returned} {
		mode := fs.FileMode(0600)
		h := d.revisions(t)
		entries := h.Entries
		if d == hub {
			mode = 0640
			if len(entries) == 0 || !reflect.DeepEqual(entries[0], old) {
				t.Fatal("lost existing checkpoint")
			}
			entries = entries[1:]
		}
		info, err := os.Stat(syncPath(d))
		if err != nil || info.Mode().Perm() != mode || d.contents(t, path) != merged || d.detail(t, path, id).Messages[0].Body != "OfflineNote" {
			t.Fatal("incorrect permissions, Markdown or discussion after return")
		}
		if len(entries) != 2 || entries[1].Kind != "sync" || entries[1].Revision != h.Revision || len(entries[0].Images)+len(entries[1].Images) != 0 {
			t.Fatalf("incorrect private history: %+v", h)
		}
		d.checkVersion(t, entries[0].ID, entries[0].Revision, d.source)
		d.checkVersion(t, entries[1].ID, h.Revision, merged)
	}
}

func TestSyncBoundaryEvidence(t *testing.T) {
	isolatePresentation(t)
	hub := newDraft(t, "Base\n")
	hub.ok(t, "init", path)
	work := boundaryCheckout(t, hub)
	other := boundaryCheckout(t, hub)
	private := []string{"WorkOnly", "HubOnly"}
	work.edit(t, "WorkOnly\n")
	hub.edit(t, "HubOnly\n")
	plan := boundarySync(t, work, "conflicts", nil, "preview", path, syncPath(hub))
	apply := []string{"apply", "--plan", plan.Plan, "--resolve", plan.Conflicts[0].ID + "=work", "--json"}
	deny := func() {
		t.Helper()
		rejectBoundary(t, work, hub, private, "preview", "--json")
		rejectBoundary(t, work, hub, private, apply...)
	}
	for _, name := range []string{path, syncSidecar, ".doct-checkout", ".doct-sync/state"} {
		file := filepath.Join(work.dir, name)
		if err := os.Rename(file, file+".saved"); err != nil {
			t.Fatal(err)
		}
		deny()
		if name != path {
			work.writeFixture(t, name, "{truncated")
			deny()
		}
		if err := os.Rename(file+".saved", file); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []draft{hub, work} {
		if err := os.Link(syncPath(d)+".doct.json", filepath.Join(d.dir, "linked")); err != nil {
			t.Fatal(err)
		}
		deny()
		if err := os.Remove(filepath.Join(d.dir, "linked")); err != nil {
			t.Fatal(err)
		}
	}
	foreign := newDraft(t, hub.source)
	foreign.ok(t, "init", path)
	for _, d := range []draft{hub, work} {
		saved := d.contents(t, syncSidecar)
		d.writeFixture(t, syncSidecar, foreign.contents(t, syncSidecar))
		deny()
		d.writeFixture(t, syncSidecar, saved)
	}
	foreign.writeFixture(t, syncSidecar, hub.contents(t, syncSidecar))
	if err := os.Chmod(foreign.dir, 0700); err != nil {
		t.Fatal(err)
	}
	rejectBoundary(t, foreign, hub, private, "preview")
	rejectBoundary(t, work, foreign, private, "preview")
	rejectBoundary(t, work, other, private, "preview")
	rejectBoundary(t, work, work, private, "preview")
	// A directory with the original path, source and discussion is still not
	// the original directory. Restoring that directory should suffice.
	original := filepath.Join(localProjectDir(t), "original")
	if err := os.Rename(hub.dir, original); err != nil {
		t.Fatal(err)
	}
	exclude(t, work.reject(t, "sync", "preview", path, syncPath(hub)), private...)
	if _, err := os.Stat(hub.dir); !os.IsNotExist(err) {
		t.Fatal("recreated absent hub")
	}
	if err := os.Rename(foreign.dir, hub.dir); err != nil {
		t.Fatal(err)
	}
	deny()
	if err := os.Rename(hub.dir, foreign.dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, hub.dir); err != nil {
		t.Fatal(err)
	}
	boundarySync(t, work, "conflicts", nil, "preview", path, syncPath(hub))
}

func TestSyncBoundaryAccess(t *testing.T) {
	isolatePresentation(t)
	s := newAccess(t)
	s.ok(t, "init", path)
	s.enableAgents(t, s.json(t, "threads", path, "--json").DocumentID)
	s.start(t, "127.0.0.1")
	t.Setenv("DOCT_TOKEN", s.writer)
	work := boundaryCheckout(t, s.draft, s.writer)
	work.edit(t, "PrivateAlternative\n")
	s.edit(t, "TeamAlternative\n")
	private := []string{"PrivateAlternative", "TeamAlternative", s.writer}
	for _, change := range []struct {
		target string
		mode   fs.FileMode
	}{
		{syncPath(s.draft), 0400}, {syncPath(s.draft) + ".doct.json", 0400}, {s.dir, 0500},
		{work.dir, 0755}, {syncPath(work), 0644}, {syncPath(work) + ".doct.json", 0644},
		{filepath.Join(work.dir, ".doct-sync/state"), 0644},
	} {
		target := change.target
		r := boundarySync(t, work, "conflicts", nil, "preview", path, syncPath(s.draft))
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, change.mode); err != nil {
			t.Fatal(err)
		}
		rejectBoundary(t, work, s.draft, private, "preview", "--json")
		rejectBoundary(t, work, s.draft, private, "defer", "--plan", r.Plan)
		rejectBoundary(t, work, s.draft, private, "apply", "--plan", r.Plan, "--resolve", r.Conflicts[0].ID+"=work")
		if err := os.Chmod(target, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	boundarySync(t, work, "conflicts", nil, "preview", path, syncPath(s.draft))
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("sync contacted a session")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	for _, target := range []string{s.base, trap.URL + "/plan.md", s.access} {
		exclude(t, work.reject(t, "sync", "checkout", target, "copy"), private...)
		exclude(t, work.reject(t, "sync", "preview", path, target), private...)
		work.absentLocal(t, "copy")
	}
}
