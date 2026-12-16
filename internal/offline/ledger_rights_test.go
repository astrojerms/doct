//go:build linux || darwin

package offline

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
)

func historyExchange(t *testing.T) (x *interruptCase, ancestor, config string) {
	t.Helper()
	ancestor, err := filepath.EvalSymlinks(t.TempDir())
	interruptCheck(t, err)
	home := filepath.Join(ancestor, "missing", "home")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	config, err = os.UserConfigDir()
	interruptCheck(t, err)
	work, hub := planFixture(t, "first\nlast\n")
	planWrite(t, work, "away\nlast\n")
	planWrite(t, hub, "first\nteam\n")
	return &interruptCase{work: work, hub: hub}, ancestor, config
}

func TestSyncHistoryRights(t *testing.T) {
	for _, at := range []string{"ancestor", "config", "doct", "revisions", "work history", "work index", "setgid ancestor"} {
		t.Run(at, func(t *testing.T) {
			x, ancestor, config := historyExchange(t)
			path, mode, restore := ancestor, os.FileMode(0500), os.FileMode(0700)
			switch at {
			case "config", "doct", "revisions":
				path = config
				if at != "config" {
					path = filepath.Join(path, "doct")
				}
				if at == "revisions" {
					path, mode = filepath.Join(path, "revisions"), 0755
				}
				interruptCheck(t, os.MkdirAll(path, 0700))
			case "work history", "work index":
				// The hub reservation is valid; reject the second history
				// before creating even the first endpoint's storage or marker.
				opts := revision.Options{Path: x.work}
				_, err := revision.Checkpoint(opts)
				interruptCheck(t, err)
				h, err := revision.History(opts)
				interruptCheck(t, err)
				path = h.Directory
				if at == "work index" {
					path, mode, restore = filepath.Join(path, "index"), 0400, 0600
				}
			case "setgid ancestor":
				if runtime.GOOS != "linux" {
					t.Skip("Linux directories inherit setgid")
				}
				mode = os.ModeSetgid | 0700
			}
			interruptCheck(t, os.Chmod(path, mode))
			t.Cleanup(func() { interruptCheck(t, os.Chmod(path, restore)) })
			before := x.pairs(t)
			p := wantPreview(t, x.work, x.hub, "ready", "none")
			_, err := Apply(x.work, x.hub, p.Plan, nil)
			if err == nil || errors.Is(err, ErrPending) {
				t.Errorf("expected rejection before publication, got %v", err)
			}
			before.unchanged(t)
			for _, name := range []string{review.JournalPath(x.work, "", false), review.JournalPath(x.hub, "", false), filepath.Join(filepath.Dir(x.work), journalPath)} {
				if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("unexpected pending file %s: %v", name, err)
				}
			}
			interruptCheck(t, os.Chmod(path, restore))
			h, err := revision.History(revision.Options{Path: x.hub})
			interruptCheck(t, err)
			if _, err := os.Stat(h.Directory); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed exchange created hub history: %v", err)
			}
			if at == "ancestor" {
				_, err = Apply(x.work, x.hub, p.Plan, nil)
				interruptCheck(t, err)
				wantPreview(t, x.work, x.hub, "unchanged", "none")
			}
		})
	}
}

func TestSyncHistoryWritableDescendant(t *testing.T) {
	x, _, config := historyExchange(t)
	_, err := revision.Checkpoint(revision.Options{Path: x.work})
	interruptCheck(t, err)
	// An existing ledger and a new sibling can both be written without
	// modifying the config directory or its existing doct child.
	interruptCheck(t, os.Chmod(config, 0500))
	t.Cleanup(func() { interruptCheck(t, os.Chmod(config, 0700)) })
	p := wantPreview(t, x.work, x.hub, "ready", "none")
	_, err = Apply(x.work, x.hub, p.Plan, nil)
	interruptCheck(t, err)
	for _, path := range []string{x.work, x.hub} {
		h, err := revision.History(revision.Options{Path: path})
		interruptCheck(t, err)
		if len(h.Entries) != 2 || h.Entries[1].Kind != "sync" || string(interruptRead(t, path)) != "away\nteam\n" {
			t.Fatalf("missing combined result at %s: %+v", path, h)
		}
	}
}

func TestSyncHistoryRightsAfterCrash(t *testing.T) {
	x, ancestor, _ := historyExchange(t)
	x.crash(t, "apply", "journal")
	if _, err := os.Stat(filepath.Join(ancestor, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("preflight created configuration storage: %v", err)
	}
	before := x.pairs(t)
	interruptCheck(t, os.Chmod(ancestor, 0500))
	t.Cleanup(func() { interruptCheck(t, os.Chmod(ancestor, 0700)) })
	x.recover(t, "needs-new-preview")
	before.unchanged(t)
	wantPreview(t, x.work, x.hub, "ready", "none")
}
