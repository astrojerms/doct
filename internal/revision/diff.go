package revision

import (
	"bytes"
	"slices"
)

// Diff compares exact lines, including the terminator. Runs, not per-line
// records, keep a large replacement (even millions of blank lines) compact.
// A bounded search can coarsen a change, never omit it.
func Diff(before, after []byte) []Hunk {
	changes, _ := lineChanges(before, after)
	if changes == nil {
		return []Hunk{}
	}
	return hunks(before, after, changes)
}

// lineChanges aligns whole lines. Coarse reports that the search budget ran
// out and the single remaining change is an unaligned replacement.
func lineChanges(before, after []byte) ([]change, bool) {
	// Search in byte order so ties and budget exhaustion take the same
	// path in both directions. Put each change back in the requested order.
	order := bytes.Compare(before, after)
	if order == 0 {
		return nil, false
	}
	if order > 0 {
		before, after = after, before
	}
	// Always retain common outer lines, even if detailed alignment fails.
	start, _ := commonPrefix(before, after)
	a, b := len(before), len(after)
	for a > start && b > start {
		x := start + lastLine(before[start:a])
		y := start + lastLine(after[start:b])
		if !bytes.Equal(before[x:a], after[y:b]) {
			break
		}
		a, b = x, y
	}
	changes, coarse := align(before[start:a], after[start:b])
	for i := range changes {
		c := &changes[i]
		if order > 0 {
			c.a, c.b = c.b, c.a
			c.n, c.m = c.m, c.n
		}
		c.a += start
		c.b += start
	}
	return changes, coarse
}

// A change replaces n bytes at a with m bytes at b, on line boundaries.
type change struct{ a, b, n, m int }

func firstLine(s []byte) int {
	if i := bytes.IndexByte(s, '\n'); i >= 0 {
		return i + 1
	}
	return len(s)
}

func lastLine(s []byte) int {
	return bytes.LastIndexByte(s[:len(s)-1], '\n') + 1
}

func commonPrefix(a, b []byte) (equal, scanned int) {
	for equal < len(a) && equal < len(b) {
		n, m := firstLine(a[equal:]), firstLine(b[equal:])
		scanned += n + m
		if n != m || !bytes.Equal(a[equal:equal+n], b[equal:equal+m]) {
			break
		}
		equal += n
	}
	return equal, scanned
}

type point struct {
	x, y  int
	prev  *point
	equal int // common bytes after the edit
}

// Myers' frontier: for each edit count and diagonal keep just the furthest
// reachable point. On a fixed diagonal byte offsets order points just like
// line numbers, so no full line index is needed. Bound both trace size and
// bytes searched (including long lines and repetitive input).
func align(a, b []byte) ([]change, bool) {
	const maxEdits = 512
	budget := 64 << 20
	replacement := []change{{0, 0, len(a), len(b)}}
	if len(a) == 0 || len(b) == 0 {
		return replacement, false
	}
	row := []point{{}}
	for d := 1; d <= maxEdits; d++ {
		next := make([]point, d+1)
		for i := range row {
			p := &row[i]
			if d > 1 && p.prev == nil {
				continue
			}
			// A removal advances the diagonal; an addition from the
			// next point can supersede it only if it reaches farther.
			if p.x < len(a) {
				n := firstLine(a[p.x:])
				budget -= n
				next[i+1] = point{x: p.x + n, y: p.y, prev: p}
			}
			if p.y < len(b) && (next[i].prev == nil || p.x > next[i].x) {
				n := firstLine(b[p.y:])
				budget -= n
				next[i] = point{x: p.x, y: p.y + n, prev: p}
			}
			if budget <= 0 {
				return replacement, true
			}
		}
		for i := range next {
			p := &next[i]
			if p.prev == nil {
				continue
			}
			n, scanned := commonPrefix(a[p.x:], b[p.y:])
			p.x += n
			p.y += n
			p.equal = n
			if p.x == len(a) && p.y == len(b) {
				return traceChanges(p), false
			}
			budget -= scanned
			if budget <= 0 {
				return replacement, true
			}
		}
		row = next
	}
	return replacement, true
}

// Coalesce adjacent additions and removals into a single replacement.
func traceChanges(p *point) []change {
	var edits []change
	for p.prev != nil {
		x, y := p.x-p.equal, p.y-p.equal
		p = p.prev
		for p.prev != nil && p.equal == 0 {
			p = p.prev
		}
		edits = append(edits, change{p.x, p.y, x - p.x, y - p.y})
	}
	slices.Reverse(edits)
	return edits
}

func lineCount(s []byte) int {
	n := bytes.Count(s, []byte{'\n'})
	if len(s) != 0 && s[len(s)-1] != '\n' {
		n++
	}
	return n
}

func (h *Hunk) append(kind string, data []byte) {
	if len(data) > 0 {
		h.Blocks = append(h.Blocks, Block{Kind: kind, Text: string(data)})
	}
}

func hunks(a, b []byte, changes []change) []Hunk {
	const context = 3
	var out []Hunk
	x, left, right := 0, 1, 1
	for i, c := range changes {
		gap := a[x:c.a]
		n := lineCount(gap)
		if i == 0 || n > 2*context {
			if i > 0 {
				out[len(out)-1].append("context", leadingContext(gap, context))
			}
			start := len(gap)
			for range min(n, context) {
				start = lastLine(gap[:start])
			}
			gap = gap[start:]
			skip := max(0, n-context)
			out = append(out, Hunk{Before: left + skip, After: right + skip})
		}
		h := &out[len(out)-1]
		h.append("context", gap)
		removed, added := a[c.a:c.a+c.n], b[c.b:c.b+c.m]
		h.append("remove", removed)
		h.append("add", added)
		left += n + lineCount(removed)
		right += n + lineCount(added)
		x = c.a + c.n
	}
	out[len(out)-1].append("context", leadingContext(a[x:], context))
	return out
}

func leadingContext(s []byte, lines int) []byte {
	end := 0
	for range lines {
		end += firstLine(s[end:])
	}
	return s[:end]
}
