package tui

import (
	"os"
	"strings"
	"testing"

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
