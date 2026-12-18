package revision

import (
	"github.com/astrojerms/doct/internal/insight"
	"github.com/rivo/uniseg"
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

// Touched lists every section each side's edits touch, in source order.
// Alignment is never evidence that a section or discussion moved.
type Touched struct {
	Before []insight.Section `json:"before"`
	After  []insight.Section `json:"after"`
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
	ra, rb := a, b
	sa, sb := -1, -1
	for len(ra) > 0 && len(rb) > 0 {
		var ca, cb []byte
		ca, ra, _, sa = uniseg.Step(ra, sa)
		cb, rb, _, sb = uniseg.Step(rb, sb)
		if string(ca) != string(cb) {
			break
		}
		prefix += len(ca)
	}
	a, b = a[prefix:], b[prefix:]
	common := 0
	for common < len(a) && common < len(b) && a[len(a)-1-common] == b[len(b)-1-common] {
		common++
	}
	// The suffix starts at the latest offset that is a grapheme boundary on
	// both sides. Boundaries depend on what precedes, so scan from the prefix.
	suffix := 0
	if common > 0 {
		ba := tailBoundaries(a, common)
		bb := tailBoundaries(b, common)
		for k := common; k > 0; k-- {
			if ba[common-k] && bb[common-k] {
				suffix = k
				break
			}
		}
	}
	return Range{x.Start + prefix, x.End - suffix}, Range{y.Start + prefix, y.End - suffix}
}

// tailBoundaries marks, for k in (0, n], whether len(s)-k is a grapheme
// boundary, at index n-k.
func tailBoundaries(s []byte, n int) []bool {
	marks := make([]bool, n)
	if n == len(s) {
		marks[0] = true // the start of s is always a boundary
	}
	pos, state := 0, -1
	rest := s
	for len(rest) > 0 {
		var cluster []byte
		cluster, rest, _, state = uniseg.Step(rest, state)
		pos += len(cluster)
		if k := len(s) - pos; k > 0 && k <= n {
			marks[n-k] = true
		}
	}
	return marks
}

// TouchedSections lists the outline sections, and the preamble, that the
// edits overlap or whose interior holds an insertion point, per side.
func TouchedSections(before, after []byte, edits []InlineEdit) Touched {
	pick := func(source []byte, side func(InlineEdit) Range) []insight.Section {
		touched := []insight.Section{}
		if len(edits) == 0 || len(source) == 0 {
			return touched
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
		return touched
	}
	return Touched{
		Before: pick(before, func(e InlineEdit) Range { return e.Before }),
		After:  pick(after, func(e InlineEdit) Range { return e.After }),
	}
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
