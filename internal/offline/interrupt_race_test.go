//go:build linux || darwin

package offline

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

func TestInterruptRepeatedRecovery(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "hub-source")
	interruptOutgoing(t, x.hub, interruptHub)
	x.crash(t, "recover", "hub-review")
	x.crash(t, "recover", "work-source")
	interruptOutgoing(t, x.work, interruptWork)
	x.crash(t, "recover", "state")
	x.recover(t, "recovered")
	x.checkComplete(t)

	// This would be a no-op against the original wording, but is now a
	// deliberate reversal. The checkout itself needs no source write.
	reversal := strings.Replace(interruptMerged, "Offline wording", "Draft", 1)
	interruptWrite(t, x.work, reversal)
	stable := x.pairs(t)
	delete(stable, x.hub)
	x.crash(t, "apply", "hub-source")
	x.recover(t, "recovered")
	stable.unchanged(t)
	x.checkPairs(t, reversal)
	x.checkHistory(t, x.hub, interruptBase, interruptHub, interruptMerged, reversal)
	x.checkHistory(t, x.work, interruptWork, interruptMerged)
}

func TestInterruptPendingWriters(t *testing.T) {
	x := newInterruptCase(t)
	other, err := Checkout(x.hub, filepath.Join(filepath.Dir(x.work), "other"))
	interruptCheck(t, err)
	interruptWrite(t, other.Work, "Another reviewer's changes\n")
	competing, err := Preview(other.Work, x.hub)
	interruptCheck(t, err)
	restore, err := revision.Restore(revision.Options{Path: x.hub}, x.previous, "")
	interruptCheck(t, err)
	editors := map[string]*revision.Editor{}
	for _, path := range []string{x.work, x.hub} {
		editors[path], err = revision.OpenEditor(revision.Options{Path: path})
		interruptCheck(t, err)
	}
	// No source or review changed yet: all these writers still have current
	// evidence. Only the recovery interlock should prevent their publication.
	x.crash(t, "apply", "hub-marker")
	files := x.pairs(t)
	files.capture(t, other.Work)
	files.capture(t, review.ReviewPath(other.Work, "", false))
	if _, err := Apply(other.Work, x.hub, competing.Plan, nil); !errors.Is(err, ErrPending) {
		t.Fatalf("competing checkout: %v", err)
	}
	if _, err := Recover(other.Work, x.hub); err == nil {
		t.Fatal("a second checkout recovered the first checkout's publication")
	}
	if _, err := revision.Restore(revision.Options{Path: x.hub}, x.previous, restore.Guard); err == nil {
		t.Fatal("confirmed restore overwrote a pending exchange")
	}
	for path, editor := range editors {
		doc, err := document.Read(path)
		interruptCheck(t, err)
		if err := review.Update(doc, func(f *review.File) error { return f.Threads[0].Reply("Lee", "late reply") }); err == nil {
			t.Fatalf("reply published to %s", path)
		}
		if _, err := editor.Save([]byte("late save")); err == nil {
			t.Fatalf("draft published to %s", path)
		}
		if _, err := revision.Checkpoint(revision.Options{Path: path}); err == nil {
			t.Fatalf("history changed at %s", path)
		}
	}
	files.unchanged(t)
	x.recover(t, "recovered")
	x.checkComplete(t)
	if _, err := Apply(other.Work, x.hub, competing.Plan, nil); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("competing plan after release: %v", err)
	}
}

func TestInterruptReleasedHub(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "hub-release")
	// Only the checkout is still locked against ordinary writers. A real
	// save on the hub has already extended the completed sync's history.
	later := strings.Replace(interruptMerged, "Offline wording", "Revised again", 1)
	editor, err := revision.OpenEditor(revision.Options{Path: x.hub})
	interruptCheck(t, err)
	saved, err := editor.Save([]byte(later))
	interruptCheck(t, err)
	files := x.pairs(t)
	x.recover(t, "needs-new-preview")
	files.unchanged(t)
	p, err := Preview(x.work, x.hub)
	if err != nil || p.State != "ready" {
		t.Fatalf("did not keep the completed common state: %+v, %v", p, err)
	}
	_, err = Apply(x.work, x.hub, p.Plan, nil)
	interruptCheck(t, err)
	x.checkPairs(t, later)
	x.checkHistory(t, x.hub, interruptBase, interruptHub, interruptMerged, later)
	x.checkHistory(t, x.work, interruptWork, interruptMerged, later)
	shown, err := revision.Show(revision.Options{Path: x.hub}, saved.Entry.ID)
	if err != nil || shown.Version.Markdown != later {
		t.Fatalf("lost the new editor checkpoint: %+v, %v", shown, err)
	}
}

