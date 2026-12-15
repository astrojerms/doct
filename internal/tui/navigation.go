package tui

import (
	"cmp"
	"slices"
	"sort"

	"github.com/astrojerms/doct/internal/session"
)

type point struct{ row, col int }

func (p point) before(q point) bool {
	return p.row < q.row || p.row == q.row && p.col < q.col
}

func cell(rows Rows, p point) Cell {
	if p.row >= len(rows) || p.col >= len(rows[p.row].Cells) {
		return Cell{Start: -1, End: -1}
	}
	return rows[p.row].Cells[p.col]
}

// Mapped cells occur in source order. Hidden syntax can have no corresponding
// cell, so callers that need an exact endpoint must check the whole interval.
func (m *model) atByte(offset int) (point, bool) {
	r := sort.Search(len(m.rows), func(i int) bool { return m.rows[i].through > offset })
	if r < len(m.rows) {
		for c, ch := range m.rows[r].Cells {
			if ch.Start >= 0 && ch.End > offset {
				return point{r, c}, true
			}
		}
	}
	return point{}, false
}

func (m *model) reflow() {
	old := m.rows
	cursor := cell(old, m.cursor)
	m.pageWidth, m.pageCompact = m.textWidth(), m.compact()
	m.rows = layoutPage(m.view.Markdown, m.pageWidth, m.raw, m.pageCompact)
	m.project()
	p, ok := m.atByte(max(0, cursor.Start))
	if !ok || len(old) > 0 && cursor.Start < 0 {
		p.row = min(m.cursor.row, len(m.rows)-1)
		if m.raw && len(old) > 0 && old[m.cursor.row].origin >= 0 {
			origin := old[m.cursor.row].origin
			p.row = sort.Search(len(m.rows), func(i int) bool { return m.rows[i].origin > origin }) - 1
		}
		p.col = min(m.cursor.col, max(0, len(m.rows[p.row].Cells)-1))
	}
	// Keep the same amount of context above the cursor when wrapping changes.
	m.top = max(0, p.row-(m.cursor.row-m.top))
	m.cursor = p
	if m.mark != nil {
		mark := cell(old, *m.mark)
		start, found := m.atByte(mark.Start)
		same := func(before Cell, after point) bool {
			ch := cell(m.rows, after)
			return before.Start >= 0 && before.Start == ch.Start && before.End == ch.End
		}
		if found && same(mark, start) && same(cursor, p) {
			*m.mark = start
		} else if m.draft != nil {
			// Clipping a glyph cannot change an already-bound draft target.
			m.mark = nil
		} else {
			m.invalidate()
		}
	}
	m.trackColumn()
	m.follow()
}

func (m *model) follow() {
	if m.docHeight > 0 {
		m.top = min(max(m.top, m.cursor.row-m.docHeight+1), m.cursor.row, max(0, len(m.rows)-m.docHeight))
	}
}

func (m *model) trackColumn() {
	m.column = 0
	for _, ch := range m.rows[m.cursor.row].Cells[:m.cursor.col] {
		m.column += ch.Width
	}
}

func (m *model) move(key string) {
	p := &m.cursor
	switch key {
	case "j", "down", "k", "up":
		if key == "j" || key == "down" {
			p.row = min(p.row+1, len(m.rows)-1)
		} else {
			p.row = max(0, p.row-1)
		}
		p.col = 0
		x := 0
		for i, ch := range m.rows[p.row].Cells {
			p.col = i
			x += ch.Width
			if x > m.column {
				break
			}
		}
		m.follow()
		return // preserve the desired display column across short rows
	case "g":
		*p, _ = m.atByte(0)
	case "G":
		p.row = len(m.rows) - 1
		for p.row > 0 && len(m.rows[p.row].Cells) == 0 {
			p.row--
		}
		p.col = max(0, len(m.rows[p.row].Cells)-1)
	case "0", "home":
		p.col = 0
	case "$", "end":
		p.col = max(0, len(m.rows[p.row].Cells)-1)
	case "h", "left":
		if p.col > 0 {
			p.col--
		} else if p.row > 0 {
			p.row--
			p.col = max(0, len(m.rows[p.row].Cells)-1)
		}
	case "l", "right":
		if p.col+1 < len(m.rows[p.row].Cells) {
			p.col++
		} else if p.row+1 < len(m.rows) {
			p.row++
			p.col = 0
		}
	}
	m.trackColumn()
	m.follow()
}

func (m *model) current() *session.Thread {
	if m.active < 0 || m.active >= len(m.view.Threads) {
		return nil
	}
	return &m.view.Threads[m.active]
}

func (m *model) cycle(delta int) {
	if delta != 0 {
		idx := m.find.indices
		if len(idx) == 0 {
			m.notice = "No matches"
			if len(m.view.Threads) == 0 {
				m.notice = "No threads"
			}
			return
		}
		m.selectThread(idx[m.nextIndex(delta, 0)], messageFocus{})
		m.focusDiscussion()
	}
	m.threadTop = 0
	m.wrapDiscussion()
	if m.current().Unhighlighted {
		m.notice = "Thread highlight removed"
	}
	l := m.current().Location
	if l.State != "attached" {
		m.notice = "Thread is " + l.State
		return
	}
	p := m.highlights.targets[m.active]
	if p.row < 0 {
		if m.current().Unhighlighted {
			return
		}
		m.notice = "No exact highlight in this view"
		if !m.raw {
			m.notice += "; t for raw source"
		}
		return
	}
	m.cursor = p
	m.trackColumn()
	m.follow()
}

func (m *model) lastThreadPage() int {
	return max(0, len(m.discussion)-m.threadHeight)
}

func scroll(key string, top, last int) int {
	switch key {
	case "j", "down":
		return min(top+1, last)
	case "k", "up":
		return max(0, top-1)
	case "g", "home":
		return 0
	case "G", "end":
		return last
	}
	return top
}

type span struct{ start, end int }

type projections struct {
	targets []point // first visible cell by thread; row -1 if not projectable
	merged  []span
}

// Hidden syntax can surround visible text, but neither boundary may split
// a mapped grapheme. Check each passage before merging: adjacent partial
// ranges must not combine into a highlight that neither thread selected.
func (m *model) project() {
	h := &m.highlights
	h.targets = slices.Grow(h.targets[:0], len(m.view.Threads))
	spans := h.merged[:0]
	visible := m.find.indices
	for i := range m.view.Threads {
		h.targets = append(h.targets, point{row: -1})
		if len(visible) != 0 && visible[0] == i {
			visible = visible[1:]
		} else if i != m.active {
			continue
		}
		l := m.view.Threads[i].Location
		if l.State != "attached" || m.view.Threads[i].Unhighlighted {
			continue
		}
		first, ok := m.atByte(*l.Start)
		if !ok {
			continue
		}
		ch := cell(m.rows, first)
		if ch.Start < *l.Start || ch.Start >= *l.End {
			continue
		}
		if after, ok := m.atByte(*l.End); ok && cell(m.rows, after).Start < *l.End {
			continue
		}
		h.targets[i] = first
		spans = append(spans, span{*l.Start, *l.End})
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	merged := spans[:0]
	for _, s := range spans {
		if n := len(merged); n > 0 && merged[n-1].end >= s.start {
			merged[n-1].end = max(merged[n-1].end, s.end)
		} else {
			merged = append(merged, s)
		}
	}
	h.merged = merged
}
