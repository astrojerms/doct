package tui

import (
	"errors"
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

// A Cell is one cursor stop. Start and End are half-open Markdown byte
// offsets. A negative Start and End == -1 mean there is no exact span.
type Cell struct {
	Text              string
	Start, End, Width int
	Style             string
}

// A generated prefix may be skipped to reach the text it introduces.
// Unlike other unmapped text (Start == -1), it consumes no source bytes.
const generatedPrefix = -2

// Rows are wrapped for display. A column indexes cells, not terminal columns.
type Rows []Row

type Row struct {
	Cells      []Cell
	origin     int    // raw row or generated code caption byte offset; -1 otherwise
	through    int    // end of the last mapped cell up to and including this row
	media      span   // navigation only: containing Markdown construct, never a selection
	drawing    bool   // this row substitutes for hidden diagram source
	panel      bool   // continue the panel background to the column edge
	tableDecor uint32 // generated cells, including prefixes, in a table row
}

// EditorOffset finds a source position for the editor, not a selection
// endpoint. Raw lines and code captions can have an origin without text.
func (rows Rows) EditorOffset(row, col int) (int, bool) {
	if row < 0 || row >= len(rows) {
		return 0, false
	}
	r := rows[row]
	if col < 0 || col >= max(1, len(r.Cells)) {
		return 0, false
	}
	// A generated marker can lead directly to the text it introduces.
	// Never skip unmapped text: a rendered row can join source lines.
	for _, ch := range r.Cells[col:] {
		if ch.Start >= 0 {
			return ch.Start, true
		}
		if ch.Start != generatedPrefix {
			break
		}
	}
	if r.origin >= 0 {
		return r.origin, true
	}
	return 0, false
}

// Range includes both cursor stops. Slice the displayed revision at the
// returned offsets to retain intervening markup, whitespace and line endings.
func (rows Rows) Range(r1, c1, r2, c2 int) (start, end int, err error) {
	if r1 > r2 || r1 == r2 && c1 > c2 {
		r1, c1, r2, c2 = r2, c2, r1, c1
	}
	if r1 < 0 || r2 >= len(rows) || c1 < 0 || c1 >= len(rows[r1].Cells) || c2 < 0 || c2 >= len(rows[r2].Cells) {
		return 0, 0, errors.New("select text at both ends of the passage")
	}
	first, last := rows[r1].Cells[c1], rows[r2].Cells[c2]
	if first.Start < 0 || last.Start < 0 {
		return 0, 0, errors.New("selection endpoint has no exact source position")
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

// Layout wraps the source without extra block spacing. Even an empty or
// entirely hidden document has a row for the cursor.
func Layout(source string, width int, raw bool) Rows {
	return layoutPage("", source, width, raw, true, nil)
}

func layoutPage(path, source string, width int, raw, compact bool, previews *pagePreviews) Rows {
	width = max(1, width)
	var rows Rows
	if raw {
		start := 0
		for line := range strings.Lines(source) {
			text := strings.TrimSuffix(strings.TrimSuffix(line, "\r\n"), "\n")
			runs := []layoutRun{{source: start, style: "plain"}}
			rows = rows.wrap(width, start, len(text), lineFormat{literal: true}, lineCells(text, runs))
			start += len(line)
		}
		if len(rows) == 0 {
			return Rows{{origin: 0}}
		}
	} else {
		rows = renderedRows(path, source, width, compact, previews)
	}
	if len(rows) == 0 {
		return Rows{{origin: -1}}
	}
	return rows
}

// A run starts at byte 'at' of a visible line and extends to the next run.
// Only a mapped run is byte-for-byte identical to the document at 'source'.
type layoutRun struct {
	at, source   int
	style        string
	transformEnd int // nonzero only in inert comparison rows
}

// Segment the whole visible line, not individual style spans. Hidden syntax
// can land inside a grapheme; no part of that stop is then an exact endpoint.
// Tabs are measured later, when their final screen column is known.
func lineCells(text string, runs []layoutRun) iter.Seq2[int, Cell] {
	return func(yield func(int, Cell) bool) {
		for g := graphemes.FromString(text); g.Next(); {
			at, end, cluster := g.Start(), g.End(), g.Value()
			for len(runs) > 1 && runs[1].at <= at {
				runs = runs[1:]
			}
			cell := Cell{Text: cluster, Style: runs[0].style, Start: -1, End: -1}
			if len(runs) == 1 || end <= runs[1].at {
				if runs[0].transformEnd > 0 {
					// Never divide a transform between cells or map only
					// part of a grapheme. The comparison checks coverage.
					if at == runs[0].at && (end == len(text) || len(runs) > 1 && end == runs[1].at) {
						cell.Start, cell.End = runs[0].source, runs[0].transformEnd
					}
				} else if runs[0].source >= 0 {
					cell.Start = runs[0].source + at - runs[0].at
					cell.End = cell.Start + len(cluster)
				} else if runs[0].source == generatedPrefix {
					cell.Start = generatedPrefix
				}
			}
			if cluster != "\t" {
				// Width is independent of cursor boundaries: uniseg can
				// count multiple glyphs for one Indic conjunct (GB9c).
				if Safe(cluster) == cluster {
					cell.Width = uniseg.StringWidth(cluster)
				}
				if cell.Width == 0 {
					cell = replacement(cell.Style)
				}
			}
			if !yield(at, cell) {
				return
			}
		}
	}
}

func replacement(style string) Cell {
	return Cell{Text: "\ufffd", Width: 1, Style: style, Start: -1, End: -1}
}

func (rows Rows) add(cells []Cell, origin int) Rows {
	row := Row{Cells: cells, origin: origin}
	if len(rows) > 0 {
		row.through = rows[len(rows)-1].through
	}
	for i := len(cells) - 1; i >= 0; i-- {
		if cells[i].Start >= 0 {
			row.through = cells[i].End
			break
		}
	}
	return append(rows, row)
}

// Generated labels use only single-column characters.
func marker(text string) Cell {
	return Cell{Text: text, Width: utf8.RuneCountInString(text), Style: "marker", Start: generatedPrefix, End: -1}
}

func appendMarkers(dst []Cell, text string) []Cell {
	for text != "" {
		_, n := utf8.DecodeRuneInString(text)
		dst = append(dst, marker(text[:n]))
		text = text[n:]
	}
	return dst
}

type lineFormat struct {
	first, next string // equal-width label and hanging indent
	literal     bool   // raw source and preformatted blocks
}

func (c *Cell) expandTab(column, room int) {
	c.Width = min(4-column%4, room)
	c.Text = "    "[:c.Width]
}

func wordSpace(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	switch r {
	case '\u00a0', '\u2007', '\u202f': // non-breaking spaces
		return false
	}
	return unicode.IsSpace(r)
}

// Keep the most recent break in the row being filled. On overflow carry
// only the unfinished word to the next row, never re-scanning a long token.
// The separator itself stays a mapped cursor stop, including at a wrap.
func (rows Rows) wrap(width, origin, size int, format lineFormat, cells iter.Seq2[int, Cell]) Rows {
	inset := utf8.RuneCountInString(format.first)
	line := appendMarkers(make([]Cell, 0, min(width, size+inset)), format.first)
	start, column := origin, inset
	cut, after := 0, 0
	for at, ch := range cells {
		if ch.Width > width {
			ch = replacement(ch.Style)
		}
		if column == width || column+ch.Width > width {
			if len(line) > inset {
				n, carry := len(line), 0
				if cut > 0 && inset+column-after+ch.Width <= width {
					n, carry = cut, column-after
				}
				rows = rows.add(line[:n:n], start)
				tail := line[n:]
				line = appendMarkers(make([]Cell, 0, min(width, size-at+len(tail)+inset)), format.next)
				line = append(line, tail...)
				column, cut = inset+carry, 0
				if origin >= 0 { // raw rows never carry a word
					start = origin + at
				}
			}
			// Sacrifice the indent, not an unusually wide grapheme.
			if column+ch.Width > width {
				line, column = line[:0], 0
				inset = 0
				format.next = ""
			}
		}
		space := !format.literal && wordSpace(ch.Text)
		if ch.Text == "\t" {
			ch.expandTab(column-inset, width-column)
		}
		line = append(line, ch)
		column += ch.Width
		if space {
			cut, after = len(line), column
		}
	}
	return rows.add(line, start)
}
