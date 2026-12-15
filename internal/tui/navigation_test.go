package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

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
		{"hanging indent", "- " + strings.Repeat("x", 60) + " Goal", "G0", 120, 16},
		{"empty code line", "```\ncode\n\nGoal\n```", "Gk", 120, 16},
		{"table label on its own row", "Key | Description\n---|---\nx | Goal", "Gk0", 15, 9},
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
