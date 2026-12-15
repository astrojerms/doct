package session

import "github.com/astrojerms/doct/internal/review"

// Group activity by discussion: thread IDs are opaque, and repeating a long
// one on every short reply could make even a modest review enormous on wire.
type ReviewSummary struct {
	ThreadID    string        `json:"thread_id"`
	Outstanding []ReviewItem  `json:"outstanding"`
	Completions []ReviewItem  `json:"completions"`
	Approvals   []ReviewItem  `json:"approvals"`
	Stale       []ReviewItem  `json:"stale"`
	Pending     []PendingItem `json:"pending"`
}

// ReviewItem identifies one question and, if answered, its evidence. Author
// asked the question; Agent identifies an agent response, not the requester.
type ReviewItem struct {
	RequestID  string `json:"request_id"`
	Revision   string `json:"revision"`
	Author     string `json:"author"`
	To         string `json:"to"`
	ResponseID string `json:"response_id,omitempty"`
	Responder  string `json:"responder,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	Agent      bool   `json:"agent,omitempty"`
}

// PendingItem names a proposal that still needs a decision. Its guard is a
// precondition on the whole discussion, not permission to apply the edit.
type PendingItem struct {
	SuggestionID string `json:"suggestion_id"`
	Revision     string `json:"revision"`
	Author       string `json:"author"`
	Agent        bool   `json:"agent,omitempty"`
	Guard        string `json:"guard"`
	Stale        bool   `json:"stale"`
}

// Summary partitions requests in discussion order against the same snapshot
// used to locate each thread. Resolving a discussion never answers a request.
func Summary(v View) []ReviewSummary {
	out := []ReviewSummary{}
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.Hidden() {
			continue
		}
		s := ReviewSummary{
			ThreadID: t.ID, Outstanding: []ReviewItem{}, Completions: []ReviewItem{},
			Approvals: []ReviewItem{}, Stale: []ReviewItem{}, Pending: []PendingItem{},
		}
		answers := make(map[string]*review.Message)
		for j := range t.Messages {
			m := &t.Messages[j]
			if !m.Deleted && m.Response != nil {
				answers[m.Response.RequestID] = m
			}
		}
		for j := range t.Messages {
			m := &t.Messages[j]
			q := m.Request
			if m.Deleted || q == nil {
				continue
			}
			item := ReviewItem{RequestID: m.ID, Revision: q.Revision, Author: m.Author, To: q.To}
			if a := answers[m.ID]; a != nil {
				item.ResponseID, item.Responder = a.ID, a.Author
				item.Outcome, item.Agent = a.Response.Outcome, a.Agent
			}
			switch {
			case !review.MatchesTarget(v.Revision, t.Location, t.Anchor.Quote, q.Revision, q.Start, q.Quote):
				s.Stale = append(s.Stale, item)
			case item.Outcome == "complete":
				s.Completions = append(s.Completions, item)
			case item.Outcome == "approve":
				s.Approvals = append(s.Approvals, item)
			default:
				s.Outstanding = append(s.Outstanding, item)
			}
		}
		for j := range t.Suggestions {
			p := &t.Suggestions[j]
			if p.Status != "pending" {
				continue
			}
			a := &p.Anchor
			item := PendingItem{
				SuggestionID: p.ID, Revision: a.Revision, Author: p.Author, Agent: p.Agent,
				Stale: !review.MatchesTarget(v.Revision, t.Location, t.Anchor.Quote, a.Revision, a.Start, a.Quote),
			}
			if len(t.Controls) != 0 {
				item.Guard = t.Controls[0].Guard
			}
			s.Pending = append(s.Pending, item)
		}
		if len(s.Outstanding)+len(s.Completions)+len(s.Approvals)+len(s.Stale)+len(s.Pending) != 0 {
			out = append(out, s)
		}
	}
	return out
}

type ThreadNotifications struct {
	ThreadID string         `json:"thread_id"`
	Items    []Notification `json:"items"`
}

// Notification identifies a reason on a thread or message. A mention and a
// reply on the same message are independent; repeated mentions count once.
type Notification struct {
	Reason    string `json:"reason"`
	MessageID string `json:"message_id,omitempty"`
	Author    string `json:"author,omitempty"`
	Agent     bool   `json:"agent,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
}

// HasOpener distinguishes the comment created with a discussion from a first
// reply on a highlight. Withdrawal preserves the opening comment's slot.
func (t *Thread) HasOpener() bool {
	if len(t.Messages) == 0 {
		return false
	}
	m := &t.Messages[0]
	return m.Request == nil && m.Response == nil && m.Author == t.Author && m.CreatedAt.Equal(t.CreatedAt)
}

func routesTo(v View, name string) bool {
	return (v.Actor == nil || !v.Actor.Agent || v.Actor.Name == name) && review.ValidHandle(name)
}

// Inbox keeps the open assignment/mention filter separate from notifications.
func Inbox(v View, name string) []Thread {
	out := []Thread{}
	if routesTo(v, name) {
		for i := range v.Threads {
			if t := &v.Threads[i]; t.InInbox(name) {
				out = append(out, *t)
			}
		}
	}
	return out
}

// Notifications derives one handle's current reasons, not a delivery history.
// Participation and mentions are recomputed from visible contributions only.
func Notifications(v View, name string) []ThreadNotifications {
	out := []ThreadNotifications{}
	if !routesTo(v, name) {
		return out
	}
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.Hidden() {
			continue
		}
		items := notifications(t, name)
		if len(items) != 0 {
			out = append(out, ThreadNotifications{ThreadID: t.ID, Items: items})
		}
	}
	return out
}

func notifications(t *Thread, name string) []Notification {
	participant := t.Author == name
	asked := make(map[string]bool)
	for i := range t.Messages {
		m := &t.Messages[i]
		if !m.Deleted && m.Author == name {
			participant = true
			if m.Request != nil {
				asked[m.ID] = true
			}
		}
	}
	if !participant {
		for i := range t.Suggestions {
			if t.Suggestions[i].Author == name {
				participant = true
				break
			}
		}
	}
	var items []Notification
	if t.Assignee == name {
		items = append(items, Notification{Reason: "assignment"})
	}
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.Deleted {
			continue
		}
		n := Notification{MessageID: m.ID, Author: m.Author, Agent: m.Agent}
		if m.Mentions(name) {
			n.Reason = "mention"
			items = append(items, n)
		}
		switch {
		case m.Request != nil:
			if m.Request.To != name {
				continue
			}
			n.Reason, n.RequestID = "request", m.ID
		case m.Response != nil:
			if !asked[m.Response.RequestID] {
				continue
			}
			n.Reason, n.RequestID, n.Outcome = "response", m.Response.RequestID, m.Response.Outcome
		default:
			if !participant || m.Author == name || i == 0 && t.HasOpener() {
				continue
			}
			n.Reason = "reply"
		}
		items = append(items, n)
	}
	return items
}
