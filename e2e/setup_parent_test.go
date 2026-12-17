//go:build linux || darwin

package e2e

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestSetupPreservesReviewPaths(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := newDraft(t, "Keep this answer.")
	d.ok(t, "init", path)
	before := boundaryFiles(t, d, home)
	for _, dir := range []string{
		path + ".doct.txn/skills", "new.md.doct.json", "nested/PLAN.MD.DOCT.TXN/skills",
		"doct.workspace.json/skills", ".doct-checkout/skills", ".doct-stage/skills",
	} {
		for _, action := range []string{"install", "status", "uninstall"} {
			d.reject(t, "setup", action, "--skills-dir", dir, "--json")
		}
	}
	if !maps.Equal(before, boundaryFiles(t, d, home)) {
		t.Fatal("setup changed the review or created reserved paths")
	}
	d.ok(t, "comment", path, "--quote", "answer", "--body", "Which one?")
}

func TestSetupRejectsUnsafeParents(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := draft{dir: localProjectDir(t)}
	for _, tc := range []struct{ name, unsafe, target string }{
		{"skills", filepath.Join(d.dir, "skills"), "skills"},
		{"ancestor", filepath.Join(d.dir, "project"), "project/.agents/skills"},
		{"home", filepath.Join(home.dir, ".agents"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Mkdir(tc.unsafe, 0700); err != nil {
				t.Fatal(err)
			}
			var args []string
			if tc.target != "" {
				args = []string{"--skills-dir", tc.target}
			}
			for _, state := range []string{"absent", "installed"} {
				if err := os.Chmod(tc.unsafe, 0777); err != nil {
					t.Fatal(err)
				}
				before := boundaryFiles(t, d, home)
				for _, action := range []string{"install", "status", "uninstall"} {
					d.reject(t, append([]string{"setup", action, "--json"}, args...)...)
					if !maps.Equal(before, boundaryFiles(t, d, home)) {
						t.Fatalf("%s changed the %s installation", action, state)
					}
				}
				if err := os.Chmod(tc.unsafe, 0775); err != nil {
					t.Fatal(err)
				}
				if state == "absent" {
					d.ok(t, append([]string{"setup", "install"}, args...)...)
				}
			}
			d.ok(t, append([]string{"setup", "uninstall"}, args...)...)
		})
	}
}
