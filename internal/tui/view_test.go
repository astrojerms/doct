package tui

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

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
	deliver(t, m, runes("]"))
	if !strings.Contains(m.View(), "Threads focus") || strings.Contains(m.View(), "last words") {
		t.Fatal("expected long discussion to start above the last message")
	}
	deliver(t, m, runes("G"))
	if !strings.Contains(m.View(), "last words") || strings.Contains(m.View(), "Document focus") {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 16})
	if !strings.Contains(m.View(), "last words") || !strings.Contains(m.View(), activeStyle+"Find me") {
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
	unpadded := func() string {
		rows := strings.Split(plainView(m.View()), "\n")
		for i, row := range rows {
			rows[i] = strings.TrimRight(row, " ")
		}
		return strings.Join(rows, "\n")
	}
	if view := unpadded(); !strings.HasSuffix(view, strings.Repeat("a", 29)+"\nReply: "+conjunct+tail[:20]+"\n       x▏") {
		t.Fatalf("clipped inside a status or draft grapheme:\n%s", view)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 31, Height: 30})
	if view := unpadded(); !strings.HasSuffix(view, m.notice+"\nReply: "+conjunct+tail+"▏") {
		t.Fatalf("lost a grapheme that fits after resize:\n%s", view)
	}

	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, tea.WindowSizeMsg{Width: 30, Height: 30})
	body := strings.Repeat("b", 27) // Leave room for the two-cell body marker.
	deliver(t, m, runes("r"+body+conjunct+"!"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("]"))
	if view := unpadded(); !strings.Contains(view, "│ "+body+"\n│ "+conjunct+"!") {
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
		for _, keys := range []string{"t", "?G", "?t", "]", "gvc"} {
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

func TestDiscussionAttributionAndWithdrawal(t *testing.T) {
	m := discussion(t, "Question", "Same answer", "Same answer", "withdrawn words")
	deliver(t, m, tea.WindowSizeMsg{Width: 150, Height: 26})
	thread := m.current()
	replies := thread.Messages[1:]
	start := time.Date(2026, time.March, 4, 13, 21, 8, 0, time.FixedZone("local", 3600))
	replies[0].Author, replies[0].CreatedAt = "Jo", start
	replies[1].Author, replies[1].CreatedAt = "Kai", start.Add(time.Second)
	edit := start.Add(2 * time.Minute)
	replies[1].EditedBy, replies[1].EditedAt = "Fin\x1b[2J", &edit
	replies[2].Author = strings.Repeat("界", 45) + "Coda\u202e"
	replies[2].Deleted = true
	m.wrapDiscussion()
	view := plainView(m.View())
	for _, forbidden := range []string{m.view.DocumentID, thread.ID, replies[0].ID, replies[1].ID, "\x1b[2J", "\u202e", "withdrawn words"} {
		if strings.Contains(view, forbidden) {
			t.Fatalf("ordinary conversation exposed %q:\n%s", forbidden, view)
		}
	}
	for _, want := range []string{"open · attached", "“Passage”", "Question", "Jo · 04 Mar 12:21:08 UTC", "Same answer",
		"Kai · 04 Mar 12:21:09 UTC", "Same answer", "edited by Fin", "04 Mar 12:23:08 UTC", "Coda", "[deleted]"} {
		_, rest, ok := strings.Cut(view, want)
		if !ok {
			t.Fatalf("missing or misplaced %q:\n%s", want, m.View())
		}
		view = rest
	}
}

func TestRepeatedHeadingMarkWithoutColor(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	// Read the effective attributes on the heading letters, not the order
	// of the SGR parameters or the palette's foreground/background colors.
	type attrs struct{ bold, underline, reverse bool }
	tokens := regexp.MustCompile("\x1b\\[([0-9;]*)m|[A-Za-z]")
	heading := func(t *testing.T, m *model) []attrs {
		t.Helper()
		var row string
		for line := range strings.SplitSeq(m.View(), "\n") {
			gutter, text, ok := strings.Cut(line, "[2]")
			if ok && strings.TrimSpace(plainView(gutter)) == "" {
				row, _, _ = strings.Cut(text, " │")
				break
			}
		}
		var style attrs
		var letters strings.Builder
		var styles []attrs
		for _, token := range tokens.FindAllStringSubmatch(row, -1) {
			if token[0][0] != '\x1b' {
				letters.WriteString(token[0])
				styles = append(styles, style)
				continue
			}
			if strings.HasPrefix(token[1], "38;") || strings.HasPrefix(token[1], "48;") {
				continue // Palette colors, not attributes.
			}
			for code := range strings.SplitSeq(token[1], ";") {
				switch code {
				case "0":
					style = attrs{}
				case "1":
					style.bold = true
				case "4":
					style.underline = true
				case "7":
					style.reverse = true
				}
			}
		}
		if letters.String() != "BuildvsBuild" {
			t.Fatalf("missing marked heading: %q", row)
		}
		return styles
	}

	for _, theme := range []string{"system", "light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			m := localModel(t, "# Build vs Build")
			m.reader.Theme = theme
			deliver(t, m, tea.WindowSizeMsg{Width: 120, Height: 20})
			deliver(t, m, runes("gllllllvlH")) // Inactive mark on "vs".
			enterField(t, m, "$vhhhhcWhich build?")
			deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
			deliver(t, m, runes("]]"))
			if !m.threads || m.current().Anchor.Start != len("# Build vs ") {
				t.Fatal(m.View())
			}
			followed := heading(t, m)
			active := followed[7]
			for _, style := range followed[8:] {
				if style != active {
					t.Fatalf("cursor not hidden on second Build: %+v", followed)
				}
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
			cursor := heading(t, m)
			deliver(t, m, runes("vl"))
			selected := heading(t, m)
			if cursor[8] != active || selected[9] != active {
				t.Fatal("lost active mark beyond cursor or selection")
			}
			states := []attrs{followed[0], followed[5], active, cursor[7], selected[7], selected[8]}
			for i, style := range states {
				if style == (attrs{}) || slices.Contains(states[:i], style) {
					t.Fatalf("indistinguishable heading, inactive mark, active mark, cursor, selection or selected cursor: %+v", states)
				}
			}
		})
	}
}

func TestThemeKeepsSelectionAndRestoresBackground(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	m := localModel(t, "**Exact** passage with `code` and 界.")
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 18})
	deliver(t, m, runes("v$H"))
	deliver(t, m, runes("gvll"))
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, tc := range []struct{ name, base string }{{"system", ""}, {"light", lightIndexed.base}, {"dark", darkIndexed.base}} {
		m.reader.Theme = tc.name
		screen := m.View()
		plain := plainView(screen)
		for _, want := range []string{"Document focus", "Selection", "open · attached"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%s lost %q while selecting a marked passage:\n%s", tc.name, want, screen)
			}
		}
		for _, want := range []string{selectionStyle + "Ex", selectCursor + "a", appearance(tc.name).runs[activeStyle]} {
			if !strings.Contains(screen, want) {
				t.Fatalf("%s lost %q on a styled selection over a highlight:\n%s", tc.name, want, screen)
			}
		}
		if strings.Contains(screen, "\x1b[2m") {
			t.Fatalf("faint text in %s", tc.name)
		}
		if tc.base == "" {
			if regexp.MustCompile(`\x1b\[[0-9;]*[349][0-9]`).MatchString(screen) {
				t.Fatal("system appearance overrode terminal colors")
			}
			continue
		}
		for row := range strings.SplitSeq(screen, "\n") {
			if !strings.HasPrefix(row, tc.base) || !strings.HasSuffix(row, reset) || uniseg.StringWidth(sgr.ReplaceAllString(row, "")) != m.width {
				t.Fatalf("%s left part of the row unpainted: %q", tc.name, row)
			}
			if strings.Contains(strings.ReplaceAll(strings.TrimSuffix(row, reset), reset+tc.base, ""), reset) {
				t.Fatalf("%s lost background inside row: %q", tc.name, row)
			}
		}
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
