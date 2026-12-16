//go:build linux || darwin

package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func startEditor(t *testing.T, text string) (*model, revision.Options) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	opts := revision.Options{Path: filepath.Join(dir, "notes.md")}
	if err := os.WriteFile(opts.Path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := session.LocalApply(opts.Path, session.Action{Op: "init"}); err != nil {
		t.Fatal(err)
	}
	m, err := openEditor(opts)
	if err != nil {
		t.Fatal(err)
	}
	m.width, m.height = 80, 24
	return m, opts
}

func checkDisk(t *testing.T, opts revision.Options, text string, entries int) {
	t.Helper()
	b, err := os.ReadFile(opts.Path)
	if err != nil || string(b) != text {
		t.Fatalf("Markdown %q, err %v; want %q", b, err, text)
	}
	h, err := revision.History(opts)
	if err != nil || len(h.Entries) != entries {
		t.Fatalf("history %+v, err %v; want %d entries", h, err, entries)
	}
}

func screen(t *testing.T, m *model, want ...string) string {
	t.Helper()
	s := strings.NewReplacer(inverse, "", bold, "", plain, "").Replace(m.view())
	for _, part := range want {
		if !strings.Contains(s, part) {
			t.Fatalf("missing %q:\n%s", part, s)
		}
	}
	if strings.ContainsAny(s, "\x1b\a\r") || strings.Count(s, "\n") >= m.height {
		t.Fatalf("unsafe or overflowing screen: %q", s)
	}
	for line := range strings.SplitSeq(s, "\n") {
		if uniseg.StringWidth(line) > m.width {
			t.Fatalf("row exceeds %d columns: %q", m.width, line)
		}
	}
	return s
}

func TestConflictCompareKeepsBaseAndReloadRequiresVerifiedRead(t *testing.T) {
	m, opts := startEditor(t, "original")
	var d decoder
	d.feed(m, []byte("draft "))
	if err := os.WriteFile(opts.Path, []byte("newer"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		d.feed(m, []byte("\x13"))
		screen(t, m, "conflict", "Unsaved", "Ctrl+D", "Ctrl+R")
		d.feed(m, []byte("\x04"))
		screen(t, m, "Disk vs draft", "- newer", "+ draft original")
		d.feed(m, []byte("\x13\x12\x11"))
		screen(t, m, "Disk vs draft")
		m.handle(key{kind: tea.KeyEsc})
		screen(t, m, "draft original", "Unsaved")
		checkDisk(t, opts, "newer", 0)
	}
	d.feed(m, []byte("\x12"))
	screen(t, m, "Discard draft and reload?")
	if err := os.Rename(opts.Path, opts.Path+".away"); err != nil {
		t.Fatal(err)
	}
	d.feed(m, []byte("y"))
	screen(t, m, "Reload failed:", "draft original", "Unsaved")
	d.feed(m, []byte("\x04"))
	screen(t, m, "Compare failed:", "draft original", "Unsaved")
	if err := os.Rename(opts.Path+".away", opts.Path); err != nil {
		t.Fatal(err)
	}
	d.feed(m, []byte("\x12"))
	screen(t, m, "Discard draft and reload?")
	d.feed(m, []byte("y"))
	screen(t, m, "Reloaded", "newer", "Clean")
	d.feed(m, []byte("corrected \x13"))
	screen(t, m, "Saved", "Clean")
	d.feed(m, []byte("\x13"))
	screen(t, m, "No changes")
	checkDisk(t, opts, "corrected newer", 2)
	if !d.feed(m, []byte("\x11")) {
		t.Fatal("clean quit requested a discard")
	}
}

func TestFragmentedPasteIsTextAndCannotConfirm(t *testing.T) {
	m, opts := startEditor(t, "title\r\nend")
	var d decoder
	text := "\x13\x11y\x12\x04\x1b[2J\n界�"
	// An interrupted CSI and a delayed Esc must not swallow the opener.
	d.feed(m, []byte("\x1b[1;\x1b"))
	if d.loneEsc() {
		d.escape(m)
	}
	data := []byte(pasteStart[1:] + text + pasteEnd)
	for i := range data {
		if d.feed(m, data[i:i+1]) {
			t.Fatal("paste quit")
		}
		if d.loneEsc() {
			d.escape(m)
		}
	}
	screen(t, m, "Unsaved", "界�title")
	want := strings.ReplaceAll(text, "\n", "\r\n") + "title\r\nend"
	if got := string(m.draft.bytes()); got != want {
		t.Fatalf("draft %q; want %q", got, want)
	}
	for _, command := range []string{"\x11", "\x12"} {
		if d.feed(m, []byte(command+"y")) || d.feed(m, []byte(pasteStart+"y"+pasteEnd)) {
			t.Fatal("queued or pasted discard")
		}
		screen(t, m, "Discard draft")
		d.feed(m, []byte("n"))
		screen(t, m, "Draft kept", "Unsaved")
	}
	checkDisk(t, opts, "title\r\nend", 0)
	d.feed(m, []byte("\x03"))
	screen(t, m, "Discard draft and quit?")
	if !d.feed(m, []byte("y")) {
		t.Fatal("explicit discard did not quit")
	}
	checkDisk(t, opts, "title\r\nend", 0)
}

func TestResizeAndPageThroughLongChange(t *testing.T) {
	m, opts := startEditor(t, "first\nlast")
	var d decoder
	d.feed(m, []byte("\x1b[B\x1b[F\x7f\x1b[H\x1b[3~\x1b[F\r"))
	long := strings.Repeat("界e\u0301", 400) + "TAIL"
	d.feed(m, []byte(long))
	m.width, m.height = 32, 7
	screen(t, m, "TAIL", "Unsaved", "private history")
	d.feed(m, []byte("\x04"))
	screen(t, m, "Disk vs draft", "Before")
	d.feed(m, []byte("\x1b[6~"))
	m.width = 41
	screen(t, m, "Disk vs draft")
	d.feed(m, []byte("\x1b[F"))
	for i := 0; !strings.Contains(screen(t, m), "TAIL"); i++ {
		if i > 10 {
			t.Fatal("end of changed statement unreachable")
		}
		d.feed(m, []byte("\x1b[A"))
	}
	m.width, m.height = 19, 5
	d.feed(m, []byte("\x13"))
	screen(t, m, "Resize")
	m.width, m.height = 80, 12
	d.feed(m, []byte("\x1b[H"))
	screen(t, m, "Before", "After")
	d.feed(m, []byte("\x1b"))
	d.escape(m)
	screen(t, m, "TAIL", "Unsaved")
	checkDisk(t, opts, "first\nlast", 0)
	d.feed(m, []byte("\x07"))
	screen(t, m, "Keyboard help", "Enter")
	m.handle(key{kind: tea.KeyEsc})
	d.feed(m, []byte("!\x13"))
	checkDisk(t, opts, "first\nas\n"+long+"!", 2)
}
