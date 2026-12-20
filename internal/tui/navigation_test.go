package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestFollowFallbackTextThroughReflow(t *testing.T) {
	design, err := os.ReadFile("../../docs/examples/queue.md")
	if err != nil {
		t.Fatal(err)
	}
	source := string(design)
	start := strings.Index(source, "B[Check]") + len("B[")
	for _, mode := range []string{"document", "reply", "moved away"} {
		t.Run(mode, func(t *testing.T) {
			m := localModel(t, source)
			deliver(t, m, tea.WindowSizeMsg{Width: 36, Height: 24})
			if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Kai", Quote: "Check", Start: &start}); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			deliver(t, m, runes("]"))
			if m.raw || cell(m.rows, m.cursor).Start != start {
				t.Fatalf("expected the second Check in the fallback: %s", m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
			switch mode {
			case "reply":
				deliver(t, m, runes("runsent"))
			case "moved away":
				deliver(t, m, runes("g"))
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
			if mode == "moved away" {
				if m.raw || m.top != 0 {
					t.Fatalf("discussion took over unrelated reading: %s", m.View())
				}
				return
			}
			if !m.raw || cell(m.rows, m.cursor).Start != start || m.activeSpan() != (span{start, start + len("Check")}) {
				t.Fatalf("lost the followed occurrence: %s", m.View())
			}
			if mode == "reply" {
				if m.draft == nil || m.draft.Body != "unsent" || m.draft.ID != m.current().ID {
					t.Fatalf("lost the reply: %s", m.View())
				}
				return
			}
			deliver(t, m, runes("t"))
			deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
			if m.raw || !m.rows[m.cursor.row].drawing || m.activeSpan() != (span{}) {
				t.Fatalf("explicit return to drawing did not stick: %s", m.View())
			}
		})
	}
}

func TestCodeCaptionNavigation(t *testing.T) {
	const indented = "    echo done\n"
	const fenced = "```go\nreturn false\n```\n"
	const diagram = "~~~mermaid\n~~~\n"
	for _, tc := range []struct {
		name, prefix, block, label, body string
	}{
		{"leading indented", "", indented, "Code", "echo done"},
		{"leading fenced", "", fenced, "go", "return false"},
		{"quoted fenced", "> ", "```go\n> return false\n> ```\n", "go", "return false"},
		{"indented after drawing", dispatch + "\n", indented, "Code", "echo done"},
		{"fenced after drawing", dispatch + "\n", fenced, "go", "return false"},
		{"second indented", indented + "\nCafé\r\n\r\n", indented, "Code", "echo done"},
		{"second fenced", fenced + "\n", fenced, "go", "return false"},
		{"past artifact limit", strings.Repeat("~~~\n~~~\n", 1024), fenced, "go", "return false"},
		{"past diagram limit", strings.Repeat(diagram, 64), "~~~mermaid\nA --> B\n~~~\n", "preview limit", "A --> B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.prefix + tc.block
			m := localModel(t, source)
			if tc.prefix != "" {
				deliver(t, m, runes("Gk"))
			}
			row := m.cursor.row
			deliver(t, m, runes("v"))
			if m.mark != nil || !strings.Contains(layoutText(m.rows[row]), tc.label) {
				t.Fatalf("expected an unselectable %q caption: %s", tc.label, m.View())
			}
			for c := range m.rows[row].Cells {
				if _, _, err := m.rows.Range(row, c, row, c); err == nil {
					t.Fatalf("caption supplied a selection endpoint at column %d", c)
				}
			}
			if line, ok := m.editorLine(); !ok || line != 1+strings.Count(tc.prefix, "\n") {
				t.Errorf("wrong editor line: %d, ok=%t", line, ok)
			}
			deliver(t, m, runes("t"))
			if !m.raw || cell(m.rows, m.cursor).Start != len(tc.prefix) {
				t.Fatalf("caption opened byte %d, want %d", cell(m.rows, m.cursor).Start, len(tc.prefix))
			}
			deliver(t, m, runes("t"))
			if m.raw || m.cursor.row != row {
				t.Fatalf("did not return to caption row %d: %s", row, m.View())
			}
			deliver(t, m, runes("j$v"))
			if m.mark == nil || cell(m.rows, *m.mark).End != strings.LastIndex(source, tc.body)+len(tc.body) {
				t.Fatalf("lost selectable body of this block: %s", m.View())
			}
		})
	}
}

func TestLeadingCodeCaptionVisible(t *testing.T) {
	m := localModel(t, "```go\n"+strings.Repeat("return false\n", 30)+"```\n")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, keys := range []string{"", "Gg"} {
		if keys != "" {
			deliver(t, m, runes(keys))
		}
		if m.top != 0 || !strings.Contains(plainView(m.View()), "╭─ go") {
			t.Errorf("after %q: missing language badge (top %d)", keys, m.top)
		}
	}
}

func TestDrawingNavigationByConstructNotLabel(t *testing.T) {
	block := strings.ReplaceAll(dispatch, "\n", "\r\n")
	source := block + "\r\nBetween\r\n\r\n" + block
	m := localModel(t, source)
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	for _, tc := range []struct {
		key   string
		start int
	}{
		{"G", strings.LastIndex(source, "```mermaid")},
		{"g", 0},
	} {
		deliver(t, m, runes(tc.key+"v"))
		row := m.rows[m.cursor.row]
		if m.raw || !row.drawing || m.mark != nil || !strings.Contains(m.notice, "mapped text") {
			t.Fatalf("expected a drawing, not selectable text: %s", m.View())
		}
		if line, ok := m.editorLine(); !ok || line != 1+strings.Count(source[:tc.start], "\n") {
			t.Fatalf("editor at line %d, ok %t for fence at byte %d", line, ok, tc.start)
		}
		deliver(t, m, runes("t"))
		if !m.raw || cell(m.rows, m.cursor).Start != tc.start || !strings.Contains(m.View(), "%% id: dispatch") {
			t.Fatalf("did not reveal the correct fence at %d: %s", tc.start, m.View())
		}
		deliver(t, m, runes("jjjt"))
		for _, width := range []int{128, 80} {
			deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 15})
			p := m.cursor
			if m.raw || !m.rows[p.row].drawing || m.rows[p.row].media.start != tc.start ||
				cell(m.rows, p).Start >= 0 || p.row < m.top || p.row >= m.top+m.docHeight {
				t.Fatalf("lost drawing at %d: %s", tc.start, m.View())
			}
		}
	}
}

