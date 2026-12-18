package session

import "github.com/astrojerms/doct/internal/review"

// Work kinds, in the fixed order reported by WorkGroup.Kinds.
const (
	WorkNeedsResponse        = "needs_response"
	WorkAwaitingVerification = "awaiting_verification"
	WorkPlacementCheck       = "placement_check"
	WorkPendingDecision      = "pending_decision"
)

var workKinds = [...]string{WorkNeedsResponse, WorkAwaitingVerification, WorkPlacementCheck, WorkPendingDecision}

// WorkGroup lists the remaining work on one visible discussion. It names
// records by ID only; bodies are read with thread.
type WorkGroup struct {
	ThreadID  string        `json:"thread_id"`
	Status    string        `json:"status"`
	Placement string        `json:"placement"`
	Kinds     []string      `json:"kinds"`
	Items     []WorkItem    `json:"items"`
	Decided   []DecidedItem `json:"decided"`
}

// WorkItem is one reason the discussion is not finished. MessageID names
// feedback (a comment, ordinary reply or request question); AddressID names
// reported evidence, which never verifies or completes that feedback.
type WorkItem struct {
	Kind         string   `json:"kind"`
	MessageID    string   `json:"message_id,omitempty"`
	RequestID    string   `json:"request_id,omitempty"`
	To           string   `json:"to,omitempty"`
	AddressID    string   `json:"address_id,omitempty"`
	SuggestionID string   `json:"suggestion_id,omitempty"`
	Author       string   `json:"author,omitempty"`
	Agent        bool     `json:"agent,omitempty"`
	Revision     string   `json:"revision,omitempty"`
	Start        *int     `json:"start,omitempty"`
	End          *int     `json:"end,omitempty"`
	Reason       string   `json:"reason,omitempty"`
	Detail       string   `json:"detail,omitempty"`
	Stale        bool     `json:"stale,omitempty"`
	AddressedBy  []string `json:"addressed_by,omitempty"`
}

// DecidedItem is context, not work: a final decision on a proposal. An
// acceptance without a recorded applied revision has an unknown result.
type DecidedItem struct {
	SuggestionID    string `json:"suggestion_id"`
	Status          string `json:"status"`
	Result          string `json:"result"`
	AppliedRevision string `json:"applied_revision,omitempty"`
	Author          string `json:"author"`
	Agent           bool   `json:"agent,omitempty"`
}

// Work projects remaining work in review order from the same snapshot as
// Summary. Every open discussion and every pending proposal appears,
// whatever its assignee, placement or staleness. Address evidence never
// removes a discussion; only resolution, withdrawal or hiding can, once no
// proposal on it is pending.
func Work(v View) []WorkGroup {
	out := []WorkGroup{}
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.Hidden() {
			continue
		}
		if g, ok := threadWork(t, v.Revision); ok {
			out = append(out, g)
		}
	}
	return out
}

func threadWork(t *Thread, revision string) (WorkGroup, bool) {
	open := t.Status != "resolved"
	pending := false
	for i := range t.Suggestions {
		pending = pending || t.Suggestions[i].Status == "pending"
	}
	if !open && !pending {
		return WorkGroup{}, false
	}
	g := WorkGroup{
		ThreadID: t.ID, Status: t.Status, Placement: t.Location.State,
		Items: []WorkItem{}, Decided: []DecidedItem{},
	}
	if g.Status == "" {
		g.Status = "open"
	}
	if reason := placement(t); reason != "" {
		g.Items = append(g.Items, WorkItem{Kind: WorkPlacementCheck, Reason: reason, Detail: t.Location.Reason})
	}
	if open {
		g.Items = append(g.Items, feedbackWork(t, revision)...)
	}
	addressedBy := t.AddressedBy
	if pending && addressedBy == nil {
		addressedBy = t.Thread.AddressedBy()
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		if s.Status != "pending" {
			d := DecidedItem{SuggestionID: s.ID, Status: s.Status, Result: s.Status, AppliedRevision: s.AppliedRevision, Author: s.Author, Agent: s.Agent}
			if s.Status == "accepted" {
				d.Result = "unknown"
				if s.AppliedRevision != "" {
					d.Result = "applied"
				}
			}
			g.Decided = append(g.Decided, d)
			continue
		}
		a := &s.Anchor
		item := WorkItem{SuggestionID: s.ID, Author: s.Author, Agent: s.Agent, Revision: a.Revision}
		if reason := targetReason(t, revision, a.Revision, a.Start, a.Quote); reason != "" {
			check := item
			check.Kind, check.Reason = WorkPlacementCheck, reason
			g.Items = append(g.Items, check)
			item.Stale = true
		}
		item.Kind, item.AddressedBy = WorkPendingDecision, addressedBy[s.ID]
		g.Items = append(g.Items, item)
	}
	if len(g.Items) == 0 {
		// A bare highlight or a discussion whose messages were all withdrawn
		// is still open until someone permitted resolves or hides it.
		g.Items = append(g.Items, WorkItem{Kind: WorkNeedsResponse})
	}
	g.Kinds = kinds(g.Items)
	return g, true
}

