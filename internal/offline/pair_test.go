//go:build linux || darwin

package offline

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func pairMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func pairFixture(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	pairMust(t, err)
	pairMust(t, os.Chmod(dir, 0700))
	name := filepath.Join(dir, "design.Markdown")
	pairMust(t, os.WriteFile(name, []byte("first\r\n"), 0600))
	pairMust(t, os.WriteFile(name+".doct.json", []byte(`{"version":1,"document_id":"one","threads":[]}`), 0600))
	return name
}

func TestPairStickyReplacementAuthority(t *testing.T) {
	for _, name := range []string{"Markdown", "review"} {
		t.Run(name, func(t *testing.T) {
			path := pairFixture(t)
			dir := filepath.Dir(path)
			pairMust(t, os.Chmod(dir, os.ModeSetgid|0770))
			for _, file := range []string{path, path + ".doct.json"} {
				pairMust(t, os.Chmod(file, 0660))
			}
			p, err := openPair(path, false)
			pairMust(t, err)
			defer p.Root.Close()
			pairMust(t, p.load(false))
			team, err := p.directory()
			pairMust(t, err)
			pairMust(t, os.Chmod(dir, os.ModeSticky|os.ModeSetgid|0770))
			sticky, err := p.directory()
			pairMust(t, err)

			// Model teammate ownership in the stat snapshot only, without
			// privileged chown. The files and directory are still writable.
			file := p.Source.Info
			if name == "review" {
				file = p.Review.Info
			}
			team.Sys().(*syscall.Stat_t).Uid++
			sticky.Sys().(*syscall.Stat_t).Uid++
			pairMust(t, p.access(sticky)) // own both files
			file.Sys().(*syscall.Stat_t).Uid++
			pairMust(t, p.access(team)) // no sticky bit
			pairMust(t, p.check())      // own the sticky directory
			if err := p.access(sticky); err == nil || !strings.Contains(err.Error(), "sticky") {
				t.Fatalf("accepted writable teammate %s in a sticky team directory: %v", name, err)
			}
		})
	}
}

func TestPairLocksBothWriters(t *testing.T) {
	a, b := pairFixture(t), pairFixture(t)
	for _, order := range [][2]string{{a, b}, {b, a}} {
		pairMust(t, withPairs(order[0], order[1], false, func(work, hub *pair) error {
			for _, p := range []*pair{work, hub} {
				d, err := os.Open(filepath.Dir(p.Path))
				pairMust(t, err)
				defer d.Close()
				if err := unix.Flock(int(d.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != unix.EWOULDBLOCK {
					t.Fatalf("competing ordinary writer: %v", err)
				}
			}
			return nil
		}))
	}
	if err := withPairs(a, a, false, func(*pair, *pair) error { t.Fatal("admitted alias"); return nil }); err == nil {
		t.Fatal("same endpoint allowed")
	}
}

func TestPairLosesAuthorityBeforeDisclosure(t *testing.T) {
	for _, change := range []string{"Markdown read-only", "review read-only", "parent read-only", "work Markdown public", "work review public", "work parent public", "pending acceptance", "directory substitution", "hub becomes checkout"} {
		t.Run(change, func(t *testing.T) {
			work, hub := pairFixture(t), pairFixture(t)
			dir := filepath.Dir(hub)
			called := false
			err := withPairs(work, hub, false, func(*pair, *pair) error {
				called = true
				switch change {
				case "Markdown read-only":
					pairMust(t, os.Chmod(hub, 0400))
				case "review read-only":
					pairMust(t, os.Chmod(hub+".doct.json", 0400))
				case "parent read-only":
					pairMust(t, os.Chmod(dir, 0500))
					t.Cleanup(func() { pairMust(t, os.Chmod(dir, 0700)) })
				case "work Markdown public":
					pairMust(t, os.Chmod(work, 0644))
				case "work review public":
					pairMust(t, os.Chmod(work+".doct.json", 0644))
				case "work parent public":
					pairMust(t, os.Chmod(filepath.Dir(work), 0755))
				case "pending acceptance":
					pairMust(t, os.WriteFile(hub+".doct.txn", []byte("pending"), 0600))
				case "directory substitution":
					pairMust(t, os.Rename(dir, dir+"-original"))
					t.Cleanup(func() { pairMust(t, os.Remove(dir)); pairMust(t, os.Rename(dir+"-original", dir)) })
					pairMust(t, os.Mkdir(dir, 0700))
				case "hub becomes checkout":
					pairMust(t, os.Mkdir(filepath.Join(dir, stateDir), 0700))
				}
				return nil
			})
			if !called || err == nil {
				t.Fatalf("admitted changed pair or failed before change: %v", err)
			}
			if err := withPairs(work, hub, false, func(*pair, *pair) error { t.Fatal("new open admitted changed authority"); return nil }); err == nil {
				t.Fatal("changed authority accepted")
			}
		})
	}
}

func TestPairIdentityRejectsReplacementEvenWithSameBytes(t *testing.T) {
	for _, suffix := range []string{"", ".doct.json"} {
		file := pairFixture(t)
		var before pairIdentity
		err := withHub(file, func(p *pair) error {
			before = p.identity()
			path := file + suffix
			data, err := os.ReadFile(path)
			pairMust(t, err)
			pairMust(t, os.WriteFile(path+".new", data, 0600))
			pairMust(t, os.Rename(path+".new", path))
			return nil
		})
		if err == nil {
			t.Fatal("replacement not detected under lock")
		}
		pairMust(t, withHub(file, func(p *pair) error {
			if before == p.identity() {
				t.Fatal("old plan would authorize new file")
			}
			return nil
		}))
	}
}
