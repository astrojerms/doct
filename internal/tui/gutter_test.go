package tui

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestGutterFollowsIndependentOverlappingRanges(t *testing.T) {
	const source = "first passage\n\nshared passage\n\nlast passage"
	m := localModel(t, source)
	width := m.pageWidth
	for _, quote := range []string{"first passage\n\nshared passage", "shared passage\n\nlast passage"} {
		if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Ada", Quote: quote}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, m, connectionMsg{true})
	if m.pageWidth != width {
		t.Fatal("new highlights changed the reading width")
	}
	check := func(first, shared, last string) {
		t.Helper()
		for word, want := range map[string]string{"first": first, "shared": shared, "last": last} {
			p, ok := m.atByte(strings.Index(source, word))
			if !ok || strings.TrimSpace(plainView(m.gutter(p.row))) != want || m.activeMark(cell(m.rows, p).Start) != (want != "│") {
				t.Fatalf("expected %q at %s, got %q:\n%s", want, word, m.gutter(p.row), m.View())
			}
		}
		for row := -1; row < len(m.rows); row++ {
			g := plainView(m.gutter(row))
			if uniseg.StringWidth(g) != m.leftPad() || (row < 0 || len(m.rows[row].Cells) == 0) && strings.TrimSpace(g) != "" {
				t.Fatalf("unmapped row or incorrect pad: row %d gutter %q", row, g)
			}
		}
	}
	check("[1]", "›", "│")
	deliver(t, m, runes("]"))
	check("│", "[2]", "›")
	deliver(t, m, tea.WindowSizeMsg{Width: 13, Height: 14})
	check("│", "›", "›")
	deliver(t, m, runes("["))
	check("›", "›", "│")
	if cell(m.rows, m.cursor).Start != 0 {
		t.Fatal("active navigation did not return to the first mark")
	}
}

func TestTypedTargetMarksOneDrawingRow(t *testing.T) {
	m := localModel(t, "Intro\n\n"+dispatch)
	chooseMember(t, m, "node", "B")
	enterField(t, m, "Why this node?")
	deliver(t, m, runes("]"))
	header := m.cursor.row
	if !m.rows[header].drawing {
		t.Fatal("expected the typed discussion to follow its drawing")
	}
	check := func(drawing, intro string) {
		t.Helper()
		for i := range m.rows {
			want := ""
			switch i {
			case header:
				want = drawing
			case 0:
				want = intro
			}
			if got := strings.TrimSpace(plainView(m.gutter(i))); got != want {
				t.Fatalf("row %d: marker %q, want %q:\n%s", i, got, want, m.View())
			}
		}
	}
	check("[1]", "")
	deliver(t, m, runes("gvH"))
	check("│", "[2]")
	deliver(t, m, runes("["))
	check("[1]", "│")
}

func TestGutterOmitsUnprojectableAndRemovedMarks(t *testing.T) {
	m := localModel(t, "*word*\n\ne\u0301\n\nremoved\n\ndetached\n\nambiguous")
	for _, quote := range []string{"*", "e", "removed", "detached", "ambiguous"} {
		start := strings.Index(m.view.Markdown, quote)
		if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Ada", Quote: quote, Start: &start}); err != nil {
			t.Fatal(err)
		}
	}
	v, err := session.Read(t.Context(), m.target)
	if err != nil {
		t.Fatal(err)
	}
	for i := range v.Threads {
		th := &v.Threads[i]
		switch th.Anchor.Quote {
		case "removed":
			th.Unhighlighted = true
		case "detached", "ambiguous":
			th.Location.State = th.Anchor.Quote
			th.Location.Start, th.Location.End = nil, nil
		}
	}
	m.install(v)
	deliver(t, m, runes("G"))
	before := m.cursor
	for range v.Threads {
		deliver(t, m, runes("]"))
		if m.cursor != before {
			t.Fatalf("jumped to a false placement for %q", m.current().Anchor.Quote)
		}
		for row := range m.rows {
			if strings.TrimSpace(m.gutter(row)) != "" {
				t.Fatalf("false marker for %q at row %d", m.current().Anchor.Quote, row)
			}
		}
	}
	deliver(t, m, runes("t"))
	if strings.TrimSpace(plainView(m.gutter(0))) != "[1]" || !m.activeMark(0) {
		t.Fatal("raw mode did not expose the marked opening emphasis delimiter")
	}
	for i := 1; i < len(m.rows); i++ {
		if strings.TrimSpace(m.gutter(i)) != "" {
			t.Fatalf("raw mode exposed a false mark at row %d", i)
		}
	}
}
