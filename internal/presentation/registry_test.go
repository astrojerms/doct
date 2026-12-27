//go:build darwin || linux

package presentation

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func indexMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func indexEnv(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	indexMust(t, err)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	return dir
}

func indexRead(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	indexMust(t, err)
	return data
}

func TestPresentationRejectsPrivateHistory(t *testing.T) {
	dir := filepath.Join(indexEnv(t), "old", "Doct", "Rounds")
	indexMust(t, os.MkdirAll(dir, 0700))
	source := filepath.Join(dir, "notes.md")
	indexMust(t, os.WriteFile(source, []byte("private"), 0600))
	for _, temporary := range []bool{true, false} {
		if l, err := Create(source, nil, "", "", temporary); err == nil {
			l.Close()
			t.Errorf("presented private source (temporary=%v)", temporary)
		}
	}
	if _, err := os.Stat(source + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected review: %v", err)
	}
}

func TestPresentationRegistrationAndStorage(t *testing.T) {
	base := indexEnv(t)
	path := filepath.Join(base, "worker notes.MARKDOWN")
	source := []byte("# A\r\n\r\nCafé: worker and worker.")
	indexMust(t, os.WriteFile(path, source, 0600))
	const title = "Compare <b>workers</b>\n$HOME"
	l, err := Create(path, nil, title, "Ada", false)
	indexMust(t, err)
	defer l.Close()
	if l.Temporary || l.Path != path || l.Title != title || l.Author != "Ada" || l.ReviewID == l.DocumentID || !boundfs.ValidSessionID(l.ReviewID) {
		t.Fatalf("in-place registration: %+v", l.Record)
	}
	sidecar := path + ".doct.json"
	saved := indexRead(t, sidecar)
	info, err := os.Stat(sidecar)
	indexMust(t, err)
	other, err := Create(path, nil, title, "Ada", false)
	indexMust(t, err)
	defer other.Close()
	unchanged, err := os.Stat(sidecar)
	indexMust(t, err)
	if other.ReviewID == l.ReviewID || other.DocumentID != l.DocumentID || !bytes.Equal(saved, indexRead(t, sidecar)) || !os.SameFile(info, unchanged) {
		t.Fatal("repeated presentation changed the review or reused the presentation ID")
	}
	for _, tc := range []struct {
		path      string
		temporary bool
	}{{path, true}, {"", true}, {"", false}} {
		copy, err := Create(tc.path, bytes.NewReader(source), title, "Ada", tc.temporary)
		indexMust(t, err)
		if copy.DocumentID == l.DocumentID || copy.Path == path || copy.Temporary != tc.temporary || !bytes.Equal(indexRead(t, copy.Path), source) {
			t.Fatalf("bad managed copy: %+v", copy.Record)
		}
		for _, name := range []string{copy.home, copy.Path, copy.Path + ".doct.json", filepath.Join(copy.home, metaName), filepath.Join(copy.home, lockName)} {
			info, err := os.Stat(name)
			indexMust(t, err)
			if info.Mode().Perm()&0077 != 0 {
				t.Fatalf("managed data not private: %s", name)
			}
		}
		indexMust(t, copy.Close())
		if _, err := Create(copy.Path, nil, "", "", false); err == nil {
			t.Fatal("second persistent registration can lose its files to cleanup")
		}
	}
	records, err := List()
	indexMust(t, err)
	if len(records) != 5 || !bytes.Equal(source, indexRead(t, path)) || !bytes.Equal(saved, indexRead(t, sidecar)) {
		t.Fatal("lost sessions or changed the input pair")
	}
}

func TestPresentationPrepareDoesNotAdvertiseFailure(t *testing.T) {
	indexEnv(t)
	l, err := Prepare("", strings.NewReader("unpublished"), "", "", true)
	indexMust(t, err)
	if _, _, err := l.Store.Read(nil); err != nil {
		t.Fatalf("not usable at listen time: %v", err)
	}
	if sessions, err := List(); err != nil || len(sessions) != 0 {
		t.Fatalf("unpublished record listed: %+v %v", sessions, err)
	}
	indexMust(t, l.Close())
	if _, err := os.Stat(l.home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed startup left a managed copy: %v", err)
	}
	l, err = Create("", strings.NewReader("saved"), "", "", true)
	indexMust(t, err)
	indexMust(t, l.Close())
	_, err = Archive(l.ReviewID)
	indexMust(t, err)
	pending, err := PrepareResume(l.ReviewID)
	indexMust(t, err)
	indexMust(t, pending.Close())
	if records, err := List(); err != nil || len(records) != 1 || !records[0].Archived {
		t.Fatalf("failed listen unarchived a presentation: %+v %v", records, err)
	}
}

