package tui

import (
	"sort"
	"strings"
)

// A single pane can be intentional (solo) or a temporary collapse of Review.
// The active pane always determines which one is visible, including after a
// search, a jump to a message, recovery of a draft or Escape.
type geometry struct {
	width, height             int
	docWidth, docHeight       int
	threadWidth, threadHeight int
	split, single, solo       bool
}

func panes(width, height int, solo bool) geometry {
	g := geometry{width: width, height: height, solo: solo}
	g.split = !solo && width >= 80
	g.single = !g.split
	g.docWidth, g.threadWidth = width, width
	if g.split {
		g.threadWidth = width * 2 / 5
		g.docWidth = width - g.threadWidth - 3 // divider
	}
	// Banner, pane heading, status and hint. Extra input lines take space
	// from both panes, never from a full-screen panel or confirmation.
	g.docHeight, g.threadHeight = max(0, height-4), max(0, height-4)
	return g
}

func (m *model) modeName() string {
	if !m.solo {
		return "Review"
	}
	if m.threads {
		return "Focus"
	}
	return "Reader"
}

func (m *model) focusDiscussion() {
	if m.single {
		m.threads = true
	}
}

// Only an explicit visit acknowledges the discussion. In a selection or
// draft Tab is a way to look around without leaving the current operation.
func (m *model) readingCommand(key string) bool {
	recolor := false
	switch key {
	case "tab":
		m.threads = !m.threads
		if m.threads && m.mark == nil && m.draft == nil && m.threadHeight > 0 {
			m.visitCurrent()
		}
		return true
	case "ctrl+l":
		switch m.modeName() {
		case "Review":
			m.solo, m.threads = true, true
		case "Focus":
			m.threads = false
		case "Reader":
			m.solo = false
		}
	case "view:review":
		m.solo = false
	case "view:reader", "view:focus":
		m.solo, m.threads = true, key == "view:focus"
	case "density:automatic", "density:comfortable", "density:compact":
		m.reader.Density = strings.TrimPrefix(key, "density:")
		m.notice = "Density: " + m.reader.Density
	case "theme:system", "theme:light", "theme:dark":
		theme := strings.TrimPrefix(key, "theme:")
		recolor = theme != m.reader.Theme
		m.reader.Theme, m.notice = theme, "Theme: "+theme
	default:
		return false
	}
	m.arrange(m.width, m.height, recolor)
	return true
}

func (m *model) compact() bool {
	switch m.reader.Density {
	case "comfortable":
		return false
	case "compact":
		return true
	}
	return m.width < 80 || m.height < 18
}

func (m *model) textWidth() int {
	width := m.docWidth
	// On very narrow screens give even the gutter back to the text.
	if width >= 20 && !m.compact() {
		width -= 5
	} else if width >= 8 {
		width -= 3
	}
	if m.reader.Width > 0 {
		width = min(width, m.reader.Width)
	} else if !m.raw {
		width = min(width, 76)
	}
	return width
}

func (m *model) leftPad() int {
	return (m.docWidth - m.pageWidth + 1) / 2
}

func (m *model) resize(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	m.arrange(w, h, false)
	m.helpTop = 0
	if m.batch != nil && m.batch.preview {
		m.drawReview(false)
	}
	if m.panel != nil {
		m.panel.top = 0
		m.drawPanel()
	}
}

// Remember a position within one message, not an absolute row number in
// all the preceding messages. Rewrapping the same thread keeps their order.
type discussionPlace struct {
	message, offset, extent int
	end, selected           bool
}

func (m *model) messageBounds(index int) (start, end int) {
	if index >= 0 {
		start = m.messageRows[index]
	}
	end = len(m.discussion)
	if index+1 < len(m.messageRows) {
		end = m.messageRows[index+1]
	}
	return start, end
}

func (m *model) place() discussionPlace {
	i := sort.Search(len(m.messageRows), func(i int) bool { return m.messageRows[i] > m.threadTop }) - 1
	start, end := m.messageBounds(i)
	return discussionPlace{
		message: i, offset: m.threadTop - start, extent: end - start,
		end:      m.threadTop > 0 && m.threadTop == m.lastThreadPage(),
		selected: m.find.message.id != "" && m.find.messageTop >= m.threadTop && m.find.messageTop < m.threadTop+m.threadHeight,
	}
}

func (m *model) restorePlace(p discussionPlace) {
	last := m.lastThreadPage()
	if p.end {
		m.threadTop = last
	} else if p.extent > 0 {
		start, end := m.messageBounds(p.message)
		m.threadTop = min(last, start+p.offset*(end-start)/p.extent)
	}
	if p.selected && (m.find.messageTop < m.threadTop || m.find.messageTop >= m.threadTop+m.threadHeight) {
		m.threadTop = min(m.find.messageTop, last)
	}
}

func (m *model) arrange(w, h int, recolor bool) {
	old := m.geometry
	place := m.place()
	m.geometry = panes(w, h, m.solo)
	if len(m.rows) == 0 {
		return
	}
	if w == old.width && h == old.height {
		m.docHeight, m.threadHeight = old.docHeight, old.threadHeight
	} else if m.draft != nil {
		height := max(0, h-4-m.composerExtra())
		m.docHeight, m.threadHeight = height, height
	}
	spacing := m.pageCompact != m.compact()
	reflow := m.pageWidth != m.textWidth() || spacing && !m.raw
	if reflow {
		m.reflow()
	} else {
		m.pageCompact = m.compact()
		m.follow()
	}
	if old.threadWidth != m.threadWidth || spacing || recolor || reflow {
		m.wrapDiscussion()
	}
	m.restorePlace(place)
}

func (m *model) fitComposer() {
	height := max(0, m.height-4-m.composerExtra())
	if height == m.docHeight {
		return
	}
	place := m.place()
	m.docHeight, m.threadHeight = height, height
	m.follow()
	m.restorePlace(place)
}
