package tui

import "strings"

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
	// Keep at least 73 columns for the document and 36 for a conversation.
	// Below that, Tab gives the focused pane the full reading area.
	const splitWidth = 112
	g.split = !solo && width >= splitWidth
	g.single = !g.split
	g.docWidth, g.threadWidth = width, width
	if g.split {
		g.threadWidth = 36 + (width-splitWidth)/2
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
	case "images:toggle":
		m.hidePreviews = !m.hidePreviews
		m.notice = "Image previews enabled"
		if m.hidePreviews {
			m.notice = "Image previews hidden"
		}
		if !m.raw {
			m.reflow()
		}
		return true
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
	switch {
	case width >= 48:
		width -= 6 // Five gutter cells and at least one trailing cell.
	case width >= 20 && !m.compact():
		width -= 5
	case width >= 8:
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
	inset := (m.docWidth - m.pageWidth + 1) / 2
	if m.docWidth >= 48 {
		return max(5, inset)
	}
	return inset
}

func (m *model) resize(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	m.arrange(w, h, false)
	if d := m.draft; d != nil && d.recipientView > 0 {
		d.recipientView = min(d.recipientView, d.recipientLast(w)+1)
	}
	if m.quitPending && m.draftPost == nil && m.quitChecking == nil {
		m.resetDraftQuitCode()
	}
	m.helpTop = 0
	if m.presence.open {
		if m.presence.confirm {
			m.inspection++
			m.presence.top = 0
		}
		m.drawPresence()
	}
	if m.batch != nil && m.batch.preview {
		m.drawReview(false)
	}
	if m.editingAnswer() {
		m.focusAnswer()
	} else if m.questions != nil {
		m.questions.lines = nil
	}
	if m.batch != nil && m.batch.dialog.lines != nil {
		m.drawReviewDialog()
	}
	if m.panel != nil {
		m.panel.top = 0
		m.drawPanel()
	}
	if m.compare != nil {
		m.layoutCompare()
	}
}

func (m *model) arrange(w, h int, recolor bool) {
	old := m.geometry
	m.geometry = panes(w, h, m.solo)
	if len(m.rows) == 0 {
		return
	}
	height := m.paneHeight()
	m.docHeight, m.threadHeight = height, height
	spacing := m.pageCompact != m.compact()
	reflow := m.pageWidth != m.textWidth() || !m.raw && (spacing || recolor && len(m.images) != 0)
	if reflow {
		m.reflow()
	} else {
		m.pageCompact = m.compact()
		m.follow()
	}
	if old.threadWidth != m.threadWidth || spacing || recolor || reflow {
		m.wrapDiscussion()
	} else {
		m.clampDiscussion()
	}
}

// Keep space above the article and the discussion outside the cursor and
// scroll ranges. Full-screen inspectors always retain their entire viewport.
func (m *model) paneGap() int {
	if !m.compact() && m.height >= 18 {
		return 1
	}
	return 0
}

func (m *model) reviewBar() bool { return m.batch != nil && m.height >= 8 }

func (m *model) paneHeight() int {
	height := m.height - 4 - m.composerExtra() - m.paneGap()
	if m.reviewBar() {
		height--
	}
	return max(0, height)
}

func (m *model) fitComposer() {
	height := m.paneHeight()
	if height == m.docHeight {
		return
	}
	m.docHeight, m.threadHeight = height, height
	m.follow()
	m.clampDiscussion()
}
