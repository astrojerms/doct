package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestDrawingMemberProjectionDoesNotSupplyTextEndpoints(t *testing.T) {
	second := strings.Replace(dispatch, "id: dispatch", "id: later", 1)
	source := dispatch + "\nBefore\n\n" + second
	m := localModel(t, source)
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	target := chooseMember(t, m, "edge", "B->C")
	enterField(t, m, "Last arrow")
	deliver(t, m, runes("]"))
	row := m.cursor.row
	if m.raw || !m.rows[row].drawing || strings.TrimSpace(m.gutter(row)) == "" || len(m.highlights.merged) != 0 {
		t.Fatalf("expected only a margin mark for the typed edge: %s", m.View())
	}
	for r, line := range m.rows {
		if !line.drawing {
			continue
		}
		for c := range line.Cells {
			if _, _, err := m.rows.Range(r, c, r, c); err == nil {
				t.Fatalf("accepted generated endpoint %d:%d", r, c)
			}
		}
		if r != row && strings.TrimSpace(m.gutter(r)) != "" {
			t.Fatalf("marked another drawing row %d", r)
		}
	}
	deliver(t, m, runes("t"))
	if !m.raw || cell(m.rows, m.cursor).Start != strings.Index(source, "A[Run]") || m.current().Target != target {
		t.Fatalf("did not reveal the active edge statement: %s", m.View())
	}
	deliver(t, m, runes("tGt"))
	if !m.raw || cell(m.rows, m.cursor).Start != strings.LastIndex(source, "```mermaid") || m.current().Target != target {
		t.Fatalf("active discussion stole another drawing's cursor: %s", m.View())
	}
}

func TestLayoutBoundsLazyContinuationMarkers(t *testing.T) {
	for _, prefix := range []string{strings.Repeat(">", 64) + " ", strings.Repeat("- ", 24), strings.Repeat("> ", 8) + "999999999. "} {
		for _, width := range []int{1, 2, 3, 8, 80} {
			text := "a\nb\nc"
			if width >= 2 {
				text = "界\nb\nc"
			}
			rows := Layout(prefix+text, width, false)
			if len(rows) != 3 {
				t.Fatalf("width %d, %q: markers pushed text onto extra rows: %d", width, prefix, len(rows))
			}
			start := len(prefix)
			for i, want := range strings.Split(text, "\n") {
				line := layoutText(rows[i])
				if !strings.HasSuffix(line, want) || uniseg.StringWidth(line) > min(width, 14) {
					t.Fatalf("width %d, %q: excessive or missing content on row %d: %q", width, prefix, i, line)
				}
				last := len(rows[i].Cells) - 1
				a, b, err := rows.Range(i, last, i, last)
				if err != nil || a != start || b != start+len(want) {
					t.Fatalf("width %d, %q: %q mapped to [%d,%d), want %d: %v", width, prefix, want, a, b, start, err)
				}
				start += len(want) + 1
			}
		}
	}
}

func TestPassiveHTMLProjectionKeepsInlineSourceRanges(t *testing.T) {
	const quote = "Café <em>plan</em>."
	const source = "<div># Literal **stars**</div><p>" + quote + "</p><p>" + quote + "</p>" +
		"<table><tr><td>Outer<table><tr><td>Inner</td></tr></table></td></tr></table>"
	path := filepath.Join(t.TempDir(), "plan.HTM")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), path, "Ada")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	deliver(t, m, connectionMsg{true})
	text := previewText(m.rows)
	if m.raw || !strings.Contains(text, "# Literal **stars**\n") || strings.Count(text, "Café plan.\n") != 2 ||
		!strings.Contains(text, "Outer\nInner\n") || strings.Contains(text, "<em>") {
		t.Fatalf("not a passive HTML layout: %q", text)
	}

	start := strings.LastIndex(source, quote)
	p, pok := m.atByte(start)
	q, qok := m.atByte(start + len(quote) - 1)
	a, b, err := m.rows.Range(p.row, p.col, q.row, q.col)
	if !pok || !qok || err != nil || a != start || b != start+len(quote) {
		t.Fatalf("second rendered occurrence mapped to [%d,%d): %v", a, b, err)
	}
	m.showRange(a, b)
	if !m.raw || cell(m.rows, m.cursor).Start != start || !m.visibleSource(m.cursor, a, b) {
		t.Fatalf("exact range did not fall back to raw HTML at its reviewed occurrence: %q", m.View())
	}
}

func TestEditorOffsetWithoutSelectableCell(t *testing.T) {
	m := localModel(t, "first\r\n\r\nthird")
	deliver(t, m, runes("tj"))
	for _, width := range []int{80, 2, 1} {
		deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 12})
		p := m.cursor
		if offset, ok := m.rows.EditorOffset(p.row, p.col); !ok || offset != len("first\r\n") {
			t.Fatalf("width %d: lost empty line, offset %d, ok %t", width, offset, ok)
		}
		if _, _, err := m.rows.Range(p.row, p.col, p.row, p.col); err == nil {
			t.Fatal("empty line became selectable")
		}
	}
	if offset, ok := Layout("a\n界", 1, true).EditorOffset(1, 0); !ok || offset != 2 {
		t.Fatalf("clipped raw line: offset %d, ok %t", offset, ok)
	}
	if _, ok := Layout("Intro\n\n&copy;\n\nEnd", 80, false).EditorOffset(1, 0); ok {
		t.Fatal("guessed an offset for an unmapped rendered row")
	}
	if offset, ok := Layout("Intro\n\n- item", 80, false).EditorOffset(1, 0); !ok || offset != len("Intro\n\n- ") {
		t.Fatalf("list marker did not use the item line: offset %d, ok %t", offset, ok)
	}
}

