package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/review"
)

func (m *model) lastPanelPage() int {
	return max(0, len(m.panel.lines)-max(0, m.height-4))
}

func (m *model) drawPanel() {
	p := m.panel
	if p.stale {
		return
	}
	p.lines = nil
	add := func(s string) { p.lines = wrap(p.lines, s, m.width) }
	switch {
	case p.detached != nil:
		p.title = "Draft · read-only · previous review"
		if p.detached.unconfirmed {
			add("Unconfirmed · check review before retry")
		}
		add(p.detached.body)
	case p.recovery:
		p.title = fmt.Sprintf("Kept draft %d/%d · read-only", p.index+1, m.keptCount())
		if p.index < len(m.edits) {
			edit := m.edits[p.index]
			add(fmt.Sprintf("Message %q in thread %q", edit.message, edit.thread))
			add(fmt.Sprintf("Document %q", edit.document))
			if edit.unconfirmed {
				add("Unconfirmed · check review before retry")
			}
			add("")
			add(m.editPreview(edit))
		} else {
			d := m.kept[p.index-len(m.edits)]
			switch {
			case !d.reselect:
				add("Text only · no target")
			case d.thread != "":
				add(fmt.Sprintf("Reply to thread %q", d.thread))
			case d.typed:
				add("Artifact comment · Y to select again")
			default:
				add(fmt.Sprintf("Comment at byte %d", d.start))
			}
			if d.text.unconfirmed {
				add("Unconfirmed · check review before retry")
			}
			add("")
			add(d.text.body)
		}
		p.hint = "Select text to copy · g/G top/end"
	case p.activity == "Proposal":
		m.drawProposal(add)
	case p.activity != "":
		m.drawActivity(add)
	case p.pending.Op != "":
		for _, s := range p.warning {
			add(s)
		}
	case p.threadOnly != "":
		t := m.current()
		p.title = "Thread details"
		p.hint = "Read-only"
		add(fmt.Sprintf("Thread %q", t.ID))
		add(fmt.Sprintf("Document %q", m.view.DocumentID))
		add("by " + Safe(t.Author) + " · " + t.CreatedAt.Format(time.RFC3339Nano))
		m.panelTarget(t, add)
		if len(t.Messages) == 0 {
			add("No messages")
		} else {
			add("New replies · Esc then m to inspect")
		}
	case p.link != "":
		p.title = "Copy link"
		add(p.link)
		p.hint = "Select text to copy · join wrapped lines · Esc back"
	default:
		c, _ := m.view.Control(p.id)
		var actions []string
		if p.trash {
			p.title = fmt.Sprintf("Trash %d/%d", p.index+1, len(m.view.Trash))
			add(fmt.Sprintf("Deleted thread %q", p.id))
		} else {
			t := m.current()
			msg := &t.Messages[p.index]
			p.title = fmt.Sprintf("Messages %d/%d", p.index+1, len(t.Messages))
			add(fmt.Sprintf("%s %q", m.messageKind(), msg.ID))
			add(fmt.Sprintf("Thread %q", t.ID))
			add(fmt.Sprintf("Document %q", m.view.DocumentID))
			add("by " + contributor(msg.Author, msg.Agent) + " · " + msg.CreatedAt.Format(time.RFC3339Nano))
			m.messageDetails(t, msg, add)
			m.panelTarget(t, add)
			if m.canAnswer(t, msg) {
				actions = append(actions, "c Complete", "a Approve")
			}
			if !msg.Deleted {
				actions = append(actions, "L Copy link")
				if m.work != nil {
					actions = append(actions, "b Bookmark", "F Follow link")
				}
				if m.allowed("edit") && c.Manage && c.Guard != "" {
					actions = append(actions, "E Edit", "d Delete")
				}
			}
			if msg.EditedAt != nil {
				add(editMarker(msg))
			}
		}
		if m.allowed("undo") && c.Undo != "" {
			actions = append(actions, "u Undo")
		}
		if !m.remote && m.work == nil && c.Purge {
			actions = append(actions, "P Purge history")
		}
		p.hint = strings.Join(actions, " · ")
		if p.hint != "" {
			add(p.hint)
		}
		if !p.trash {
			add("")
			p.lines = formatMessage(p.lines, &m.current().Messages[p.index], m.width, nil)
		}
	}
	p.top = min(p.top, m.lastPanelPage())
}

