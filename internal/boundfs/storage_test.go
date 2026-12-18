//go:build darwin || linux

package boundfs

import (
	"path/filepath"
	"testing"
)

// A copied or alternate config tree's doct storage is refused by name, not
// only the current user's configuration directory.
func TestOutsideStorageRefusesNamedDoctTrees(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	for _, tree := range []string{"sessions", "revisions", "rounds", "Rounds", "ROUNDS", "passes", "Passes"} {
		path := filepath.Join(root, "old", "doct", tree, "key", "plan.md")
		if OutsideStorage(path) == nil {
			t.Errorf("accepted private storage path %s", path)
		}
	}
	for _, path := range []string{
		filepath.Join(root, "project", "rounds", "plan.md"),
		filepath.Join(root, "project", "doct", "roundsx", "plan.md"),
		filepath.Join(root, "project", "passes", "plan.md"),
	} {
		if err := OutsideStorage(path); err != nil {
			t.Errorf("refused ordinary path %s: %v", path, err)
		}
	}
}
