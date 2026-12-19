package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// A nil actor means filesystem authority only for a local path. Loopback
// reviews share the discussion controls but never permit source writes.
func (m *model) allowed(op string) bool {
	actor := m.view.Actor
	if m.remote && actor == nil {
		actor = &session.Actor{Role: "open"}
	}
	return actor.Allowed(op)
}

func (m *model) reviewer() string {
	if actor := m.view.Actor; actor != nil {
		return actor.Name
	}
	return m.author
}

func contributor(name string, agent bool) string {
	if agent {
		return "[agent] " + Safe(name)
	}
	return Safe(name)
}

func (m *model) targetState(t *session.Thread, revision string, start int, quote string) string {
	if review.MatchesTarget(m.view.Revision, t.Location, t.Anchor.Quote, revision, start, quote) {
		return "current"
	}
	if t.Location.State != "attached" {
		return "stale: unplaced (" + t.Location.State + ")"
	}
	if *t.Location.Start != start || t.Anchor.Quote != quote {
		return "stale: moved"
	}
	return "stale"
}

func threadGuard(t *session.Thread) string {
	if len(t.Controls) == 0 {
		return ""
	}
	return t.Controls[0].Guard
}

func (m *model) canAnswer(t *session.Thread, msg *review.Message) bool {
	r := msg.Request
	return r != nil && m.allowed("complete") && t.Status == "open" && r.To == m.reviewer() && threadGuard(t) != "" &&
		review.MatchesTarget(m.view.Revision, t.Location, t.Anchor.Quote, r.Revision, r.Start, r.Quote) &&
		!slices.ContainsFunc(t.Messages, func(other review.Message) bool {
			return other.Response != nil && other.Response.RequestID == msg.ID
		})
}

// The guard is always the thread's, even if the operation addresses an
// individual request or suggestion. Capture it before accepting any input.
func (m *model) collaborationAction(op string) (session.Action, bool) {
	t := m.current()
	if t == nil {
		m.notice = "No thread selected · [ ] choose"
		return session.Action{}, false
	}
	if !m.allowed(op) || threadGuard(t) == "" || m.view.DocumentID == "" {
		m.notice = "Not permitted · no available action"
		return session.Action{}, false
	}
	a := m.guarded(op, t.Controls[0])
	id := m.view.DocumentID
	a.ExpectedDocumentID = &id
	switch op {
	case "request", "suggest", "complete", "approve":
		if !t.Target.IsZero() {
			m.notice = "Requires a text discussion · v to select a passage"
			return session.Action{}, false
		}
		if t.Status != "open" || t.Location.State != "attached" {
			m.notice = "Requires an open, attached thread"
			return session.Action{}, false
		}
		a.Author = m.author
	}
	return a, true
}

func (m *model) collaborate(op string) tea.Cmd {
	a, ok := m.collaborationAction(op)
	if !ok {
		return nil
	}
	t := m.current()
	switch op {
	case "unassign":
		if t.Assignee == "" {
			m.notice = "Thread is not assigned"
			return nil
		}
		return m.submit(a)
	case "complete", "approve":
		msg := &t.Messages[m.panel.index]
		if !m.canAnswer(t, msg) {
			m.notice = "Not permitted · no current request for you"
			return nil
		}
		a.ID = msg.ID
		m.find.message = messageFocus{id: msg.ID}
		m.threadPlace = discussionPlace{message: msg.ID}
		m.panel = nil
	}
	m.draft = &draft{Action: a, editTarget: editTarget{thread: t.ID}}
	m.threads = true
	m.wrapDiscussion()
	return nil
}

func (m *model) enterCollaboration(d *draft) tea.Cmd {
	if d.Op == "assign" || d.Op == "request" && d.Assignee == "" {
		if !review.ValidHandle(d.Body) {
			m.notice = "Enter a valid handle without @"
			return nil
		}
		m.notice = ""
		if d.Op == "request" {
			d.Assignee, d.Body, d.tail = d.Body, "", 0
			return nil
		}
	} else if d.Op == "suggest" {
		if d.Body == m.current().Anchor.Quote {
			m.notice = "Replacement must change the passage"
			return nil
		}
		if d.Body == "" {
			d.confirming = true
			return nil
		}
	} else if strings.TrimSpace(d.Body) == "" {
		m.notice = "Message cannot be blank"
		return nil
	}
	return m.submitDraft(d)
}

func (m *model) submitDraft(d *draft) tea.Cmd {
	a := d.Action
	if a.Op == "assign" {
		a.Assignee, a.Body = a.Body, ""
	} else if a.Op == "suggest" {
		replacement := a.Body
		a.Replacement, a.Body = &replacement, ""
	}
	return m.submit(a)
}

func (m *model) collaborationHelp(add func(string)) {
	add("i / I / S           inbox / notifications / review summary")
	add("p                   proposals and exact diff · Enter follows thread")
	add("In a proposal       > show applied change on the current revision")
	add("In these views      n/p next/previous · Space next page · Esc close")
	if m.allowed("reject") {
		actions := "r Reject"
		if m.allowed("accept") {
			actions = "a Accept / " + actions
		}
		confirm := "y confirm"
		if m.console != nil {
			confirm = "type shown code to confirm"
		}
		add("After full diff     " + actions + " · " + confirm + " · Esc cancel")
	}
	if m.allowed("assign") {
		add("= / -               assign a handle / unassign")
		add("Q                   request review on text · handle Enter question Enter")
	}
	if m.allowed("complete") {
		add("@handle             mention in a message")
		add("In m on your request c Complete / a Approve · enter evidence, not an edit")
	}
	if m.allowed("suggest") {
		add("+                   suggest text replacement · empty Enter then y for deletion")
	}
}

func (m *model) messageDetails(t *session.Thread, msg *review.Message, add func(string)) {
	if msg.Answer != nil {
		m.answerDetails(t, add)
		add(fmt.Sprintf("Original question: %q", t.OriginalQuote))
		add("Editing this message does not change the choice.")
	} else if r := msg.Request; r != nil {
		add(fmt.Sprintf("Request to %s · %s", r.To, m.targetState(t, r.Revision, r.Start, r.Quote)))
		quote := fmt.Sprintf("bytes [%d,%d) · %q", r.Start, r.Start+len(r.Quote), r.Quote)
		m.panel.lines = formatQuote(m.panel.lines, quote, m.width, nil)
		add("Revision " + r.Revision)
	} else if r := msg.Response; r != nil {
		add(fmt.Sprintf("%s · request %q", r.Outcome, r.RequestID))
	}
	m.addressDetails(t, msg, add)
}
