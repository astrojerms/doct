//go:build darwin || linux

package presentation

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func lifecycleOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func lifecycleHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	lifecycleOK(t, err)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	return home
}

func lifecycleReview(t *testing.T, temporary bool) Record {
	t.Helper()
	l, err := Create("", strings.NewReader("# Café\r\nworker and worker"), "Plan", "Jo", temporary)
	lifecycleOK(t, err)
	r := l.Record
	lifecycleOK(t, l.Close())
	return r
}

func lifecycleHTML(t *testing.T, home string) Record {
	t.Helper()
	input := filepath.Join(home, "design.HTM")
	lifecycleOK(t, os.WriteFile(input, []byte("\ufeff<p>Café: <em>worker</em> and worker.</p>\r\n"), 0600))
	l, err := Create(input, nil, "Plan", "Jo", true)
	lifecycleOK(t, err)
	lifecycleOK(t, l.Close())
	if filepath.Base(l.Path) != "review.html" || !bytes.Equal(lifecycleBytes(t, l.Path), lifecycleBytes(t, input)) {
		t.Fatalf("HTML copy changed format or bytes: %q", l.Path)
	}
	return l.Record
}

func lifecycleBytes(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	lifecycleOK(t, err)
	return b
}

func checkLifecycleRecord(t *testing.T, want Record) {
	t.Helper()
	l, err := Open(want.ReviewID)
	lifecycleOK(t, err)
	defer l.Close()
	if l.Record != want {
		t.Fatalf("wrong registration: got %+v, want %+v", l.Record, want)
	}
	_, file, err := l.Store.Read(nil)
	lifecycleOK(t, err)
	if file.DocumentID != want.DocumentID {
		t.Fatal("opened another discussion")
	}
}

func TestPresentationPromoteExactPair(t *testing.T) {
	home := lifecycleHome(t)
	r := lifecycleReview(t, true)
	sidecar := r.Path + ".doct.json"
	// Preserve even insignificant JSON whitespace and editor saves by rename.
	want := append(lifecycleBytes(t, sidecar), '\r', '\n', ' ')
	lifecycleOK(t, os.WriteFile(sidecar, want, 0600))
	current := []byte("# Latest\r\nCafé")
	lifecycleOK(t, os.WriteFile(r.Path+".save", current, 0600))
	lifecycleOK(t, os.Rename(r.Path+".save", r.Path))
	archived, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	r.Archived = true
	if archived != r || !bytes.Equal(lifecycleBytes(t, sidecar), want) {
		t.Fatal("archive changed the binding or discussion")
	}
	posted := filepath.Join(home, "Saved work")
	saved, err := Promote(r.ReviewID, posted)
	lifecycleOK(t, err)
	expected := r
	expected.Path, expected.Temporary = filepath.Join(posted, sourceName), false
	if saved != expected || !bytes.Equal(lifecycleBytes(t, saved.Path), current) || !bytes.Equal(lifecycleBytes(t, saved.Path+".doct.json"), want) {
		t.Fatal("promotion changed the record, source or sidecar")
	}
	for _, name := range []string{r.Path, sidecar} {
		if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("duplicate temporary file left at %q: %v", name, err)
		}
	}
	if err := Cleanup(saved.ReviewID); err == nil {
		t.Fatal("cleaned up a promoted review")
	}
	checkLifecycleRecord(t, expected)
}