func TestInterruptUnverifiedRename(t *testing.T) {
	for _, stage := range []string{"hub-rename", "work-rename"} {
		t.Run(stage, func(t *testing.T) {
			x := newInterruptCase(t)
			x.crash(t, "apply", stage)
			path, before := x.hub, interruptHub
			if stage == "work-rename" {
				path, before = x.work, interruptWork
			}
			// Neither identical nor divergent bytes on another inode prove
			// the staged source arrived before the crash.
			interruptCheck(t, os.Rename(path, path+".original"))
			for _, text := range []string{interruptMerged, "Someone else's version\n"} {
				interruptWrite(t, path, text)
				files := x.pairs(t)
				if _, err := Recover(x.work, x.hub); !errors.Is(err, ErrPending) {
					t.Fatalf("unverified rename: %v", err)
				}
				files.unchanged(t)
				interruptOutgoing(t, path, before)
			}
			interruptCheck(t, os.Rename(path+".original", path))
			x.recover(t, "recovered")
			x.checkComplete(t)
		})
	}
}

func TestInterruptExternalSave(t *testing.T) {
	for _, tc := range []struct {
		stage                                                     string
		inPlace, saveWork, sameBytes, hubPublished, workPublished bool
	}{
		{stage: "work-prepare", sameBytes: true},
		{stage: "hub-rename", inPlace: true, hubPublished: true},
		{stage: "hub-source", inPlace: true, hubPublished: true},
		{stage: "hub-source", hubPublished: true},
		{stage: "work-rename", inPlace: true, saveWork: true, hubPublished: true, workPublished: true},
		{stage: "work-source", inPlace: true, saveWork: true, hubPublished: true, workPublished: true},
		{stage: "work-source", saveWork: true, hubPublished: true, workPublished: true},
		{stage: "hub-review", saveWork: true, hubPublished: true},
		{stage: "work-review", saveWork: true, hubPublished: true, workPublished: true},
	} {
		name := tc.stage
		if tc.inPlace {
			name += "/in-place"
		}
		t.Run(name, func(t *testing.T) {
			x := newInterruptCase(t)
			x.crash(t, "apply", tc.stage)
			path, choice := x.hub, "hub"
			if tc.saveWork {
				path, choice = x.work, "work"
			}
			text := string(interruptRead(t, path))
			want := strings.Replace(interruptMerged, "Offline wording", "Later save", 1)
			if tc.sameBytes {
				want = strings.Replace(interruptMerged, "Offline wording", "Team wording", 1)
			} else {
				text = strings.Replace(text, "Offline wording", "Later save", 1)
			}
			if tc.inPlace {
				interruptWrite(t, path, text)
			} else {
				interruptWrite(t, path+".save", text)
				interruptCheck(t, os.Rename(path+".save", path))
			}
			saved := x.pairs(t)
			if strings.HasSuffix(tc.stage, "-rename") {
				root, err := boundfs.Open(filepath.Dir(path))
				interruptCheck(t, err)
				defer root.Close()
				f, err := root.Read(filepath.Base(path), review.MaxSharedBytes)
				interruptCheck(t, err)
				birth, err := f.BirthTime()
				interruptCheck(t, err)
				if birth == 0 {
					if _, err := Recover(x.work, x.hub); !errors.Is(err, ErrPending) {
						t.Fatalf("accepted changed bytes without creation time: %v", err)
					}
					saved.unchanged(t)
					return
				}
				// The recovered receipt and interruption must survive a
				// second crash, including cancellation at the other end.
				x.crash(t, "recover", "work-finish")
			}
			if tc.stage == "hub-review" {
				x.crash(t, "recover", "work-finish") // cancelled ledger
			}
			if tc.stage == "work-review" {
				x.crash(t, "recover", "state") // delivered discussion, stale source
			}
			x.recover(t, "needs-new-preview")
			if tc.hubPublished {
				x.checkHistory(t, x.hub, interruptBase, interruptHub, interruptMerged)
			} else {
				x.checkHistory(t, x.hub, interruptBase, interruptHub)
			}
			if tc.workPublished {
				x.checkHistory(t, x.work, interruptWork, interruptMerged)
			} else {
				x.checkHistory(t, x.work, interruptWork)
			}
			if _, err := Apply(x.work, x.hub, x.plan.Plan, x.choices); !errors.Is(err, ErrStalePlan) {
				t.Fatalf("old choices after an external save: %v", err)
			}
			saved.unchanged(t)
			p, err := Preview(x.work, x.hub)
			interruptCheck(t, err)
			if p.State != "conflicts" || len(p.Conflicts) == 0 || p.Conflicts[0].Kind != "source" || p.Conflicts[0].Base != "Draft\n" {
				t.Fatalf("lost the original common state: %+v", p)
			}
			choices := interruptChoices(p)
			choices[p.Conflicts[0].ID] = choice
			_, err = Apply(x.work, x.hub, p.Plan, choices)
			interruptCheck(t, err)
			x.checkPairs(t, want)
			again, err := Preview(x.work, x.hub)
			if err != nil || again.State != "unchanged" {
				t.Fatalf("after reconnect: %+v, %v", again, err)
			}
		})
	}
}

