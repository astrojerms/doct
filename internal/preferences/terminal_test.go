package preferences

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTerminalIgnoresUntrustedDraftsAndLinks(t *testing.T) {
	configPath(t)
	profile, err := OpenTerminal("http://localhost:7000", "first", "review", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Revision: "revision", Thread: "target", Body: "question"}
	if err := profile.SaveDraft(&d); err != nil {
		t.Fatal(err)
	}
	name := "draft-" + d.Key
	path := filepath.Join(profile.dir, name)
	info, err := os.Lstat(path)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("private work is not private: %v, %v", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := OpenTerminal("http://localhost:7000", "second", "review", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(replacement.dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(replacement.dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
	if drafts, err := replacement.Load(nil); err != nil || len(drafts) != 0 {
		t.Fatalf("replacement instance inherited a copied record: %v, %v", drafts, err)
	}
	corrupt := bytes.Replace(data, []byte(`"thread":"target"`), []byte(`"thread":"target","thread":"other"`), 1)
	if err := os.WriteFile(path, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if drafts, err := profile.Load(nil); err != nil || len(drafts) != 0 {
		t.Fatalf("ambiguous targets accepted: %v, %v", drafts, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(replacement.dir, name), path); err != nil {
		t.Skip(err)
	}
	if drafts, err := profile.Load(nil); err != nil || len(drafts) != 0 {
		t.Fatalf("followed a draft link: %v, %v", drafts, err)
	}
}

func TestTerminalScopeFollowsParentLinksBeforeDotDot(t *testing.T) {
	configPath(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "actual", "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "actual", "sub"), filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}
	for _, path := range []string{filepath.Join(root, "same.md"), filepath.Join(root, "actual", "same.md")} {
		if err := os.WriteFile(path, []byte("same source"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	store := func(path string) *Terminal {
		s, err := OpenTerminal(path, "", "same-id", "Ada")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	alias := store(filepath.Join(root, "link") + "/../same.md")
	if err := alias.SaveDraft(&Draft{Thread: "t", Body: "personal"}); err != nil {
		t.Fatal(err)
	}
	if drafts, err := store(filepath.Join(root, "same.md")).Load(nil); err != nil || len(drafts) != 0 {
		t.Fatalf("cleaned path too early: %v, %v", drafts, err)
	}
	if drafts, err := store(filepath.Join(root, "actual", "same.md")).Load(nil); err != nil || len(drafts) != 1 || drafts[0].Body != "personal" {
		t.Fatalf("lost work on the actual file: %v, %v", drafts, err)
	}
}