func TestEditorOnMultilineRenderedRow(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	m := localModel(t, "`a\nb` &copy;")
	deliver(t, m, runes("$"))
	if cell(m.rows, m.cursor).Text != "©" {
		t.Fatalf("expected cursor on entity, got %v", m.cursor)
	}
	if cmd := m.keys(runes("e")); cmd != nil || !strings.Contains(m.View(), "raw Markdown") {
		t.Fatalf("guessed a source line for an unmapped entity:\n%s", m.View())
	}
	deliver(t, m, runes("hh"))
	if line, ok := m.editorLine(); !ok || line != 2 {
		t.Fatalf("mapped inline code: line %d, ok=%v", line, ok)
	}
}

func TestPartialGraphemeThreadsStayReadableWithoutProjection(t *testing.T) {
	const joined = "\U0001f469\u200d\U0001f4bb"
	const last = "\U0001f4bb"
	m := localModel(t, "A"+joined+"B!")
	// These adjacent source quotes together cover A and the full grapheme.
	// Neither is a valid terminal highlight, even for the whole A cell.
	for _, quote := range []string{"A" + strings.TrimSuffix(joined, last), last, "B"} {
		if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Kai", Quote: quote}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, m, connectionMsg{true})
	for range 2 {
		deliver(t, m, runes("$"))
		end := m.cursor
		for _, quote := range []string{last, "A" + strings.TrimSuffix(joined, last)} {
			key := "]"
			if quote != last {
				key = "["
			}
			deliver(t, m, runes(key))
			doc := m.documentLine(0)
			view := m.View()
			if m.cursor != end || !strings.Contains(view, "“"+quote+"”") || !strings.Contains(view, "No exact highlight") {
				t.Fatalf("followed or hid split quote %q: %s", quote, view)
			}
			if strings.Contains(doc, activeStyle) || !strings.Contains(doc, "A"+joined+highlightStyle+"B"+reset) {
				t.Fatalf("partial or merged highlight for %q: %q", quote, doc)
			}
		}
		deliver(t, m, runes("["))
		if cell(m.rows, m.cursor).Text != "B" || strings.Contains(m.documentLine(0), highlightStyle) {
			t.Fatalf("incorrect background highlight or navigation: %s", m.View())
		}
		deliver(t, m, runes("]t"))
	}
}

func TestIndicConjunctSelectionAndProjection(t *testing.T) {
	const partial = "\u0915\u094d"
	const conjunct = partial + "\u0924" // UAX #29 GB9c
	for _, mode := range []string{"rendered", "raw"} {
		t.Run(mode, func(t *testing.T) {
			m := localModel(t, conjunct+"!")
			if mode == "raw" {
				deliver(t, m, runes("t"))
			}
			// CLI quotes can end at a rune boundary inside a cursor stop.
			if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Kai", Quote: partial}); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			deliver(t, m, runes("l"))
			if ch := cell(m.rows, m.cursor); ch.Text != "!" || ch.Start != len(conjunct) {
				t.Fatalf("one right step landed on %+v", ch)
			}
			deliver(t, m, runes("]"))
			view := m.View()
			if cell(m.rows, m.cursor).Text != "!" || strings.Contains(m.documentLine(0), activeStyle) {
				t.Fatalf("followed or highlighted a partial quote: %s", view)
			}
			if !strings.Contains(view, "“"+partial+"”") || !strings.Contains(view, "No exact highlight") {
				t.Fatalf("missing partial quote or projection warning: %s", view)
			}

			deliver(t, m, runes("hvH"))
			if th := m.current(); th == nil || th.Anchor.Start != 0 || th.Anchor.Quote != conjunct {
				t.Fatalf("wrong single-stop highlight: %+v", th)
			}
			deliver(t, m, runes("l"))
			if !strings.Contains(m.documentLine(0), activeStyle+conjunct+reset) {
				t.Fatalf("missing whole-conjunct highlight: %s", m.View())
			}
		})
	}
}

func TestThreadProjectionReflowsWithVisibleCells(t *testing.T) {
	m := localModel(t, "start\n\n*界* end")
	for _, quote := range []string{"*界*", "界"} {
		if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Kai", Quote: quote}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("["))
	if cell(m.rows, m.cursor).Text != "界" {
		t.Fatalf("did not follow whole glyph: %s", m.View())
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 1, Height: 14})
	deliver(t, m, runes("g]"))
	if m.cursor != (point{}) || m.notice == "" {
		t.Fatal("followed a clipped glyph to unrelated text")
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 14})
	deliver(t, m, runes("[]"))
	if cell(m.rows, m.cursor).Text != "界" {
		t.Fatal("did not follow visible text inside hidden markup after resizing")
	}
	deliver(t, m, runes("t[]"))
	if cell(m.rows, m.cursor).Text != "*" {
		t.Fatal("raw navigation did not include source syntax")
	}
}
