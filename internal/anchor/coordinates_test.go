package anchor

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// Hand-labeled renderer output, not Markdown parsing. Each span is one
// grapheme, one line ending, or a run of syntax omitted from the view.
type renderSpan struct {
	source, text string
	cells        int
}

type screenPoint struct{ row, column int }

func TestRenderedSelections(t *testing.T) {
	accents := []renderSpan{
		{"é", "é", 1}, {"e\u0301", "e\u0301", 1},
		{"👩‍💻", "👩‍💻", 2}, {"界", "界", 2},
	}
	tabs := []renderSpan{
		{"a", "a", 1}, {"\t", "\t", 3}, {"b", "b", 1}, {"\n", "\n", 0},
		{"界", "界", 2}, {"\t", "\t", 2}, {"x", "x", 1},
	}
	markup := []renderSpan{
		{"A", "A", 1}, {" ", " ", 1}, {"*", "", 0}, {"o", "o", 1}, {"k", "k", 1}, {"*", "", 0},
		{"\r\n", "\n", 0}, {"[", "", 0}, {"g", "g", 1}, {"o", "o", 1}, {"](u)", "", 0},
		{" ", " ", 1}, {"\\", "", 0}, {"!", "!", 1}, {" ", " ", 1}, {"Z", "Z", 1},
	}

	// Independent expectations: half-open source byte, flattened UTF-16
	// and (row, cell) ranges, plus both exact substrings.
	for _, tc := range []struct {
		name             string
		spans            []renderSpan
		start, end       int
		first, last      int
		from, to         screenPoint
		quote, highlight string
	}{
		{"composed", accents, 0, 2, 0, 1, screenPoint{0, 0}, screenPoint{0, 1}, "é", "é"},
		{"decomposed", accents, 2, 5, 1, 3, screenPoint{0, 1}, screenPoint{0, 2}, "e\u0301", "e\u0301"},
		{"joined emoji", accents, 5, 16, 3, 8, screenPoint{0, 2}, screenPoint{0, 4}, "👩‍💻", "👩‍💻"},
		{"wide", accents, 16, 19, 8, 9, screenPoint{0, 4}, screenPoint{0, 6}, "界", "界"},
		{"tabs across LF", tabs, 1, 8, 1, 6, screenPoint{0, 1}, screenPoint{1, 4}, "\tb\n界\t", "\tb\n界\t"},
		{"across markup", markup, 1, 19, 1, 10, screenPoint{0, 1}, screenPoint{1, 5}, " *ok*\r\n[go](u) \\! ", " ok\ngo ! "},
		{"inside emphasis to inside link", markup, 4, 10, 3, 6, screenPoint{0, 3}, screenPoint{1, 1}, "k*\r\n[g", "k\ng"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, text, points := renderExample(tc.spans)
			check := func(offset, units int, cell screenPoint) int {
				t.Helper()
				p, n := lookupPoint(points, func(p renderPoint) int { return p.source }, offset)
				if n != 1 || p.units != units || p.cell != cell {
					t.Fatalf("byte %d: got %d matches, point %+v; want UTF-16 %d, cell %v", offset, n, p, units, cell)
				}
				if back, n := lookupPoint(points, func(p renderPoint) int { return p.units }, units); n != 1 || back != p {
					t.Fatalf("UTF-16 %d: got %d matches, point %+v; want %+v", units, n, back, p)
				}
				if back, n := lookupPoint(points, func(p renderPoint) screenPoint { return p.cell }, cell); n != 1 || back != p {
					t.Fatalf("cell %v: got %d matches, point %+v; want %+v", cell, n, back, p)
				}
				return p.visible
			}
			start := check(tc.start, tc.first, tc.from)
			end := check(tc.end, tc.last, tc.to)
			if quote, highlight := source[tc.start:tc.end], text[start:end]; quote != tc.quote || highlight != tc.highlight {
				t.Fatalf("got %q highlighted as %q; want %q highlighted as %q", quote, highlight, tc.quote, tc.highlight)
			}
		})
	}

	// Multiple candidates at either endpoint make the selection ambiguous.
	for _, tc := range []struct {
		name  string
		units int
		cell  screenPoint
		bytes [2]int
	}{
		{"opening emphasis", 2, screenPoint{0, 2}, [2]int{2, 3}},
		{"closing emphasis", 4, screenPoint{0, 4}, [2]int{5, 6}},
		{"opening link", 5, screenPoint{1, 0}, [2]int{8, 9}},
		{"link destination", 7, screenPoint{1, 2}, [2]int{11, 15}},
		{"escape", 8, screenPoint{1, 3}, [2]int{16, 17}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, points := renderExample(markup)
			for _, offset := range tc.bytes {
				p, n := lookupPoint(points, func(p renderPoint) int { return p.source }, offset)
				if n != 1 || p.units != tc.units || p.cell != tc.cell {
					t.Fatalf("byte %d: got %+v (%d matches), want UTF-16 %d, cell %v", offset, p, n, tc.units, tc.cell)
				}
			}
			_, dom := lookupPoint(points, func(p renderPoint) int { return p.units }, tc.units)
			_, terminal := lookupPoint(points, func(p renderPoint) screenPoint { return p.cell }, tc.cell)
			if dom != 2 || terminal != 2 {
				t.Fatalf("want two candidates, got DOM %d, terminal %d", dom, terminal)
			}
		})
	}

	// No boundary at all: never round a partial unit to a neighbor.
	for _, tc := range []struct {
		name  string
		spans []renderSpan
		bytes []int
		units []int
		cells []screenPoint
	}{
		{"inside UTF-8", accents, []int{1}, nil, nil},
		{"before combining accent", accents, []int{3}, []int{2}, nil},
		{"inside surrogate pairs", accents, nil, []int{4, 7}, nil},
		{"inside joined emoji", accents, []int{9, 12}, []int{5, 6}, []screenPoint{{0, 3}}},
		{"inside wide glyph", accents, nil, nil, []screenPoint{{0, 5}}},
		{"inside tabs", tabs, nil, nil, []screenPoint{{0, 2}, {0, 3}, {1, 3}}},
		{"inside CRLF", markup, []int{7}, nil, nil},
		{"inside hidden syntax", markup, []int{12, 13, 14}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, points := renderExample(tc.spans)
			for _, p := range points {
				if slices.Contains(tc.bytes, p.source) || slices.Contains(tc.units, p.units) || slices.Contains(tc.cells, p.cell) {
					t.Errorf("unexpected boundary %+v", p)
				}
			}
		})
	}
}

type renderPoint struct {
	source, visible int // UTF-8 byte offsets in original and highlighted text
	units           int // UTF-16 code units in highlighted text
	cell            screenPoint
}

func renderExample(spans []renderSpan) (string, string, []renderPoint) {
	var source, text strings.Builder
	var p renderPoint
	points := make([]renderPoint, 1, len(spans)+1) // include origin
	for _, span := range spans {
		source.WriteString(span.source)
		text.WriteString(span.text)
		p.source, p.visible = source.Len(), text.Len()
		for _, r := range span.text {
			p.units += utf16.RuneLen(r)
		}
		if span.text == "\n" {
			p.cell = screenPoint{row: p.cell.row + 1}
		} else {
			p.cell.column += span.cells
		}
		points = append(points, p)
	}
	return source.String(), text.String(), points
}

// Return a usable point only if exactly one boundary matches.
func lookupPoint[T comparable](points []renderPoint, key func(renderPoint) T, target T) (renderPoint, int) {
	var match renderPoint
	count := 0
	for _, p := range points {
		if key(p) == target {
			match = p
			count++
		}
	}
	if count != 1 {
		return renderPoint{}, count
	}
	return match, count
}
