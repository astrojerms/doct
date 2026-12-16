package offline

import (
	"bytes"
	"errors"
	"slices"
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
	matchSourceGaps(we, he, w, h)
	matchSourceGaps(he, we, h, w)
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
	before, after        int // shared insertion lengths; -1 for a disputed gap
}

func (e sourceEdit) growth() int { return e.to - e.from - (e.end - e.start) }

func (e sourceEdit) remainingGrowth() int {
	return e.growth() - max(e.before, 0) - max(e.after, 0)
}

// Only a whole insertion establishes agreement. If the boundary line occurs
// in a different insertion, treating them as independent could duplicate it.
func sourceGap(replacement, insert []int, before bool) int {
	n := len(insert)
	start, edge := 0, 0
	if !before {
		start, edge = len(replacement)-n, len(replacement)-1
	}
	if n <= len(replacement) && slices.Equal(replacement[start:start+n], insert) {
		return n
	}
	if slices.Contains(insert, replacement[edge]) {
		return -1
	}
	return 0
}

// A replacement can contain inserted lines even when it shrinks or deletes
// the original passage. Compare both complete gap insertions with the original
// replacement, before attributing any lines to a rewrite or the opposite gap.
func matchSourceGaps(edits, other []sourceEdit, side, peer sourceLines) {
	for i := range edits {
		e := &edits[i]
		if e.ambiguous != 0 || e.start == e.end || e.from == e.to {
			continue
		}
		for len(other) > 0 && other[0].start < e.start {
			other = other[1:]
		}
		for _, o := range other {
			if o.start > e.end {
				break
			}
			if o.start != o.end {
				continue
			}
			replacement, insert := side.ids[e.from:e.to], peer.ids[o.from:o.to]
			switch o.start {
			case e.start:
				e.before = sourceGap(replacement, insert, true)
			case e.end:
				e.after = sourceGap(replacement, insert, false)
			}
		}
	}
}

// For adjacent rewrites, compare the growth not already explained by the
// outer gaps. Without room for the block in both original expansions, the
// same words could be a line replacement rather than a shared insertion.
func adjacentSourceGap(left, right sourceEdit, a, b sourceLines) int {
	l, r := left.remainingGrowth(), right.remainingGrowth()
	if max(l, r) <= 0 {
		return 0
	}
	var n int
	if l > r {
		n = sourceGap(b.ids[right.from:right.to], a.ids[left.to-l:left.to], true)
	} else {
		n = sourceGap(a.ids[left.from:left.to], b.ids[right.from:right.from+r], false)
	}
	if n > 0 && n > min(left.growth(), right.growth()) {
		return -1
	}
	return n
}

// Inspect each edge against the same unsplit edit. Shared sub-rewrites can
// cover base lines too, unlike a pure insertion at a gap.
func splitSource(edits, other []sourceEdit, side, peer sourceLines) []sourceEdit {
	out := make([]sourceEdit, 0, len(edits))
	for _, original := range edits {
		e := original
		if e.ambiguous != 0 || e.start == e.end || e.from == e.to {
			out = append(out, e)
			continue
		}
		for len(other) > 0 && other[0].end < e.start {
			other = other[1:]
		}
		var head, tail sourceEdit
		growth := e.remainingGrowth()
		for _, o := range other {
			if o.start > e.end {
				break
			}
			if o.ambiguous != 0 || o.start == o.end || o.from == o.to {
				continue
			}
			if o.end == e.start {
				e.before = adjacentSourceGap(o, original, peer, side)
				continue
			}
			if o.start == e.end {
				e.after = adjacentSourceGap(original, o, side, peer)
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
		if n := e.before; n > 0 {
			head = sourceEdit{start: e.start, end: e.start, from: e.from, to: e.from + n}
		}
		if n := e.after; n > 0 {
			tail = sourceEdit{start: e.end, end: e.end, from: e.to - n, to: e.to}
		}
		// One copy cannot establish agreement at two different gaps.
		if head.to != 0 && tail.to != 0 && head.to > tail.from {
			e.before, e.after = -1, -1
			out = append(out, e)
			continue
		}
		if head.to != 0 {
			out = append(out, head)
			e.start, e.from = head.end, head.to
		}
		if tail.to != 0 {
			e.end, e.to = tail.start, tail.from
		}
		// Equal-sized rewrites have one slot per line. Never divide a
		// deletion or a disputed passage into invented correspondences.
		if e.growth() == 0 {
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
		} else {
			out = append(out, e)
		}
		if tail.to != 0 {
			out = append(out, tail)
		}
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
	if e.before < 0 || (expands && e.before == 0) {
		start--
	}
	if e.after < 0 || (expands && e.after == 0) || (e.to > e.from && e.to == len(side.ids) && !strings.HasSuffix(side.text, "\n")) {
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
