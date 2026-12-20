package preferences

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTerminalConcurrentDraftWriters(t *testing.T) {
	configPath(t)
	open := func() *Terminal {
		t.Helper()
		s, err := OpenTerminal("http://localhost:7000", "instance", "review", "Ada")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := open(), open()
	original := Draft{Revision: "revision", Thread: "t", Body: "Answer"}
	if err := a.SaveDraft(&original); err != nil {
		t.Fatal(err)
	}
	drafts, err := b.Load(nil)
	if err != nil || len(drafts) != 1 {
		t.Fatalf("restoring shared draft: %+v, %v", drafts, err)
	}

	original.Body += " one"
	drafts[0].Body += " two"
	done := make(chan error, 1)
	go func() { done <- a.SaveDraft(&original) }()
	if err := errors.Join(b.SaveDraft(&drafts[0]), <-done); err != nil {
		t.Fatal(err)
	}

	drafts, err = open().Load(nil)
	if err != nil || len(drafts) != 2 {
		t.Fatalf("expected two independent drafts: %+v, %v", drafts, err)
	}
	got := map[string]bool{drafts[0].Body: true, drafts[1].Body: true}
	if !got["Answer one"] || !got["Answer two"] {
		t.Fatalf("lost divergent work: %+v", drafts)
	}
}

func TestTerminalMarkDraftSendingRequiresExactCheckpoint(t *testing.T) {
	configPath(t)
	s, err := OpenTerminal("http://localhost:7000", "instance", "review", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Revision: "revision", Thread: "t", Body: "Answer"}
	if err := s.SaveDraft(&d); err != nil {
		t.Fatal(err)
	}
	queued := d
	if marked, err := s.MarkDraftSending(&d, func() bool { return false }); marked || err != nil {
		t.Fatalf("fenced marker: marked=%t, err=%v", marked, err)
	}
	drafts, err := s.Load(nil)
	if err != nil || len(drafts) != 1 || drafts[0] != queued || d != queued {
		t.Fatalf("fenced writer changed the exact checkpoint: %+v, %v", drafts, err)
	}

	if marked, err := s.MarkDraftSending(&d, func() bool { return true }); !marked || err != nil {
		t.Fatalf("claimed marker: marked=%t, err=%v", marked, err)
	}
	mustNotClaim := func() bool {
		t.Fatal("attempted to claim an outdated checkpoint")
		return false
	}
	if marked, err := s.MarkDraftSending(&queued, mustNotClaim); marked || !errors.Is(err, ErrDraftChanged) {
		t.Fatalf("stale marker: marked=%t, err=%v", marked, err)
	}
	drafts, err = s.Load(nil)
	if err != nil || len(drafts) != 1 || drafts[0] != d || d.Key != queued.Key || d.Body != "Answer" || !d.Unconfirmed {
		t.Fatalf("want the exact marker at the original key: %+v, %v", drafts, err)
	}
	if err := s.Discard(d); err != nil {
		t.Fatal(err)
	}
	if marked, err := s.MarkDraftSending(&d, mustNotClaim); marked || !errors.Is(err, ErrDraftChanged) {
		t.Fatalf("discarded marker: marked=%t, err=%v", marked, err)
	}
	drafts, err = s.Load(nil)
	if err != nil || len(drafts) != 0 {
		t.Fatalf("discarded checkpoint reappeared: %+v, %v", drafts, err)
	}
}

func TestTerminalDiscardRequiresExactCheckpoint(t *testing.T) {
	configPath(t)
	s, err := OpenTerminal("http://localhost:7000", "instance", "review", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Revision: "revision", Thread: "t", Body: "Answer"}
	if err := s.SaveDraft(&d); err != nil {
		t.Fatal(err)
	}
	preview := d
	// An editor can change its mind and return to the same text while
	// another picker is still showing the original checkpoint.
	for _, body := range []string{"Answer!", "Answer"} {
		d.Body = body
		if err := s.SaveDraft(&d); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Discard(preview); !errors.Is(err, ErrDraftChanged) {
		t.Fatalf("stale discard: %v", err)
	}
	drafts, err := s.Load(nil)
	if err != nil || len(drafts) != 1 || drafts[0].Body != "Answer" {
		t.Fatalf("lost newer checkpoint: %+v, %v", drafts, err)
	}
}

func TestTerminalReplacedLegacyDraft(t *testing.T) {
	configPath(t)
	s, err := OpenTerminal("http://localhost:7000", "instance", "review", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.checkDir(true); err != nil {
		t.Fatal(err)
	}
	// Records without a generation must remain readable. A replaced file
	// with the same key and no counter must still invalidate the preview.
	path := filepath.Join(s.dir, "draft-legacy")
	write := func(body string) {
		t.Helper()
		data := `{"key":"legacy","scope":"` + s.scope + `","thread":"t","revision":"rev","body":"` + body + `"}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("old")
	drafts, err := s.Load(nil)
	if err != nil || len(drafts) != 1 || drafts[0].Body != "old" {
		t.Fatalf("legacy draft not recovered: %+v, %v", drafts, err)
	}
	write("new")
	if err := s.Discard(drafts[0]); !errors.Is(err, ErrDraftChanged) {
		t.Fatalf("discarded replacement: %v", err)
	}
}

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
