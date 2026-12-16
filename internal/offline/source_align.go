package offline

import (
	"errors"
	"slices"
	"strings"
)

const (
	maxSourceLines = 262144
	maxSourceCells = 96_000_000
)

// Intern whole lines, including the terminator. The search compares integers
// rather than repeatedly scanning long lines; equality is still byte-exact.
type sourceLines struct {
	text    string
	offsets []int
	ids     []int
}

func indexSource(data []byte, ids map[string]int) (sourceLines, error) {
	s := sourceLines{text: string(data)}
	n := strings.Count(s.text, "\n")
	if len(data) != 0 && data[len(data)-1] != '\n' {
		n++
	}
	if n > maxSourceLines {
		return sourceLines{}, errors.New("sync: comparing divergent Markdown exceeds the 262144 line limit; keep the checkout and reconcile smaller changes")
	}
	s.offsets = make([]int, 1, n+1)
	s.ids = make([]int, 0, n)
	for line := range strings.Lines(s.text) {
		id := ids[line]
		if id == 0 {
			id = len(ids) + 1
			ids[line] = id
		}
		s.ids = append(s.ids, id)
		s.offsets = append(s.offsets, s.offsets[len(s.offsets)-1]+len(line))
	}
	return s, nil
}

func (s sourceLines) span(start, end int) string {
	return s.text[s.offsets[start]:s.offsets[end]]
}

type sourceMatch struct{ base, side int }

// Keep only matches forced in every longest common subsequence. The two
// outermost shortest paths in the insertion/deletion grid enclose all other
// optimal paths. A diagonal shared by both is mandatory, and its rank is the
// length of an optimal prefix. Never trim an apparently common prefix/suffix:
// even the first or last line may be an ambiguous copy.
func sourceDiff(base, side []int) ([]sourceEdit, error) {
	search := sourceSearch{remaining: maxSourceCells, forward: make([]int, len(side)+1), backward: make([]int, len(side)+1)}
	d := max(len(base)-len(side), len(side)-len(base))
	for len(base) != 0 && len(side) != 0 {
		if !search.row(base, side, d, false, search.forward) {
			return nil, errSourceBudget
		}
		if cost := search.forward[len(side)]; cost <= d {
			d = cost
			break
		}
		d = max(1, 2*d)
	}
	n := (len(base) + len(side) - d) / 2
	left, right := make([]sourceMatch, 0, n), make([]sourceMatch, 0, n)
	if !search.path(base, side, 0, 0, d, false, &left) || !search.path(base, side, 0, 0, d, true, &right) {
		return nil, errSourceBudget
	}
	var edits []sourceEdit
	e := sourceEdit{}
	for i := 0; i <= n; i++ {
		anchor := sourceMatch{len(base), len(side)}
		if i < n {
			if left[i] != right[i] {
				e.ambiguous++
				continue
			}
			anchor = left[i]
		}
		e.end, e.to = anchor.base, anchor.side
		if e.start != e.end || e.from != e.to {
			edits = append(edits, e)
		}
		e = sourceEdit{start: anchor.base + 1, from: anchor.side + 1}
	}
	return edits, nil
}

var errSourceBudget = errors.New("sync: divergent Markdown exceeds the comparison budget; keep the checkout and reconcile smaller changes")

type sourceSearch struct {
	remaining         int
	forward, backward []int
}

// Compute insertion/deletion distances to the last row in a band of width
// 2*d+1. All paths costing at most d fit. Reuse two rows for the entire search.
func (s *sourceSearch) row(a, b []int, d int, reverse bool, row []int) bool {
	// For the first min(n,m) rows the band covers at least d+1
	// columns (or the entire short row). Reject huge deltas up front.
	if min(len(a), len(b)) > s.remaining/(min(d, len(b))+1) {
		return false
	}
	for j := 0; j <= min(len(b), d); j++ {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		lo, hi := max(0, i-d), min(len(b), i+d)
		s.remaining -= hi - lo + 1
		if s.remaining < 0 {
			return false
		}
		ai := i - 1
		if reverse {
			ai = len(a) - i
		}
		prev := d + 1
		if lo > 0 {
			prev = row[lo-1]
		}
		for j := lo; j <= hi; j++ {
			up := row[j]
			if j == i+d {
				up = d + 1
			}
			cost := up + 1
			if j > lo {
				cost = min(cost, row[j-1]+1)
			}
			bj := j - 1
			if reverse {
				bj = len(b) - j
			}
			if j > 0 && a[ai] == b[bj] {
				cost = min(cost, prev)
			}
			prev, row[j] = up, cost
		}
	}
	return true
}

// Hirschberg's split reconstructs a path in linear space. Break every tie
// toward the same edge, including when just one base line remains.
func (s *sourceSearch) path(a, b []int, x, y, d int, right bool, out *[]sourceMatch) bool {
	switch {
	case d == len(a)+len(b):
		return true
	case d == 0:
		for i := range a {
			*out = append(*out, sourceMatch{x + i, y + i})
		}
		return true
	case len(a) == 1:
		var j int
		if right {
			for j = len(b) - 1; b[j] != a[0]; j-- {
			}
		} else {
			j = slices.Index(b, a[0])
		}
		*out = append(*out, sourceMatch{x, y + j})
		return true
	}
	mid := len(a) / 2
	if !s.row(a[:mid], b, d, false, s.forward) || !s.row(a[mid:], b, d, true, s.backward) {
		return false
	}
	lo := max(0, mid-d, len(b)-(len(a)-mid)-d)
	hi := min(len(b), mid+d, len(b)-(len(a)-mid)+d)
	for j := lo; j <= hi; j++ {
		cut := j
		if right {
			cut = hi - (j - lo)
		}
		cost := s.forward[cut]
		if cost+s.backward[len(b)-cut] == d {
			return s.path(a[:mid], b[:cut], x, y, cost, right, out) && s.path(a[mid:], b[cut:], x+mid, y+cut, d-cost, right, out)
		}
	}
	panic("missing optimal source alignment")
}
