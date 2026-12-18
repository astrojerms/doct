package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

// Outcomes are labeled in text. Acceptance is "applied" only with the
// revision it produced; a legacy acceptance never claims a result.
func outcomeLabel(status, applied string) string {
	if status != "accepted" {
		return status
	}
	if applied == "" {
		return "accepted · result unknown"
	}
	return "applied at " + applied
}

// An address reply reports that feedback was addressed. It is never
// verified here, and never applies, resolves or approves anything.
func addressLabel(t *session.Thread, msg *review.Message) string {
	label := "reported addressed · not verified"
	if state := t.AddressState[msg.ID]; state != "" {
		label += " · " + state
	}
	return label
}

// The thread's evidence in review order by stable ID: the original comment,
// each report and each proposal with its outcome. Following one changes
// nothing; Enter only moves focus.
func evidenceItems(t *session.Thread) []activityItem {
	var items []activityItem
	if len(t.Messages) > 0 && t.HasOpener() {
		items = append(items, activityItem{thread: t.ID, message: t.Messages[0].ID, reason: "original comment"})
	}
	for i := range t.Messages {
		msg := &t.Messages[i]
		if msg.Address == nil || msg.Deleted {
			continue
		}
		item := activityItem{thread: t.ID, message: msg.ID, reason: addressLabel(t, msg)}
		if a := msg.Address; a.Start != nil && a.End != nil {
			item.ranged = true
		}
		items = append(items, item)
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		reason := outcomeLabel(s.Status, s.AppliedRevision)
		items = append(items, activityItem{thread: t.ID, proposal: s.ID, reason: reason})
	}
	return items
}

func workItems(v session.View) []activityItem {
	var items []activityItem
	for _, g := range session.Work(v) {
		for _, w := range g.Items {
			reason := w.Kind
			if w.Reason != "" {
				reason += " · " + w.Reason
			}
			if w.Detail != "" {
				reason += " · " + w.Detail
			}
			if w.Stale {
				reason += " · stale"
			}
			message := w.MessageID
			if w.Kind == "awaiting_verification" && w.AddressID != "" {
				message = w.AddressID
			}
			items = append(items, activityItem{thread: g.ThreadID, message: message, proposal: w.SuggestionID, reason: reason, request: w.RequestID})
		}
		for _, d := range g.Decided {
			reason := "decided · " + outcomeLabel(d.Status, d.AppliedRevision)
			items = append(items, activityItem{thread: g.ThreadID, proposal: d.SuggestionID, reason: reason})
		}
	}
	return items
}

// AddressedBy also includes historical reports. Only a current report
// concerns the feedback as it appears today.
func reverseReports(t *session.Thread, id string, add func(string)) {
	for _, report := range t.AddressedBy[id] {
		state := t.AddressState[report]
		label := "Earlier report"
		if state == review.AddressCurrent {
			label = "Reported addressed by"
		}
		add(fmt.Sprintf("%s %q · %s · not verified", label, report, state))
	}
}

// addressDetails describes a report and its link without inferring one.
func (m *model) addressDetails(t *session.Thread, msg *review.Message, add func(string)) {
	if a := msg.Address; a != nil {
		add(addressLabel(t, msg))
		add(fmt.Sprintf("Addresses message %q · reviewed revision %s", a.MessageID, a.Revision))
		switch {
		case a.SuggestionID != "":
			add(fmt.Sprintf("Links proposal %q", a.SuggestionID))
		case a.Start != nil && a.End != nil:
			state := "recorded on another revision · not shown"
			if m.rangeShown(a) {
				state = "current · Enter in Evidence shows it"
			}
			add(fmt.Sprintf("Links bytes [%d,%d) · %s", *a.Start, *a.End, state))
		}
	}
	reverseReports(t, msg.ID, add)
}

// Show a linked range only on the exact revision it names.
func (m *model) rangeShown(a *review.Address) bool {
	return a.Start != nil && a.End != nil && a.Revision == m.view.Revision &&
		0 <= *a.Start && *a.Start <= *a.End && *a.End <= len(m.view.Markdown)
}

// Applied bytes start at the proposal's own inspected offset. Never use a
// relocated thread or search for the same replacement somewhere else.
func (m *model) appliedHere(s *review.Suggestion) bool {
	start, source := s.Anchor.Start, m.view.Markdown
	return s.DecisionResult() == "applied" && s.AppliedRevision == m.view.Revision &&
		start >= 0 && start <= len(source) && (start == len(source) || utf8.RuneStart(source[start])) &&
		strings.HasPrefix(source[start:], s.Replacement)
}

func (m *model) openEvidence() {
	t := m.current()
	if t == nil {
		m.notice = "No thread selected · [ ] choose"
		return
	}
	m.panel = &discussionPanel{activity: "Evidence", items: evidenceItems(t)}
	m.drawPanel()
}

// Return to the thread's original quote or artifact target and its card.
func (m *model) backToQuote() {
	if m.current() == nil {
		m.notice = "No thread selected · [ ] choose"
		return
	}
	m.panel = nil
	if back := m.find.evidence; back != nil && back.thread == m.current().ID {
		if m.raw != back.raw {
			m.raw = back.raw
			m.reflow()
		}
		// A detached card has no current passage to follow. Stay at the
		// previous reading position if the source hasn't changed.
		if back.offset >= 0 {
			if p, ok := m.atByte(back.offset); ok {
				m.goTo(p)
			}
		}
	}
	m.find.evidence = nil
	m.find.message = messageFocus{}
	m.threads = true
	m.cycle(0)
}

func (m *model) followRange(item activityItem) {
	t := &m.view.Threads[m.threadIndex(item.thread)]
	msg := &t.Messages[messageIndex(t, item.message)]
	a := msg.Address
	if !m.rangeShown(a) {
		m.notice = "Range not shown · recorded on revision " + a.Revision
		return
	}
	m.followEvidence(*a.Start, *a.End)
	m.notice = fmt.Sprintf("Linked range · bytes [%d,%d) · reported, not verified", *a.Start, *a.End)
}

type evidenceOrigin struct {
	thread string
	raw    bool
	offset int
}

func (m *model) followEvidence(start, end int) {
	m.panel = nil
	id := m.current().ID
	if back := m.find.evidence; back == nil || back.thread != id {
		m.find.evidence = &evidenceOrigin{thread: id, raw: m.raw, offset: m.readingOffset()}
	}
	m.showRange(start, end)
}
