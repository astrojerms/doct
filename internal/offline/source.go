package offline

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/review"
)

type sourcePlan struct {
	base      []byte
	changes   []Change
	conflicts []Conflict
	parts     []sourcePart
}

// Keep offsets into the common text, not a speculative merged file.
type sourcePart struct {
	start, end int
	value      string
	conflict   bool
}

func planSource(base, work, hub []byte) (sourcePlan, error) {
	for _, data := range [][]byte{base, work, hub} {
		if len(data) > review.MaxSharedBytes || !utf8.Valid(data) {
			return sourcePlan{}, errors.New("sync: Markdown must be UTF-8 and at most 16 MiB")
		}
	}
	switch {
	case bytes.Equal(work, hub):
		if bytes.Equal(base, work) {
			return sourcePlan{base: base}, nil
		}
		return singleSource(base, work, "both"), nil
	case bytes.Equal(base, hub):
		return singleSource(base, work, "work-to-hub"), nil
	case bytes.Equal(base, work):
		return singleSource(base, hub, "hub-to-work"), nil
	}
	ids := make(map[string]int)
	b, err := indexSource(base, ids)
	if err != nil {
		return sourcePlan{}, err
	}
	w, err := indexSource(work, ids)
	if err != nil {
		return sourcePlan{}, err
	}
	h, err := indexSource(hub, ids)
	if err != nil {
		return sourcePlan{}, err
	}
	we, err := sourceDiff(b.ids, w.ids)
	if err != nil {
		return sourcePlan{}, err
	}
	he, err := sourceDiff(b.ids, h.ids)
	if err != nil {
		return sourcePlan{}, err
	}
	classifySource(we, he, w, h)
	classifySource(he, we, h, w)
	we, he = consumeSourceGaps(we), consumeSourceGaps(he)
	claims := classifyAdjacent(nil, we, he, w, h)
	claims = classifyAdjacent(claims, he, we, h, w)
	for _, c := range claims {
		// Each claim needs all the growth of both rewrites. Never spend
		// the same growth at two gaps or split a disputed passage.
		if c.left.before == disputedGap || c.left.before > 0 || c.right.after == disputedGap || c.right.after > 0 {
			c.left.after, c.right.before = disputedGap, disputedGap
		}
	}
	if len(claims) != 0 {
		we, he = consumeSourceGaps(we), consumeSourceGaps(he)
	}
	classifyOverlap(we, he, w, h)
	classifyOverlap(he, we, h, w)
	p := sourcePlan{base: base}
	p.combine(b, w, h, splitSource(we, he, w, h), splitSource(he, we, h, w))
	return p, nil
}

// No correspondence decision is necessary for a one-sided or identical save.
// Report the envelope between common whole lines. If matching the longest
// prefix would consume part of the longest suffix, include the disputed copies.
func singleSource(base, next []byte, direction string) sourcePlan {
	n := min(len(base), len(next))
	prefix, suffix := 0, 0
	for i := 0; i < n && base[i] == next[i]; i++ {
		if base[i] == '\n' {
			prefix = i + 1
		}
	}
	for i := 1; i <= n && base[len(base)-i] == next[len(next)-i]; i++ {
		if (i == len(base) || base[len(base)-i-1] == '\n') && (i == len(next) || next[len(next)-i-1] == '\n') {
			suffix = i
		}
	}
	prefix, suffix = min(prefix, n-suffix), min(suffix, n-prefix)
	end := len(base) - suffix
	count := bytes.Count(base[prefix:end], []byte{'\n'})
	if end > prefix && base[end-1] != '\n' {
		count++
	}
	change := Change{
		Kind: "source", Direction: direction,
		StartLine: 1 + bytes.Count(base[:prefix], []byte{'\n'}), LineCount: count,
		Base: string(base[prefix:end]), Value: string(next[prefix : len(next)-suffix]),
	}
	return sourcePlan{
		base: base, changes: []Change{change},
		parts: []sourcePart{{start: prefix, end: end, value: change.Value}},
	}
}