func TestFallbackSelectionSurvivesDrawingReflow(t *testing.T) {
	m := localModel(t, dispatch)
	deliver(t, m, tea.WindowSizeMsg{Width: 12, Height: 17})
	enterField(t, m, "/Run")
	deliver(t, m, runes("n"))
	start := strings.LastIndex(dispatch, "Run")
	if m.raw || cell(m.rows, m.cursor).Start != start {
		t.Fatalf("fallback did not expose selectable source: %s", m.View())
	}
	// Skip any generated indent at a soft wrap in either direction.
	for _, step := range []struct {
		key string
		at  int
	}{{"l", start + 2}, {"h", start}} {
		if step.key == "h" {
			deliver(t, m, runes("v"))
		}
		for range 12 {
			if cell(m.rows, m.cursor).Start == step.at {
				break
			}
			deliver(t, m, runes(step.key))
		}
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	if !m.raw || m.mark == nil || !m.cursor.before(*m.mark) {
		t.Fatalf("drawing hid or reversed the selection: %s", m.View())
	}
	deliver(t, m, runes("H"))
	if th := m.current(); th == nil || th.Anchor.Quote != "Run" || th.Anchor.Start != start || !th.Target.IsZero() {
		t.Fatalf("reflow changed the selected occurrence: %+v", th)
	}
}

func TestReflowOnDrawingGap(t *testing.T) {
	const fence = "```mermaid\ngraph LR\nA --> B\n```\n\n"
	drawings := strings.Repeat(fence, 6)
	for _, tc := range []struct {
		name, prefix string
	}{
		{"resize", ""},
		{"after prose", "End\n\n"},
		{"toggle", "End\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.prefix + drawings + "End"
			m := localModel(t, source)
			deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
			deliver(t, m, runes("Gkv"))
			if m.mark != nil || len(m.rows[m.cursor.row].Cells) != 0 || !m.rows[m.cursor.row-1].drawing {
				t.Fatal("expected an unselectable spacer after the last drawing")
			}
			if tc.name == "toggle" {
				deliver(t, m, runes("t"))
			} else {
				deliver(t, m, tea.WindowSizeMsg{Width: 81, Height: 24})
			}
			start := strings.LastIndex(source, "End")
			if at := cell(m.rows, m.cursor).Start; at != start {
				t.Fatalf("cursor at row %d byte %d, want final paragraph at byte %d", m.cursor.row, at, start)
			}
			// Once on the passage, a reverse selection and unsent comment
			// must remain on those exact bytes through another layout change.
			deliver(t, m, runes("$v0cdraft"))
			deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
			if m.draft == nil || m.draft.Body != "draft" || m.draft.Quote != "End" || m.draft.Start == nil ||
				*m.draft.Start != start || cell(m.rows, m.cursor).Start != start || m.mark == nil || cell(m.rows, *m.mark).End != len(source) {
				t.Fatalf("lost the selected occurrence or its draft: %s", m.View())
			}
		})
	}

	for _, tc := range []struct {
		name, suffix, keys string
	}{
		{"between drawings", "End", ""},
		{"raw blank before last drawing", "End", "tGkkkkkk"},
		{"trailing rule", "---", "Gk"},
		{"trailing raw blank", "", "tGj"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "Before\n\n" + drawings + tc.suffix
			m := localModel(t, source)
			deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
			start := strings.LastIndex(source, "```mermaid")
			if tc.keys == "" {
				// One row above the last drawing, regardless of its height.
				deliver(t, m, runes("G"))
				last := m.highlights.media[len(m.highlights.media)-1]
				deliver(t, m, runes(strings.Repeat("k", m.cursor.row-last.first+1)))
			} else {
				deliver(t, m, runes(tc.keys))
			}
			if len(m.rows[m.cursor.row].Cells) != 0 {
				t.Fatalf("expected a gap, got %q", layoutText(m.rows[m.cursor.row]))
			}
			if m.raw {
				deliver(t, m, runes("t"))
			} else {
				deliver(t, m, tea.WindowSizeMsg{Width: 81, Height: 24})
			}
			deliver(t, m, runes("v"))
			if row := m.rows[m.cursor.row]; !row.drawing || row.media.start != start || m.mark != nil {
				t.Fatalf("wanted the last drawing at byte %d, got row %d, media %+v, mark %v", start, m.cursor.row, row.media, m.mark)
			}
			deliver(t, m, runes("t"))
			if at := cell(m.rows, m.cursor).Start; !m.raw || at != start {
				t.Fatalf("opened raw byte %d, wanted final fence at %d", at, start)
			}
		})
	}
}