// feedbackWork lists each visible comment, ordinary reply and unanswered
// request in message order. Feedback with current address evidence awaits
// the reviewer's verification; stale or unavailable evidence counts for
// nothing, so the feedback needs a response again.
func feedbackWork(t *Thread, revision string) []WorkItem {
	answered := make(map[string]bool)
	current := make(map[string][]*review.Message)
	states := t.AddressState
	for i := range t.Messages {
		m := &t.Messages[i]
		switch {
		case m.Deleted:
		case m.Response != nil:
			answered[m.Response.RequestID] = true
		case m.Address != nil:
			if states == nil {
				states = t.Thread.AddressStates(revision)
			}
			if states[m.ID] == review.AddressCurrent {
				current[m.Address.MessageID] = append(current[m.Address.MessageID], m)
			}
		}
	}
	var items []WorkItem
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.Deleted || m.Response != nil || m.Address != nil {
			continue
		}
		item := WorkItem{Kind: WorkNeedsResponse, MessageID: m.ID, Author: m.Author, Agent: m.Agent}
		if q := m.Request; q != nil {
			item.RequestID, item.To, item.Revision = m.ID, q.To, q.Revision
			// A report isn't a response and can't confirm a saved placement.
			if !answered[m.ID] {
				item.Reason = targetReason(t, revision, q.Revision, q.Start, q.Quote)
				if item.Reason != "" {
					item.Kind = WorkPlacementCheck
				}
			}
		}
		reports := current[m.ID]
		if item.Kind == WorkPlacementCheck || len(reports) == 0 && !answered[m.ID] {
			items = append(items, item)
		}
		for _, a := range reports {
			e := a.Address
			items = append(items, WorkItem{
				Kind: WorkAwaitingVerification, MessageID: m.ID, RequestID: item.RequestID,
				AddressID: a.ID, SuggestionID: e.SuggestionID, Author: a.Author, Agent: a.Agent,
				Revision: e.Revision, Start: e.Start, End: e.End,
			})
		}
	}
	return items
}

// placement reports why a discussion's current target needs checking: an
// ambiguous or detached (including unverified) target. A passage the anchor
// relocated by its context is a confident placement, not work.
func placement(t *Thread) string {
	if t.Location.State != "attached" {
		return t.Location.State
	}
	return ""
}

// targetReason distinguishes request and proposal targets that no longer
// match the current placement, as the terminal client labels them.
func targetReason(t *Thread, revision, saved string, start int, quote string) string {
	loc := t.Location
	switch {
	case review.MatchesTarget(revision, loc, t.Anchor.Quote, saved, start, quote):
		return ""
	case loc.State != "attached" || loc.Start == nil:
		return "unplaced"
	case *loc.Start != start || t.Anchor.Quote != quote:
		return "moved"
	}
	return "stale"
}

func kinds(items []WorkItem) []string {
	out := []string{}
	for _, kind := range workKinds {
		for i := range items {
			if items[i].Kind == kind {
				out = append(out, kind)
				break
			}
		}
	}
	return out
}