// Replace base lines [start,end) with side lines [from,to). An ambiguous
// interval contains matches whose positions differ across optimal alignments.
type sourceEdit struct {
	start, end, from, to int
	ambiguous            int // number of non-mandatory matches
	before, after        int // positive pending insertion lengths, zero for an open edge
	interior             []sourceGap
	whole                bool // splitting could change the apparent correspondence
}

const (
	disputedGap = -1
	consumedGap = -2
)

type sourceGap struct {
	at, from, to int
}

func (e sourceEdit) growth() int { return e.to - e.from - (e.end - e.start) }

// Index the entire original replacement. A repeated line is not evidence
// for choosing one position over another.
func sourcePositions(lines []int) map[int]int {
	positions := make(map[int]int, len(lines))
	for i, id := range lines {
		if positions[id] != 0 {
			positions[id] = -1
		} else {
			positions[id] = i + 1
		}
	}
	return positions
}

// Return the unique start of a complete block, -1 for no common lines,
// or -2 for partial, reordered or ambiguous agreement.
func sourceBlock(positions map[int]int, block []int) int {
	start := positions[block[0]] - 1
	for i, id := range block {
		pos := positions[id]
		if pos < 0 || (start < 0 && pos != 0) || (start >= 0 && pos != start+i+1) {
			return -2
		}
	}
	return start
}

// Classify against the unsplit spans on both sides. A deletion plus an
// insertion can have exactly the size of a line-for-line correction. Only
// ordered, disjoint blocks at known gaps justify subdividing that passage.
func classifySource(edits, other []sourceEdit, side, peer sourceLines) {
	for i := range edits {
		e := &edits[i]
		if e.start == e.end || e.from == e.to {
			continue
		}
		for len(other) > 0 && other[0].end < e.start {
			other = other[1:]
		}
		var positions map[int]int
		cursor := e.from
		for j := range other {
			o := &other[j]
			if o.start > e.end {
				break
			}
			if o.start != o.end {
				continue
			}
			if positions == nil {
				positions = sourcePositions(side.ids[e.from:e.to])
			}
			n := o.to - o.from
			pos := sourceBlock(positions, peer.ids[o.from:o.to])
			if pos == -1 && (o.start == e.start || o.start == e.end) {
				continue
			}
			from := e.from + pos
			if pos < 0 || from < cursor || e.ambiguous != 0 ||
				(o.start == e.start && from != e.from) || (o.start == e.end && from+n != e.to) {
				e.whole = true
				if o.start == e.start {
					e.before = disputedGap
				} else if o.start == e.end {
					e.after = disputedGap
				}
				continue
			}
			switch o.start {
			case e.start:
				e.before = n
			case e.end:
				e.after = n
			default:
				e.interior = append(e.interior, sourceGap{o.start, from, from + n})
			}
			cursor = from + n
		}
	}
}

// Separate proven insertions before comparing any remaining rewrites. Each
// residual has its own base and side interval, so an insertion can't mask a
// deletion or supply growth, text or positions to a later correspondence.
func consumeSourceGaps(edits []sourceEdit) []sourceEdit {
	var out []sourceEdit
	next := 0
	for i, e := range edits {
		if e.whole {
			// Even a matching edge may be claimed by another disputed gap.
			if e.before > 0 {
				edits[i].before = disputedGap
			}
			if e.after > 0 {
				edits[i].after = disputedGap
			}
			continue
		}
		if e.before <= 0 && e.after <= 0 && len(e.interior) == 0 {
			continue
		}
		if out == nil {
			out = make([]sourceEdit, 0, len(edits)+2*len(e.interior)+2)
		}
		out = append(out, edits[next:i]...)
		next = i + 1
		if n := e.before; n > 0 {
			out = append(out, sourceEdit{start: e.start, end: e.start, from: e.from, to: e.from + n})
			e.from, e.before = e.from+n, consumedGap
		}
		for _, g := range e.interior {
			out = append(out, sourceEdit{start: e.start, end: g.at, from: e.from, to: g.from, before: e.before, after: consumedGap})
			out = append(out, sourceEdit{start: g.at, end: g.at, from: g.from, to: g.to})
			e.start, e.from, e.before = g.at, g.to, consumedGap
		}
		e.interior = nil
		if n := e.after; n > 0 {
			e.to, e.after = e.to-n, consumedGap
			out = append(out, e, sourceEdit{start: e.end, end: e.end, from: e.to, to: e.to + n})
		} else {
			out = append(out, e)
		}
	}
	if out == nil {
		return edits
	}
	return append(out, edits[next:]...)
}

