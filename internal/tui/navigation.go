package tui

import (
	"cmp"
	"slices"
	"sort"

	"github.com/astrojerms/doct/internal/artifact"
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

// readingOffset is for navigation only. A spacer borrows the next passage
// or construct, falling back to the previous one at EOF. Only the cursor
// needs this walk; through alone cannot distinguish consecutive drawings.
func (rows Rows) readingOffset(p point, raw bool) int {
	if len(rows) == 0 {
		return 0
	}
	row := rows[p.row]
	if row.origin >= 0 && cell(rows, p).Start < 0 && (raw || len(row.Cells) != 0) {
		return row.origin
	}
	for i := p.row; i < len(rows); i++ {
		row := rows[i]
		if rows.hasText(i) {
			// Prefer the text introduced by a marker, or the last mapped
			// cell on this row for a trailing decoration.
			for _, ch := range row.Cells[p.col:] {
				if ch.Start >= 0 {
					return ch.Start
				}
			}
			return row.through - 1
		}
		if offset, ok := row.constructOffset(); ok {
			return offset
		}
		p.col = 0
	}
	for i := p.row - 1; i >= 0; i-- {
		if rows.hasText(i) {
			return rows[i].through - 1
		}
		if offset, ok := rows[i].constructOffset(); ok {
			return offset
		}
	}
	return 0
}

func (rows Rows) hasText(i int) bool {
	return rows[i].through > 0 && (i == 0 || rows[i].through > rows[i-1].through)
}

func (r Row) constructOffset() (int, bool) {
	if r.media.end > 0 {
		return r.media.start, true
	}
	return r.origin, r.panel && r.origin >= 0
}

// Media intervals are for navigation, never atByte, Range or selection.
// Keep a sparse index so following many discussions doesn't scan the page
// for each one, even when no mapped text follows the last drawing.
type mediaBlock struct {
	span
	first, last int
}

// Locate the current code caption during the media pass. Unlike diagrams
// and images, ordinary code blocks are unbounded and need no retained index.
func (m *model) layout(offset int) int {
	m.pageWidth, m.pageCompact = m.textWidth(), m.compact()
	m.rows = layoutPage(m.view.Path, m.view.Markdown, m.pageWidth, m.raw, m.pageCompact, m.previews())
	h := &m.highlights
	h.media = h.media[:0]
	if m.raw {
		return -1
	}
	caption := -1
	for i := range m.rows {
		if caption < 0 && m.rows[i].origin == offset {
			caption = i
		}
		s := m.rows[i].media
		if s.end == 0 {
			continue
		}
		if n := len(h.media); n > 0 && h.media[n-1].span == s {
			h.media[n-1].last = i
		} else {
			h.media = append(h.media, mediaBlock{s, i, i})
		}
	}
	return caption
}

func (m *model) mediaAt(offset int) (mediaBlock, bool) {
	blocks := m.highlights.media
	i := sort.Search(len(blocks), func(i int) bool { return blocks[i].end > offset })
	if i < len(blocks) && blocks[i].start <= offset {
		return blocks[i], true
	}
	return mediaBlock{}, false
}

func (m *model) inDrawing(offset int) bool {
	b, ok := m.mediaAt(offset)
	return ok && m.rows[b.first].drawing
}

// Prefer the exact statement of a focused member over the containing fence.
// Never take an offset from a different drawing, a stale draft or a label.
func (m *model) readingOffset() int {
	if len(m.rows) != 0 && m.rows[m.cursor.row].drawing {
		s := m.rows[m.cursor.row].media
		if d := m.draft; d != nil && !d.stale && !d.Target.IsZero() {
			if start, end, ok := artifact.Lookup(m.view.Artifacts, d.Target); ok && start >= s.start && end <= s.end {
				return start
			}
		} else if t := m.current(); t != nil && !t.Target.IsZero() && !t.Unhighlighted &&
			t.Location.State == "attached" && *t.Location.Start >= s.start && *t.Location.End <= s.end &&
			m.cursor.col == 0 && (m.cursor.row == 0 || m.rows[m.cursor.row-1].media != s) {
			return *t.Location.Start
		}
	}
	return m.rows.readingOffset(m.cursor, m.raw)
}

func (m *model) reflowCursor(old Rows, cursor Cell, offset, caption int) point {
	if len(old) == 0 {
		return m.firstPoint()
	}
	previous := old[m.cursor.row]
	if caption >= 0 {
		if previous.panel && previous.origin == offset {
			// Keep the cursor within a wrapped caption on resize.
			for i := m.cursor.row; i > 0 && old[i-1].origin == offset && caption+1 < len(m.rows) && m.rows[caption+1].origin == offset; i-- {
				caption++
			}
			return point{caption, min(m.cursor.col, max(0, len(m.rows[caption].Cells)-1))}
		}
		return point{row: caption}
	}
	if m.raw && cursor.Start < 0 && !previous.panel && previous.origin >= 0 {
		// Even an empty raw line has its own source position.
		return m.rawLine(offset)
	}
	p, found := m.atByte(offset)
	if b, ok := m.mediaAt(offset); ok && (!found || cell(m.rows, p).Start > offset) {
		r := b.first
		if old[m.cursor.row].media == b.span && old[m.cursor.row].drawing == m.rows[r].drawing {
			// Keep a tall drawing's visible portion through a resize.
			for i := m.cursor.row; i > 0 && r < b.last && old[i-1].media == b.span; i-- {
				r++
			}
			return point{r, min(m.cursor.col, max(0, len(m.rows[r].Cells)-1))}
		}
		return point{row: r}
	}
	if found {
		return p
	}
	if end := m.rows[len(m.rows)-1].through; end > 0 {
		// Stay by the last visible text if no mapped cell follows the
		// cursor, including when a narrow window clips the final glyph.
		p, _ := m.atByte(end - 1)
		return p
	}
	r := min(m.cursor.row, len(m.rows)-1)
	return point{r, min(m.cursor.col, max(0, len(m.rows[r].Cells)-1))}
}

func (m *model) reflow() {
	old := m.rows
	cursor := cell(old, m.cursor)
	offset := m.readingOffset()
	caption := m.layout(offset)
	if hit := m.find.jump; hit != nil {
		// A wider layout can replace literal source with a drawing. Check
		// the whole range again, not just the old cursor's first cell.
		p, ok := m.sourcePoint(hit.start, hit.end, false)
		if !ok {
			m.raw = true
			m.layout(hit.start)
			p, _ = m.sourcePoint(hit.start, hit.end, false)
		}
		m.project()
		m.goTo(p)
		m.rangeHint(hit.start, hit.end)
		return
	}
	// A narrow fallback can expose statements which a wider drawing would
	// hide. Preserve the passage under the cursor, not a discussion the
	// reader has left. Raw rows have no media, so an explicit t still wins.
	if cursor.Start >= 0 {
		hidden := m.inDrawing(cursor.Start)
		selection := m.mark != nil && (hidden || m.inDrawing(cell(old, *m.mark).Start))
		hit := hidden && m.find.showMatch && m.find.atSource != 0
		t := m.current()
		followed := hidden && old[m.cursor.row].media.end > 0 && t != nil &&
			t.Target.IsZero() && !t.Unhighlighted && t.Location.State == "attached" &&
			*t.Location.Start <= cursor.Start && cursor.End <= *t.Location.End
		if selection || hit || followed {
			m.raw = true
			caption = m.layout(offset)
			if selection && m.draft == nil {
				m.notice = "Selection in raw source · Esc to cancel"
			}
		}
	}
	m.project()
	p := m.reflowCursor(old, cursor, offset, caption)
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

func (m *model) firstPoint() point {
	// Code captions precede the first mapped cell and are not indexed media.
	if m.rows[0].panel {
		return point{}
	}
	first, found := m.atByte(0)
	if blocks := m.highlights.media; len(blocks) != 0 && (!found || blocks[0].first < first.row) {
		return point{row: blocks[0].first}
	}
	return first
}

func (m *model) move(key string) {
	p := &m.cursor
	switch key {
	case "j", "down", "k", "up", "pgdown", "pgup":
		page := key == "pgdown" || key == "pgup"
		delta := 1
		if page {
			delta = pageStep(m.docHeight)
		}
		if key == "k" || key == "up" || key == "pgup" {
			delta = -delta
		}
		if page {
			m.top = max(0, min(m.top+delta, len(m.rows)-m.docHeight))
		}
		p.row = max(0, min(p.row+delta, len(m.rows)-1))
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
		*p = m.firstPoint()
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
	// Only an explicit visit reveals a hidden text discussion. Repainting
	// or toggling back to the drawing must not force raw mode again.
	t := m.current()
	l := t.Location
	if t.Target.IsZero() && !t.Unhighlighted && l.State == "attached" &&
		(m.inDrawing(*l.Start) || m.inDrawing(*l.End-1)) {
		m.raw = true
		m.reflow()
	}
	m.threadPlace = discussionPlace{message: m.find.message.id}
	m.wrapDiscussion()
	m.followThread()
}

func (m *model) followThread() {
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
	m.goTo(p)
}

// Leave room below a drawing's header when jumping into it from above.
func (m *model) goTo(p point) {
	m.cursor = p
	if s := m.rows[p.row].media; s.end > 0 && m.docHeight > 0 {
		if b, ok := m.mediaAt(s.start); ok {
			m.top = max(m.top, b.last-m.docHeight+1)
		}
	}
	m.trackColumn()
	m.follow()
}

func (m *model) lastThreadPage() int {
	return max(0, len(m.discussion)-m.threadHeight)
}

// Leave one row of context between pages when the viewport has room.
func pageStep(height int) int { return max(1, height-1) }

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
	targets    []point // first mapped cell or typed media header; row -1 if absent
	merged     []span
	media      []mediaBlock
	mediaMarks map[int]bool // typed margin cues, never cell highlights
}

// Hidden syntax can surround visible text, but neither boundary may split
// a mapped grapheme. Check each passage before merging: adjacent partial
// ranges must not combine into a highlight that neither thread selected.
func (m *model) project() {
	h := &m.highlights
	h.targets = slices.Grow(h.targets[:0], len(m.view.Threads))
	clear(h.mediaMarks)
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
		if !ok || cell(m.rows, first).Start >= *l.End {
			if !m.view.Threads[i].Target.IsZero() {
				if b, found := m.mediaAt(*l.Start); found && *l.End <= b.end {
					h.targets[i] = point{row: b.first}
					if h.mediaMarks == nil {
						h.mediaMarks = make(map[int]bool)
					}
					h.mediaMarks[b.first] = true
				}
			}
			continue
		}
		if cell(m.rows, first).Start < *l.Start {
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
