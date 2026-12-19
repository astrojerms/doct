package revision

import (
	"bytes"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Range is a half-open UTF-8 byte range. An empty range is an insertion point.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// InlineEdit replaces Before in the before side with After in the after side.
// Coarse marks an unaligned replacement left after the diff budget ran out.
type InlineEdit struct {
	Kind   string `json:"kind"` // added, removed, changed
	Before Range  `json:"before"`
	After  Range  `json:"after"`
	Coarse bool   `json:"coarse,omitempty"`
}

// Touched lists sections in source order. A limited side has an empty
// list, not a partial outline that might be mistaken for a complete one.
// Alignment is never evidence that a section or discussion moved.
type Touched struct {
	Before        []insight.Section `json:"before"`
	After         []insight.Section `json:"after"`
	BeforeLimited bool              `json:"before_limited,omitempty"`
	AfterLimited  bool              `json:"after_limited,omitempty"`
}

// Changes derives the unchanged hunks and the ordered inline edits from one
// bounded alignment. Applying the edits in order to before yields after.
func Changes(before, after []byte) ([]Hunk, []InlineEdit) {
	changes, coarse := lineChanges(before, after)
	if changes == nil {
		return []Hunk{}, []InlineEdit{}
	}
	return hunks(before, after, changes), inline(before, after, changes, coarse)
}

func inline(before, after []byte, changes []change, coarse bool) []InlineEdit {
	edits := make([]InlineEdit, 0, len(changes))
	for _, c := range changes {
		x, y := Range{c.a, c.a + c.n}, Range{c.b, c.b + c.m}
		if !coarse {
			x, y = narrow(before, after, x, y)
		}
		kind := "changed"
		switch {
		case x.Start == x.End:
			kind = "added"
		case y.Start == y.End:
			kind = "removed"
		}
		edits = append(edits, InlineEdit{Kind: kind, Before: x, After: y, Coarse: coarse})
	}
	return edits
}

// narrow trims common whole grapheme clusters (CRLF is one cluster) from
// both ends, so no edit splits a UTF-8 sequence, combining mark or CRLF.
func narrow(before, after []byte, x, y Range) (Range, Range) {
	a, b := before[x.Start:x.End], after[y.Start:y.End]
	prefix := 0
	ga, gb := graphemes.FromBytes(a), graphemes.FromBytes(b)
	for ga.Next() && gb.Next() && bytes.Equal(ga.Value(), gb.Value()) {
		prefix = ga.End()
	}
	sa, sb := len(a)-prefix, len(b)-prefix
	common := 0
	for common < sa && common < sb && a[len(a)-1-common] == b[len(b)-1-common] {
		common++
	}
	// Resume at the differing clusters. Advance the longer remaining tail
	// until both start on a boundary with the same number of common bytes.
	for common > 0 && (sa > common || sb > common) {
		if sa > common {
			sa = len(a) - ga.End()
			ga.Next()
		}
		if sb > common {
			sb = len(b) - gb.End()
			gb.Next()
		}
		common = min(common, sa, sb)
	}
	return Range{x.Start + prefix, x.End - common}, Range{y.Start + prefix, y.End - common}
}

// TouchedSections lists the outline sections, and the preamble, that the
// edits overlap or whose interior holds an insertion point, per side.
func TouchedSections(before, after []byte, edits []InlineEdit) Touched {
	pick := func(source []byte, side func(InlineEdit) Range) ([]insight.Section, bool) {
		touched := []insight.Section{}
		if len(edits) == 0 || len(source) == 0 {
			return touched, false
		}
		possible, limited := outlineBounds(source)
		if limited {
			return touched, true
		}
		if !possible {
			return []insight.Section{{ID: "preamble", End: len(source)}}, false
		}
		for _, s := range sections(string(source)) {
			for _, e := range edits {
				r := side(e)
				var hit bool
				if r.Start == r.End {
					hit = s.Start <= r.Start && (r.Start < s.End || r.Start == len(source) && s.End == len(source))
				} else {
					hit = s.Start < r.End && r.Start < s.End
				}
				if hit {
					touched = append(touched, s)
					break
				}
			}
		}
		return touched, false
	}
	var result Touched
	result.Before, result.BeforeLimited = pick(before, func(e InlineEdit) Range { return e.Before })
	result.After, result.AfterLimited = pick(after, func(e InlineEdit) Range { return e.After })
	return result
}

// HeadingIndex is the offsets-only outline for a rendered browser snapshot.
// A nil index means limited, an empty one means no headings.
func HeadingIndex(source string) []insight.Heading {
	possible, limited := outlineBounds([]byte(source))
	if limited {
		return nil
	}
	if !possible {
		return []insight.Heading{}
	}
	return insight.HeadingRanges(source)
}

// Bound parser input and potential section count before building the tree.
// Without an ATX marker or setext underline only the preamble can be touched.
func outlineBounds(source []byte) (possible, limited bool) {
	const maxBytes, maxLines = 256 << 10, 4096
	if bytes.IndexAny(source, "#=-") < 0 {
		return false, false
	}
	if len(source) > maxBytes {
		return true, true
	}
	lines := 0
	for i, c := range source {
		if i == 0 || source[i-1] == '\n' || source[i-1] == '\r' && c != '\n' {
			lines++
			if lines > maxLines {
				return true, true
			}
		}
	}
	return true, false
}

// sections is the outline plus any leading passage before the first heading.
func sections(source string) []insight.Section {
	outline := insight.Outline(source)
	first := len(source)
	if len(outline) > 0 {
		first = outline[0].Start
	}
	if first == 0 {
		return outline
	}
	return append([]insight.Section{{ID: "preamble", End: first}}, outline...)
}
