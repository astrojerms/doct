package tui

import (
	"sort"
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

// A row can contain decoration before the first source cell, or no mapped
// cells at all. Look up its actual interval in the sorted, merged projection;
// testing only the preceding row's end would mark hidden Markdown as well.
func (m *model) gutter(row int) string {
	pad := m.leftPad()
	spans := m.highlights.merged
	if pad >= 2 && row >= 0 && row < len(m.rows) && len(spans) != 0 {
		r := m.rows[row]
		for _, ch := range r.Cells {
			if ch.Start < 0 {
				continue
			}
			if s := m.activeSpan(); s.start < r.through && ch.Start < s.end {
				return strings.Repeat(" ", pad-2) + "› "
			}
			i := sort.Search(len(spans), func(i int) bool { return spans[i].end > ch.Start })
			if i < len(spans) && spans[i].start < r.through {
				return strings.Repeat(" ", pad-2) + "│ "
			}
			break
		}
	}
	return strings.Repeat(" ", pad)
}