type sourceClaim struct{ left, right *sourceEdit }

// A gap can also be embedded in two adjoining residuals. Inspect both
// neighbors before accepting either claim, independent of arrival order.
func classifyAdjacent(claims []sourceClaim, edits, other []sourceEdit, side, peer sourceLines) []sourceClaim {
	for i := range edits {
		e := &edits[i]
		if e.start == e.end || e.from == e.to {
			continue
		}
		for len(other) > 0 && other[0].start < e.end {
			other = other[1:]
		}
		if len(other) == 0 || other[0].start != e.end {
			continue
		}
		o := &other[0]
		if o.start != o.end && o.from != o.to {
			n := adjacentSourceGap(*e, *o, side, peer)
			e.after, o.before = n, n
			if n > 0 {
				claims = append(claims, sourceClaim{e, o})
			}
		}
	}
	return claims
}

func adjacentSourceGap(left, right sourceEdit, a, b sourceLines) int {
	l, r := left.growth(), right.growth()
	certain := left.ambiguous == 0 && right.ambiguous == 0 && !left.whole && !right.whole
	if certain && l == 0 && r == 0 {
		// Ordinary corrections occupy different base lines, even if the
		// reviewers wrote the same words.
		return 0
	}
	x, y := a.ids[left.from:left.to], b.ids[right.from:right.to]
	if l > 0 && r > 0 {
		// Only the same complete, uniquely positioned block can explain
		// both expansions. Otherwise these are competing insertions.
		if certain && l == r && sourceBlock(sourcePositions(x), y[:r]) == len(x)-l &&
			sourceBlock(sourcePositions(y), x[len(x)-l:]) == 0 {
			return l
		}
		return disputedGap
	}
	// A shared line anywhere in unequal rewrites could be an insertion
	// hidden by a deletion. Don't assign it to two different slots.
	if len(x) > len(y) {
		x, y = y, x
	}
	positions := sourcePositions(x)
	for _, id := range y {
		if positions[id] != 0 {
			return disputedGap
		}
	}
	return 0
}

// Splitting overlapping corrections independently can put the same new
// line in two slots. Check each pair from the longer side, indexing a large
// passage once rather than scanning it for each smaller edit.
func classifyOverlap(edits, other []sourceEdit, side, peer sourceLines) {
	for i := range edits {
		e := &edits[i]
		if e.start == e.end || e.from == e.to {
			continue
		}
		for len(other) > 0 && other[0].end <= e.start {
			other = other[1:]
		}
		var positions map[int]int
		for j := range other {
			o := &other[j]
			if o.start >= e.end {
				break
			}
			n := o.to - o.from
			if o.start == o.end || n == 0 || n > e.to-e.from {
				continue
			}
			// A complete common suffix can also be identified from
			// its end, even when the preceding rewrite expands.
			if e.end == o.end && e.start < o.start && e.growth() > 0 &&
				o.growth() >= 0 && o.growth() <= e.growth() &&
				side.span(e.to-n, e.to) == peer.span(o.from, o.to) {
				continue
			}
			if positions == nil {
				positions = sourcePositions(side.ids[e.from:e.to])
			}
			for k, id := range peer.ids[o.from:o.to] {
				pos := positions[id]
				if pos == 0 {
					continue
				}
				if pos < 0 || e.start+pos-1 != o.start+k {
					e.whole, o.whole = true, true
					break
				}
			}
		}
	}
}

