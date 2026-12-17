//go:build darwin || linux

package setup

import (
	"errors"
	"os"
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
	state, _, err := inspectManaged(root, file, proof)
	must(t, err)
	if state != "modified" {
		t.Fatalf("extra entry: got %q, want modified", state)
	}
	must(t, os.Rename(dir+"/doct", dir+"/saved"))
	must(t, os.Mkdir(dir+"/doct", 0700))
	if state, _, err := inspectManaged(root, file, proof); err == nil {
		t.Fatalf("lost binding reported as %q", state)
	}
}

func TestManualSkillNeedNotBePrivate(t *testing.T) {
	dir := temp(t)
	must(t, os.Mkdir(dir+"/doct", 0755))
	must(t, os.WriteFile(dir+"/doct/SKILL.md", skills.Doct, 0644))
	expect(t, "status", dir, dir, "unmanaged", false)
}
