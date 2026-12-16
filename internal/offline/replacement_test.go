//go:build linux || darwin

package offline

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Model a teammate's file in the checked snapshot, keeping real read and
// write access to the underlying file without a privileged ownership change.
type teammateMode struct {
	os.FileInfo
	mode os.FileMode
}

func (f teammateMode) Mode() os.FileMode { return f.mode }

func TestPairReplacementNeedsOwnerAccess(t *testing.T) {
	p, err := openPair(pairFixture(t), false)
	pairMust(t, err)
	defer p.Root.Close()
	pairMust(t, p.load(false))
	dir, err := p.directory()
	pairMust(t, err)
	for name, file := range map[string]*os.FileInfo{"Markdown": &p.Source.Info, "review": &p.Review.Info} {
		original := *file
		original.Sys().(*syscall.Stat_t).Uid++
		for _, mode := range []os.FileMode{0460, 0260, 0660} {
			*file = teammateMode{original, mode}
			if err := p.access(dir); (err == nil) != (mode == 0660) {
				t.Errorf("teammate %s mode %#o: replacement access = %v", name, mode, err)
			}
		}
		*file = original
	}
}

// Exercise an actual group change where the host allows one, without
// requiring elevated privileges or assuming a particular group exists.
func teamGroup(t *testing.T, path string) int {
	t.Helper()
	info, err := os.Stat(path)
	pairMust(t, err)
	current := int(info.Sys().(*syscall.Stat_t).Gid)
	groups, err := os.Getgroups()
	pairMust(t, err)
	if os.Geteuid() == 0 {
		groups = append(groups, 1)
	}
	for _, group := range groups {
		if group != current && group != os.Getegid() && os.Chown(path, -1, group) == nil {
			return group
		}
	}
	t.Skip("no usable second group")
	return 0
}

func TestReplacementPreservesDestinations(t *testing.T) {
	for _, tc := range []struct {
		name           string
		source, review os.FileMode
		setgid         bool
	}{
		{"ordinary", 0644, 0600, false},
		{"team", 0660, 0660, false},
		{"setgid", 0660, 0604, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newInterruptCase(t)
			dir := filepath.Dir(x.hub)
			sidecar := x.hub + ".doct.json"
			if tc.setgid {
				// The Markdown belongs to the parent group, but the
				// review excludes a different group from other-read.
				group := teamGroup(t, dir)
				teamDirectory(t, dir)
				pairMust(t, os.Chown(x.hub, -1, group))
				pairMust(t, os.Chown(sidecar, -1, os.Getegid()))
			} else {
				pairMust(t, os.Chmod(dir, 0770))
				if tc.source == 0660 {
					teamGroup(t, x.hub)
					teamGroup(t, sidecar)
				}
			}
			pairMust(t, os.Chmod(x.hub, tc.source))
			pairMust(t, os.Chmod(sidecar, tc.review))
			before := x.pairs(t)
			p, err := Preview(x.work, x.hub)
			pairMust(t, err)
			_, err = Apply(x.work, x.hub, p.Plan, interruptChoices(p))
			pairMust(t, err)
			for path, prev := range before {
				now, err := os.Stat(path)
				pairMust(t, err)
				oldGroup := prev.info.Sys().(*syscall.Stat_t).Gid
				group := now.Sys().(*syscall.Stat_t).Gid
				if now.Mode() != prev.info.Mode() || now.Mode()&0077 != 0 && oldGroup != group {
					t.Errorf("%s: mode %#o group %d, want mode %#o group %d", path, now.Mode(), group, prev.info.Mode(), oldGroup)
				}
			}
			x.checkPairs(t, interruptMerged)
		})
	}
}

func TestReplacementUnavailableGroupLeavesNoPublication(t *testing.T) {
	x := newInterruptCase(t)
	pairMust(t, os.Chmod(x.hub+".doct.json", 0660))
	// Model a checked destination whose group the writer can't assign.
	// Probe the actual restriction on an empty file, not a review.
	probe := filepath.Join(t.TempDir(), "probe")
	planWrite(t, probe, "")
	const deniedGroup = 65534
	if err := os.Chown(probe, -1, deniedGroup); !errors.Is(err, os.ErrPermission) {
		t.Skip("need an unassignable group")
	}
	before := x.pairs(t)
	err := withPairs(x.work, x.hub, false, func(w, h *pair) error {
		s, err := loadState(w, h)
		pairMust(t, err)
		h.Review.Info.Sys().(*syscall.Stat_t).Gid = deniedGroup
		p, err := makePlan(w, h, s, x.plan.Plan)
		pairMust(t, err)
		_, err = p.apply(w, h, s, x.choices)
		return err
	})
	if err == nil || errors.Is(err, ErrPending) {
		t.Fatalf("expected rejection before publication, got %v", err)
	}
	before.unchanged(t)
	for _, path := range []string{x.hub + ".doct.txn", x.work + ".doct.txn", filepath.Join(filepath.Dir(x.work), journalPath)} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("unexpected pending file %s: %v", path, err)
		}
	}
	for _, path := range []string{x.hub, x.work} {
		stages, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".doct-*/data"))
		pairMust(t, err)
		if len(stages) != 0 {
			t.Errorf("left unpublished plaintext: %v", stages)
		}
	}
}

func TestReplacementGroupRecheckedOnRecovery(t *testing.T) {
	x := newInterruptCase(t)
	sidecar := x.hub + ".doct.json"
	pairMust(t, os.Chmod(x.hub, 0660))
	pairMust(t, os.Chmod(sidecar, 0660))
	x.crash(t, "apply", "journal")
	var j journal
	pairMust(t, j.decode(interruptRead(t, filepath.Join(filepath.Dir(x.work), journalPath))))
	h := j.Operation.Hub
	dir := filepath.Dir(x.hub)
	before := x.pairs(t)
	for _, path := range []string{filepath.Join(dir, h.Markdown.Name), filepath.Join(dir, h.Sidecar.Name), x.hub, sidecar} {
		info, err := os.Stat(path)
		pairMust(t, err)
		teamGroup(t, path)
		if _, err := Recover(x.work, x.hub); !errors.Is(err, ErrPending) {
			t.Fatalf("accepted changed group at %s: %v", path, err)
		}
		before.unchanged(t)
		pairMust(t, os.Chown(path, -1, int(info.Sys().(*syscall.Stat_t).Gid)))
	}
	x.recover(t, "recovered")
	x.checkComplete(t)
}
