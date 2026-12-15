package tui

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Buffer only nonempty values until all the column widths are known. The
// Markdown parser can synthesize many trailing empty cells for a short row.
type pageTable struct {
	rows   [][]tableValue
	widths []int
	column int
}

type tableValue struct {
	column int
	cells  []Cell
}

func (t *pageTable) newRow() {
	t.rows = append(t.rows, nil)
	t.column = 0
}

func (t *pageTable) value(text string, runs []layoutRun) {
	col := t.column
	t.column++
	if col == len(t.widths) {
		t.widths = append(t.widths, 1)
	}
	if text == "" {
		return
	}
	cells := make([]Cell, 0, min(len(text), 64))
	used := 0
	for _, ch := range lineCells(text, runs) {
		cells = append(cells, ch)
		if ch.Text == "\t" {
			ch.expandTab(used, 4)
		}
		used += ch.Width
	}
	t.widths[col] = max(t.widths[col], used)
	i := len(t.rows) - 1
	t.rows[i] = append(t.rows[i], tableValue{col, cells})
}

const tableDivider = " │ "

func (t *pageTable) layout(rows Rows, width int, format lineFormat) Rows {
	size := utf8.RuneCountInString(format.first) + (len(t.widths)-1)*utf8.RuneCountInString(tableDivider)
	for _, w := range t.widths {
		size += w
	}
	if size > width {
		return t.stacked(rows, width, format)
	}

	// A very long header might align thousands of short rows. Share the
	// spaces and represent each gap as one unmapped stop, not one per column.
	padding := ""
	for i, values := range t.rows {
		// Allocate for actual stops rather than the available width.
		stops := utf8.RuneCountInString(format.first)
		for _, v := range values {
			stops += len(v.cells)
		}
		if len(values) > 0 {
			stops += values[len(values)-1].column * 4 // divider and up to one pad
		}
		line := appendMarkers(make([]Cell, 0, stops), format.first)
		format.first = format.next
		column, used := 0, 0
		for _, v := range values {
			for column < v.column {
				if n := t.widths[column] - used; n > 0 {
					if n > len(padding) {
						padding = strings.Repeat(" ", slices.Max(t.widths))
					}
					line = append(line, Cell{Text: padding[:n], Width: n, Style: "marker", Start: -1, End: -1})
				}
				line = appendMarkers(line, tableDivider)
				column++
				used = 0
			}
			for _, ch := range v.cells {
				if ch.Text == "\t" {
					ch.expandTab(used, 4)
				}
				line = append(line, ch)
				used += ch.Width
			}
		}
		rows = rows.add(line, -1)
		t.rows[i] = nil
	}
	return rows
}

// Labels identify the header and original row/column even when the first
// value is empty or two headers are identical. Never repeat source text.
func (t *pageTable) stacked(rows Rows, width int, format lineFormat) Rows {
	for i, values := range t.rows {
		row := "H"
		if i != 0 {
			row = "R" + strconv.Itoa(i)
		}
		for _, v := range values {
			label := row + " C" + strconv.Itoa(v.column+1)
			f := format
			if utf8.RuneCountInString(f.first)+len(label)+2 <= width/2 {
				f.first += label + "  "
				f.next += strings.Repeat(" ", len(label)+2)
			} else {
				// A separate label buys the value the full width in tiny panes.
				runs := []layoutRun{{source: -1, style: "marker"}}
				f.literal = true
				rows = rows.wrap(width, -1, len(label), f, lineCells(label, runs))
				f = lineFormat{first: format.next, next: format.next}
			}
			rows = rows.wrap(width, -1, len(v.cells), f, slices.All(v.cells))
			format.first = format.next
		}
		t.rows[i] = nil
	}
	return rows
}
