package tui

import (
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/session"
)

func (m *model) presenceCommand(key string) {
	p := &m.presence
	if !m.canParticipate() {
		return
	}
	switch {
	case key == "presence:join" && p.done == nil:
		if !session.ValidPresenceName(m.reviewer()) {
			m.notice = "Invalid presence name · use 1–256 bytes without controls or outer spaces"
			return
		}
		m.inspection++
		*p = presenceState{open: true, confirm: true}
	case key == "presence:list" && p.stop != nil:
		p.open, p.top = true, 0
	case key == "presence:leave" && p.stop != nil:
		p.end()
		p.status = "Leaving…"
		return
	default:
		// The palette keeps its original choices during a refresh. Never
		// let Enter turn a stale leave or list request into a new join.
		m.notice = "Presence ended"
		return
	}
	m.drawPresence()
}

func (m *model) presenceHeight() int {
	if m.presence.confirm {
		return max(0, m.height-2)
	}
	return max(0, m.height-3)
}

func (m *model) drawPresence() {
	p := &m.presence
	p.lines = nil
	if p.confirm {
		p.lines = wrap(nil, "Name: "+Safe(m.reviewer()), m.width)
		p.lines = wrap(p.lines, "Visible to participants\nin this document", m.width)
		if m.view.Actor == nil {
			p.lines = wrap(p.lines, "Unverified name", m.width)
		}
	} else {
		// Keep every untrusted name behind a fixed marker, including on
		// continuation rows. A duplicate or literal "You: …" is not self.
		for _, self := range []bool{true, false} {
			for _, participant := range p.list {
				if participant.Self != self {
					continue
				}
				marker, indent := "  • ", 4
				if self {
					marker, indent = "You: ", 5
				}
				first := len(p.lines)
				p.lines = wrap(p.lines, Safe(participant.Name), max(1, m.width-indent))
				for i := first; i < len(p.lines); i++ {
					p.lines[i] = marker + p.lines[i]
					marker = "  │ "
				}
			}
		}
	}
	p.top = min(p.top, max(0, len(p.lines)-m.presenceHeight()))
}

func (m *model) presenceKey(key string) {
	p := &m.presence
	last := max(0, len(p.lines)-m.presenceHeight())
	switch key {
	case "esc", ":":
		if p.confirm {
			m.notice = "Cancelled"
		}
		p.open, p.confirm, p.lines = false, false, nil
		if key == ":" {
			m.openCommands()
		}
	case "y":
		// A held palette Enter can repeat even after the prompt is visible.
		if !p.confirm || !m.decisionDisplayed() || m.keyFrame.prefix(m.inspection) < len(p.lines) {
			return
		}
		if !m.streaming || m.refreshErr != nil || m.syncing {
			return
		}
		m.joinPresence()
	case " ", "space", "pgdown":
		if shown := m.keyFrame.prefix(m.inspection); p.confirm && p.top > shown {
			p.top = shown
		} else {
			p.top = min(last, p.top+m.presenceHeight())
		}
	default:
		p.top = scroll(key, p.top, last)
	}
}

func (m *model) presenceScreen() string {
	p := &m.presence
	rows := make([]string, m.height)
	if m.width < 12 || m.height < 4 {
		rows[0] = line("Need 12×4 · Esc", m.width)
		return strings.Join(rows, "\n")
	}
	n := m.presenceHeight()
	if p.confirm {
		end := min(len(p.lines), p.top+n)
		copy(rows[1:1+n], p.lines[p.top:end])
		hint, confirm := "j/k scroll · Esc cancel", 0
		if !m.streaming || m.refreshErr != nil || m.syncing {
			hint = "Disconnected · Esc cancel"
		} else if end == len(p.lines) {
			if p.top > m.display.Load().prefix(m.inspection) {
				hint = "Space to read · Esc cancel"
			} else {
				hint, confirm = "y join · Esc cancel", 1
			}
		}
		// As for review submission, a burst of input cannot consent to a
		// name or audience that has not yet reached the terminal.
		rows[0] = fmt.Sprintf(frameFormat, m.inspection, m.width, m.height, p.top, end, confirm) + line("Join presence?", m.width)
		rows[m.height-1] = line(hint, m.width)
	} else {
		header := "Live participants"
		status := p.status
		hint := "Esc back · :Join presence"
		if p.stop != nil {
			hint = "j/k · Esc back · :Leave presence"
		}
		if len(p.lines) != 0 {
			header += fmt.Sprintf(" %d/%d", p.top+1, len(p.lines))
			if m.view.Actor == nil {
				if m.width < len([]rune("Joined · Unverified")) {
					header, status = status, "Unverified"
				} else {
					status += " · Unverified"
				}
			}
			copy(rows[2:2+n], p.lines[p.top:])
		} else if p.stop == nil {
			status = "List unavailable"
			copy(rows[2:2+n], wrap(nil, p.status, m.width))
		} else if p.status == "Disconnected" {
			copy(rows[2:2+n], wrap(nil, "List unavailable · retrying", m.width))
		}
		rows[0] = line(header, m.width)
		rows[1] = line(status, m.width)
		rows[m.height-1] = line(hint, m.width)
	}
	return strings.Join(rows, "\n")
}
