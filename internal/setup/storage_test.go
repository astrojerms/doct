//go:build darwin || linux

package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupPrivateStorage(t *testing.T) {
	root := temp(t)
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	config, err := os.UserConfigDir()
	must(t, err)
	// The skills parent itself is outside storage, but its doct child isn't.
	reject(t, config)
	reject(t, filepath.Join(config, "doct", "skills"))
	t.Setenv("HOME", filepath.Join(root, ".doct"))
	reject(t, "")

	t.Setenv("HOME", "")
	if config, err := os.UserConfigDir(); err == nil {
		// Linux still has an explicit XDG config directory without HOME.
		reject(t, config)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(root)
	for _, dir := range []string{".doct/skills", "project/.doct-sync/skills", "old/doct/sessions/id/skills", "old/DOCT/Revisions/id/skills"} {
		reject(t, dir)
	}
	entries, err := os.ReadDir(root)
	must(t, err)
	if len(entries) != 0 {
		t.Fatalf("setup created parents in private storage: %v", entries)
	}
	dir := filepath.Join(root, "skills")
	expect(t, "install", "skills", dir, "current", true)
	expect(t, "status", dir, dir, "current", false)
	expect(t, "uninstall", dir, dir, "absent", true)
}