func TestPresentationHTMLLifecycle(t *testing.T) {
	home := lifecycleHome(t)
	r := lifecycleHTML(t, home)
	input := filepath.Join(home, "design.HTM")
	src := lifecycleBytes(t, input)
	_, err := session.Apply(t.Context(), r.Path, session.Action{Op: "comment", Quote: "Café", Body: "Keep this wording", Author: "Sam"})
	lifecycleOK(t, err)
	sidecar := r.Path + ".doct.json"
	history := append(lifecycleBytes(t, sidecar), '\r', '\n', ' ')
	lifecycleOK(t, os.WriteFile(sidecar, history, 0600))

	archived, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	r.Archived = true
	if archived != r {
		t.Fatalf("archive changed the HTML binding: %+v", archived)
	}
	resumed, err := Resume(r.ReviewID)
	lifecycleOK(t, err)
	doc, file, err := resumed.Store.Read(nil)
	lifecycleOK(t, err)
	r.Archived = false
	if resumed.Record != r || !resumed.MatchPath(r.Path) || resumed.MatchPath(input) ||
		!bytes.Equal(doc.Markdown, src) || file.DocumentID != r.DocumentID || len(file.Threads) != 1 {
		t.Fatal("resume changed the HTML binding, source, or discussion")
	}
	target := filepath.Join(home, "saved")
	if _, err := Archive(r.ReviewID); err == nil {
		t.Fatal("archived an active HTML review")
	}
	if _, err := Promote(r.ReviewID, target); err == nil {
		t.Fatal("promoted an active HTML review")
	}
	if err := Cleanup(r.ReviewID); err == nil {
		t.Fatal("cleaned an active HTML review")
	}
	lifecycleOK(t, resumed.Close())

	// Promotion only retires the bound pair, not files with the other
	// format's fixed names in the old directory.
	unrelated := filepath.Join(filepath.Dir(r.Path), "review.md")
	lifecycleOK(t, os.WriteFile(unrelated, []byte("other"), 0600))
	saved, err := Promote(r.ReviewID, target)
	lifecycleOK(t, err)
	want := r
	want.Path, want.Temporary = filepath.Join(target, "review.html"), false
	if want != saved || !bytes.Equal(lifecycleBytes(t, saved.Path), src) ||
		!bytes.Equal(lifecycleBytes(t, saved.Path+".doct.json"), history) {
		t.Fatal("promotion changed the HTML binding, source, or discussion")
	}
	for _, name := range []string{r.Path, sidecar, input + ".doct.json"} {
		if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected file at %q: %v", name, err)
		}
	}
	if err := Cleanup(saved.ReviewID); err == nil || string(lifecycleBytes(t, unrelated)) != "other" ||
		!bytes.Equal(lifecycleBytes(t, input), src) {
		t.Fatal("cleanup or promotion touched an unrelated file")
	}
	checkLifecycleRecord(t, want)
}

