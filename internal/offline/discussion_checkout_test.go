//go:build darwin || linux

package offline

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscussionCheckoutEmptySuggestions(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	checkoutMust(t, err)
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	hub := filepath.Join(root, "plan.md")
	planWrite(t, hub, discussionMarkdown)
	compact := discussionBytes(t, discussionFixture(t))
	hubData := bytes.Replace(compact, []byte(`"messages":`), []byte(`"suggestions":[],"messages":`), 1)
	planWrite(t, hub+".doct.json", string(hubData))
	r, err := Checkout(hub, filepath.Join(root, "away"))
	checkoutMust(t, err)
	work := r.Work
	preview := wantPreview(t, work, hub, "unchanged", "none")
	if len(preview.Changes) != 0 {
		t.Fatalf("phantom changes after checkout: %+v", preview.Changes)
	}

	// A real publication must also preserve both sidecars, including a
	// compact working file which isn't byte-identical to the canonical base.
	planWrite(t, work+".doct.json", string(compact))
	workInfo, err := os.Stat(work + ".doct.json")
	checkoutMust(t, err)
	hubInfo, err := os.Stat(hub + ".doct.json")
	checkoutMust(t, err)
	planWrite(t, work, discussionMarkdown+"Next step.\n")
	p := wantPreview(t, work, hub, "ready", "none")
	_, err = Apply(work, hub, p.Plan, nil)
	checkoutMust(t, err)
	clean := wantPreview(t, work, hub, "unchanged", "none")
	applied, err := Apply(work, hub, clean.Plan, nil)
	checkoutMust(t, err)
	if applied.State != "unchanged" || wantPreview(t, work, hub, "unchanged", "none").Plan != clean.Plan {
		t.Fatal("reconnecting changed the agreed pair")
	}
	for _, side := range []struct {
		path   string
		before os.FileInfo
		data   []byte
	}{{work, workInfo, compact}, {hub, hubInfo, hubData}} {
		path := side.path + ".doct.json"
		after, err := os.Stat(path)
		checkoutMust(t, err)
		if !os.SameFile(side.before, after) || !bytes.Equal(checkoutRead(t, path), side.data) {
			t.Fatalf("rewrote matching discussion %s", path)
		}
	}
}