func TestPromotedPresentationAcceptsFreshGrantsOnly(t *testing.T) {
	base := indexEnv(t)
	const name = "wire.svg"
	l, err := Create("", strings.NewReader("![Wireframe](wire.svg)"), "", "", true)
	indexMust(t, err)
	indexMust(t, l.Close())
	record, err := Promote(l.ReviewID, filepath.Join(base, "saved"))
	indexMust(t, err)
	_, err = Archive(record.ReviewID)
	indexMust(t, err)
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`)
	path := filepath.Join(filepath.Dir(record.Path), name)
	indexMust(t, os.WriteFile(path, svg, 0600))
	t.Chdir(base)
	shared, err := PrepareResume(record.ReviewID, name)
	indexMust(t, err)
	indexMust(t, os.Remove(path))
	_, err = shared.Activate(t.Context())
	indexMust(t, err)
	image, ok := shared.Images[name]
	indexMust(t, shared.Close())
	if !ok || !strings.HasPrefix(image.DataURL(), "data:image/svg+xml") {
		t.Fatal("removing an admitted file dropped its snapshot")
	}
	if bytes.Contains(indexRead(t, filepath.Join(l.home, metaName)), []byte(name)) {
		t.Fatal("persisted a listener-local image name")
	}
	plain, err := Resume(record.ReviewID)
	indexMust(t, err)
	defer plain.Close()
	if len(plain.Images) != 0 || plain.Record != record {
		t.Fatal("resume inherited a grant or changed the promoted binding")
	}
}

func TestPresentationPendingSyncAdmission(t *testing.T) {
	path := filepath.Join(indexEnv(t), "plan.md")
	indexMust(t, os.WriteFile(path, []byte("plan"), 0600))
	host, err := Create(path, nil, "", "", false)
	indexMust(t, err)
	indexMust(t, host.Close())
	pending, err := PrepareResume(host.ReviewID)
	indexMust(t, err)
	before := indexRead(t, path+".doct.json")
	marker := review.SyncMarker("exchange", "directory", path)
	indexMust(t, os.WriteFile(path+".doct.txn", marker, 0600))
	_, err = pending.Activate(t.Context())
	indexMust(t, pending.Close())
	if !errors.Is(err, review.ErrSyncPending) {
		t.Fatalf("expected sync recovery before activation: %v", err)
	}
	if !bytes.Equal(indexRead(t, path+".doct.txn"), marker) || !bytes.Equal(indexRead(t, path+".doct.json"), before) {
		t.Fatal("presentation startup changed interrupted publication")
	}
}

func TestPresentationInterruptedAcceptanceAdmission(t *testing.T) {
	for _, phase := range []string{"resume", "prepared resume", "prepared start"} {
		t.Run(phase, func(t *testing.T) {
			path := filepath.Join(indexEnv(t), "plan.md")
			indexMust(t, os.WriteFile(path, []byte("plan"), 0600))
			var archived Record
			var pending *Lease
			var err error
			if phase == "prepared start" {
				pending, err = Prepare(path, nil, "", "", false)
				indexMust(t, err)
			} else {
				host, err := Create(path, nil, "", "", false)
				indexMust(t, err)
				indexMust(t, host.Close())
				archived, err = Archive(host.ReviewID)
				indexMust(t, err)
				if phase == "prepared resume" {
					pending, err = PrepareResume(archived.ReviewID)
					indexMust(t, err)
				}
			}
			before := indexRead(t, path+".doct.json")
			journal := path + ".doct.txn"
			indexMust(t, os.WriteFile(journal, []byte("pending acceptance"), 0600))
			if pending == nil {
				pending, err = Resume(archived.ReviewID)
			} else {
				_, err = pending.Activate(t.Context())
			}
			if pending != nil {
				indexMust(t, pending.Close())
			}
			if err == nil || !strings.Contains(err.Error(), "interrupted acceptance") {
				t.Errorf("expected recovery diagnostic before activation: %v", err)
			}
			if string(indexRead(t, journal)) != "pending acceptance" || !bytes.Equal(indexRead(t, path+".doct.json"), before) || string(indexRead(t, path)) != "plan" {
				t.Fatal("startup changed recovery evidence")
			}
			records, err := List()
			indexMust(t, err)
			if phase == "prepared start" {
				if len(records) != 0 {
					t.Fatalf("registered failed startup: %+v", records)
				}
			} else {
				checkLifecycleRecord(t, archived) // Inspection remains available for recovery.
			}
		})
	}
}

func TestPresentationReaderRegistrationReplacement(t *testing.T) {
	indexEnv(t)
	host, err := Create("", strings.NewReader("private"), "Plan", "Sam", true)
	indexMust(t, err)
	defer host.Close()
	reader, err := Open(host.ReviewID)
	indexMust(t, err)
	defer reader.Close()
	name := filepath.Join(host.home, metaName)
	original := indexRead(t, name)
	replace := func(data []byte, mode os.FileMode) {
		t.Helper()
		indexMust(t, os.WriteFile(name+".new", data, mode))
		indexMust(t, os.Chmod(name+".new", mode))
		indexMust(t, os.Rename(name+".new", name))
	}
	// A complete archive/resume cycle between checks can leave identical
	// trusted metadata, but no such transition is legal under a serving lock.
	replace(original, 0600)
	indexMust(t, reader.Store.Check(nil))
	if host.Store.Check(nil) == nil {
		t.Error("serving lease adopted a replacement record")
	}
	for _, change := range []struct{ from, to string }{
		{`"title":"Plan"`, `"title":"Other"`},
		{`"author":"Sam"`, `"author":"Other"`},
		{`"temporary":true`, `"temporary":false`},
		{`"parent":"`, `"parent":"other`},
		{`"lock":"`, `"lock":"other`},
		{`"review_id":"`, `"review_id":"other`},
		{`"home":"`, `"home":"other`},
		{`"document_id":"`, `"document_id":"other`},
		{`review.md"`, `wrong.md"`},
		{`"archived":false`, `"archived":null`},
	} {
		replace(bytes.Replace(original, []byte(change.from), []byte(change.to), 1), 0600)
		if reader.Store.Check(nil) == nil {
			t.Errorf("followed replacement with %s", change.to)
		}
	}
	replace(original, 0644)
	if reader.Store.Check(nil) == nil {
		t.Error("followed non-private replacement")
	}
}

func TestPresentationReadersDoNotContendWithServingLease(t *testing.T) {
	path := filepath.Join(indexEnv(t), "same.md")
	indexMust(t, os.WriteFile(path, []byte("same"), 0600))
	type result struct {
		lease *Lease
		err   error
	}
	results := make(chan result, 4)
	start := make(chan struct{})
	for range cap(results) {
		go func() {
			<-start
			l, err := Create(path, nil, "", "", false)
			results <- result{l, err}
		}()
	}
	close(start)
	var first string
	for range cap(results) {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		l := r.lease
		if first == "" {
			first = l.DocumentID
		}
		if first != l.DocumentID {
			t.Error("racing initializations replaced a review")
		}
		if second, err := Resume(l.ReviewID); err == nil {
			second.Close()
			t.Error("acquired a second exclusive lease")
		}
		reader, err := Open(l.ReviewID)
		if err != nil {
			t.Error(err)
		} else {
			if !reader.MatchPath(path) {
				t.Error("reader lost a live session")
			}
			reader.Close()
		}
		if err := l.Close(); err != nil {
			t.Error(err)
		}
		resumed, err := Resume(l.ReviewID)
		if err != nil {
			t.Error(err)
		} else {
			if resumed.Record != l.Record {
				t.Error("resume changed identity")
			}
			resumed.Close()
		}
	}
}

func TestPresentationDirectoryAndReviewIdentity(t *testing.T) {
	base := indexEnv(t)
	dir := filepath.Join(base, "docs")
	indexMust(t, os.Mkdir(dir, 0700))
	path := filepath.Join(dir, "one.md")
	indexMust(t, os.WriteFile(path, []byte("old"), 0600))
	l, err := Create(path, nil, "", "", false)
	indexMust(t, err)
	indexMust(t, os.WriteFile(path+".new", []byte("new"), 0600))
	indexMust(t, os.Rename(path+".new", path))
	doc, file, err := l.Store.Read(nil)
	indexMust(t, err)
	if string(doc.Markdown) != "new" || file.DocumentID != l.DocumentID {
		t.Fatal("normal editor save invalidated binding")
	}
	sidecar := path + ".doct.json"
	saved := indexRead(t, sidecar)
	indexMust(t, os.Remove(sidecar))
	if _, err := Open(l.ReviewID); err == nil {
		t.Fatal("reinitialized a missing review")
	}
	if _, err := os.Stat(sidecar); !os.IsNotExist(err) {
		t.Fatal("recreated the missing sidecar")
	}
	other := bytes.ReplaceAll(saved, []byte(l.DocumentID), []byte("another"))
	indexMust(t, os.WriteFile(sidecar, other, 0600))
	if l.Store.Check(nil) == nil || l.MatchPath(path) {
		t.Fatal("adopted another document ID")
	}
	indexMust(t, os.WriteFile(sidecar, saved, 0600))
	indexMust(t, os.Rename(dir, dir+"-old"))
	indexMust(t, os.Mkdir(dir, 0700))
	indexMust(t, os.WriteFile(path, []byte("new"), 0600))
	indexMust(t, os.WriteFile(sidecar, saved, 0600))
	if l.Store.Check(nil) == nil {
		t.Fatal("live check followed a replacement directory")
	}
	indexMust(t, l.Close())
	if _, err := Resume(l.ReviewID); err == nil {
		t.Fatal("restart adopted a copied directory")
	}
	if records, err := List(); err != nil || len(records) != 1 || records[0] != l.Record {
		t.Fatal("lost unavailable registration")
	}
}

func TestPresentationRefusesUnsafePathsAndLocks(t *testing.T) {
	base := indexEnv(t)
	path := filepath.Join(base, "x.md")
	indexMust(t, os.WriteFile(path, []byte("safe"), 0600))
	indexMust(t, os.Symlink(path, base+"/link.md"))
	indexMust(t, os.Symlink(base, base+"/alias"))
	for _, name := range []string{base + "/link.md", base + "/alias/x.md", base + "/alias/../" + filepath.Base(base) + "/x.md"} {
		if _, err := Create(name, nil, "", "", false); err == nil {
			t.Errorf("accepted unsafe path %s", name)
		}
	}
	sidecar := path + ".doct.json"
	indexMust(t, os.Symlink("absent", sidecar))
	if _, err := Create(path, nil, "", "", false); err == nil {
		t.Fatal("treated a dangling sidecar link as absence")
	}
	indexMust(t, os.Remove(sidecar))
	indexMust(t, os.Link(path, base+"/alias.md"))
	if _, err := Create(path, nil, "", "", true); err == nil {
		t.Fatal("copied a hard-linked source")
	}
	indexMust(t, os.Remove(base+"/alias.md"))
	l, err := Create(path, nil, "", "", false)
	indexMust(t, err)
	if l.MatchPath(base + "/alias/../" + filepath.Base(base) + "/x.md") {
		t.Fatal("cleaned a symlink out of a host binding")
	}
	lock := filepath.Join(l.home, lockName)
	data := indexRead(t, lock)
	err = l.Store.UpdateChecked(nil, func(_ document.Snapshot, f *review.File) (bool, error) {
		indexMust(t, os.Rename(lock, lock+".old"))
		indexMust(t, os.WriteFile(lock, data, 0600))
		return true, nil
	})
	if err == nil || l.Store.Check(nil) == nil {
		t.Fatal("continued operating through a substituted lifetime lock")
	}
	if _, err := Resume(l.ReviewID); err == nil {
		t.Fatal("new lock silently took over the presentation")
	}
	indexMust(t, l.Close())
}

func TestPresentationHTMLInputGuards(t *testing.T) {
	base := indexEnv(t)
	safe := filepath.Join(base, "safe.HTmL")
	indexMust(t, os.WriteFile(safe, []byte("<p>safe</p>"), 0600))
	size := filepath.Join(base, "large.htm")
	indexMust(t, os.WriteFile(size, nil, 0600))
	indexMust(t, os.Truncate(size, review.MaxSharedBytes+1))
	invalid := filepath.Join(base, "invalid.html")
	indexMust(t, os.WriteFile(invalid, []byte("<p>\xff</p>"), 0600))
	link := filepath.Join(base, "link.HTM")
	indexMust(t, os.Symlink(safe, link))
	alias := filepath.Join(base, "alias")
	indexMust(t, os.Symlink(base, alias))
	indexMust(t, os.Symlink("missing", safe+".doct.json"))
	for _, temporary := range []bool{false, true} {
		for _, name := range []string{size, invalid, link, alias + "/../" + filepath.Base(base) + "/safe.HTmL"} {
			if l, err := Create(name, nil, "", "", temporary); err == nil {
				l.Close()
				t.Errorf("accepted guarded HTML source %q (temporary=%t)", name, temporary)
			}
		}
	}
	if l, err := Create(safe, nil, "", "", false); err == nil {
		l.Close()
		t.Fatal("replaced a dangling HTML sidecar")
	}
	if target, err := os.Readlink(safe + ".doct.json"); err != nil || target != "missing" {
		t.Fatalf("changed guarded sidecar: %q, %v", target, err)
	}
	if records, err := List(); err != nil || len(records) != 0 {
		t.Fatalf("failed HTML input left a registration: %v, %v", records, err)
	}
}

func TestPresentationManagedHTMLBinding(t *testing.T) {
	base := indexEnv(t)
	r := lifecycleHTML(t, base)
	meta := filepath.Join(filepath.Dir(r.Path), metaName)
	original := indexRead(t, meta)
	alias := filepath.Join(filepath.Dir(r.Path), "other.htm")
	indexMust(t, os.Rename(r.Path, alias))
	indexMust(t, os.Rename(r.Path+".doct.json", alias+".doct.json"))
	indexMust(t, os.WriteFile(meta, bytes.Replace(original, []byte("review.html"), []byte("other.htm"), 1), 0600))
	if l, err := Open(r.ReviewID); err == nil {
		l.Close()
		t.Fatal("accepted a different filename as a managed HTML pair")
	}

	indexMust(t, os.Rename(alias, r.Path))
	indexMust(t, os.Rename(alias+".doct.json", r.Path+".doct.json"))
	indexMust(t, os.WriteFile(meta, original, 0600))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "other-config"))
	if l, err := Create(r.Path, nil, "", "", false); err == nil {
		l.Close()
		t.Fatal("second catalog claimed a managed HTML pair")
	}
}

func TestPresentationConfigParentPermissions(t *testing.T) {
	indexEnv(t)
	sessions, err := registryPath()
	indexMust(t, err)
	doct := filepath.Dir(sessions)
	config := filepath.Dir(doct)
	indexMust(t, os.MkdirAll(doct, 0700))
	// Set permissions explicitly, independent of the invoking user's umask.
	for _, dir := range []string{config, doct} {
		indexMust(t, os.Chmod(dir, 0755))
	}
	l, err := Create("", strings.NewReader("private"), "", "", true)
	indexMust(t, err)
	indexMust(t, l.Close())
	for name, want := range map[string]os.FileMode{
		config: 0755, doct: 0755, sessions: 0700, l.home: 0700,
		l.Path: 0600, l.Path + ".doct.json": 0600,
		filepath.Join(l.home, metaName): 0600, filepath.Join(l.home, lockName): 0600,
	} {
		info, err := os.Stat(name)
		indexMust(t, err)
		if got := info.Mode().Perm(); got != want {
			t.Fatalf("permissions on %q: got %o, want %o", name, got, want)
		}
	}
	for _, dir := range []string{config, doct} {
		for _, mode := range []os.FileMode{0775, 0757} {
			indexMust(t, os.Chmod(dir, mode))
			if reader, err := Open(l.ReviewID); err == nil {
				reader.Close()
				t.Fatalf("opened a private review through %q with permissions %o", dir, mode)
			}
		}
		indexMust(t, os.Chmod(dir, 0755))
	}
}

func TestPresentationActiveParentPermissions(t *testing.T) {
	indexEnv(t)
	l, err := Create("", strings.NewReader("private"), "", "", true)
	indexMust(t, err)
	defer l.Close()
	reader, err := Open(l.ReviewID)
	indexMust(t, err)
	defer reader.Close()
	doct := filepath.Dir(l.registry.path)
	for _, parent := range []string{filepath.Dir(doct), doct} {
		indexMust(t, os.Chmod(parent, 0775))
		for _, lease := range []*Lease{l, reader} {
			if _, _, err := lease.Store.Read(nil); err == nil {
				t.Errorf("read through group-writable parent %q", parent)
			}
		}
		indexMust(t, os.Chmod(parent, 0755))
		indexMust(t, l.Store.Check(nil))
	}
}

func TestPresentationPrivateRegistry(t *testing.T) {
	indexEnv(t)
	path, err := registryPath()
	indexMust(t, err)
	indexMust(t, os.MkdirAll(filepath.Dir(path), 0700))
	indexMust(t, os.Symlink(filepath.Dir(path), path))
	if _, err := Create("", strings.NewReader("private"), "", "", true); err == nil {
		t.Fatal("followed redirected registry")
	}
	indexMust(t, os.Remove(path))
	indexMust(t, os.Mkdir(path, 0700))
	indexMust(t, os.Chmod(path, 0755))
	if _, err := List(); err == nil {
		t.Fatal("listed through non-private registry")
	}
	indexMust(t, os.Chmod(path, 0700))
	l, err := Create("", strings.NewReader("private"), "", "", true)
	indexMust(t, err)
	defer l.Close()
	for _, id := range []string{"", "..", l.ReviewID + "/..", "a" + l.ReviewID[1:]} {
		if _, err := Open(id); err == nil {
			t.Errorf("accepted non-canonical session %q", id)
		}
	}
	indexMust(t, os.Chmod(filepath.Join(l.home, metaName), 0644))
	if _, err := Open(l.ReviewID); err == nil || l.Store.Check(nil) == nil {
		t.Fatal("trusted unsafe metadata")
	}
}

func TestPresentationOpaqueDocumentIDLimit(t *testing.T) {
	path := filepath.Join(indexEnv(t), "notes.md")
	indexMust(t, os.WriteFile(path, []byte("draft"), 0600))
	id := strings.Repeat("é", 128)
	for _, value := range []string{id, id + "x"} {
		data := []byte(`{"version":1,"document_id":"` + value + `","threads":[]}`)
		indexMust(t, os.WriteFile(path+".doct.json", data, 0600))
		l, err := Create(path, nil, "", "", false)
		if value == id {
			indexMust(t, err)
			indexMust(t, l.Close())
			if l.DocumentID != id {
				t.Fatal("did not preserve opaque document ID")
			}
		} else if err == nil {
			l.Close()
			t.Fatal("accepted oversized document ID")
		}
		if !bytes.Equal(indexRead(t, path+".doct.json"), data) {
			t.Fatal("rewrote existing review")
		}
	}
}

func TestPresentationInputAndSizeLimits(t *testing.T) {
	base := indexEnv(t)
	problem := errors.New("input stopped")
	broken := io.MultiReader(strings.NewReader("valid prefix"), iotest.ErrReader(problem))
	if _, err := Create("", broken, "", "", true); !errors.Is(err, problem) {
		t.Fatal("presented an incomplete answer")
	}
	if _, err := Create("", strings.NewReader("ok\xff"), "", "", true); err == nil {
		t.Fatal("accepted invalid UTF-8")
	}
	if _, err := Create("", strings.NewReader("ok"), "", strings.Repeat("é", 2049), true); err == nil {
		t.Fatal("accepted oversized attribution")
	}
	data := bytes.Repeat([]byte(" "), review.MaxSharedBytes+1)
	if _, err := readInput(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted oversized stdin")
	}
	if got, err := readInput(bytes.NewReader(data[1:])); err != nil || !bytes.Equal(got, data[1:]) {
		t.Fatal("rejected or changed exact-limit stdin")
	}
	path := filepath.Join(base, "limit.md")
	indexMust(t, os.WriteFile(path, []byte("text"), 0600))
	sidecar := path + ".doct.json"
	copy(data, `{"version":1,"document_id":"limit","threads":[]}`)
	indexMust(t, os.WriteFile(sidecar, data[:review.MaxSharedBytes], 0600))
	l, err := Prepare(path, nil, "", "", false)
	indexMust(t, err)
	indexMust(t, l.Close())
	indexMust(t, os.Truncate(sidecar, review.MaxSharedBytes+1))
	if _, err := Create(path, nil, "", "", false); err == nil {
		t.Fatal("accepted oversized sidecar")
	}
	if records, err := List(); err != nil || len(records) != 0 {
		t.Fatal("registered failed presentation")
	}
}