func TestPresentationHTMLCleanupKeepsForeignFiles(t *testing.T) {
	home := lifecycleHome(t)
	r := lifecycleHTML(t, home)
	input := filepath.Join(home, "design.HTM")
	src := lifecycleBytes(t, input)
	r, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	foreign := filepath.Join(filepath.Dir(r.Path), "review.md.doct.json")
	lifecycleOK(t, os.WriteFile(foreign, []byte("foreign"), 0600))
	if err := Cleanup(r.ReviewID); err == nil || string(lifecycleBytes(t, foreign)) != "foreign" {
		t.Fatal("HTML cleanup accepted an unrelated Markdown sidecar")
	}
	checkLifecycleRecord(t, r)
	lifecycleOK(t, os.Remove(foreign))
	lifecycleOK(t, Cleanup(r.ReviewID))
	if _, err := os.Lstat(filepath.Dir(r.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("HTML cleanup left the managed directory: %v", err)
	}
	if !bytes.Equal(lifecycleBytes(t, input), src) {
		t.Fatal("cleanup changed the input HTML")
	}
}

func TestPresentationInterruptedPromotion(t *testing.T) {
	t.Run("Markdown", func(t *testing.T) {
		testPresentationInterruptedPromotion(t, func(t *testing.T, _ string) Record {
			return lifecycleReview(t, true)
		})
	})
	t.Run("HTML", func(t *testing.T) {
		testPresentationInterruptedPromotion(t, lifecycleHTML)
	})
}

func testPresentationInterruptedPromotion(t *testing.T, create func(*testing.T, string) Record) {
	t.Helper()
	for _, phase := range []string{"after publish", "editor save", "destination replaced"} {
		t.Run(phase, func(t *testing.T) {
			home := lifecycleHome(t)
			r := create(t, home)
			target := filepath.Join(home, "saved")
			savedPath := filepath.Join(target, filepath.Base(r.Path))
			before := lifecycleBytes(t, r.Path)
			want := before
			history := lifecycleBytes(t, r.Path+".doct.json")
			// Stop at a deterministic boundary while both directories are
			// locked. Reopening by ID must never adopt the uncommitted copy.
			func() {
				l, release, err := lockInactive(r.ReviewID)
				lifecycleOK(t, err)
				defer release()
				p, err := l.scratch()
				lifecycleOK(t, err)
				root, err := boundfs.Open(home)
				lifecycleOK(t, err)
				defer root.Close()
				stage, err := root.StageDir("saved", p.source, p.sidecar)
				lifecycleOK(t, err)
				defer stage.Discard()
				lifecycleOK(t, stage.Publish(p.check))
				next := r
				next.Path, next.Temporary = savedPath, false
				switch phase {
				case "after publish":
					return
				case "editor save":
					want = []byte("newer draft")
					lifecycleOK(t, os.WriteFile(r.Path, want, 0600))
				case "destination replaced":
					lifecycleOK(t, os.WriteFile(next.Path+".copy", before, 0600))
					lifecycleOK(t, os.Rename(next.Path+".copy", next.Path))
				}
				if _, err := p.rebind(next, stage); err == nil {
					t.Fatal("committed a changed binding")
				}
			}()
			if _, err := Promote(r.ReviewID, target); err == nil {
				t.Fatal("retry overwrote the published directory")
			}
			checkLifecycleRecord(t, r)
			if !bytes.Equal(lifecycleBytes(t, r.Path), want) || !bytes.Equal(lifecycleBytes(t, savedPath), before) {
				t.Fatal("lost an edit or rewrote a published copy")
			}
			for _, path := range []string{r.Path, savedPath} {
				if !bytes.Equal(lifecycleBytes(t, path+".doct.json"), history) {
					t.Fatal("interruption lost history")
				}
			}
		})
	}
}

func TestPresentationMoveActive(t *testing.T) {
	home := lifecycleHome(t)
	l, err := Create("", strings.NewReader("Draft"), "Plan", "Jo", true)
	lifecycleOK(t, err)
	defer l.Close()
	if _, err := Archive(l.ReviewID); err == nil {
		t.Fatal("archived a live presentation")
	}
	if _, err := Promote(l.ReviewID, home+"/saved"); err == nil {
		t.Fatal("promoted a live presentation")
	}
	if err := Cleanup(l.ReviewID); err == nil {
		t.Fatal("cleaned a live presentation")
	}
	if _, err := os.Lstat(home + "/saved"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("active promotion wrote destination: %v", err)
	}
	checkLifecycleRecord(t, l.Record)
	lifecycleOK(t, l.Store.Check(nil))
}

// Stop after a durable cleanup boundary and release all descriptors as a
// process exit would. The restart must work without either lease or pair.
func interruptCleanup(t *testing.T, r Record, removed int) (Record, string) {
	t.Helper()
	r, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	l, release, err := lockInactive(r.ReviewID)
	lifecycleOK(t, err)
	defer release()
	_, files, err := l.beginCleanup()
	lifecycleOK(t, err)
	for _, file := range files[:min(removed, len(files))] {
		lifecycleOK(t, file.Remove())
	}
	if removed > len(files) {
		lifecycleOK(t, os.Remove(l.home))
	}
	return r, filepath.Join(l.registry.path, boundfs.CleanupName(r.ReviewID))
}

func TestPresentationInterruptedCleanup(t *testing.T) {
	home := lifecycleHome(t)
	other := lifecycleReview(t, true)
	for _, format := range []string{"Markdown", "HTML"} {
		t.Run(format, func(t *testing.T) {
			for removed, phase := range []string{"intent", "source", "sidecar", "registration", "lock", "directory"} {
				t.Run(phase, func(t *testing.T) {
					var r Record
					if format == "HTML" {
						r = lifecycleHTML(t, home)
					} else {
						r = lifecycleReview(t, true)
					}
					r, marker := interruptCleanup(t, r, removed)
					if active, err := Resume(r.ReviewID); err == nil {
						active.Close()
						t.Fatal("resumed a session pending cleanup")
					}
					lifecycleOK(t, Cleanup(r.ReviewID))
					for _, path := range []string{filepath.Dir(r.Path), marker} {
						if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
							t.Fatalf("temporary state survived cleanup at %q: %v", path, err)
						}
					}
					list, err := List()
					lifecycleOK(t, err)
					if len(list) != 1 || list[0] != other {
						t.Fatalf("wrong remaining sessions: %v", list)
					}
				})
			}
		})
	}
	checkLifecycleRecord(t, other)
}

