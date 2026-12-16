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
	column, width, widest int
	cells                 []Cell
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
	v := tableValue{column: col, cells: make([]Cell, 0, min(len(text), 64))}
	for _, ch := range lineCells(text, runs) {
		v.cells = append(v.cells, ch)
		if ch.Text == "\t" {
			ch.expandTab(v.width, 4)
		}
		v.width += ch.Width
		v.widest = max(v.widest, ch.Width)
	}
	t.widths[col] = max(t.widths[col], v.width)
	i := len(t.rows) - 1
	t.rows[i] = append(t.rows[i], v)
}

const tableDivider = " │ "

func (t *pageTable) layout(rows Rows, width int, format lineFormat) Rows {
	inset := utf8.RuneCountInString(format.first)
	size := inset + (len(t.widths)-1)*utf8.RuneCountInString(tableDivider)
	for _, w := range t.widths {
		size += w
	}
	if size > width {
		return t.stacked(rows, width, format)
	}

	// Build an empty row once. Every gap (including any number of empty
	// columns) is a single stop sharing a slice of this template. Keep both
	// string and screen offsets: the separators and empty cues are Unicode.
	type offset struct{ at, x int }
	var blank, rule strings.Builder
	starts := make([]offset, len(t.widths))
	x := 0
	for col, w := range t.widths {
		if col > 0 {
			blank.WriteString(tableDivider)
			rule.WriteString("─┼─")
			x += utf8.RuneCountInString(tableDivider)
		}
		starts[col] = offset{blank.Len(), x}
		blank.WriteString("·")
		blank.WriteString(strings.Repeat(" ", w-1))
		rule.WriteString(strings.Repeat("─", w))
		x += w
	}
	for i, values := range t.rows {
		content := 0
		for _, v := range values {
			content += len(v.cells)
		}
		line := appendMarkers(make([]Cell, 0, inset+content+len(values)+1), format.first)
		format.first = format.next
		style := "rule"
		if i == 0 {
			style = "th"
		}
		var left offset
		fill := func(right offset) {
			if right.x > left.x {
				line = append(line, Cell{Text: blank.String()[left.at:right.at], Width: right.x - left.x, Style: style, Start: generatedPrefix, End: -1})
			}
		}
		for _, v := range values {
			start := starts[v.column]
			fill(start)
			line = v.appendTo(line)
			left = offset{start.at + len("·") - 1 + v.width, start.x + v.width}
		}
		// Fill the header band and all missing columns, but keep End on
		// the last character of an occupied final column in the body.
		if i == 0 || len(values) == 0 || values[len(values)-1].column < len(t.widths)-1 {
			fill(offset{blank.Len(), x})
		}
		rows = rows.add(line, -1)
		rows[len(rows)-1].tableDecor = uint32(len(line) - content)
		if i == 0 {
			edge := appendMarkers(nil, format.next)
			rows = rows.add(append(edge, Cell{Text: rule.String(), Width: x, Style: "rule", Start: -1, End: -1}), -1)
			rows[len(rows)-1].tableDecor = uint32(len(edge) + 1)
		}
		t.rows[i] = nil
	}
	return rows
}

func (v tableValue) appendTo(line []Cell) []Cell {
	used := 0
	for _, ch := range v.cells {
		if ch.Text == "\t" {
			ch.expandTab(used, 4)
		}
		line = append(line, ch)
		used += ch.Width
	}
	return line
}

// Repeat short, safe header labels without their source coordinates. Keep
// ordinals even with names: headers can be blank or identical. Bound both
// display width and bytes so a large combining cluster isn't copied per row.
func (t *pageTable) names(limit int) ([]Cell, int) {
	var names []Cell
	longest := 0
	for _, v := range t.rows[0] {
		if v.width > limit {
			continue
		}
		var name strings.Builder
		for _, ch := range v.cells {
			if ch.Text == "\t" || name.Len()+len(ch.Text) > 128 {
				name.Reset()
				break
			}
			name.WriteString(ch.Text)
		}
		if name.Len() != 0 {
			if names == nil {
				names = make([]Cell, len(t.widths))
			}
			names[v.column] = Cell{Text: name.String(), Width: v.width, Start: -1, End: -1}
			longest = max(longest, v.width)
		}
	}
	return names, longest
}

func (t *pageTable) stacked(rows Rows, width int, format lineFormat) Rows {
	room := width - utf8.RuneCountInString(format.first)
	digits := len(strconv.Itoa(len(t.widths)))
	// Leave room for the ordinal, three spaces and at least six value cells.
	names, longest := t.names(min(20, room/2, room-digits-3-6))
	for i, values := range t.rows {
		title := "Columns"
		if i != 0 {
			title = "Row " + strconv.Itoa(i)
		}
		rows = rows.tableDecoration(width, format, title, "label")
		format.first = format.next
		for col := 0; col < len(t.widths); {
			first := col
			var v tableValue
			if len(values) > 0 && values[0].column == col {
				v, values = values[0], values[1:]
				col++
			} else {
				// Compress runs of missing cells, including synthetic tails.
				col = len(t.widths)
				if len(values) > 0 {
					col = values[0].column
				}
			}
			label := marker(strconv.Itoa(first + 1))
			indent := digits + 2
			if col > first+1 {
				label = marker(label.Text + "–" + strconv.Itoa(col))
				indent = max(indent, label.Width+2)
			} else if i > 0 && names != nil {
				name := names[first]
				label.Text += " " + name.Text
				label.Width += 1 + name.Width
				indent += 1 + longest
			}
			label.Style = "th"
			rows = rows.tableField(width, format, v, label, indent)
		}
		t.rows[i] = nil
	}
	return rows
}

func (rows Rows) tableDecoration(width int, format lineFormat, text, style string) Rows {
	start := len(rows)
	rows = rows.wrap(width, -1, len(text), format, lineCells(text, []layoutRun{{source: -1, style: style}}))
	for i := start; i < len(rows); i++ {
		rows[i].tableDecor = uint32(len(rows[i].Cells))
	}
	return rows
}

func (rows Rows) tableField(width int, format lineFormat, v tableValue, label Cell, indent int) Rows {
	inset := utf8.RuneCountInString(format.first)
	if width-inset-indent < max(2, v.widest) {
		// Give even an exceptionally wide grapheme the full pane.
		rows = rows.tableDecoration(width, format, label.Text, label.Style)
		if len(v.cells) == 0 {
			return rows.tableDecoration(width, format, "—", "rule")
		}
		return rows.wrap(width, -1, len(v.cells), format, slices.All(v.cells))
	}

	// Reserve one stop after the surrounding quote/list prefix. Account
	// for its extra width up front so wrapping never needs to move text.
	format.first += " "
	format.next = format.first
	decor := uint32(inset + 1)
	if len(v.cells) == 0 {
		v.cells = []Cell{{Text: "—", Width: 1, Style: "rule", Start: -1, End: -1}}
		decor++
	}
	start := len(rows)
	rows = rows.wrap(width-indent+1, -1, len(v.cells), format, slices.All(v.cells))
	label.Text += strings.Repeat(" ", indent-label.Width)
	label.Width = indent
	for i := start; i < len(rows); i++ {
		if i == start+1 {
			label = marker(strings.Repeat(" ", indent))
		}
		rows[i].Cells[inset] = label
		rows[i].tableDecor = decor
	}
	return rows
}
