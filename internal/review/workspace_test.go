//go:build darwin || linux

package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
)

type boundCase struct {
	*Store
	doc        document.Snapshot
	proposal   Suggestion
	reviewPath string
	journal    string
}

func newBoundCase(t *testing.T, project bool) boundCase {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const source = "docs/plan.md"
	doc := document.Snapshot{Path: filepath.Join(base, source), Markdown: []byte("café\r\n")}
	if err := os.Mkdir(filepath.Dir(doc.Path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(doc.Path, 0751); err != nil {
		t.Fatal(err)
	}
	proposal := propose(t, doc, 0, "café", "tea")
	root, err := boundfs.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	id, err := AdjacentID(root, source)
	if err != nil {
		t.Fatal(err)
	}
	review := filepath.Join(base, ReviewPath(source, id, project))
	if project {
		if err := os.MkdirAll(filepath.Dir(review), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(doc.Path+sidecarSuffix, review); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewStore(root, source, id, project, nil)
	if err != nil {
		t.Fatal(err)
	}
	return boundCase{store, doc, proposal, review, filepath.Join(base, JournalPath(source, id, project))}
}

func TestWorkspaceReadAcrossPublication(t *testing.T) {
	for _, change := range []string{"adjacent reply", "project reply", "source save", "in-place source save", "revoked", "wrong ID", "in place"} {
		t.Run(change, func(t *testing.T) {
			b := newBoundCase(t, change != "adjacent reply")
			published := false
			doc, file, err := b.Read(func(id string) error {
				if id != b.DocumentID() || published && change == "revoked" {
					return ErrDenied
				}
				if published {
					return nil
				}
				// The reader has loaded both files but hasn't checked their
				// identities yet. Publish right here, without racing a timer.
				published = true
				switch change {
				case "adjacent reply":
					return Update(b.doc, func(f *File) error {
						return f.Threads[0].Reply("lee", "published")
					})
				case "source save":
					if err := os.WriteFile(b.doc.Path+".new", []byte("saved"), 0600); err != nil {
						return err
					}
					return os.Rename(b.doc.Path+".new", b.doc.Path)
				case "in-place source save":
					return os.WriteFile(b.doc.Path, []byte("saved"), 0600)
				case "wrong ID":
					writeMergeInput(t, b.reviewPath+".new", NewFile())
					return os.Rename(b.reviewPath+".new", b.reviewPath)
				case "in place":
					return os.WriteFile(b.reviewPath, append(storeBytes(t, b.reviewPath), '\n'), 0600)
				default:
					return b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
						return true, f.Threads[0].Reply("lee", "published")
					})
				}
			})
			switch change {
			case "revoked", "wrong ID", "in place":
				if err == nil || doc.Markdown != nil || file.DocumentID != "" {
					t.Fatalf("disclosed a failed snapshot: %v", err)
				}
				if change == "revoked" && !errors.Is(err, ErrDenied) || change == "wrong ID" && !errors.Is(err, errWrongReview) {
					t.Fatalf("did not revalidate the new binding: %v", err)
				}
			case "source save", "in-place source save":
				if err != nil || file.DocumentID != b.DocumentID() || string(doc.Markdown) != "saved" {
					t.Fatalf("lost editor save: %q, %v", doc.Markdown, err)
				}
			default:
				if err != nil || file.DocumentID != b.DocumentID() || doc.Revision() != b.doc.Revision() ||
					len(file.Threads) != 1 || len(file.Threads[0].Messages) != 2 || file.Threads[0].Messages[1].Body != "published" {
					t.Fatalf("lost published reply: %v", err)
				}
			}
		})
	}
}

func TestWorkspaceInPlaceSaveRevalidatesBinding(t *testing.T) {
	for _, change := range []string{"busy", "revoked", "wrong ID", "removed", "linked", "permissions"} {
		t.Run(change, func(t *testing.T) {
			b := newBoundCase(t, true)
			checks := 0
			doc, file, err := b.Read(func(id string) error {
				if id != b.DocumentID() {
					return ErrDenied
				}
				checks++
				if checks == 2 {
					// Must reauthorize before reopening after a save.
					if change == "revoked" {
						return ErrDenied
					}
					return nil
				}
				saved := "first"
				if checks > 1 {
					saved = "second"
				}
				if err := os.WriteFile(b.doc.Path, []byte(saved), 0600); err != nil {
					t.Fatal(err)
				}
				switch change {
				case "wrong ID", "revoked":
					writeMergeInput(t, b.reviewPath, NewFile())
				case "removed", "linked":
					if err := os.Remove(b.doc.Path); err != nil {
						t.Fatal(err)
					}
					if change == "linked" {
						if err := os.Symlink(b.reviewPath, b.doc.Path); err != nil {
							t.Fatal(err)
						}
					}
				case "permissions":
					if err := os.Chmod(b.doc.Path, 0600); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			})
			if err == nil || doc.Markdown != nil || file.DocumentID != "" {
				t.Fatalf("disclosed an unverified snapshot: %v", err)
			}
			switch change {
			case "busy":
				if !errors.Is(err, ErrBusy) {
					t.Fatalf("consecutive saves terminated the read: %v", err)
				}
				doc, _, err := b.Read(nil)
				if err != nil || string(doc.Markdown) != "second" {
					t.Fatalf("could not resume after saves: %q, %v", doc.Markdown, err)
				}
			case "revoked":
				if !errors.Is(err, ErrDenied) {
					t.Fatalf("reopened before checking authority: %v", err)
				}
			case "wrong ID":
				if !errors.Is(err, errWrongReview) {
					t.Fatalf("did not check current review ID: %v", err)
				}
			default:
				if checks != 1 || errors.Is(err, ErrBusy) {
					t.Fatalf("retried a lost binding: %v", err)
				}
			}
		})
	}
}

func TestWorkspaceJournalInitialization(t *testing.T) {
	for _, change := range []string{"written", "permissions", "project", "link", "oversized"} {
		t.Run(change, func(t *testing.T) {
			b := newBoundCase(t, change == "project")
			// Pause a single-file acceptance between O_EXCL and writeNew.
			// Project storage never uses this in-place sequence.
			f, err := os.OpenFile(b.journal, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			empty, err := b.marker()
			if err != nil {
				f.Close()
				t.Fatal(err)
			}
			if _, err := writeNew(f, []byte("pending"), 0600); err != nil {
				t.Fatal(err)
			}
			if change == "permissions" {
				if err := os.Chmod(b.journal, 0400); err != nil {
					t.Fatal(err)
				}
			}
			changed := empty.bound.CheckIdentity()
			switch change {
			case "permissions", "project":
				if changed == nil || b.snapshotChanged(changed) {
					t.Fatalf("treated %s change as journal initialization", change)
				}
				return
			case "link":
				if err := os.Remove(b.journal); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(b.doc.Path, b.journal); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				if err := os.Truncate(b.journal, MaxSharedBytes+1); err != nil {
					t.Fatal(err)
				}
			}
			if change == "written" {
				if !b.snapshotChanged(changed) {
					t.Fatalf("journal initialization terminated the subscription: %v", changed)
				}
				if err := b.Check(nil); err != nil {
					t.Fatal(err)
				}
				doc, file, err := b.Read(nil)
				if err != nil || file.DocumentID != b.DocumentID() || doc.Revision() != b.doc.Revision() {
					t.Fatalf("lost the review during journal initialization: %v", err)
				}
				if err := b.UpdateChecked(nil, func(document.Snapshot, *File) (bool, error) {
					t.Fatal("passed a pending acceptance to a writer")
					return false, nil
				}); err == nil || string(storeBytes(t, b.journal)) != "pending" {
					t.Fatal("ignored or disturbed the pending acceptance")
				}
				return
			}
			if b.snapshotChanged(changed) {
				t.Fatal("treated an unsafe journal as initialization")
			}
			if err := b.Check(nil); err == nil || errors.Is(err, ErrBusy) {
				t.Fatalf("unsafe journal remained eligible for events: %v", err)
			}
			if doc, file, err := b.Read(nil); err == nil || errors.Is(err, ErrBusy) || doc.Markdown != nil || file.DocumentID != "" {
				t.Fatalf("unsafe journal did not block disclosure: %v", err)
			}
		})
	}
}

func TestWorkspaceJournalCleanup(t *testing.T) {
	for _, project := range []bool{false, true} {
		b := newBoundCase(t, project)
		if err := os.WriteFile(b.journal, []byte("pending"), 0600); err != nil {
			t.Fatal(err)
		}
		journal, err := b.marker()
		if err != nil {
			t.Fatal(err)
		}
		if err := journal.bound.Remove(); err != nil {
			t.Fatal(err)
		}
		// An interrupted acceptance can clear and restage the marker
		// before the reader rechecks the name.
		gone := journal.bound.CheckIdentity()
		if !b.snapshotChanged(gone) {
			t.Fatalf("cleanup terminated the subscription: %v", gone)
		}
		if err := b.Check(nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(b.journal, []byte("restaged"), 0600); err != nil {
			t.Fatal(err)
		}
		if !b.snapshotChanged(gone) {
			t.Fatal("a new journal after cleanup terminated the subscription")
		}
		restaged, err := b.marker()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(b.journal+".new", []byte("next"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(b.journal+".new", b.journal); err != nil {
			t.Fatal(err)
		}
		replaced := restaged.bound.CheckIdentity()
		if !b.snapshotChanged(replaced) {
			t.Fatalf("journal replacement terminated the subscription: %v", replaced)
		}
		if err := os.Remove(b.journal); err != nil {
			t.Fatal(err)
		}
		if !b.snapshotChanged(replaced) {
			t.Fatal("lost journal cleanup after replacement")
		}
		if err := os.Symlink("missing", b.journal); err != nil {
			t.Fatal(err)
		}
		if b.snapshotChanged(gone) {
			t.Fatal("ignored a journal substitution after cleanup")
		}
		if err := b.Check(nil); err == nil || errors.Is(err, ErrBusy) {
			t.Fatalf("unsafe journal remained eligible for events: %v", err)
		}
		if doc, file, err := b.Read(nil); err == nil || errors.Is(err, ErrBusy) || doc.Markdown != nil || file.DocumentID != "" {
			t.Fatalf("unsafe journal did not block disclosure: %v", err)
		}
	}
}

func TestWorkspaceBusyAfterConsecutivePublications(t *testing.T) {
	b := newBoundCase(t, true)
	checks := 0
	doc, file, err := b.Read(func(id string) error {
		if id != b.DocumentID() {
			return ErrDenied
		}
		checks++
		// Publish after both loads, not during the intervening reauthorization.
		if checks == 1 || checks == 3 {
			return b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
				return true, f.Threads[0].Reply("lee", "published")
			})
		}
		return nil
	})
	if !errors.Is(err, ErrBusy) || doc.Markdown != nil || file.DocumentID != "" {
		t.Fatalf("expected contention without a snapshot: %v", err)
	}
	_, current, err := b.Read(nil)
	if err != nil || current.DocumentID != b.DocumentID() || len(current.Threads[0].Messages) != 3 {
		t.Fatalf("fresh read lost a publication: %v", err)
	}
}

func TestWorkspaceRejectsSubstitutionBeforeRevision(t *testing.T) {
	b := newBoundCase(t, true)
	deny := func(string) error { return ErrDenied }
	if _, err := b.AcceptChecked(b.proposal.ID, "stale", AcceptGuard{}, deny); !errors.Is(err, ErrDenied) {
		t.Fatalf("disclosed a revision error before authorization: %v", err)
	}
	_, replacement, err := b.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	replacement.DocumentID = "different"
	other := writeMergeInput(t, b.reviewPath, replacement)
	if doc, f, err := b.Read(nil); !errors.Is(err, errWrongReview) || doc.Markdown != nil || f.DocumentID != "" {
		t.Fatalf("disclosed replacement: %v", err)
	}
	if err := b.Check(func() bool { return false }); !errors.Is(err, ErrDenied) {
		t.Fatalf("checked the replacement before authorization: %v", err)
	}
	if err := b.Check(nil); !errors.Is(err, errWrongReview) {
		t.Fatalf("replacement remained eligible for events: %v", err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, "stale", AcceptGuard{}, nil); !errors.Is(err, errWrongReview) {
		t.Fatalf("checked revision before review identity: %v", err)
	}
	err = b.UpdateChecked(nil, func(document.Snapshot, *File) (bool, error) {
		t.Fatal("passed the replacement to the action")
		return false, nil
	})
	if !errors.Is(err, errWrongReview) || !bytes.Equal(storeBytes(t, b.reviewPath), other) {
		t.Fatalf("did not preserve the replacement: %v", err)
	}
}

func TestWorkspaceNeverAdoptsOrInitializesAMissingReview(t *testing.T) {
	b := newBoundCase(t, true)
	other := b.doc.Path + sidecarSuffix
	if err := os.Rename(b.reviewPath, other); err != nil {
		t.Fatal(err)
	}
	original := storeBytes(t, other)
	for _, name := range []string{other, filepath.Join(t.TempDir(), "backup")} {
		if name != other {
			if err := os.Rename(other, name); err != nil {
				t.Fatal(err)
			}
		}
		if doc, file, err := b.Read(nil); err == nil || doc.Markdown != nil || file.DocumentID != "" {
			t.Fatalf("disclosed a review outside its selected storage: %v", err)
		}
		if err := b.UpdateChecked(nil, func(document.Snapshot, *File) (bool, error) {
			t.Fatal("attempted to update an unbound review")
			return true, nil
		}); err == nil {
			t.Fatal("initialized a missing review")
		}
		if !bytes.Equal(storeBytes(t, name), original) {
			t.Fatal("overwrote the original review")
		}
		storeFiles(t, filepath.Dir(b.reviewPath))
	}
}

func TestWorkspaceRechecksBeforeWritingDiscussion(t *testing.T) {
	for _, cause := range []string{"review", "source", "other copy", "other journal", "journal", "changed ID", "revoked"} {
		t.Run(cause, func(t *testing.T) {
			b := newBoundCase(t, true)
			want := storeBytes(t, b.reviewPath)
			active := true
			err := b.UpdateChecked(func(id string) error {
				if !active || id != b.DocumentID() {
					return ErrDenied
				}
				return nil
			}, func(doc document.Snapshot, file *File) (bool, error) {
				if doc.Path != "docs/plan.md" || doc.Revision() != b.doc.Revision() {
					t.Fatal("action received a different document")
				}
				write := func(name string, data []byte) {
					if err := os.WriteFile(name, data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				switch cause {
				case "review":
					want = writeMergeInput(t, b.reviewPath, NewFile())
				case "source":
					write(b.doc.Path, []byte("editor save"))
				case "other copy":
					write(b.doc.Path+sidecarSuffix, want)
				case "other journal":
					write(b.doc.Path+intentSuffix, []byte("unrelated"))
				case "journal":
					write(b.journal, []byte("interrupted"))
				case "changed ID":
					file.DocumentID = "different"
				case "revoked":
					active = false
				}
				return true, file.Threads[0].Reply("writer", "new")
			})
			if err == nil || !bytes.Equal(storeBytes(t, b.reviewPath), want) {
				t.Fatalf("published after losing a precondition: %v", err)
			}
			if cause == "other copy" || cause == "other journal" {
				if _, _, err := b.Read(nil); err == nil {
					t.Fatal("read through a conflict at the alternate location")
				}
			}
		})
	}
}

func TestWorkspaceSerializesWithSingleFileWriters(t *testing.T) {
	b := newBoundCase(t, false)
	const count = 6
	start, done := make(chan struct{}), make(chan error, count)
	for i := range count {
		go func() {
			<-start
			reply := func(f *File) error { return f.Threads[0].Reply("reader", strconv.Itoa(i)) }
			if i%2 == 0 {
				done <- Update(b.doc, reply)
			} else {
				done <- b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
					return true, reply(f)
				})
			}
		}()
	}
	close(start)
	for range count {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	file, err := Load(b.doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, m := range file.Threads[0].Messages {
		seen[m.Body]++
	}
	for i := range count {
		if seen[strconv.Itoa(i)] != 1 {
			t.Fatalf("lost or duplicated reply %d: %v", i, seen)
		}
	}
}

func TestWorkspaceAcceptanceAuthorityAtSourceCommit(t *testing.T) {
	b := newBoundCase(t, true)
	before := storeBytes(t, b.reviewPath)
	_, err := b.AcceptChecked(b.proposal.ID, b.doc.Revision(), AcceptGuard{}, func(string) error {
		// Revoke after both files are staged but before the first rename.
		if _, err := os.Lstat(b.journal); err == nil {
			return ErrDenied
		}
		return nil
	})
	if !errors.Is(err, ErrDenied) || !bytes.Equal(storeBytes(t, b.doc.Path), b.doc.Markdown) ||
		!bytes.Equal(storeBytes(t, b.reviewPath), before) {
		t.Fatalf("revoked acceptance changed a destination: %v", err)
	}
	storeFiles(t, filepath.Dir(b.reviewPath), filepath.Base(b.reviewPath))
	edit, err := b.AcceptChecked(b.proposal.ID, b.doc.Revision(), AcceptGuard{}, func(string) error {
		// Expiration after publication cannot prevent recording the decision.
		if !bytes.Equal(storeBytes(t, b.doc.Path), b.doc.Markdown) {
			return ErrDenied
		}
		return nil
	})
	if !errors.Is(err, ErrDenied) || edit.File != nil || edit.Markdown != nil {
		t.Fatalf("disclosed the decision after access expired: %v", err)
	}
	doc, file, err := b.Read(nil)
	if err != nil || string(doc.Markdown) != "tea\r\n" || file.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatalf("did not finish recording the committed edit: %v", err)
	}
	info, err := os.Stat(b.doc.Path)
	if err != nil || info.Mode().Perm() != 0751 {
		t.Fatalf("source permissions changed: %v, %v", info, err)
	}
	storeFiles(t, filepath.Dir(b.doc.Path), "plan.md")
	storeFiles(t, filepath.Dir(b.reviewPath), filepath.Base(b.reviewPath))
}

func TestWorkspaceRecoverAcrossDirectories(t *testing.T) {
	b := newBoundCase(t, true)
	pending := storeBytes(t, b.reviewPath)
	// Interrupt the real protocol on a lost project binding immediately
	// after publishing the source. The next operation reopens that binding.
	changed := errors.New("changed project")
	interrupted, err := NewStore(b.root, b.Path(), b.DocumentID(), true, func() error {
		if !bytes.Equal(storeBytes(t, b.doc.Path), b.doc.Markdown) {
			return changed
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := interrupted.AcceptChecked(b.proposal.ID, b.doc.Revision(), AcceptGuard{}, nil); !errors.Is(err, changed) {
		t.Fatalf("did not stop after source publication: %v", err)
	}
	journal := storeBytes(t, b.journal)
	doc, file, err := b.Read(nil)
	if err != nil || string(doc.Markdown) != "tea\r\n" || !bytes.Equal(pending, storeBytes(t, b.reviewPath)) {
		t.Fatalf("could not inspect interrupted operation: %v", err)
	}
	published, err := os.Stat(b.doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	guard := AcceptGuard{Thread: file.Project(Access{}).ThreadGuard(&file.Threads[0])}
	err = b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
		return true, f.Threads[0].Reply("reader", "unrelated")
	})
	if err == nil || !bytes.Equal(journal, storeBytes(t, b.journal)) || !bytes.Equal(pending, storeBytes(t, b.reviewPath)) {
		t.Fatal("unrelated operation disturbed recovery")
	}
	if _, err := b.AcceptChecked(b.proposal.ID, b.doc.Revision(), guard, nil); !errors.Is(err, ErrRevisionChanged) {
		t.Fatalf("recovered with a stale revision: %v", err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, doc.Revision(), guard, func(string) error { return ErrDenied }); !errors.Is(err, ErrDenied) {
		t.Fatalf("recovered without authority: %v", err)
	}
	alternate := b.doc.Path + intentSuffix
	if err := os.Rename(b.journal, alternate); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, doc.Revision(), guard, nil); err == nil ||
		!bytes.Equal(journal, storeBytes(t, alternate)) || !bytes.Equal(pending, storeBytes(t, b.reviewPath)) {
		t.Fatal("used or discarded a journal at the wrong location")
	}
	if err := os.Rename(alternate, b.journal); err != nil {
		t.Fatal(err)
	}
	var saved acceptIntent
	if err := json.Unmarshal(journal, &saved); err != nil {
		t.Fatal(err)
	}
	saved.ID = "another"
	saved.Checksum = saved.checksum()
	other, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.journal, other, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, doc.Revision(), guard, nil); err == nil ||
		!bytes.Equal(other, storeBytes(t, b.journal)) || !bytes.Equal(pending, storeBytes(t, b.reviewPath)) {
		t.Fatal("accepted another proposal's recovery evidence")
	}
	if err := os.WriteFile(b.journal, journal, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, doc.Revision(), guard, nil); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(b.doc.Path)
	if err != nil || !os.SameFile(published, after) {
		t.Fatalf("rewrote source during recovery: %v", err)
	}
	_, file, err = b.Read(nil)
	if err != nil || file.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatalf("did not persist recovered decision: %v", err)
	}
	storeFiles(t, filepath.Dir(b.doc.Path), "plan.md")
	storeFiles(t, filepath.Dir(b.reviewPath), filepath.Base(b.reviewPath))
}

func TestWorkspaceRecoversAdjacentSingleFileJournal(t *testing.T) {
	b := newBoundCase(t, false)
	tx, source, _ := stagedAcceptance(t, b.doc, b.proposal, "tea\r\n")
	if err := tx.publish(source, &tx.source); err != nil {
		t.Fatal(err)
	}
	if _, err := b.AcceptChecked(b.proposal.ID, "", AcceptGuard{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.source.check(); err != nil {
		t.Fatalf("rewrote an already published edit: %v", err)
	}
	f, err := Load(b.doc.Path)
	if err != nil || f.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatalf("legacy reader lost the decision: %v", err)
	}
}

func TestWorkspaceOutputBounds(t *testing.T) {
	b := newBoundCase(t, true)
	before := storeBytes(t, b.reviewPath)
	err := b.UpdateChecked(nil, func(_ document.Snapshot, f *File) (bool, error) {
		thread := &f.Threads[0]
		messages := make([]Message, MaxSharedRecords)
		for i := range messages {
			messages[i] = Message{ID: strconv.Itoa(i), CreatedAt: thread.CreatedAt, Author: "a", Body: "b"}
		}
		thread.Messages = messages
		return true, nil
	})
	if !errors.Is(err, ErrReviewCapacity) || !strings.Contains(err.Error(), "record limit") || !bytes.Equal(storeBytes(t, b.reviewPath), before) {
		t.Fatalf("allowed an unreadable discussion: %v", err)
	}
	if err := os.Truncate(b.doc.Path, MaxSharedBytes); err != nil {
		t.Fatal(err)
	}
	var id string
	err = b.UpdateChecked(nil, func(doc document.Snapshot, f *File) (bool, error) {
		a, err := anchor.Select(doc.Markdown, doc.Revision(), "café", nil)
		if err != nil {
			return false, err
		}
		thread, err := f.Add(a, "reader", "")
		if err != nil {
			return false, err
		}
		s, err := thread.Suggest(a, "writer", "larger")
		if err != nil {
			return false, err
		}
		id = s.ID
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before = storeBytes(t, b.reviewPath)
	if _, err := b.AcceptChecked(id, "", AcceptGuard{}, nil); err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("allowed oversized source after acceptance: %v", err)
	}
	info, err := os.Stat(b.doc.Path)
	if err != nil || info.Size() != MaxSharedBytes || !bytes.Equal(before, storeBytes(t, b.reviewPath)) {
		t.Fatalf("oversized edit changed source or review: %v", err)
	}
	storeFiles(t, filepath.Dir(b.reviewPath), filepath.Base(b.reviewPath))
}
