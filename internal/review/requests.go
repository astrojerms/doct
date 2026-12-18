package review

import (
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/anchor"
)

// A ReviewRequest uses its message's ID and body as the request ID and question.
// Keep only exact selection evidence: approval must never follow relocation.
type ReviewRequest struct {
	To       string `json:"to"`
	Revision string `json:"revision"`
	Start    int    `json:"start"`
	Quote    string `json:"quote"`
}

// ReviewResponse links the evidence in its message body to one earlier request.
type ReviewResponse struct {
	RequestID string `json:"request_id"`
	Outcome   string `json:"outcome"`
}

// Typed messages are immutable evidence: requests, responses and addresses.
func (m *Message) typed() bool { return m.Request != nil || m.Response != nil || m.Address != nil }

func validOutcome(outcome string) bool { return outcome == "complete" || outcome == "approve" }

// Track unanswered IDs within one discussion, in message order. Consuming a
// request excludes duplicate, out-of-order and cross-thread answers alike.
type pendingRequests map[string]string

func (pending *pendingRequests) observe(version int, m *Message) error {
	if version < 3 && (m.Agent || m.typed()) {
		return errors.New("agent attribution and review messages require version 3")
	}
	if m.Agent && !ValidHandle(m.Author) {
		return errors.New("invalid agent handle")
	}
	if q := m.Request; q != nil {
		if m.Response != nil || m.Agent || !ValidHandle(q.To) {
			return errors.New("invalid review request")
		}
		if err := validateAnchor(anchor.Anchor{Revision: q.Revision, Start: q.Start, Quote: q.Quote}); err != nil {
			return fmt.Errorf("invalid review request target: %w", err)
		}
		if *pending == nil {
			*pending = make(pendingRequests)
		}
		(*pending)[m.ID] = q.To
	}
	if r := m.Response; r != nil {
		to, ok := (*pending)[r.RequestID]
		if !ok || to != m.Author || !validOutcome(r.Outcome) {
			return errors.New("invalid or duplicate review response")
		}
		delete(*pending, r.RequestID)
	}
	return nil
}

// Selection captures the current attached text range, including legitimate moves
// since the discussion was opened. The thread's original anchor stays intact.
func (t *Thread) Selection(source []byte, revision string) (anchor.Anchor, error) {
	if !t.Target.IsZero() {
		return anchor.Anchor{}, errors.New("review requests and suggestions require a text discussion")
	}
	loc := t.Anchor.Locate(source, revision)
	if loc.State != "attached" {
		return anchor.Anchor{}, fmt.Errorf("thread is %s; reattach it first: %w", loc.State, ErrStale)
	}
	return anchor.Select(source, revision, t.Anchor.Quote, loc.Start)
}

func (t *Thread) matchesSelection(a anchor.Anchor) bool {
	return t.Target.IsZero() && a.Quote == t.Anchor.Quote && (a.Revision != t.Anchor.Revision || a.Start == t.Anchor.Start)
}

// MatchesTarget compares saved evidence with the discussion's actual current
// placement. In particular a repeated quote at a different start is stale.
func MatchesTarget(revision string, loc anchor.Location, threadQuote, savedRevision string, start int, quote string) bool {
	return revision == savedRevision && loc.State == "attached" && loc.Start != nil && loc.End != nil &&
		*loc.Start == start && *loc.End == start+len(quote) && threadQuote == quote
}

// Request appends a question using the selection captured under the write lock.
func (f *File) Request(t *Thread, selection anchor.Anchor, author, to, body string) (*Message, error) {
	if !ValidHandle(to) {
		return nil, errors.New("expected a valid review recipient handle")
	}
	if err := validateAnchor(selection); err != nil {
		return nil, err
	}
	if !t.matchesSelection(selection) {
		return nil, errors.New("request does not match the thread selection")
	}
	if err := t.Reply(author, body); err != nil {
		return nil, err
	}
	m := &t.Messages[len(t.Messages)-1]
	m.Request = &ReviewRequest{To: to, Revision: selection.Revision, Start: selection.Start, Quote: selection.Quote}
	f.Version = max(f.Version, 3)
	return m, nil
}

// FindRequest locates the visible discussion whose guard covers the request.
func (f *File) FindRequest(id string) (*Thread, *Message, error) {
	for i := range f.Threads {
		t := &f.Threads[i]
		for j := range t.Messages {
			m := &t.Messages[j]
			if m.Request != nil && m.ID == id {
				return t, m, nil
			}
		}
	}
	return nil, nil, errors.New("review request not found")
}

// Respond runs after checking the supplied revision against the source. A
// matching retry returns the original answer with added=false: skip publication.
func (f *File) Respond(t *Thread, requestID, author, outcome, body string, agent bool, revision string, loc anchor.Location) (answer *Message, added bool, err error) {
	if t.Status != "open" {
		return nil, false, errors.New("reopen the resolved thread before answering")
	}
	if !validOutcome(outcome) || !validText(body) {
		return nil, false, errors.New("expected complete or approve with nonblank UTF-8 evidence")
	}
	var request *ReviewRequest
	for i := range t.Messages {
		m := &t.Messages[i]
		if m.ID == requestID && m.Request != nil {
			request = m.Request
			if author != request.To {
				return nil, false, ErrDenied
			}
			if !MatchesTarget(revision, loc, t.Anchor.Quote, request.Revision, request.Start, request.Quote) {
				return nil, false, fmt.Errorf("review target changed: %w", ErrStale)
			}
		}
		if request != nil && m.Response != nil && m.Response.RequestID == requestID {
			if m.Author != author || m.Agent != agent || m.Body != body || m.Response.Outcome != outcome {
				return nil, false, fmt.Errorf("review request already answered: %w", ErrStale)
			}
			return m, false, nil
		}
	}
	if request == nil {
		return nil, false, errors.New("review request not found")
	}
	if err := t.Reply(author, body); err != nil {
		return nil, false, err
	}
	answer = &t.Messages[len(t.Messages)-1]
	answer.Response = &ReviewResponse{RequestID: requestID, Outcome: outcome}
	answer.Agent = agent
	return answer, true, nil
}

// StampSuggestion attributes a freshly created proposal to a remote agent.
func (f *File) StampSuggestion(s *Suggestion, a Access) {
	if a.Agent {
		s.Agent = true
		f.Version = max(f.Version, 3)
	}
}
