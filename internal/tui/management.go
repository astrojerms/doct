package tui

import (
	"crypto/sha256"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// A picker follows a stable ID through refreshes. A confirmation, in contrast,
// freezes the entire intent, including the target guard and undo action ID.
type discussionPanel struct {
	trash      bool
	threadOnly string // Inspect a bare highlight without selecting a message.
	recovery   bool
	detached   *keptText // Last look at the previous editor, only until this panel closes.
	id         string
	index      int
	link       string
	pending    session.Action
	warning    []string
	stale      bool
	activity   string
	items      []activityItem
	guard      string // Frozen whole-thread guard for the inspected proposal.
	code       string // One console attempt per inspection; empty once consumed.
	typed      int

	title, hint string
	lines       []string
	top         int
}

func messageIndex(t *session.Thread, id string) int {
	for i := range t.Messages {
		if t.Messages[i].ID == id {
			return i
		}
	}
	return -1
}

func (m *model) manage(key string) {
	if key == "A" {
		if m.view.Actor != nil {
			m.notice = "Not permitted · your signed-in account sets your name"
			return
		}
		m.draft = &draft{Action: session.Action{Op: "author"}}
		m.notice = "Default for this user in the CLI and terminal"
		return
	}
	if key != "m" && !m.canResolve() {
		m.notice = "Not permitted · only editors manage threads"
		return
	}
	if key == "T" {
		if len(m.view.Trash) == 0 {
			m.notice = "Trash empty"
			return
		}
		m.panel = &discussionPanel{trash: true}
		m.pick(0)
		return
	}
	t := m.current()
	if t == nil {
		m.notice = "No threads"
		return
	}
	if key == "m" {
		index := 0
		if id := m.find.message.id; id != "" {
			index = messageIndex(t, id)
			if index < 0 {
				m.notice = "Message disappeared · [ ] choose again"
				return
			}
		}
		m.visitCurrent()
		if len(t.Messages) == 0 {
			m.panel = &discussionPanel{threadOnly: t.ID}
			m.drawPanel()
		} else {
			m.panel = &discussionPanel{}
			m.pick(index)
		}
		return
	}
	c, _ := m.view.Control(t.ID)
	if (key == "u" || key == "U") && t.Unhighlighted && c.Undo == "" {
		m.notice = "No authorized undo available"
		if t.Target.IsZero() {
			m.notice += " · use doct reattach to restore the mark"
		}
		return
	}
	switch key {
	case "U":
		if t.Unhighlighted {
			m.notice = "Thread highlight removed · u to undo"
			if t.Target.IsZero() {
				m.notice += " or use doct reattach"
			}
			return
		}
		m.confirm("unhighlight", c, false)
	case "D":
		for i := range t.Suggestions {
			if t.Suggestions[i].Status == "pending" {
				m.notice = "Decide pending suggestion before deleting thread"
				return
			}
		}
		m.confirm("delete-thread", c, false)
	case "u":
		m.confirm("undo", c, false)
	}
}

func (m *model) pick(delta int) {
	p := m.panel
	if p.recovery {
		n := m.keptCount()
		p.index = (p.index + n + delta) % n
	} else if p.trash {
		n := len(m.view.Trash)
		p.index = (p.index + n + delta) % n
		p.id = m.view.Trash[p.index].ID
	} else {
		messages := m.current().Messages
		p.index = (p.index + len(messages) + delta) % len(messages)
		p.id = messages[p.index].ID
	}
	p.top = 0
	m.drawPanel()
}

func (m *model) panelKey(key string) tea.Cmd {
	p := m.panel
	if key == "esc" {
		if p.detached != nil {
			m.panel, m.notice = nil, "Dismissed previous draft"
		} else if p.link != "" && p.id != "" {
			p.link, p.top = "", 0
			m.drawPanel()
		} else {
			m.panel, m.notice = nil, "Cancelled"
		}
		return nil
	}
	if p.stale {
		return nil
	}
	if p.activity != "" {
		return m.activityKey(key)
	}
	if key == ">" && !p.trash && !p.recovery && p.detached == nil && p.link == "" && p.pending.Op == "" {
		m.openEvidence()
		return nil
	}
	p.top = scroll(key, p.top, m.lastPanelPage())
	if p.pending.Op != "" {
		if key == p.confirmKey() && p.top == m.lastPanelPage() && m.height > 4 {
			return m.submit(p.pending)
		}
		return nil
	}
	if p.link != "" || p.detached != nil || p.threadOnly != "" {
		return nil
	}
	if m.work != nil && !p.trash && !p.recovery {
		msg := &m.current().Messages[p.index]
		switch key {
		case "F":
			body := msg.Body
			if msg.Answer != nil && body == msg.Answer.Summary() {
				body = "" // A literal answer value isn't an authored link.
			}
			m.promptLink(body)
			return nil
		case "L", "b":
			if msg.Deleted {
				m.notice = "Message deleted"
				return nil
			}
			return m.shareTarget(key, msg.ID)
		}
	}
	switch key {
	case "n", "right":
		m.pick(1)
	case "p", "left":
		m.pick(-1)
	case "c", "a":
		if !p.trash && !p.recovery && m.current().Messages[p.index].Request != nil {
			if key == "c" {
				return m.collaborate("complete")
			}
			return m.collaborate("approve")
		}
	case "P", "u", "L", "E", "d":
		if p.recovery {
			return nil
		}
		c, _ := m.view.Control(p.id)
		switch {
		case key == "P":
			m.confirm("purge", c, p.trash)
		case key == "u":
			m.confirm("undo", c, p.trash)
		case p.trash:
			m.notice = "Restore the thread first"
		case m.current().Messages[p.index].Deleted:
			m.notice = "Message deleted"
		case key == "L":
			link, err := m.view.MessageLink(m.target, p.id)
			if err != nil {
				m.notice = err.Error()
				return nil
			}
			p.link, p.top = link, 0
			m.drawPanel()
		case !m.allowed("edit") || !c.Manage || c.Guard == "":
			m.notice = "Not permitted to change this message"
		case key == "E":
			m.beginEdit(c, m.current().Messages[p.index].Body)
		case key == "d":
			m.confirm("delete", c, false)
		}
	}
	return nil
}

func (m *model) guarded(op string, c review.Control) session.Action {
	return session.Action{Op: op, ID: c.ID, Guard: c.Guard, Revision: m.view.Revision, Instance: m.view.Instance}
}

func (m *model) confirm(op string, c review.Control, trash bool) {
	a := m.guarded(op, c)
	switch {
	case op == "purge" && (m.remote || m.work != nil):
		m.notice = "Local path only"
		return
	case !m.allowed(op) || c.Guard == "":
		m.notice = "Not permitted · no available action"
		return
	case op == "undo":
		if c.Undo == "" {
			m.notice = "No authorized undo available"
			return
		}
		a.Undo = c.Undo
	case op == "purge":
		if !c.Purge {
			m.notice = "No retained history available"
			return
		}
	case !c.Manage:
		m.notice = "Not permitted to change this target"
		return
	}
	p := &discussionPanel{id: c.ID, pending: a, trash: trash}
	if m.panel != nil {
		p.index = m.panel.index
	}
	m.panel = p
	m.warning(func(s string) { p.warning = append(p.warning, s) })
	m.drawPanel()
}

func (p *discussionPanel) confirmKey() string {
	if p.pending.Op == "purge" {
		return "Y"
	}
	return "y"
}

func (m *model) refreshManagement(switched bool) {
	if d := m.draft; d != nil && d.Collaboration() {
		t := m.current()
		if t == nil || t.ID != d.thread || threadGuard(t) != d.Guard || !m.allowed(d.Op) {
			d.markStale()
		}
	}
	if d := m.draft; d != nil && d.Op == "edit" {
		c, ok := m.view.Control(d.ID)
		if !ok || !c.Manage || c.Guard != d.Guard {
			d.markStale()
		}
	}
	p := m.panel
	if p == nil || p.detached != nil {
		return
	}
	if p.recovery {
		if p.index < len(m.edits) {
			m.drawPanel()
		}
		return
	}
	if p.activity != "" {
		m.refreshActivity(switched)
		return
	}
	if p.link != "" && p.id == "" {
		if _, err := catalog.Follow(m.view, p.link); err != nil {
			m.panel, m.notice = nil, "Link stale · choose again"
		}
		return
	}
	if a := p.pending; a.Op != "" {
		c, ok := m.view.Control(a.ID)
		allowed := c.Manage
		switch a.Op {
		case "undo":
			allowed = c.Undo == a.Undo
		case "purge":
			allowed = c.Purge
		}
		if !ok || !allowed || c.Guard != a.Guard {
			p.stale = true
		}
		return
	}
	if !switched {
		if p.trash {
			for i := range m.view.Trash {
				if m.view.Trash[i].ID == p.id {
					p.index = i
					m.drawPanel()
					return
				}
			}
		} else if t := m.current(); t != nil {
			if p.threadOnly == t.ID {
				// An incoming reply is not a message the reader selected.
				m.drawPanel()
				return
			}
			if i := messageIndex(t, p.id); i >= 0 {
				p.index = i
				if t.Messages[i].Deleted {
					p.link = ""
				}
				m.drawPanel()
				return
			}
		}
	}
	m.panel, m.notice = nil, "Selection stale · choose again"
}

// Recovery is independent of the current selection. Only reselecting the
// original message with fresh authority can turn a saved edit into a write.
type editTarget struct{ document, thread, message string }
type savedEdit struct {
	editTarget
	body        string // Only the reviewer's typing, even before a workspace handoff.
	prefill     []sourceSpan
	original    [sha256.Size]byte
	unconfirmed bool
}

// The current snapshot, never private history, supplies inherited text.
// A fresh guard is still required before opening an editor on this message.
func (e savedEdit) recover(current string) (string, bool) {
	if len(e.prefill) == 0 {
		return e.body, true
	}
	if sha256.Sum256([]byte(current)) != e.original {
		return e.body, false
	}
	var b strings.Builder
	tail := e.body
	for _, s := range e.prefill {
		n := s.at - b.Len()
		b.WriteString(tail[:n])
		tail = tail[n:]
		b.WriteString(current[s.from : s.from+s.size])
	}
	b.WriteString(tail)
	return b.String(), true
}

func (m *model) editPreview(e savedEdit) string {
	if i := m.threadIndex(e.thread); i >= 0 {
		t := &m.view.Threads[i]
		if j := messageIndex(t, e.message); j >= 0 && !t.Messages[j].Deleted {
			if body, ok := e.recover(t.Messages[j].Body); ok {
				return body
			}
		}
	}
	if e.body == "" {
		return "Original unavailable · deletion only, no typed text"
	}
	return e.body
}

func (d *draft) markStale() {
	if !d.stale && d.Op == "edit" {
		if sha256.Sum256([]byte(d.Body)) == d.original {
			d.Body, d.prefill = "", nil
		} else {
			// Discard the prefill now, including any fragments on the far
			// side of the caret. Keep offsets for explicit same-body recovery.
			d.Body = d.typedText()
		}
		d.tail = 0
	}
	d.stale, d.confirming = true, false
}

func (m *model) keepEdit(d *draft) {
	if d.Body == "" && len(d.prefill) == 0 || !d.stale && sha256.Sum256([]byte(d.Body)) == d.original {
		return
	}
	m.edits = append(m.edits, savedEdit{editTarget: d.editTarget, body: d.typedText(), prefill: d.prefill, original: d.original, unconfirmed: d.unconfirmed})
	m.notice = "Draft kept · R read-only · m then E on same message to retry"
}

func (m *model) beginEdit(c review.Control, body string) {
	key := editTarget{m.view.DocumentID, m.current().ID, c.ID}
	d := &draft{Action: m.guarded("edit", c), editTarget: key, original: sha256.Sum256([]byte(body))}
	d.Body = body
	if body != "" {
		d.prefill = []sourceSpan{{size: len(body)}}
	}
	for i, saved := range m.edits {
		if saved.editTarget != key {
			continue
		}
		m.edits = slices.Delete(m.edits, i, i+1)
		if recovered, ok := saved.recover(body); ok {
			d.prefill, d.Body = saved.prefill, recovered
			m.notice = "Recovered draft · check against current message before saving"
		} else {
			d.prefill, d.Body = nil, recovered
			m.notice = "Original changed · recovered typed text only · check before saving"
		}
		break
	}
	m.panel, m.draft, m.threads = nil, d, true
	m.threadPlace = discussionPlace{message: c.ID}
	m.wrapDiscussion()
}

func (m *model) useDefault(name string) {
	if name == "" {
		name = "local"
	}
	m.author = name
}

func (m *model) saveAuthor(name string) {
	if err := preferences.SetAuthor(name); err != nil {
		m.notice = "Cannot set author: " + err.Error()
		return
	}
	m.draft, m.notice = nil, "Author saved"
	if name == "" {
		m.notice = "Author cleared"
	}
	if m.fixedAuthor {
		m.notice += " · --author or DOCT_AUTHOR still overrides the default"
	} else {
		old := m.author
		m.useDefault(name)
		if old != m.author {
			m.rebindReviewer()
		}
	}
}

// A new reviewer gets a fresh profile, not a different discussion target.
func (m *model) rebindReviewer() {
	m.presence.end()
	m.dropComparison() // Even a change back to the previous name.
	id := ""
	if t := m.current(); t != nil {
		id = t.ID
	}
	m.bindProfile()
	m.find.clearFilters()
	m.refreshFind(id, false, false)
	m.project()
	m.wrapDiscussion()
}
