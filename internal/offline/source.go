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
}

func (e sourceEdit) growth() int { return e.to - e.from - (e.end - e.start) }

// Expose shared edits embedded at either edge of a longer replacement. For
// example, a shared insertion followed immediately by a rewrite must not be
// inserted again. Never split a deletion, a disputed alignment or a gap into
// invented line correspondences. Equal-sized rewrites have one slot per line.
func splitSource(edits, other []sourceEdit, side, peer sourceLines) []sourceEdit {
	var out []sourceEdit
	for _, e := range edits {
		if e.ambiguous != 0 || e.start == e.end || e.growth() < 0 {
			out = append(out, e)
			continue
		}
		var tail sourceEdit
		if e.growth() > 0 {
			for len(other) > 0 && other[0].end < e.start {
				other = other[1:]
			}
			for _, o := range other {
				if o.start > e.end {
					break
				}
				// Two adjacent rewrites can share an inserted block at
				// their common gap even when neither edit is a pure insert.
				if n := e.growth(); n > 0 && o.growth() == n && o.ambiguous == 0 {
					if o.end == e.start {
						o.start, o.from = o.end, o.to-n
					} else if o.start == e.end {
						o.end, o.to = o.start, o.from+n
					}
				}
				if o.ambiguous != 0 || o.from == o.to || o.end > e.end || o.growth() < 0 || o.growth() > e.growth() {
					continue
				}
				n := o.to - o.from
				if o.start == e.start && o.end < e.end && side.span(e.from, e.from+n) == peer.span(o.from, o.to) {
					out = append(out, sourceEdit{start: e.start, end: o.end, from: e.from, to: e.from + n})
					e.start, e.from = o.end, e.from+n
				} else if o.end == e.end && o.start > e.start && side.span(e.to-n, e.to) == peer.span(o.from, o.to) {
					tail = sourceEdit{start: o.start, end: e.end, from: e.to - n, to: e.to}
					e.end, e.to = o.start, e.to-n
				}
			}
		}
		if e.growth() == 0 {
			for i := e.start; i < e.end; i++ {
				j := e.from + i - e.start
				out = append(out, sourceEdit{start: i, end: i + 1, from: j, to: j + 1})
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
	if e.growth() > 0 || (e.ambiguous > 0 && e.ambiguous < e.to-e.from) {
		return 2 * e.start, 2 * e.end
	}
	end := 2*e.end - 1
	if e.to > e.from && e.to == len(side.ids) && !strings.HasSuffix(side.text, "\n") {
		end++
	}
	return 2*e.start + 1, end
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
