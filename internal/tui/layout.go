package tui

import (
	"errors"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

// A Cell is one cursor stop. Start and End are half-open Markdown byte
// offsets, both -1 for decorations and text without an exact source span.
type Cell struct {
	Text              string
	Start, End, Width int
	Style             string
}

// Rows are wrapped for display. A column indexes cells, not terminal columns.
type Rows [][]Cell

// Range includes both cursor stops. Slice the displayed revision at the
// returned offsets to retain intervening markup, whitespace and line endings.
func (rows Rows) Range(r1, c1, r2, c2 int) (start, end int, err error) {
	if r1 > r2 || r1 == r2 && c1 > c2 {
		r1, c1, r2, c2 = r2, c2, r1, c1
	}
	if r1 < 0 || r2 >= len(rows) || c1 < 0 || c1 >= len(rows[r1]) || c2 < 0 || c2 >= len(rows[r2]) {
		return 0, 0, errors.New("select text at both ends of the passage")
	}
	first, last := rows[r1][c1], rows[r2][c2]
	if first.Start < 0 || last.Start < 0 {
		return 0, 0, errors.New("selection endpoint has no exact Markdown position")
	}
	return first.Start, last.End, nil
}

// Safe keeps untrusted plain text on a single terminal line. In particular,
// reject C1 controls as well as ASCII escapes and bidirectional overrides.
func Safe(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t', '\u2028', '\u2029':
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return unicode.ReplacementChar
		}
		return r
	}, s)
}

// Layout returns at least one row, even for an empty or entirely hidden file.
func Layout(source string, width int, raw bool) Rows {
	width = max(1, width)
	var rows Rows
	if raw {
		start := 0
		for line := range strings.Lines(source) {
			text := strings.TrimSuffix(strings.TrimSuffix(line, "\r\n"), "\n")
			rows = rows.addLine(width, text, []layoutRun{{source: start, style: "plain"}})
			start += len(line)
		}
	} else {
		rows = renderedRows(source, width)
	}
	if len(rows) == 0 {
		return Rows{nil}
	}
	return rows
}

// A run starts at byte 'at' of a visible line and extends to the next run.
// Only a mapped run is byte-for-byte identical to Markdown at 'source'.
type layoutRun struct {
	at, source int
	style      string
}

func (rows Rows) addLine(width int, text string, runs []layoutRun) Rows {
	row := make([]Cell, 0, min(width, len(text)))
	column, state := 0, -1
	for at := 0; at < len(text); {
		for len(runs) > 1 && runs[1].at <= at {
			runs = runs[1:]
		}
		cluster, _, size, next := uniseg.FirstGraphemeClusterInString(text[at:], state)
		state = next
		end := at + len(cluster)
		cell := Cell{Text: cluster, Width: size, Style: runs[0].style, Start: -1, End: -1}
		// Segment after joining the runs: even hidden syntax can land inside
		// a displayed grapheme. Never assign part of it to a cursor stop.
		if runs[0].source >= 0 && (len(runs) == 1 || end <= runs[1].at) {
			cell.Start = runs[0].source + at - runs[0].at
			cell.End = cell.Start + len(cluster)
		}
		if cluster != "\t" && (size == 0 || size > width || Safe(cluster) != cluster) {
			cell.Text, cell.Width, cell.Start, cell.End = "\ufffd", 1, -1, -1
		}
		if column == width || column+cell.Width > width {
			rows = append(rows, row)
			row = make([]Cell, 0, min(width, len(text)-at))
			column = 0
		}
		if cluster == "\t" {
			// Expand as a single cursor stop, stopping at the right margin.
			cell.Width = min(4-column%4, width-column)
			cell.Text = "    "[:cell.Width]
		}
		row = append(row, cell)
		column += cell.Width
		at = end
	}
	return append(rows, row)
}
