//go:build darwin || linux

package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/skills"
	"golang.org/x/sys/unix"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func temp(t *testing.T) string {
	t.Helper()
	// macOS can put TempDir under the /var symlink.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir
}

func expect(t *testing.T, action, dir, target, status string, changed bool) {
	t.Helper()
	got, err := Run(action, dir)
	must(t, err)
	want := Result{Path: target + "/doct/SKILL.md", Status: status, Changed: changed}
	if got != want {
		t.Fatalf("%s: got %+v, want %+v", action, got, want)
	}
}

func contents(t *testing.T, name string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(name)
	must(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("unexpected contents of %s", name)
	}
}

func TestSkillLifecycle(t *testing.T) {
	home := temp(t)
	t.Setenv("HOME", home)
	dir := home + "/.agents/skills"
	expect(t, "status", "", dir, "absent", false)
	expect(t, "uninstall", "", dir, "absent", false)
	if _, err := os.Lstat(home + "/.agents"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected skills tree before install: %v", err)
	}
	expect(t, "install", "", dir, "current", true)
	for name, mode := range map[string]fs.FileMode{
		home + "/.agents": 0700, dir: 0700, dir + "/doct": 0700,
		dir + "/doct/SKILL.md": 0600, dir + "/doct/.doct-install": 0600,
	} {
		info, err := os.Stat(name)
		must(t, err)
		if info.Mode().Perm() != mode {
			t.Errorf("%s mode = %o, want %o", name, info.Mode().Perm(), mode)
		}
	}
	expect(t, "install", dir, dir, "current", false)
	expect(t, "uninstall", "", dir, "absent", true)
	expect(t, "uninstall", "", dir, "absent", false)
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestRefreshIntactEarlierInstallation(t *testing.T) {
	dir := temp(t)
	t.Setenv("HOME", "")
	t.Chdir(dir)
	expect(t, "install", ".", dir, "current", true)
	must(t, os.Mkdir(".doct-other", 0700))
	must(t, os.WriteFile(".doct-other/notes", []byte("keep"), 0600))
	previous := []byte("previous instructions\n")
	proof := fmt.Appendf(nil, "doct skill v1 sha256:%x\n", sha256.Sum256(previous))
	must(t, os.WriteFile("doct/SKILL.md", previous, 0600))
	must(t, os.WriteFile("doct/.doct-install", proof, 0600))
	expect(t, "status", ".", dir, "outdated", false)
	contents(t, "doct/SKILL.md", previous)
	contents(t, "doct/.doct-install", proof)
	expect(t, "install", "./", dir, "current", true)
	contents(t, "doct/SKILL.md", skills.Doct)
	expect(t, "status", dir, dir, "current", false)
	expect(t, "install", ".", dir, "current", false)
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 2 || entries[0].Name() != ".doct-other" || entries[1].Name() != "doct" {
		t.Fatalf("unexpected entries after upgrade: %v", entries)
	}
	expect(t, "uninstall", ".", dir, "absent", true)
	contents(t, ".doct-other/notes", []byte("keep"))
}

func TestProtectConflicts(t *testing.T) {
	for _, tc := range []struct{ change, state string }{
		{"manual", "unmanaged"}, {"invalid", "unmanaged"}, {"oversized receipt", "unmanaged"},
		{"extra", "modified"}, {"edited", "modified"}, {"missing", "modified"},
	} {
		t.Run(tc.change, func(t *testing.T) {
			dir := temp(t)
			expect(t, "install", dir, dir, "current", true)
			file, proof := dir+"/doct/SKILL.md", dir+"/doct/.doct-install"
			switch tc.change {
			case "manual":
				must(t, os.Remove(proof))
			case "invalid":
				invalid := record(skills.Doct)
				invalid[len(prefix)] = 'Z'
				must(t, os.WriteFile(proof, invalid, 0600))
			case "oversized receipt":
				must(t, os.Truncate(proof, 1<<20))
			case "extra":
				must(t, os.WriteFile(dir+"/doct/notes", []byte("mine"), 0600))
			case "edited":
				must(t, os.WriteFile(file, []byte("mine"), 0600))
			case "missing":
				must(t, os.Remove(file))
			}
			expect(t, "status", dir, dir, tc.state, false)
			for _, action := range []string{"install", "uninstall"} {
				if _, err := Run(action, dir); err == nil {
					t.Fatalf("%s accepted %s", action, tc.change)
				}
				expect(t, "status", dir, dir, tc.state, false)
			}
			switch tc.change {
			case "extra":
				contents(t, dir+"/doct/notes", []byte("mine"))
			case "edited":
				contents(t, file, []byte("mine"))
			case "missing":
				if _, err := os.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("skill recreated: %v", err)
				}
			default:
				contents(t, file, skills.Doct)
			}
		})
	}
}

func reject(t *testing.T, dir string) {
	t.Helper()
	for _, action := range []string{"status", "install", "uninstall"} {
		if _, err := Run(action, dir); err == nil {
			t.Fatalf("%s accepted unsafe directory %q", action, dir)
		}
	}
}

func TestUnsafePaths(t *testing.T) {
	dir := temp(t)
	t.Chdir(dir)
	for _, home := range []string{"", "relative"} {
		t.Setenv("HOME", home)
		reject(t, "")
	}
	must(t, os.Symlink(dir, "link"))
	for _, target := range []string{" ", "https://example.org/skills", "link/parent", "link/../cleaned", "missing/../cleaned"} {
		reject(t, target)
	}
	entries, err := os.ReadDir(dir)
	must(t, err)
	if len(entries) != 1 || entries[0].Name() != "link" {
		t.Fatalf("unsafe target created files: %v", entries)
	}
}

func TestUnsafePackageEntries(t *testing.T) {
	for _, entry := range []string{"doct", "doct/.doct-install", "doct/SKILL.md"} {
		for _, kind := range []string{"symlink", "pipe", "hard link"} {
			if entry == "doct" && kind == "hard link" {
				continue
			}
			t.Run(entry+"/"+kind, func(t *testing.T) {
				dir := temp(t)
				expect(t, "install", dir, dir, "current", true)
				name := dir + "/" + entry
				saved := dir + "/saved"
				must(t, os.Rename(name, saved))
				switch kind {
				case "symlink":
					must(t, os.Symlink(saved, name))
				case "hard link":
					must(t, os.Link(saved, name))
				case "pipe":
					must(t, unix.Mkfifo(name, 0600))
				}
				reject(t, dir)
				must(t, os.Remove(name))
				must(t, os.Rename(saved, name))
				expect(t, "status", dir, dir, "current", false)
			})
		}
	}
}
