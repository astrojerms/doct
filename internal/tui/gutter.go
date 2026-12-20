package tui

import (
	"sort"
	"strconv"
	"strings"
)

func (m *model) activeSpan() span {
	if t := m.current(); t != nil && m.highlights.targets[m.active].row >= 0 {
		return span{*t.Location.Start, *t.Location.End}
	}
	return span{}
}

// Projection has already ruled out a boundary inside a mapped cell.
func (m *model) activeMark(start int) bool {
	s := m.activeSpan()
	return s.start <= start && start < s.end
}

func (m *model) threadMarker() string {
	return "[" + strconv.Itoa(m.active+1) + "]"
}

func (m *model) gutter(row int) string {
	pad := m.leftPad()
	if pad >= 2 && row >= 0 {
		if mark := m.marginMark(row); mark != "" {
			cells, style := 1, ruleStyle
			if mark == "›" {
				style = accentStyle
				if pad >= 4 && row == m.highlights.targets[m.active].row {
					if tag := m.threadMarker(); len(tag) < pad {
						mark, cells = tag, len(tag)
					}
				}
			}
			return strings.Repeat(" ", pad-1-cells) + style + mark + reset + " "
		}
	}
	return strings.Repeat(" ", pad)
}

func (m *model) marginMark(row int) string {
	// A typed target marks the containing preview once, never a generated
	// label, and never a text occurrence inside it.
	if m.highlights.mediaMarks[row] {
		if m.current() != nil && m.highlights.targets[m.active].row == row {
			return "›"
		}
		return "│"
	}
	spans := m.highlights.merged
	if len(spans) == 0 {
		return ""
	}
	// Use the actual interval starting at the first mapped cell. The end
	// of the preceding row could include hidden Markdown.
	r := m.rows[row]
	for _, ch := range r.Cells {
		if ch.Start < 0 {
			continue
		}
		if s := m.activeSpan(); s.start < r.through && ch.Start < s.end {
			return "›"
		}
		i := sort.Search(len(spans), func(i int) bool { return spans[i].end > ch.Start })
		if i < len(spans) && spans[i].start < r.through {
			return "│"
		}
		break
	}
	return ""
}