func TestReflowOnParagraphGap(t *testing.T) {
	const paragraph = "Same text\n\n"
	for _, change := range []string{"density", "width", "height"} {
		t.Run(change, func(t *testing.T) {
			m := localModel(t, strings.Repeat(paragraph, 100))
			resize := func(w, h int) { deliver(t, m, tea.WindowSizeMsg{Width: w, Height: h}) }
			resize(80, 24)
			// Select from paragraph 60 into the generated gap preceding 61.
			deliver(t, m, runes(strings.Repeat("j", 118)+"vj"))
			if m.mark == nil || len(m.rows[m.cursor.row].Cells) != 0 {
				t.Fatal("expected a selection ending on an empty separator")
			}
			switch change {
			case "density":
				m.command("density:compact")
			case "width":
				resize(79, 24)
			case "height":
				resize(80, 17)
			}
			pos := cell(m.rows, m.cursor).Start
			if pos < 59*len(paragraph) || pos >= 61*len(paragraph) || m.cursor.row < m.top || m.cursor.row >= m.top+m.docHeight {
				t.Errorf("lost paragraphs 60–61: cursor at byte %d, row %d, top %d", pos, m.cursor.row, m.top)
			}
			deliver(t, m, runes("H"))
			if m.current() != nil || m.mark != nil {
				t.Fatal("the navigation fallback supplied a selection endpoint")
			}
		})
	}
}

func TestReflowOnUnmappedStops(t *testing.T) {
	prefix := strings.Repeat("A paragraph that wraps in a narrow window.\n\n", 20)
	for _, tc := range []struct {
		name, block, keys string
		wide, narrow      int
	}{
		{"heading", "## Goal", "G0", 120, 16},
		// Fit the long token but force Goal onto a continuation line.
		{"hanging indent", "- " + strings.Repeat("x", 60) + " Goal", "G0", 70, 16},
		{"empty code line", "```\ncode\n\nGoal\n```", "Gk", 120, 16},
		// Fit Goal alone, not alongside the stacked column label.
		{"table label on its own row", "Key | Description\n---|---\nx | Goal", "Gk0", 4, 3},
		{"entity", "&copy;Goal", "G0", 120, 16},
		{"trailing rule", "Goal\n\n---", "G", 120, 16},
		{"trailing entity", "Goal&copy;", "G", 120, 16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := prefix + tc.block
			m := localModel(t, source)
			deliver(t, m, tea.WindowSizeMsg{Width: tc.wide, Height: 24})
			deliver(t, m, runes(tc.keys+"v"))
			if m.mark != nil || cell(m.rows, m.cursor).Start >= 0 {
				t.Fatalf("expected an unselectable stop: %v", m.cursor)
			}
			deliver(t, m, tea.WindowSizeMsg{Width: tc.narrow, Height: 24})
			goal := strings.Index(source, "Goal")
			if pos := cell(m.rows, m.cursor).Start; pos < goal || pos >= goal+len("Goal") {
				t.Errorf("cursor at byte %d, wanted the neighboring passage at %d", pos, goal)
			}
		})
	}
}

func TestReflowClipsFinalGlyph(t *testing.T) {
	prefix := strings.Repeat("Earlier paragraph\n\n", 10)
	m := localModel(t, prefix+"x界")
	deliver(t, m, runes("Ghvl"))
	deliver(t, m, tea.WindowSizeMsg{Width: 1, Height: 24})
	if pos := cell(m.rows, m.cursor).Start; pos != len(prefix) || m.mark != nil {
		t.Fatalf("expected to stay by the clipped glyph without rounding the selection: byte %d, mark %v", pos, m.mark)
	}
}
