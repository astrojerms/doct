package tui

import (
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
)

// Code entry belongs only to this modal. It has no draft, ordinary input
// history or path through the action and submission encoders.
type reviewDialog struct {
	store                *preferences.Recovery
	saved                *savedReview
	code, guard, problem string
	top                  int
	lines                []string
}

func (m *model) drawReviewDialog() {
	b := m.batch
	d := &b.dialog
	d.lines, d.top = nil, 0
	m.inspection++
	add := func(s string) { d.lines = wrap(d.lines, s, m.width) }
	switch b.prompt {
	case "protect":
		add("Encrypt this draft in this terminal profile only.")
		add("Use a trusted terminal and profile. Keep this code separately.")
		add("Lose the code or local data and you cannot recover the draft.")
		add("Recovery code:")
		add(d.code)
	case "rebind":
		add("Check the fresh destination from the host before continuing.")
		add("Old listener: " + d.saved.Instance)
		add("New listener: " + m.view.Instance)
		add("Review: " + m.view.Presentation.ReviewID)
		add("Document: " + m.view.DocumentID)
		add(fmt.Sprintf("Reviewer: %q", m.author))
		add("This restores the draft only. Nothing is sent.")
	case "renewAnswer":
		q := &m.view.Questions[m.renewalIndex()]
		add(fmt.Sprintf("Same question %s · current bytes [%d,%d)", q.ID, q.Start, q.End))
		add(fmt.Sprintf("%q", q.Quote))
		if near := m.surrounding(q.Start, q.End); near != "" {
			add(near)
		}
		add("Current revision " + m.view.Revision)
		if b.answer != nil {
			add("Reselect for this unfinished edit only. Nothing will be queued.")
		} else {
			add(fmt.Sprintf("Reselect for #%d only.", b.index+1))
			previewAnswer(&b.comments[b.index], add)
		}
	case "inspect":
		c := &b.comments[b.index]
		t := m.replyTarget(c.Thread)
		add("Reply to #" + c.Thread)
		m.replyContext(t, add)
		if near := m.surrounding(*t.Location.Start, *t.Location.End); near != "" {
			add(near)
		}
		for i := range t.Messages {
			msg := &t.Messages[i]
			if msg.Deleted {
				continue
			}
			if msg.Answer != nil {
				answerEvidence(t, add)
				add(fmt.Sprintf("Original question: %q", t.OriginalQuote))
				add("Editable message:")
			}
			add(fmt.Sprintf("%q: %q", msg.Author, msg.Body))
		}
		add(fmt.Sprintf("Renew only #%d on this thread: %q", b.index+1, c.Body))
		add("Current revision " + m.view.Revision)
	}
}

// Show only currently visible context. Never preserve copies of discussion
// messages in private storage, even for an unconfirmed request.
func (m *model) replyContext(t *session.Thread, add func(string)) {
	if t == nil {
		add("  Thread unavailable, resolved or unplaced")
		return
	}
	if !t.Target.IsZero() {
		for _, label := range targetDetails(t.Target) {
			add("  " + label)
		}
	}
	start, end := *t.Location.Start, *t.Location.End
	add(fmt.Sprintf("  Current bytes [%d,%d) · %s", start, end, targetExcerpt(m.view.Markdown[start:end])))
}

func (m *model) reviewDialogScreen() string {
	b := m.batch
	d := &b.dialog
	rows := make([]string, m.height)
	if b.prompt == "unlock" || b.prompt == "checking" {
		title := "Enter recovery code"
		info := strings.Repeat("*", min(len(d.code), m.width))
		hint := "Enter unlock · Ctrl+U clear · Esc back"
		if b.prompt == "checking" {
			title, info, hint = "Checking live review…", "", "Esc back"
			if !m.streaming || m.refreshErr != nil {
				info = "Reconnecting…"
			}
		}
		rows[0] = line(title, m.width)
		if m.height > 2 {
			rows[1] = line(info, m.width)
		}
		if m.height > 3 {
			rows[2] = line(d.problem, m.width)
		}
		rows[m.height-1] = line(hint, m.width)
		return strings.Join(rows, "\n")
	}
	title := "Inspect reply target"
	switch b.prompt {
	case "renewAnswer":
		title = "Inspect question before reselecting"
	case "protect":
		title = "Protect this draft?"
	case "rebind":
		title = "Confirm new listener?"
	}
	rows[0] = line(title, m.width)
	end := min(len(d.lines), d.top+max(0, m.height-2))
	copy(rows[1:], d.lines[d.top:end])
	hint := "y confirm · Esc cancel"
	if shown := m.display.Load().prefix(m.inspection); shown < len(d.lines) && (d.top > shown || end < len(d.lines)) {
		hint = "Space next · Esc back · read all before confirming"
	} else if m.width < 23 {
		hint = "y yes · Esc back"
	}
	if m.width < 19 || m.height < 6 {
		hint = "Need 19×6 · Esc"
	} else {
		rows[0] = fmt.Sprintf(frameFormat, m.inspection, m.width, m.height, d.top, end, 1) + rows[0]
	}
	rows[m.height-1] = line(hint, m.width)
	return strings.Join(rows, "\n")
}
