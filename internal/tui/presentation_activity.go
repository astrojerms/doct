package tui

import (
	"fmt"
	"slices"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

// These are display-name matches, not authenticated messages from a host.
// Keep identities, never bodies, through reconnects, withdrawal and edits.
type replyAlert struct{ thread, message string }
type replyAlerts struct {
	seen    map[string]bool
	pending []replyAlert
	follow  replyAlert
}

func participated(t *session.Thread, name string) bool {
	if t.Author == name {
		return true
	}
	for i := range t.Messages {
		if msg := &t.Messages[i]; !msg.Deleted && msg.Author == name {
			return true
		}
	}
	for i := range t.Suggestions {
		if t.Suggestions[i].Author == name {
			return true
		}
	}
	return false
}

func isReply(t *session.Thread, i int, reviewer string) bool {
	msg := &t.Messages[i]
	return !msg.Deleted && msg.Author != reviewer && msg.Request == nil && msg.Response == nil && (i != 0 || !t.HasOpener())
}

func (m *model) trackReplies() {
	a := &m.replies
	initial := a.seen == nil
	if initial {
		a.seen = make(map[string]bool)
	}
	var wanted map[replyAlert]bool
	if len(a.pending) != 0 {
		wanted = make(map[replyAlert]bool, len(a.pending))
		for _, alert := range a.pending {
			wanted[alert] = false
		}
	}
	n := len(a.pending)
	for i := range m.view.Threads {
		t := &m.view.Threads[i]
		show := !initial && !t.Hidden() && participated(t, m.author)
		for j := range t.Messages {
			id := t.Messages[j].ID
			if show && isReply(t, j, m.author) {
				alert := replyAlert{t.ID, id}
				if !a.seen[id] {
					a.pending = append(a.pending, alert)
				} else if _, ok := wanted[alert]; ok {
					wanted[alert] = true
				}
			}
			a.seen[id] = true
		}
	}
	if n != 0 {
		a.pending = slices.DeleteFunc(a.pending, func(alert replyAlert) bool {
			visible, old := wanted[alert]
			return old && !visible
		})
	}
}

func (m *model) replyNotice(text string) {
	m.notice = text
	if m.questions != nil {
		m.questions.problem = text
	}
}

func (m *model) jumpReply() tea.Cmd {
	if !m.streaming || m.syncing || m.refreshErr != nil {
		m.replyNotice("Reconnect before visiting replies")
		return nil
	}
	if len(m.replies.pending) == 0 {
		m.replyNotice("No new replies")
		return nil
	}
	// Capture IDs, not the queue position or the body. If a read is already
	// in flight, refresh queues another one that starts after this action.
	m.replies.follow = m.replies.pending[0]
	return m.refresh()
}

// Only the last authorized snapshot can complete a jump. Changing reviewer
// resets the alerts, and trackReplies removes ineligible IDs before we get here.
func (m *model) finishReplyJump() {
	a := m.replies.follow
	m.replies.follow = replyAlert{}
	if len(m.replies.pending) == 0 || m.replies.pending[0] != a {
		m.replyNotice("Reply no longer visible")
		if m.batch.preview {
			m.batch.problem = m.notice
		}
		return
	}
	i := m.threadIndex(a.thread)
	t := &m.view.Threads[i]
	j := messageIndex(t, a.message)
	m.replies.pending = m.replies.pending[1:]
	m.batch.preview, m.batch.lines = false, nil
	m.questions = nil
	m.visitMessage(i, a.message)
	m.notice, m.noticeHint = fmt.Sprintf("Reply %d/%d · m details", j+1, len(t.Messages)), ""
}

func (m *model) hostStatus(width int) string {
	if !m.streaming || m.refreshErr != nil {
		return "Reconnecting · host activity unknown"
	}
	if m.syncing {
		return "Refreshing host activity…"
	}
	p := m.view.Presentation
	h := p.Host
	if h == nil || h.Phase == "disconnected" {
		label := "Manual"
		if h != nil {
			label = "Host disconnected"
		}
		const reminder = "Check my doct review"
		if full := label + " · Return to the original task and say: " + reminder; uniseg.StringWidth(full) <= width {
			return full
		}
		return label + " · " + reminder
	}
	last := p.Cursor
	if p.Finished {
		last-- // A finish is a durable event, not another question.
	}
	if h.Phase == "waiting" && h.Cursor < last {
		return fmt.Sprintf("Awaiting pickup · sent %d · host through %d", last, h.Cursor)
	}
	label := fmt.Sprintf("Host %s · cursor %d", h.Phase, h.Cursor)
	if h.Cursor < last {
		label += fmt.Sprintf(" · Awaiting pickup: %d", last)
	}
	return label
}

func (m *model) replyStatus() string {
	n := len(m.replies.pending)
	if n == 0 {
		return ""
	}
	count, separator := "1 new reply", " · "
	if m.width < 23 {
		count, separator = "1 reply", " "
		if n > 1 {
			count = fmt.Sprintf("%d replies", n)
		}
	} else if n > 1 {
		count = fmt.Sprintf("%d new replies", n)
	}
	action := "J jump"
	switch {
	case m.replies.follow.message != "":
		action = "Checking reply…"
	case m.draft != nil || m.mark != nil || m.editingAnswer():
		action = "J after editing"
		if len(count)+3+len(action) > m.width {
			action = "J later"
		}
	}
	return count + separator + action
}

func (m *model) reviewActivityRow() string {
	prefix := m.replyStatus()
	if prefix != "" {
		prefix += " · "
	}
	return surface(statusStyle, line(prefix+m.hostStatus(m.width-uniseg.StringWidth(prefix)), m.width), m.width)
}
