//go:build linux || darwin

package revision

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func actionFile(t *testing.T, text string) Options {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	opts := Options{Path: filepath.Join(dir, "design.md")}
	actionWrite(t, opts.Path, []byte(text))
	actionWrite(t, opts.Path+".doct.json", []byte(`{"version":1,"document_id":"doc","threads":[]}`))
	return opts
}

func actionWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func actionReplace(t *testing.T, path string, data []byte) {
	t.Helper()
	actionWrite(t, path+".new", data)
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

func actionHistory(t *testing.T, opts Options, kinds ...string) Listing {
	t.Helper()
	h, err := History(Options{Path: opts.Path})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Entries) != len(kinds) {
		t.Fatalf("history = %+v, want %v", h.Entries, kinds)
	}
	for i, kind := range kinds {
		if h.Entries[i].Kind != kind {
			t.Fatalf("entry %d = %+v, want %s", i, h.Entries[i], kind)
		}
	}
	return h
}

func actionCheckpoint(t *testing.T, opts Options) Entry {
	t.Helper()
	r, err := Checkpoint(opts)
	if err != nil {
		t.Fatal(err)
	}
	return r.Entry
}

func TestActionSelection(t *testing.T) {
	const first = "\tCafé\r\n末\x1b  "
	opts := actionFile(t, first)
	h := actionHistory(t, opts)
	if _, err := os.Stat(h.Directory); !os.IsNotExist(err) {
		t.Fatalf("empty history created storage: %v", err)
	}
	a := actionCheckpoint(t, opts)
	actionWrite(t, opts.Path, []byte("second"))
	b := actionCheckpoint(t, opts)
	actionReplace(t, opts.Path, []byte("external"))
	shown, err := Show(opts, a.ID)
	if err != nil || shown.Version.Markdown != first || shown.Version.Revision != a.Revision || shown.Revision != sourceRevision([]byte("external")) {
		t.Fatalf("selected = %+v, %v", shown, err)
	}
	c, err := Compare(opts, b.ID, a.ID)
	if err != nil || string(c.Before.Markdown) != "second" || string(c.After.Markdown) != first {
		t.Fatalf("direction = %+v, %v", c, err)
	}
	for _, invalid := range []string{"", a.ID[:len(a.ID)-1], a.Revision, "latest"} {
		if _, err := Show(opts, invalid); err == nil {
			t.Errorf("show accepted %q", invalid)
		}
		if _, err := Compare(opts, "current", invalid); err == nil {
			t.Errorf("compare accepted %q", invalid)
		}
	}
	if _, err := Restore(opts, "current", ""); err == nil {
		t.Error("accepted current as restore target")
	}
	actionHistory(t, opts, "checkpoint", "checkpoint")
}

func TestActionEditorConflict(t *testing.T) {
	opts := actionFile(t, "base")
	e, err := OpenEditor(opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Save([]byte{0xff}); err == nil {
		t.Fatal("invalid UTF-8 published")
	}
	if r, err := e.Save(e.Source()); err != nil || r.Entry.ID != "" {
		t.Fatalf("no-op = %+v, %v", r, err)
	}
	draft := []byte("draft")
	actionReplace(t, opts.Path, []byte("base"))
	if _, err := e.Save(draft); err == nil {
		t.Fatal("saved across identical replacement")
	}
	actionWrite(t, opts.Path, []byte("external"))
	c, err := e.Compare(draft)
	if err != nil || string(c.Before.Markdown) != "external" || !bytes.Equal(c.After.Markdown, draft) || string(e.Source()) != "base" {
		t.Fatalf("conflict comparison = %+v, %v", c, err)
	}
	if _, err := e.Save(draft); err == nil {
		t.Fatal("comparison reset stale base")
	}
	actionHistory(t, opts)
	if err := e.Reload(); err != nil || string(e.Source()) != "external" {
		t.Fatalf("reload: %q, %v", e.Source(), err)
	}
	if _, err := e.Save(draft); err != nil {
		t.Fatal(err)
	}
	draft[0] = 'D'
	if string(e.Source()) != "draft" {
		t.Fatal("editing the buffer changed the saved base")
	}
	if _, err := e.Save(draft); err != nil {
		t.Fatal(err)
	}
	h := actionHistory(t, opts, "before", "edit", "edit")
	for i, text := range []string{"external", "draft", "Draft"} {
		got, err := Show(opts, h.Entries[i].ID)
		if err != nil || got.Version.Markdown != text {
			t.Fatalf("version %d = %+v, %v", i, got, err)
		}
	}
	actionReplace(t, opts.Path+".doct.json", []byte(`{"version":1,"document_id":"other","threads":[]}`))
	if _, err := e.Compare(draft); err == nil {
		t.Fatal("compared across reviews")
	}
	if err := e.Reload(); err == nil || string(e.Source()) != "Draft" {
		t.Fatal("adopted another review")
	}
	if _, err := e.Save([]byte("lost")); err == nil {
		t.Fatal("saved into another review")
	}
	actionHistory(t, opts)
}
