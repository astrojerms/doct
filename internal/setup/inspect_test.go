//go:build darwin || linux

package setup

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/skills"
)

func TestUnsafeManagedModes(t *testing.T) {
	for _, tc := range []struct {
		entry string
		mode  os.FileMode
		older bool
	}{
		{"doct", 0777, false},
		{"doct/SKILL.md", 0666, false},
		{"doct/.doct-install", 0644, true},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			dir := temp(t)
			expect(t, "install", dir, dir, "current", true)
			file, proof := dir+"/doct/SKILL.md", dir+"/doct/.doct-install"
			data := skills.Doct
			if tc.older {
				data = []byte("earlier instructions\n")
				must(t, os.WriteFile(file, data, 0600))
				must(t, os.WriteFile(proof, record(data), 0600))
			}
			name := dir + "/" + tc.entry
			must(t, os.Chmod(name, tc.mode))
			reject(t, dir)
			info, err := os.Stat(name)
			must(t, err)
			if info.Mode().Perm() != tc.mode {
				t.Fatalf("setup changed %s permissions to %o", tc.entry, info.Mode().Perm())
			}
			contents(t, file, data)
			contents(t, proof, record(data))
		})
	}
}

func TestForeignManagedOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing file owners requires root")
	}
	for _, entry := range []string{"doct", "doct/SKILL.md", "doct/.doct-install"} {
		t.Run(entry, func(t *testing.T) {
			dir := temp(t)
			expect(t, "install", dir, dir, "current", true)
			name := dir + "/" + entry
			err := os.Chown(name, 1, -1)
			if errors.Is(err, os.ErrPermission) {
				t.Skip("cannot change ownership on this filesystem")
			}
			must(t, err)
			reject(t, dir)
			info, err := os.Stat(name)
			must(t, err)
			if boundfs.CheckOwner(info) == nil {
				t.Fatal("setup changed ownership")
			}
			contents(t, dir+"/doct/SKILL.md", skills.Doct)
			contents(t, dir+"/doct/.doct-install", record(skills.Doct))
		})
	}
}

func TestManagedInventory(t *testing.T) {
	dir := temp(t)
	expect(t, "install", dir, dir, "current", true)
	root, err := boundfs.Open(dir)
	must(t, err)
	defer root.Close()
	file, err := root.Read("doct/SKILL.md", 1<<20)
	must(t, err)
	proof, err := root.Read("doct/.doct-install", int64(recordSize))
	must(t, err)

	// A new entry is a conflict. Losing the directory binding after reading
	// both files instead means we cannot report a status at all.
	must(t, os.WriteFile(dir+"/doct/notes", []byte("mine"), 0600))
	found, err := inspectManaged(root, file, proof)
	must(t, err)
	if found.status != "modified" {
		t.Fatalf("extra entry: got %q, want modified", found.status)
	}
	must(t, os.Rename(dir+"/doct", dir+"/saved"))
	must(t, os.Mkdir(dir+"/doct", 0700))
	if found, err := inspectManaged(root, file, proof); err == nil {
		t.Fatalf("lost binding reported as %q", found.status)
	}
}

func TestEmptySkillDirectory(t *testing.T) {
	for _, mode := range []os.FileMode{0700, 0755} {
		t.Run(mode.String(), func(t *testing.T) {
			dir := temp(t)
			name := dir + "/doct"
			must(t, os.Mkdir(name, mode))
			must(t, os.Chmod(name, mode))
			before, err := os.Stat(name)
			must(t, err)
			expect(t, "status", dir, dir, "absent", false)
			expect(t, "uninstall", dir, dir, "absent", false)
			after, err := os.Stat(name)
			must(t, err)
			if !os.SameFile(before, after) || after.Mode() != before.Mode() || !after.ModTime().Equal(before.ModTime()) {
				t.Fatal("inspection or uninstall changed empty directory")
			}

			expect(t, "install", dir, dir, "current", true)
			contents(t, name+"/SKILL.md", skills.Doct)
			contents(t, name+"/.doct-install", record(skills.Doct))
			expect(t, "status", dir, dir, "current", false)
			expect(t, "install", dir, dir, "current", false)
			expect(t, "uninstall", dir, dir, "absent", true)
			entries, err := os.ReadDir(dir)
			must(t, err)
			if len(entries) != 0 {
				t.Fatalf("left package entries behind: %v", entries)
			}
		})
	}
}

func TestProtectOrphanReceipt(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("invalid"), make([]byte, recordSize+1)} {
		dir := temp(t)
		must(t, os.Mkdir(dir+"/doct", 0700))
		path := dir + "/doct/.doct-install"
		must(t, os.WriteFile(path, data, 0600))
		expect(t, "status", dir, dir, "unmanaged", false)
		for _, action := range []string{"install", "uninstall"} {
			if _, err := Run(action, dir); err == nil || !strings.Contains(err.Error(), receipt) {
				t.Fatalf("%s: expected invalid receipt diagnostic, got %v", action, err)
			}
			contents(t, path, data)
		}
	}
}

func TestProtectEmptySkillDirectory(t *testing.T) {
	dir := temp(t)
	name := dir + "/doct"
	must(t, os.Mkdir(name, 0700))
	root, err := boundfs.Open(dir)
	must(t, err)
	defer root.Close()
	release, err := root.Lock(pkg)
	must(t, err)
	defer release()
	if _, err := Run("install", dir); err == nil {
		t.Fatal("replaced a locked directory")
	}
	release()
	for _, mode := range []os.FileMode{0500, 0775, os.ModeSticky | 0777} {
		must(t, os.Chmod(name, mode))
		if _, err := Run("install", dir); err == nil {
			t.Fatalf("replaced directory with mode %v", mode)
		}
		info, err := os.Stat(name)
		must(t, err)
		if info.Mode() != os.ModeDir|mode {
			t.Fatalf("changed permissions to %v", info.Mode())
		}
	}
	must(t, os.Chmod(name, 0755))
	if os.Geteuid() == 0 {
		if err := os.Chown(name, 1, -1); !errors.Is(err, os.ErrPermission) {
			must(t, err)
			reject(t, dir)
		}
	}
}

func TestUnsafeSkillWithoutReceipt(t *testing.T) {
	dir := temp(t)
	must(t, os.Mkdir(dir+"/doct", 0755))
	must(t, os.Symlink("missing", dir+"/doct/SKILL.md"))
	reject(t, dir)
}

func TestManualSkillNeedNotBePrivate(t *testing.T) {
	dir := temp(t)
	must(t, os.Mkdir(dir+"/doct", 0755))
	must(t, os.WriteFile(dir+"/doct/SKILL.md", skills.Doct, 0644))
	expect(t, "status", dir, dir, "unmanaged", false)
}
