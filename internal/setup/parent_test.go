//go:build darwin || linux

package setup

import (
	"errors"
	"os"
	"testing"
)

func TestSetupStickyAncestor(t *testing.T) {
	shared := temp(t)
	must(t, os.Chmod(shared, os.ModeSticky|0777))
	dir := shared + "/project/skills"
	expect(t, "install", dir, dir, "current", true)
	expect(t, "uninstall", dir, dir, "absent", true)
}

func TestSetupUnsafeManualPackage(t *testing.T) {
	dir := temp(t)
	pkg := dir + "/doct"
	data := []byte("private instructions")
	must(t, os.Mkdir(pkg, 0755))
	must(t, os.WriteFile(pkg+"/SKILL.md", data, 0644))
	must(t, os.Chmod(pkg, 0777))
	reject(t, dir)
	must(t, os.Chmod(pkg, 0755))
	expect(t, "status", dir, dir, "unmanaged", false)
	contents(t, pkg+"/SKILL.md", data)
}

func TestSetupForeignSkillsParent(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing file owners requires root")
	}
	dir := temp(t)
	expect(t, "install", dir, dir, "current", true)
	if err := os.Chown(dir, 1, -1); errors.Is(err, os.ErrPermission) {
		t.Skip("cannot change ownership on this filesystem")
	} else {
		must(t, err)
	}
	reject(t, dir)
	must(t, os.Chown(dir, 0, -1))
	expect(t, "status", dir, dir, "current", false)
}