func TestPresentationCleanupExcludesOrdinaryWriters(t *testing.T) {
	home := lifecycleHome(t)
	r := lifecycleReview(t, true)
	_, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	dir := filepath.Dir(r.Path)
	root, err := boundfs.Open(dir)
	lifecycleOK(t, err)
	defer root.Close()
	// This store has no presentation lease or binding validation callback.
	store, err := review.NewStore(root, sourceName, r.DocumentID, false, nil)
	lifecycleOK(t, err)
	sidecar := r.Path + ".doct.json"
	before := lifecycleBytes(t, sidecar)
	action := session.Action{Op: "comment", Quote: "Café", Body: "too late", Author: "Sam"}

	l, release, err := lockInactive(r.ReviewID)
	lifecycleOK(t, err)
	// Start both kinds of writer against the original pair. Neither can
	// acquire the directory lock until after publication of the intent.
	writers := make(chan error, 2)
	go func() {
		_, err := session.Apply(t.Context(), r.Path, action)
		writers <- err
	}()
	go func() {
		_, err := session.BoundApplyAs(store, action, review.Access{})
		writers <- err
	}()
	_, _, err = l.beginCleanup()
	release()
	for range 2 {
		if <-writers == nil {
			t.Error("ordinary writer committed during cleanup")
		}
	}
	lifecycleOK(t, err)
	if !bytes.Equal(before, lifecycleBytes(t, sidecar)) {
		t.Error("ordinary writer changed the pending discussion")
	}
	lifecycleOK(t, Cleanup(r.ReviewID))

	// An unrelated path with the same names and a sibling marker is not
	// part of the managed registry.
	ordinary := filepath.Join(home, r.ReviewID)
	lifecycleOK(t, os.Mkdir(ordinary, 0700))
	lifecycleOK(t, os.WriteFile(filepath.Join(home, boundfs.CleanupName(r.ReviewID)), nil, 0600))
	name := filepath.Join(ordinary, sourceName)
	lifecycleOK(t, os.WriteFile(name, []byte("Café"), 0600))
	_, err = session.Apply(t.Context(), name, action)
	lifecycleOK(t, err)
}

func TestPresentationCleanupBlocksInitializationThroughAlias(t *testing.T) {
	home := lifecycleHome(t)
	r, _ := interruptCleanup(t, lifecycleReview(t, true), 1)
	alias := filepath.Join(home, "redirect")
	lifecycleOK(t, os.Symlink(filepath.Dir(r.Path), alias))
	// The source is gone, but the discussion still exists. Treating it as
	// a new document must not add another sidecar to the verified inventory.
	name := filepath.Join(alias, sourceName+".doct.json")
	if _, err := session.Apply(t.Context(), name, session.Action{Op: "init"}); err == nil {
		t.Fatal("initialized a new review during interrupted cleanup")
	}
	lifecycleOK(t, Cleanup(r.ReviewID))
}

func TestPresentationCleanupRequiresVerifiedIntent(t *testing.T) {
	lifecycleHome(t)
	r := lifecycleReview(t, true)
	_, err := Archive(r.ReviewID)
	lifecycleOK(t, err)
	sidecar := r.Path + ".doct.json"
	want := lifecycleBytes(t, sidecar)
	lifecycleOK(t, os.Remove(r.Path))
	if err := Cleanup(r.ReviewID); err == nil || !bytes.Equal(lifecycleBytes(t, sidecar), want) {
		t.Fatal("interpreted a missing source as cleanup authorization")
	}
}

