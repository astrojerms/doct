//go:build linux || darwin

package offline

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"golang.org/x/sys/unix"
)

func TestRecoverRestoredSealPermissions(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "hub-marker")
	pending := x.pairs(t)
	seal := filepath.Join(filepath.Dir(x.work), checkoutIDPath)
	interruptCheck(t, os.Chmod(seal, 0400))
	if r, err := Recover(x.work, x.hub); err == nil || r.State != "" {
		t.Fatalf("recovered with a read-only seal: %+v, %v", r, err)
	}
	pending.unchanged(t)
	interruptCheck(t, os.Chmod(seal, 0600))
	x.recover(t, "recovered")
	x.checkComplete(t)
}

func TestRecoverOriginalSealOnly(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "complete")
	pending := x.pairs(t)
	pending.capture(t, review.JournalPath(x.hub, "", false))
	pending.capture(t, review.JournalPath(x.work, "", false))
	pending.capture(t, filepath.Join(filepath.Dir(x.work), journalPath))
	seal := filepath.Join(filepath.Dir(x.work), checkoutIDPath)
	original := string(interruptRead(t, seal))
	info, err := os.Stat(seal)
	interruptCheck(t, err)
	interruptCheck(t, os.Rename(seal, seal+".original"))
	interruptWrite(t, seal, original)
	interruptCheck(t, os.Chtimes(seal, info.ModTime(), info.ModTime()))
	if r, err := Recover(x.work, x.hub); !errors.Is(err, ErrPending) || r.State != "" {
		t.Fatalf("accepted an identical substitute seal: %+v, %v", r, err)
	}
	pending.unchanged(t)
	interruptCheck(t, os.Rename(seal+".original", seal))
	interruptWrite(t, seal, original[:len(original)/2])
	if r, err := Recover(x.work, x.hub); err == nil || r.State != "" {
		t.Fatalf("accepted a damaged seal: %+v, %v", r, err)
	}
	pending.unchanged(t)
	interruptWrite(t, seal, original)
	x.recover(t, "recovered")
	x.checkComplete(t)
}

func TestRecoverRestoredEvidencePermissions(t *testing.T) {
	x := newInterruptCase(t)
	x.crash(t, "apply", "hub-review")
	pending := x.pairs(t)
	dir := filepath.Dir(x.work)
	record := filepath.Join(dir, journalPath)
	var j journal
	interruptCheck(t, j.decode(interruptRead(t, record)))
	stage := filepath.Join(dir, j.Operation.Work.Markdown.Name)
	for _, path := range []string{
		dir, filepath.Join(dir, stateDir), filepath.Join(dir, statePath), record,
		review.JournalPath(x.work, "", false), review.JournalPath(x.hub, "", false),
		filepath.Dir(stage), stage, x.hub, review.ReviewPath(x.work, "", false),
	} {
		info, err := os.Stat(path)
		interruptCheck(t, err)
		interruptCheck(t, os.Chmod(path, info.Mode().Perm()&^0200))
		if r, err := Recover(x.work, x.hub); err == nil || r.State != "" {
			t.Fatalf("recovered with read-only %s: %+v, %v", path, r, err)
		}
		interruptCheck(t, os.Chmod(path, info.Mode().Perm()))
		pending.unchanged(t)
	}
	x.recover(t, "recovered")
	x.checkComplete(t)
}

func TestPlanBindsSealChangeTime(t *testing.T) {
	x := newInterruptCase(t)
	seal := filepath.Join(filepath.Dir(x.work), checkoutIDPath)
	var before, after unix.Stat_t
	interruptCheck(t, unix.Stat(seal, &before))
	interruptCheck(t, os.Chmod(seal, 0400))
	interruptCheck(t, os.Chmod(seal, 0600))
	interruptCheck(t, unix.Stat(seal, &after))
	if before.Ctim == after.Ctim {
		t.Skip("filesystem did not distinguish the seal change times")
	}
	wantPreview(t, x.work, x.hub, "conflicts", "stale")
	if _, err := Apply(x.work, x.hub, x.plan.Plan, x.choices); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("old plan after seal permission change: %v", err)
	}
}
