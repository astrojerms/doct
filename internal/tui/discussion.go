package tui

// Position within one independently wrapped part of a message or thread.
// The zero value is the thread heading; a message ID alone is its byline.
type discussionPlace struct {
	message string
	part    discussionPart
	offset  int
}

type discussionPart int

const (
	discussionHeading discussionPart = iota
	discussionQuote
	discussionOriginal
	discussionGap
	discussionDetails
	discussionBody
	discussionEdit
	discussionEnd
)

type discussionScroll struct {
	threadPlace discussionPlace
	places      []discussionPlace
	threadRow   int // projected position before clamping to the viewport
}

// Record the first logical stop of each row as it's rendered. Reproject the
// original stop on every wrap, not the start of the row that now contains it.
func (s *discussionScroll) record(p discussionPlace) {
	want := s.threadPlace
	if p.message == want.message {
		// If an edit removes the part, fall back to this message's byline.
		heading := p.part == discussionHeading && p.offset == 0
		if heading && s.threadRow == 0 || p.part == want.part && p.offset <= want.offset {
			s.threadRow = len(s.places)
		}
	}
	s.places = append(s.places, p)
}

func (m *model) marginInset() string {
	if m.threadWidth >= 32 {
		return " "
	}
	return ""
}

func (m *model) clampDiscussion() {
	last := m.lastThreadPage()
	if m.threadPlace.part == discussionEnd {
		m.threadTop = last
	} else {
		m.threadTop = min(last, m.threadRow)
	}
}

func (m *model) latestDiscussion() {
	m.threadPlace = discussionPlace{part: discussionEnd}
	m.clampDiscussion()
}

func (m *model) scrollDiscussion(key string) {
	last := m.lastThreadPage()
	top := scroll(key, m.threadTop, last)
	switch key {
	case "pgup":
		top = max(0, m.threadTop-pageStep(m.threadHeight))
	case "pgdown":
		top = min(last, m.threadTop+pageStep(m.threadHeight))
	}
	// Home and End are explicit choices even if the entire thread fits.
	switch {
	case key == "G" || key == "end" || top == last && top > m.threadTop:
		m.latestDiscussion()
	case key == "g" || key == "home":
		m.threadPlace, m.threadRow, m.threadTop = discussionPlace{}, 0, 0
	case top != m.threadTop:
		m.threadPlace, m.threadRow, m.threadTop = m.places[top], top, top
	}
}