func TestPresentationCleanupRetryRefusesSubstitution(t *testing.T) {
	for _, change := range []string{"sidecar", "source", "registration", "lock", "directory", "foreign", "link", "changed bytes", "wrong intent"} {
		t.Run(change, func(t *testing.T) {
			home := lifecycleHome(t)
			r, marker := interruptCleanup(t, lifecycleReview(t, true), 1)
			dir := filepath.Dir(r.Path)
			sidecar := r.Path + ".doct.json"
			target := sidecar
			switch change {
			case "sidecar", "registration", "lock":
				if change == "registration" {
					target = filepath.Join(dir, metaName)
				} else if change == "lock" {
					target = filepath.Join(dir, lockName)
				}
				// Byte-identical replacements are not the verified files.
				lifecycleOK(t, os.WriteFile(target+".new", lifecycleBytes(t, target), 0600))
				lifecycleOK(t, os.Rename(target+".new", target))
			case "source":
				target = r.Path
				lifecycleOK(t, os.WriteFile(target, []byte("replacement"), 0600))
			case "directory":
				lifecycleOK(t, os.Rename(dir, dir+".old"))
				lifecycleOK(t, os.Mkdir(dir, 0700))
				sidecar = filepath.Join(dir+".old", filepath.Base(sidecar))
				target = sidecar
			case "foreign":
				target = filepath.Join(dir, "notes")
				lifecycleOK(t, os.WriteFile(target, []byte("foreign"), 0600))
			case "link":
				target = filepath.Join(home, "other")
				lifecycleOK(t, os.Rename(sidecar, target))
				lifecycleOK(t, os.Symlink(target, sidecar))
			case "changed bytes":
				lifecycleOK(t, os.WriteFile(sidecar, append(lifecycleBytes(t, sidecar), '\n'), 0600))
			case "wrong intent":
				_, unrelated := interruptCleanup(t, lifecycleReview(t, true), 1)
				lifecycleOK(t, os.WriteFile(marker, lifecycleBytes(t, unrelated), 0600))
			}
			want, discussion := lifecycleBytes(t, target), lifecycleBytes(t, sidecar)
			if err := Cleanup(r.ReviewID); err == nil {
				t.Fatal("accepted unverified cleanup")
			}
			if !bytes.Equal(lifecycleBytes(t, target), want) || !bytes.Equal(lifecycleBytes(t, sidecar), discussion) {
				t.Fatal("cleanup changed unexpected data")
			}
			if _, err := os.Lstat(dir); err != nil {
				t.Fatal("cleanup removed a substituted directory")
			}
		})
	}
}

func TestPresentationScratchBoundaries(t *testing.T) {
	home := lifecycleHome(t)
	scratch := lifecycleReview(t, true)
	other := lifecycleReview(t, false)
	if err := Cleanup(scratch.ReviewID); err == nil {
		t.Fatal("cleaned an unarchived review")
	}
	var err error
	scratch, err = Archive(scratch.ReviewID)
	lifecycleOK(t, err)
	other, err = Archive(other.ReviewID)
	lifecycleOK(t, err)
	if err := Cleanup(other.ReviewID); err == nil {
		t.Fatal("cleaned persistent stdin")
	}
	if _, err := Promote(other.ReviewID, home+"/saved"); err == nil {
		t.Fatal("promoted persistent stdin")
	}
	lifecycleOK(t, os.Mkdir(home+"/safe", 0700))
	lifecycleOK(t, os.Symlink(home+"/safe", home+"/alias"))
	for _, dir := range []string{filepath.Dir(other.Path) + "/saved", home + "/alias/../saved", home + "/alias/saved"} {
		if _, err := Promote(scratch.ReviewID, dir); err == nil {
			t.Fatalf("promoted through unsafe destination %q", dir)
		}
	}
	for _, name := range []string{scratch.Path + ".doct.txn", filepath.Join(filepath.Dir(scratch.Path), "notes")} {
		lifecycleOK(t, os.WriteFile(name, []byte("unrelated"), 0600))
		if strings.HasSuffix(name, ".txn") {
			if _, err := Promote(scratch.ReviewID, home+"/saved"); err == nil {
				t.Fatal("dropped interrupted acceptance")
			}
		}
		if err := Cleanup(scratch.ReviewID); err == nil || string(lifecycleBytes(t, name)) != "unrelated" {
			t.Fatal("cleanup did not spare unrelated data")
		}
		lifecycleOK(t, os.Remove(name))
		checkLifecycleRecord(t, scratch)
	}
	link := filepath.Join(filepath.Dir(scratch.Path), "neighbor")
	lifecycleOK(t, os.Symlink(other.Path, link))
	if err := Cleanup(scratch.ReviewID); err == nil {
		t.Fatal("cleaned storage with a foreign link")
	}
	lifecycleOK(t, os.Remove(link))
	lifecycleOK(t, Cleanup(scratch.ReviewID))
	if _, err := os.Lstat(scratch.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("scratch source survived cleanup: %v", err)
	}
	list, err := List()
	lifecycleOK(t, err)
	if len(list) != 1 || list[0] != other {
		t.Fatalf("cleaned the wrong session: %+v", list)
	}
	checkLifecycleRecord(t, other)
}
