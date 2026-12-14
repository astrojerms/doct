package tui

import (
	"crypto/sha256"
	"strings"

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// A picker follows a stable ID through refreshes. A confirmation, in contrast,
// freezes the entire intent, including the target guard and undo action ID.
type discussionPanel struct {
	trash   bool
	id      string
	index   int
	link    string
	pending session.Action
	warning []string
	stale   bool

	title, hint string
	lines       []string
	top         int
}

func (m *model) manage(key string) {
	if key == "A" {
		if m.view.Actor != nil {
			m.notice = "Not permitted · authenticated display name"
			return
		}
		m.draft = &draft{Action: session.Action{Op: "author"}}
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
		if len(t.Messages) == 0 {
			m.notice = "No messages in this thread"
			return
		}
		m.panel = &discussionPanel{}
		m.pick(0)
		return
	}
	c, _ := m.view.Control(t.ID)
	if (key == "u" || key == "U") && t.Unhighlighted && c.Undo == "" {
		m.notice = "No authorized undo available · use doct reattach to restore the mark"
		return
	}
	switch key {
	case "U":
		if t.Unhighlighted {
			m.notice = "Thread highlight removed · u to undo or use doct reattach"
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
	if p.trash {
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
		if p.link != "" {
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
	p.top = scroll(key, p.top, m.lastPanelPage())
	if p.pending.Op != "" {
		if key == p.confirmKey() && p.top == m.lastPanelPage() && m.height > 4 {
			return m.submit(p.pending)
		}
		return nil
	}
	if p.link != "" {
		return nil
	}
	switch key {
	case "n", "right":
		m.pick(1)
	case "p", "left":
		m.pick(-1)
	case "P", "u", "L", "E", "d":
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
		case m.readOnly() || !c.Manage || c.Guard == "":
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
	case op == "purge" && m.remote:
		m.notice = "Local path only"
		return
	case m.readOnly() || c.Guard == "":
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
	if d := m.draft; d != nil && d.Op == "edit" {
		c, ok := m.view.Control(d.ID)
		if !ok || !c.Manage || c.Guard != d.Guard {
			d.stale = true
		}
	}
	p := m.panel
	if p == nil {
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
			for i := range t.Messages {
				if t.Messages[i].ID == p.id {
					p.index = i
					if t.Messages[i].Deleted {
						p.link = ""
					}
					m.drawPanel()
					return
				}
			}
		}
	}
	m.panel, m.notice = nil, "Selection stale · choose again"
}

// An edit is an unchanged prefix followed by typed text. Keep only the user's
// input when leaving a stale edit, never a copy of a withdrawn message. The
// prefix can be recovered from a reselected message only if still identical.
type editTarget struct{ document, message string }
type savedEdit struct {
	prefix int
	digest [sha256.Size]byte
	typed  string
}

func (m *model) keepEdit(d *draft) {
	if d.prefix == d.original && len(d.Body) == d.prefix {
		return
	}
	if m.edits == nil {
		m.edits = make(map[editTarget]savedEdit)
	}
	m.edits[d.editTarget] = savedEdit{d.prefix, sha256.Sum256([]byte(d.Body[:d.prefix])), strings.Clone(d.Body[d.prefix:])}
	m.notice = "Draft kept · m then E on the same message · check before retry"
}

func (m *model) beginEdit(c review.Control, body string) {
	key := editTarget{m.view.DocumentID, c.ID}
	d := &draft{Action: m.guarded("edit", c), editTarget: key, original: len(body), prefix: len(body)}
	d.Body = body
	if saved, ok := m.edits[key]; ok {
		delete(m.edits, key)
		if saved.prefix <= len(body) && saved.digest == sha256.Sum256([]byte(body[:saved.prefix])) {
			d.prefix = saved.prefix
			d.Body = body[:saved.prefix] + saved.typed
			m.notice = "Recovered draft · check against current message before saving"
		} else {
			d.prefix, d.Body = 0, saved.typed
			m.notice = "Original changed · recovered typed text only · check before saving"
		}
	}
	m.panel, m.draft, m.threads = nil, d, true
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
		m.useDefault(name)
	}
}
