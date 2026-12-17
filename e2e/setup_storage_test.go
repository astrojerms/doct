//go:build linux || darwin

package e2e

import (
	"maps"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSetupPreservesManagedStorage(t *testing.T) {
	home := draft{dir: isolatePresentation(t)}
	d := newDraft(t, "Keep this answer.")
	d.ok(t, "init", path)
	d.checkpoint(t)
	history := d.revisions(t)
	p := startPresentation(t, d, d.source, "present", "--title", "Scratch")
	p.stop(t)
	session := saved(p).archive(t, d)

	before := boundaryFiles(t, home)
	t.Run("different config", func(t *testing.T) {
		isolatePresentation(t)
		for _, dir := range []string{filepath.Dir(session.Path), history.Directory} {
			store := draft{dir: dir}
			for _, action := range []string{"install", "status", "uninstall"} {
				contains(t, store.reject(t, "setup", action, "--skills-dir", ".agents/skills", "--json"), "private doct storage")
			}
		}
	})
	if !maps.Equal(before, boundaryFiles(t, home)) {
		t.Fatal("setup changed private storage or left skills directories behind")
	}
	if !reflect.DeepEqual(d.revisions(t), history) {
		t.Fatal("setup changed the saved revision history")
	}
	d.ok(t, "cleanup", session.ReviewID, "--json")
	checkSessions(t, d)
}
