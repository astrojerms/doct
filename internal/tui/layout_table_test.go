package tui

import (
	"os"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestQueueTableFitsReviewColumn(t *testing.T) {
	design, err := os.ReadFile("../../docs/examples/queue.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(design), "<!-- id: actions -->\n")
	if !ok {
		t.Fatal("missing operator table")
	}
	source, _, _ := strings.Cut(section, "\n\n")
	for _, width := range []int{68, 75} {
		rows := Layout(source, width, false)
		checkLayout(t, rows, source, width)
		if len(rows) != 5 {
			t.Fatalf("width %d: expected header, separator and three rows; got %d rows", width, len(rows))
		}
		if rows[0].Cells[0].Style != "th" || rows[2].Cells[0].Style == "th" {
			t.Fatal("header did not stand out from the values")
		}
		for _, ch := range rows[1].Cells {
			if ch.Start >= 0 {
				t.Fatalf("separator supplied a source endpoint: %+v", ch)
			}
		}
		for _, col := range [][]string{
			{"Next action", "Return the job to the queue", "Keep its result", "Discard its result"},
			{"Who acts?", "Scheduler", "Queue", "Queue"},
		} {
			var start int
			for i, r := range []int{0, 2, 3, 4} {
				prefix, _, found := strings.Cut(layoutText(rows[r]), col[i])
				if i == 0 {
					start = uniseg.StringWidth(prefix)
				}
				if !found || uniseg.StringWidth(prefix) != start {
					t.Fatalf("width %d: %q not aligned under %q: %q", width, col[i], col[0], layoutText(rows[r]))
				}
			}
		}
		start, end, err := rows.Range(4, len(rows[4].Cells)-1, 4, 0)
		if err != nil || source[start:end] != "Previous worker finishes | Discard its result | Queue" {
			t.Fatalf("width %d: last action [%d,%d): %v", width, start, end, err)
		}
	}
}

func TestStackedTableEditorNavigation(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	design, err := os.ReadFile("../../docs/examples/queue.md")
	if err != nil {
		t.Fatal(err)
	}
	const phrase = "Previous worker finishes"
	source := string(design)
	start := strings.Index(source, phrase)
	m := localModel(t, source)
	for _, width := range []int{28, 60} {
		deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 24})
		enterField(t, m, "/"+phrase)
		if m.raw || cell(m.rows, m.cursor).Start != start {
			t.Fatalf("width %d: missed rendered table value: %s", width, m.View())
		}
		deliver(t, m, runes("0v"))
		if m.mark != nil || cell(m.rows, m.cursor).Start >= 0 {
			t.Fatalf("width %d: expected an unselectable field label: %s", width, m.View())
		}
		deliver(t, m, runes("t"))
		if !m.raw || cell(m.rows, m.cursor).Start != start {
			t.Fatalf("width %d: label did not lead to raw value at %d: %s", width, start, m.View())
		}
		deliver(t, m, runes("t"))
	}
	m.keys(runes("0e"))
	want := "+" + strconv.Itoa(1+strings.Count(source[:start], "\n"))
	if m.editor == nil || m.editor.Args[1] != want {
		t.Fatalf("expected editor at %s, got %v (%s)", want, m.editor, m.notice)
	}
}

func TestTableEditorOffsetAcrossDecorations(t *testing.T) {
	const source = "> | Key | Value |\n> | --- | --- |\n> | a long first column | ![alt](pic.png) |\n> | second | &copy;tail |"
	for _, width := range []int{28, 80} {
		m := model{rows: Layout(source, width, false)}
		for _, value := range []string{"alt", "tail"} {
			start := strings.Index(source, value)
			p, found := m.atByte(start)
			if !found || cell(m.rows, p).Start != start || p.col == 0 {
				t.Fatalf("width %d: missing decorated %q", width, value)
			}
			// Quotation, field label or divider, and image cue may
			// lead to alt text. Never step over a decoded entity.
			cells := m.rows[p.row].Cells
			for i := p.col - 1; i >= 0 && cells[i].Start < 0; i-- {
				if _, _, err := m.rows.Range(p.row, i, p.row, p.col); err == nil {
					t.Fatalf("width %d: selected %q before %q", width, cells[i].Text, value)
				}
				offset, ok := m.rows.EditorOffset(p.row, i)
				if ok != (value == "alt") || ok && offset != start {
					t.Errorf("width %d: %q before %q led to byte %d, ok=%t", width, cells[i].Text, value, offset, ok)
				}
			}
		}
	}
}

func TestTableBlankRowsAndRepeatedWideLabels(t *testing.T) {
	const last = "👩‍💻e\u0301界 |  | **same** | previous worker finishes"
	const source = "| 値 | | 値 | Signal |\r\n|---|---|---|---|\r\n| | | | |\r\n| " + last + " |"
	for _, width := range []int{2, 8, 22, 72} {
		rows := Layout(source, width, false)
		checkLayout(t, rows, source, width)
		var lines []string
		var first, final [2]int
		var mapped strings.Builder
		for r, row := range rows {
			lines = append(lines, layoutText(row))
			for c, ch := range row.Cells {
				if ch.Start < 0 {
					continue
				}
				mapped.WriteString(ch.Text)
				if ch.Text == "👩‍💻" {
					first = [2]int{r, c}
				}
				final = [2]int{r, c}
			}
		}
		if mapped.String() != "値値Signal👩‍💻e\u0301界sameprevious worker finishes" {
			t.Fatalf("width %d: lost or duplicated text: %q", width, mapped.String())
		}
		start, end, err := rows.Range(first[0], first[1], final[0], final[1])
		if err != nil || source[start:end] != last {
			t.Fatalf("width %d: exact bytes across an empty field and emphasis [%d,%d): %v", width, start, end, err)
		}
		if width == 22 {
			text := strings.Join(lines, "\n")
			for _, cue := range []string{"Row 1\n1–4  —", "Row 2\n1 値", "3 値", "4 Signal"} {
				if !strings.Contains(text, cue) {
					t.Fatalf("missing %q from stacked table: %q", cue, text)
				}
			}
		}
	}
}
