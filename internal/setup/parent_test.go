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
