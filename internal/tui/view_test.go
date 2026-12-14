package tui

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestWrappedSelectionSurvivesModeAndSizeChanges(t *testing.T) {
	const text = "short *start*\r\nwide 界e\u0301 and finish"
	m := localModel(t, text)
	deliver(t, m, runes("Gvgt"))
	for _, w := range []int{12, 104, 8, 73} {
		deliver(t, m, tea.WindowSizeMsg{Width: w, Height: 12})
		if m.mark == nil {
			t.Fatalf("lost selection at %d", w)
		}
	}
	deliver(t, m, runes("tH"))
	if th := m.current(); th == nil || th.Anchor.Start != 0 || th.Anchor.Quote != text {
		t.Fatalf("reflow changed source: %+v", th)
	}
	// The generated bullet is not a valid boundary.
	m = localModel(t, "- item")
	deliver(t, m, runes("v0H"))
	if m.current() != nil || m.notice == "" {
		t.Fatal("silently rounded a decoration to source")
	}
}

func TestThreadScrollingAndDetachedHighlight(t *testing.T) {
	m := localModel(t, "Find me")
	deliver(t, m, runes("v$c"+strings.Repeat("界\n", 30)+"last words"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, tea.WindowSizeMsg{Width: 44, Height: 16})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if strings.Contains(m.View(), "last words") {
		t.Fatal("expected long discussion to start above the last message")
	}
	deliver(t, m, runes("G"))
	if !strings.Contains(m.View(), "last words") || !strings.Contains(m.View(), activeStyle) {
		t.Fatal(m.View())
	}
	if err := os.WriteFile(m.target, []byte("Other text"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("]"))
	if strings.Contains(m.View(), activeStyle) || !strings.Contains(m.View(), "detached") {
		t.Fatal(m.View())
	}
}

func TestConjunctAtPaneEdges(t *testing.T) {
	const conjunct = "क्त" // One grapheme, measured as two columns.
	m := localModel(t, "Passage")
	deliver(t, m, tea.WindowSizeMsg{Width: 30, Height: 30})
	tail := strings.Repeat("x", 21)
	deliver(t, m, runes("vH"))
	deliver(t, m, runes("r"+conjunct+tail))
	m.notice = strings.Repeat("a", 29) + conjunct
	if view := m.View(); !strings.HasSuffix(view, strings.Repeat("a", 29)+"\nReply: "+tail+"▏") {
		t.Fatalf("clipped inside a status or draft grapheme:\n%s", view)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 31, Height: 30})
	if view := m.View(); !strings.HasSuffix(view, m.notice+"\nReply: "+conjunct+tail+"▏") {
		t.Fatalf("lost a grapheme that fits after resize:\n%s", view)
	}

	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, tea.WindowSizeMsg{Width: 30, Height: 30})
	body := strings.Repeat("b", 24)
	deliver(t, m, runes("r"+body+conjunct+"!"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); !strings.Contains(view, "Ada: "+body+"\n"+conjunct+"!") {
		t.Fatalf("discussion split a grapheme across rows:\n%s", view)
	}
	if rows := wrap(nil, conjunct+"!", 1); !slices.Equal(rows, []string{"…", "!"}) {
		t.Fatalf("expected one placeholder for an overwide grapheme, got %q", rows)
	}
}

func TestTerminalBoundsAndUntrustedFields(t *testing.T) {
	const controls = "\x1b]0;hostile\x07\x1b[2J\u009b\u202e"
	m := localModel(t, "Start 界\n"+controls+"tail")
	if _, err := session.LocalApply(m.target, session.Action{Op: "comment", Quote: "Start", Author: controls, Body: controls}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	m.author, m.view.Path = controls, controls
	styles := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, size := range []tea.WindowSizeMsg{{Width: 90, Height: 22}, {Width: 23, Height: 12}, {Width: 7, Height: 5}, {Width: 1, Height: 1}} {
		deliver(t, m, size)
		for _, keys := range []string{"t", "?G", "?t", "gvc"} {
			deliver(t, m, runes(keys))
			if m.draft != nil {
				deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(controls)})
			}
			m.notice = controls
			view := styles.ReplaceAllString(m.View(), "")
			if strings.ContainsAny(view, "\x1b\x07\u009b\u202e") || strings.Count(view, "\n") != size.Height-1 {
				t.Fatalf("unsafe or overflowing screen: %q", view)
			}
			for row := range strings.SplitSeq(view, "\n") {
				if uniseg.StringWidth(row) > size.Width {
					t.Fatalf("row overflows %d columns: %q", size.Width, row)
				}
			}
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	}
}

func TestEditorUsesOneLiteralAbsolutePath(t *testing.T) {
	t.Chdir(t.TempDir())
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const target = "+notes $(touch file).md"
	cmd, err := editorCommand("vi -n", target, 13)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cmd.Args, []string{"vi", "-n", "+13", dir + string(os.PathSeparator) + target}) {
		t.Fatalf("editor received %q", cmd.Args)
	}
	m := localModel(t, "Remote")
	m.target, m.remote = "https://example.org", true
	m.view.Path = "/path/from/server"
	if cmd := m.keys(runes("e")); cmd != nil || !strings.Contains(m.View(), "local only") {
		t.Fatal("server supplied a local editor target")
	}
}