func editMarker(msg *review.Message) string {
	return "edited " + msg.EditedAt.Format(time.RFC3339Nano) + " by " + Safe(msg.EditedBy)
}

func (m *model) messageKind() string {
	t, i := m.current(), m.panel.index
	if t.Messages[i].Answer != nil {
		return "answer"
	}
	if t.Messages[i].Request != nil {
		return "request"
	}
	if t.Messages[i].Response != nil {
		return "response"
	}
	if t.Messages[i].Address != nil {
		return "report"
	}
	// A highlight has no opener. Its first message is a later reply.
	if i == 0 && t.HasOpener() {
		return "comment"
	}
	return "reply"
}

func (m *model) warning(add func(string)) {
	p := m.panel
	a := p.pending
	t := m.current()
	switch a.Op {
	case "delete":
		p.title = "Delete " + m.messageKind()
		add(fmt.Sprintf("Message %q in thread %q", a.ID, t.ID))
		if t.Messages[p.index].Answer != nil {
			add("The choice and its message will be hidden and retained for undo. Replies, status and highlights will stay.")
		} else {
			add("Only this body will be hidden and retained for undo. Other messages, status and highlights will stay.")
		}
	case "delete-thread":
		p.title = "Delete thread"
		add(fmt.Sprintf("Thread %q · %s", a.ID, t.Status))
		add(fmt.Sprintf("Hide this entire thread, its highlight and all %d messages. The discussion will be retained for undo in Trash. This does not resolve it.", len(t.Messages)))
	case "unhighlight":
		p.title = "Remove highlight"
		add(fmt.Sprintf("Thread %q", a.ID))
		add("Remove only this mark. Keep the thread, quote, messages and proposals. Undo restores a mark only at a safe placement.")
	case "undo":
		switch {
		case p.trash:
			p.title = "Undo thread deletion"
			add("Restore the discussion, keeping separately withdrawn messages hidden.")
		case t.ID == a.ID:
			p.title = "Undo highlight removal"
			add("Show the mark again only if the placement is safe.")
		case t.Messages[p.index].Deleted:
			p.title = "Undo message deletion"
			add("Make this message visible again.")
		default:
			p.title = "Undo message edit"
			add("Restore the previous version of this message.")
		}
		add(fmt.Sprintf("Target %q · action %q", a.ID, a.Undo))
	case "purge":
		p.title = "Irreversible purge"
		if p.trash {
			add(fmt.Sprintf("Deleted thread %q", a.ID))
			add("Remove all retained content of this thread and its descendants, including all messages and their history.")
		} else {
			add(fmt.Sprintf("Message %q in thread %q", a.ID, t.ID))
			add("Remove all retained history of this message only. Keep its current state and all other messages.")
		}
		add("This cannot be reversed: undo will stop working for this scope.")
		add("This is not secure disk erasure. It does not erase Git history,")
		add("other branches, backups, archives, old exports or recipients' copies.")
	}
}

func (m *model) panelFooter() (string, string) {
	p := m.panel
	if p.detached != nil {
		return "Esc dismiss text · j/k scroll · g/G top/end", "Copy before closing · cannot send or restore here"
	}
	status, hint := "n/p next/previous · j/k scroll · Esc cancel", p.hint
	switch {
	case p.stale:
		status, hint = "Action stale · Esc cancel and choose again", "Review the latest state before trying again"
	case p.activity != "":
		status, hint = m.activityFooter()
	case p.pending.Op != "":
		status = "Esc cancel · j/k scroll · G bottom"
		hint = "Scroll to the end to confirm"
		if m.height <= 4 {
			hint = "Enlarge the terminal to read this warning"
		} else if p.top == m.lastPanelPage() {
			hint = p.confirmKey() + " confirm · " + p.title
		}
	case p.link != "" || p.threadOnly != "":
		status = "Esc back · j/k scroll"
	}
	switch {
	case m.task != "":
		status, hint = "Saving "+m.task+"…", ""
	case m.notice != "":
		if p.stale {
			hint = Safe(m.notice)
		} else {
			status = Safe(m.notice)
		}
	case m.syncing:
		status = "Waiting for refresh · Esc cancel"
	}
	return status, hint
}