// Shared sub-rewrites can cover base lines too. Check both ends against
// the same residual before assigning individual base lines.
func splitSource(edits, other []sourceEdit, side, peer sourceLines) []sourceEdit {
	out := make([]sourceEdit, 0, len(edits))
	for _, e := range edits {
		if e.start == e.end || e.from == e.to || e.ambiguous != 0 || e.whole || e.before == disputedGap || e.after == disputedGap {
			out = append(out, e)
			continue
		}
		for len(other) > 0 && other[0].end < e.start {
			other = other[1:]
		}
		var head, tail sourceEdit
		growth := e.growth()
		for _, o := range other {
			if o.start > e.end {
				break
			}
			if o.ambiguous != 0 || o.whole || o.start == o.end || o.from == o.to {
				continue
			}
			if growth <= 0 || o.growth() < 0 || o.growth() > growth {
				continue
			}
			n := o.to - o.from
			if n > e.to-e.from {
				continue
			}
			if o.start == e.start && o.end < e.end && side.span(e.from, e.from+n) == peer.span(o.from, o.to) {
				head = sourceEdit{start: e.start, end: o.end, from: e.from, to: e.from + n}
			} else if o.end == e.end && o.start > e.start && side.span(e.to-n, e.to) == peer.span(o.from, o.to) {
				tail = sourceEdit{start: o.start, end: e.end, from: e.to - n, to: e.to}
			}
		}
		if head.to != 0 && tail.to != 0 && head.to > tail.from {
			out = append(out, e)
			continue
		}
		if head.to != 0 {
			head.before, e.before = e.before, 0
			out = append(out, head)
			e.start, e.from = head.end, head.to
		}
		if tail.to != 0 {
			tail.after, e.after = e.after, 0
			e.end, e.to = tail.start, tail.from
		}
		out = appendSourceSpan(out, e)
		if tail.to != 0 {
			out = append(out, tail)
		}
	}
	return out
}

// Only a residual, undisputed, equal-sized rewrite has one slot per line.
func appendSourceSpan(out []sourceEdit, e sourceEdit) []sourceEdit {
	if e.growth() != 0 || e.end-e.start == 1 {
		return append(out, e)
	}
	for i := e.start; i < e.end; i++ {
		j := e.from + i - e.start
		line := sourceEdit{start: i, end: i + 1, from: j, to: j + 1}
		if i == e.start {
			line.before = e.before
		}
		if i+1 == e.end {
			line.after = e.after
		}
		out = append(out, line)
	}
	return out
}

// Even positions are gaps, odd positions are lines. Adjacent line edits are
// independent. An expanding block can also have inserted at its edges. An
// unterminated last replacement cannot be followed by an independent append:
// that would silently concatenate two different lines.
func (e sourceEdit) extent(side sourceLines) (int, int) {
	// A known shared gap is already accounted for on both sides; don't
	// fold it back into a larger rewrite and manufacture a disagreement.
	expands := e.growth() > 0 || (e.ambiguous > 0 && e.ambiguous < e.to-e.from)
	start, end := 2*e.start+1, 2*e.end-1
	if e.before == disputedGap || (expands && e.before == 0) {
		start--
	}
	if e.after == disputedGap || (expands && e.after == 0) || (e.to > e.from && e.to == len(side.ids) && !strings.HasSuffix(side.text, "\n")) {
		end++
	}
	return start, end
}

