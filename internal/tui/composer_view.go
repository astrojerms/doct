package tui

import (
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

const composerRows = 5

func (m *model) composerSize(label string) (string, int, int) {
	if m.width < uniseg.StringWidth(label)+4 {
		label = line(label, 1) + ": "
		if m.width < 6 {
			label = ""
		}
	}
	// Leave a cell for the caret and at least one row for reading.
	return label, max(0, m.width-uniseg.StringWidth(label)-1), min(composerRows, max(1, m.height-4))
}

// Walk display rows as byte ranges in the draft. Soft breaks belong to the
// following row for caret placement, real line endings to the previous one.
func (d *draft) walkRows(offset, width int, visit func(start, end int, caret bool) bool) {
	start, used := offset, 0
	at := d.caret()
	for g := graphemes.FromString(d.Body[offset:]); g.Next(); {
		s := g.Value()
		pos := offset + g.Start()
		if s[0] == '\r' || s[0] == '\n' {
			if !visit(start, pos, start <= at && at <= pos) {
				return
			}
			start, used = pos+len(s), 0
			continue
		}
		cells := uniseg.StringWidth(Safe(s))
		if used+cells > width && pos > start {
			if !visit(start, pos, start <= at && at < pos) {
				return
			}
			start, used = pos, 0
		}
		used += cells
	}
	visit(start, len(d.Body), start <= at)
}

func (m *model) composerExtra() int {
	if m.draft == nil {
		return 0
	}
	_, width, limit := m.composerSize(m.composerLabel())
	if limit == 1 {
		return 0
	}
	n := 0
	m.draft.walkRows(0, width, func(_, _ int, _ bool) bool {
		n++
		return n < limit
	})
	return n - 1
}

func (m *model) composerLines(label string) []string {
	label, width, limit := m.composerSize(label)
	d := m.draft
	// A long paste need not allocate a screenful of strings per page.
	type row struct {
		start, end int
		caret      bool
	}
	var window [composerRows]row
	n, focus := 0, -1
	offset := d.caret()
	for range limit {
		offset = strings.LastIndexByte(d.Body[:offset], '\n')
		if offset < 0 {
			break
		}
	}
	d.walkRows(offset+1, width, func(start, end int, caret bool) bool {
		window[n%limit] = row{start, end, caret}
		if caret {
			focus = n
		}
		n++
		return focus < 0 || n < limit || n <= focus+limit/2
	})
	lines := make([]string, min(n, limit))
	indent := strings.Repeat(" ", uniseg.StringWidth(label))
	for i := range lines {
		r := window[(n-len(lines)+i)%limit]
		prefix := indent
		if i == 0 {
			prefix = label
		}
		text := Safe(d.Body[r.start:r.end])
		if uniseg.StringWidth(text) > width {
			// A single cluster may exceed a very narrow input area.
			text = line("…", width)
		}
		if r.caret {
			switch d.caret() {
			case r.start:
				text = "▏" + text
			case r.end:
				text += "▏"
			default:
				text = Safe(d.Body[r.start:d.caret()]) + "▏" + Safe(d.Body[d.caret():r.end])
			}
		}
		lines[i] = prefix + text
	}
	return lines
}
