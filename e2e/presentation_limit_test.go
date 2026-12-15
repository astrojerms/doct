//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPresentationManagedPathAcceptanceLimit(t *testing.T) {
	d := sessionProject(t)
	source := "X" + strings.Repeat(" ", (16<<20)-1)
	p := launchPresentation(t, d, source, "present", "--json")
	p.next(t, p)
	p.stop(t)

	th := decode[response](t, d.ok(t, "comment", p.Path, "--quote", "X", "--body", "Double it?", "--json")).Thread
	edit := decode[proposal](t, d.ok(t, "suggest", p.Path, th.ID, "--with", "XX", "--json")).Suggestion
	store := draft{dir: filepath.Dir(p.Path)}
	name := filepath.Base(p.Path)
	before := store.contents(t, name+".doct.json")
	contains(t, d.reject(t, "accept", p.Path, edit.ID, "--json"), "byte limit")
	// The lock identifies the managed directory even from a different
	// catalog and through a relative alias of the parent directory.
	t.Run("alias", func(t *testing.T) {
		isolatePresentation(t)
		if err := os.Symlink(store.dir, filepath.Join(d.dir, "alias")); err != nil {
			t.Fatal(err)
		}
		contains(t, d.reject(t, "accept", filepath.Join("alias", name), edit.ID), "byte limit")
	})
	saved(p).checkPair(t, source, before)
	store.absentLocal(t, name+".doct.txn")
	saved(p).archive(t, d)
	d.ok(t, "cleanup", p.ReviewID)
}