// Walk the two ordered lists together. A conflict is a connected component
// of overlaps, so its alternatives include any untouched lines still present
// on that side of the passage (including between multiple smaller edits).
func (p *sourcePlan) combine(base, work, hub sourceLines, we, he []sourceEdit) {
	var last sourceRegion
	for len(we)+len(he) > 0 {
		start, end, bound := len(base.ids), 0, -1
		wi, hi := 0, 0
		for wi < len(we) || hi < len(he) {
			wl, hl := 2*len(base.ids)+1, 2*len(base.ids)+1
			var wr, hr int
			if wi < len(we) {
				wl, wr = we[wi].extent(work)
			}
			if hi < len(he) {
				hl, hr = he[hi].extent(hub)
			}
			if bound >= 0 && min(wl, hl) > bound {
				break
			}
			var e sourceEdit
			if wl <= hl {
				e = we[wi]
				wi++
				bound = max(bound, wr)
			} else {
				e = he[hi]
				hi++
				bound = max(bound, hr)
			}
			start, end = min(start, e.start), max(end, e.end)
		}
		r := sourceRegion{start: start, end: end}
		if wi > 0 {
			r.wFrom = we[0].from - (we[0].start - start)
			r.wTo = we[wi-1].to + end - we[wi-1].end
		}
		if hi > 0 {
			r.hFrom = he[0].from - (he[0].start - start)
			r.hTo = he[hi-1].to + end - he[hi-1].end
		}
		switch {
		case wi == 0:
			r.direction = "hub-to-work"
		case hi == 0:
			r.direction = "work-to-hub"
		case work.span(r.wFrom, r.wTo) == hub.span(r.hFrom, r.hTo):
			r.direction = "both"
		default:
			r.direction = "conflict"
		}
		// Rejoin contiguous rewrites with the same outcome. Two adjacent
		// disputed lines form a passage, but a gap is its own decision.
		if last.end == start && last.start < last.end && start < end && last.direction == r.direction {
			last.end, last.wTo, last.hTo = end, r.wTo, r.hTo
		} else {
			p.record(base, work, hub, last)
			last = r
		}
		we, he = we[wi:], he[hi:]
	}
	p.record(base, work, hub, last)
}

type sourceRegion struct {
	start, end, wFrom, wTo, hFrom, hTo int
	direction                          string
}

func (p *sourcePlan) record(base, work, hub sourceLines, r sourceRegion) {
	if r.direction == "" {
		return
	}
	start, end := r.start, r.end
	original := base.span(start, end)
	w, h := work.span(r.wFrom, r.wTo), hub.span(r.hFrom, r.hTo)
	part := sourcePart{start: base.offsets[start], end: base.offsets[end]}
	if r.direction == "conflict" {
		part.conflict = true
		p.conflicts = append(p.conflicts, Conflict{
			Kind: "source", StartLine: start + 1, LineCount: end - start,
			Base: original, Work: w, Hub: h,
			Before: base.span(max(0, start-1), start),
			After:  base.span(end, min(len(base.ids), end+1)),
		})
	} else {
		part.value = w
		if r.direction == "hub-to-work" {
			part.value = h
		}
		p.changes = append(p.changes, Change{
			Kind: "source", StartLine: start + 1, LineCount: end - start,
			Base: original, Value: part.value, Direction: r.direction,
		})
	}
	p.parts = append(p.parts, part)
}

func (p sourcePlan) resolve(choices []string) ([]byte, error) {
	if len(choices) != len(p.conflicts) {
		return nil, errors.New("sync: choose work or hub for each source conflict")
	}
	if len(p.parts) == 0 {
		return p.base, nil
	}
	size := len(p.base)
	for _, part := range p.parts {
		size += len(part.value) - (part.end - part.start)
	}
	for i, choice := range choices {
		switch choice {
		case "work":
			size += len(p.conflicts[i].Work)
		case "hub":
			size += len(p.conflicts[i].Hub)
		default:
			return nil, errors.New("sync: source conflict requires work or hub")
		}
	}
	if size > review.MaxSharedBytes {
		return nil, errors.New("sync: merged Markdown would exceed 16 MiB; keep the checkout and reduce the source size")
	}
	out := make([]byte, 0, size)
	pos, i := 0, 0
	for _, part := range p.parts {
		out = append(out, p.base[pos:part.start]...)
		value := part.value
		if part.conflict {
			value = p.conflicts[i].Work
			if choices[i] == "hub" {
				value = p.conflicts[i].Hub
			}
			i++
		}
		out = append(out, value...)
		pos = part.end
	}
	return append(out, p.base[pos:]...), nil
}