func TestInterruptUnsafeRecovery(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "hub-review")
	originals := x.pairs(t)
	workDir, hubDir := filepath.Dir(x.work), filepath.Dir(x.hub)
	denied := func(t *testing.T) {
		t.Helper()
		r, err := Recover(x.work, x.hub)
		if err == nil || r.State != "" || r.Plan != "" || len(r.Changes)+len(r.Conflicts) != 0 ||
			strings.Contains(err.Error(), interruptPrivate) || strings.Contains(err.Error(), "Offline wording") {
			t.Fatalf("unsafe recovery: %+v, %v", r, err)
		}
	}
	for _, dir := range []string{workDir, hubDir} {
		interruptCheck(t, os.Rename(dir, dir+".away"))
		denied(t)
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			t.Fatalf("recreated missing directory %s: %v", dir, err)
		}
		interruptCheck(t, os.Rename(dir+".away", dir))
	}
	for _, path := range []string{x.work, review.ReviewPath(x.hub, "", false)} {
		interruptCheck(t, os.Link(path, path+".alias"))
		denied(t)
		interruptCheck(t, os.Remove(path+".alias"))
		interruptCheck(t, os.Chmod(path, 0400))
		denied(t)
		interruptCheck(t, os.Chmod(path, 0600))
	}
	for _, path := range []string{filepath.Join(workDir, journalPath), filepath.Join(workDir, statePath), review.JournalPath(x.hub, "", false)} {
		original := interruptRead(t, path)
		interruptWrite(t, path, string(original[:len(original)/2]))
		evidence := interruptFiles{}
		evidence.capture(t, path)
		denied(t)
		evidence.unchanged(t)
		interruptWrite(t, path, string(original))
	}
	originals.unchanged(t)
	x.recover(t, "recovered")
	x.checkComplete(t)
}

func TestInterruptDuringPublication(t *testing.T) {
	for _, stage := range []string{"work-prepare", "hub-finish", "hub-review"} {
		t.Run(stage, func(t *testing.T) {
			x := newInterruptCase(t)
			var observed interruptFiles
			publicationHook = func(at string) error {
				if at != stage {
					return nil
				}
				switch stage {
				case "work-prepare": // in-place save before the first source replacement
					interruptWrite(t, x.hub, "later external save\n")
				case "hub-finish": // valid, unexpected sidecar on the original document
					f, err := review.Load(x.hub)
					interruptCheck(t, err)
					interruptCheck(t, f.Threads[0].Reply("Lee", "later reply"))
					b, err := json.Marshal(f)
					interruptCheck(t, err)
					interruptWrite(t, review.ReviewPath(x.hub, "", false), string(b))
				case "hub-review": // permission revoked before the second source replacement
					interruptCheck(t, os.Chmod(x.work, 0400))
				}
				observed = x.pairs(t)
				return nil // the transaction itself must detect the intervention
			}
			defer func() { publicationHook = nil }()
			if _, err := Apply(x.work, x.hub, x.plan.Plan, x.choices); err == nil || observed == nil {
				t.Fatalf("did not stop at %s: %v", stage, err)
			}
			publicationHook = nil
			if stage == "work-prepare" {
				x.recover(t, "needs-new-preview")
			} else if _, err := Recover(x.work, x.hub); err == nil {
				t.Fatalf("unsafe restart at %s", stage)
			}
			observed.unchanged(t)
		})
	}
}
