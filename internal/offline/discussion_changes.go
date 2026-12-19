package offline

import "github.com/astrojerms/doct/internal/review"

// Only look up visible records. In particular, a hidden thread's saved
// messages and retired children must never become contributions in a plan.
type discussionIndex struct {
	threads  map[string]*review.Thread
	messages map[string]*review.Message
}

func indexDiscussion(f review.File) discussionIndex {
	d := discussionIndex{make(map[string]*review.Thread, len(f.Threads)), make(map[string]*review.Message)}
	for i := range f.Threads {
		t := &f.Threads[i]
		if t.Hidden() {
			continue
		}
		d.threads[t.ID] = t
		for j := range t.Messages {
			m := &t.Messages[j]
			d.messages[m.ID] = m
		}
	}
	return d
}

// Every compatible result comes from at least one side. Separate equal
// advances (both) from independent contributions with equal prose.
func discussionDirection(work, hub bool) string {
	if work && hub {
		return "both"
	}
	if work {
		return "work-to-hub"
	}
	return "hub-to-work"
}

// Only r.Shared supplies display text, never the old body, quote or mark.
// The exception is the explicit pair of independently chosen assignees.
func (p *discussionPlan) describe(r review.SyncResult) {
	base, work, hub := indexDiscussion(r.Base), indexDiscussion(r.OriginalWork), indexDiscussion(r.OriginalHub)
	disputes := make(map[string]int, len(r.Assignments))
	p.conflicts = make([]Conflict, len(r.Assignments))
	for i, id := range r.Assignments {
		disputes[id] = i
	}
	for i := range r.Shared.Threads {
		t := &r.Shared.Threads[i]
		b, w, h := base.threads[t.ID], work.threads[t.ID], hub.threads[t.ID]
		if t.Hidden() {
			if b != nil {
				p.changes = append(p.changes, Change{Kind: "hide", Direction: "hub-to-work"})
			}
			continue
		}
		add := func(kind, value, direction string) {
			p.changes = append(p.changes, Change{Kind: kind, Value: value, Direction: direction, ThreadID: t.ID, Quote: t.Anchor.Quote})
		}
		if i, ok := disputes[t.ID]; ok {
			p.conflicts[i] = Conflict{Kind: "assignment", ThreadID: t.ID, Quote: t.Anchor.Quote, Work: w.Assignee, Hub: h.Assignee}
		} else if b == nil && t.Assignee != "" || b != nil && b.Assignee != t.Assignee {
			add("assignment", t.Assignee, discussionDirection(w != nil && w.Assignee == t.Assignee, h != nil && h.Assignee == t.Assignee))
		}
		if b == nil && t.Status != "open" || b != nil && b.Status != t.Status {
			add("status", t.Status, discussionDirection(w != nil && w.Status == t.Status, h != nil && h.Status == t.Status))
		}
		if b != nil && b.Anchor != t.Anchor {
			add("reattach", "", "hub-to-work")
		}
		if (b != nil && b.Unhighlighted) != t.Unhighlighted {
			mark := "highlighted"
			if t.Unhighlighted {
				mark = "unhighlighted"
			}
			add("mark", mark, "hub-to-work")
		}
		opener := len(t.Messages) > 0 && t.Messages[0].CreatedAt.Equal(t.CreatedAt) && t.Messages[0].Author == t.Author
		if b == nil && !opener {
			p.changes = append(p.changes, Change{Kind: "highlight", ID: t.ID, Author: t.Author, Direction: discussionDirection(w != nil, h != nil), ThreadID: t.ID, Quote: t.Anchor.Quote})
		}
		for j := range t.Messages {
			m := &t.Messages[j]
			old := base.messages[m.ID]
			if sameVisibleMessage(old, m) {
				continue
			}
			kind := "reply"
			switch {
			case m.Deleted:
				kind = "withdraw"
			case old != nil && old.Deleted:
				kind = "restore"
			case old != nil:
				kind = "edit"
			case m.Answer != nil:
				kind = "answer"
			case m.Address != nil:
				// Reported addressed, never a verified change or an answer.
				kind = "address"
			case m.Request != nil:
				kind = "request"
			case m.Response != nil:
				kind = "response"
			case j == 0 && opener && b == nil:
				kind = "thread"
			}
			quote := t.Anchor.Quote
			if m.Answer != nil {
				quote = t.OriginalQuote
			}
			p.changes = append(p.changes, Change{
				Kind: kind, ThreadID: t.ID, Quote: quote, ID: m.ID, Author: m.Author, Agent: m.Agent, Value: m.Body, Answer: m.Answer,
				Direction: discussionDirection(sameVisibleMessage(work.messages[m.ID], m), sameVisibleMessage(hub.messages[m.ID], m)),
			})
		}
		if len(t.Suggestions) > 0 {
			p.describeSuggestions(b, t)
		}
	}
	if len(r.Base.Deliveries) < len(r.Shared.Deliveries) {
		// Valid presentation streams can be interleaved by a hub Git merge.
		// Each cursor advances consecutively within just its own stream.
		cursors := make(map[string]int)
		for _, d := range r.Base.Deliveries {
			cursors[d.ReviewID] = d.Cursor
		}
		for _, d := range r.Shared.Deliveries {
			if d.Cursor <= cursors[d.ReviewID] {
				continue
			}
			kind := "delivery"
			if d.Finish {
				kind = "finish"
			}
			p.changes = append(p.changes, Change{Kind: kind, ID: d.SubmissionID, Author: d.Author, Value: d.Note, Direction: "hub-to-work"})
		}
	}
	if len(p.changes) == 0 && len(p.conflicts) == 0 {
		// An undo or purge can advance lineage without changing visible text.
		p.changes = append(p.changes, Change{Kind: "history", Direction: "hub-to-work"})
	}
}

// Parent, author, creation and typed request/answer evidence are immutable
// and were already checked by SyncDiscussion. Only moderation can differ.
func sameVisibleMessage(a, b *review.Message) bool {
	return a != nil && a.Deleted == b.Deleted && a.Body == b.Body && a.EditedBy == b.EditedBy &&
		(a.EditedAt == b.EditedAt || a.EditedAt != nil && b.EditedAt != nil && a.EditedAt.Equal(*b.EditedAt))
}

func (p *discussionPlan) describeSuggestions(base, t *review.Thread) {
	prior := make(map[string]string)
	if base != nil {
		for i := range base.Suggestions {
			s := &base.Suggestions[i]
			prior[s.ID] = s.Status
		}
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		status := prior[s.ID]
		if status == s.Status {
			continue
		}
		c := Change{Direction: "hub-to-work", ThreadID: t.ID, Quote: s.Anchor.Quote, ID: s.ID, Author: s.Author, Agent: s.Agent}
		if status == "" {
			c.Kind, c.Value = "suggestion", s.Replacement
			p.changes = append(p.changes, c)
			if s.Status == "pending" {
				continue
			}
		}
		c.Kind, c.Value = "suggestion-status", s.Status
		p.changes = append(p.changes, c)
	}
}
