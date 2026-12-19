package agentops

import (
	"context"
	"errors"
	"fmt"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type SuggestionResult struct {
	Path       string            `json:"path,omitempty"`
	Revision   string            `json:"revision,omitempty"`
	DocumentID string            `json:"document_id,omitempty"`
	Instance   string            `json:"instance,omitempty"`
	Suggestion review.Suggestion `json:"suggestion"`
	Diff       string            `json:"diff"`
}

// Work is projected from the same snapshot as Summary, which is unchanged.
type SummaryResult struct {
	Path       string                  `json:"path"`
	Revision   string                  `json:"revision"`
	DocumentID string                  `json:"document_id"`
	Summary    []session.ReviewSummary `json:"summary"`
	Work       []session.WorkGroup     `json:"work"`

	// Pending proposals retain historical report IDs even on resolved
	// threads. Human output needs their states from this same snapshot.
	AddressStates map[string]map[string]string `json:"-"`
}

type NotificationsResult struct {
	Path          string                        `json:"path"`
	Revision      string                        `json:"revision"`
	DocumentID    string                        `json:"document_id"`
	Notifications []session.ThreadNotifications `json:"notifications"`
}

func (q *operation) activity(ctx context.Context) (any, error) {
	var filter session.ThreadFilter
	if q.Op != "summary" {
		if !review.ValidHandle(q.Author) {
			return nil, fmt.Errorf("%s requires a valid handle", q.Op)
		}
		if q.Access.Role != "" && q.Author != q.Access.Name {
			return nil, session.ErrDenied
		}
		if q.Op == "inbox" {
			filter.Inbox = q.Author
		}
	}
	v, err := q.view(ctx, filter)
	if err != nil {
		return nil, err
	}
	if q.Op == "summary" {
		r := SummaryResult{
			Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID,
			Summary: session.Summary(v), Work: session.Work(v),
		}
		for i := range v.Threads {
			t := &v.Threads[i]
			if len(t.AddressState) != 0 && len(t.Suggestions) != 0 {
				if r.AddressStates == nil {
					r.AddressStates = make(map[string]map[string]string)
				}
				r.AddressStates[t.ID] = t.AddressState
			}
		}
		return r, nil
	}
	// Only a human in a single-review session may select another handle.
	if v.Actor != nil && (q.doc != nil || v.Actor.Agent) && q.Author != v.Actor.Name {
		return nil, session.ErrDenied
	}
	if q.Op == "inbox" {
		return list(v), nil
	}
	return NotificationsResult{
		Path: v.Path, Revision: v.Revision, DocumentID: v.DocumentID,
		Notifications: session.Notifications(v, q.Author),
	}, nil
}

func (q *operation) apply(ctx context.Context) (any, error) {
	a := session.Action{
		Op: q.Op, ID: q.ID, Revision: q.Revision, Quote: q.Quote, Body: q.Body,
		Author: q.Author, Start: q.Start, Guard: q.Guard, Undo: q.Undo, Assignee: q.Assignee,
		Target: q.Target, ExpectedDocumentID: q.ExpectedDocumentID, Instance: q.Instance,
	}
	if q.Op == "address" {
		a.MessageID, a.SuggestionID, a.End = q.Message, q.Suggestion, q.End
	} else if q.Message != "" || q.Suggestion != "" {
		return nil, fmt.Errorf("%w: %s does not take address evidence", session.ErrInvalid, q.Op)
	}
	if !a.Target.IsZero() && q.doc == nil {
		if a.ExpectedDocumentID == nil || a.Revision == "" {
			return nil, fmt.Errorf("%w: target requires revision and expected_document_id", session.ErrInvalid)
		}
		if q.Session != nil && a.Instance == "" {
			// Only the remote MCP launcher's pinned session may supply this.
			a.Instance = q.Session.Instance
		}
		if session.Remote(q.path) != (a.Instance != "") {
			return nil, fmt.Errorf("%w: instance is required for a URL target and not allowed locally", session.ErrInvalid)
		}
	}
	if q.Op == "suggest" {
		a.Replacement = &q.Replacement
	}
	if q.Session != nil {
		if err := a.Bind(*q.Session); err != nil {
			return nil, err
		}
	}
	var r session.Result
	var err error
	switch {
	case q.Op == "reply" && q.Guard != "":
		if q.store != nil {
			r, err = session.BoundReplyWithAssets(q.store, a, q.Access, q.Images)
		} else if q.doc != nil || q.Session != nil || q.Images != nil {
			return nil, session.ErrDenied
		} else {
			r, err = session.LocalGuardedReply(q.path, a, q.Access)
		}
	case q.doc != nil:
		// A one-shot command has no cached view. The bound client fills
		// missing live preconditions without refreshing supplied ones.
		r, err = q.doc.Apply(ctx, session.View{}, a)
	case q.store != nil:
		r, err = session.BoundApplyWithAssets(q.store, a, q.Access, q.Images)
	case session.Remote(q.path):
		r, err = session.Apply(ctx, q.path, a)
	default:
		r, err = session.LocalApplyWithAssets(q.path, a, q.Access, q.Images)
	}
	if err != nil {
		return nil, err
	}
	switch q.Op {
	case "suggest", "accept", "reject":
		proposal, err := q.proposal(r.Thread)
		if err != nil {
			return nil, err
		}
		if q.doc != nil {
			proposal.Path, proposal.DocumentID = r.Path, r.DocumentID
			proposal.Revision, proposal.Instance = r.Revision, r.Instance
		}
		return proposal, nil
	default:
		if q.doc == nil {
			r.Path, r.Instance = q.path, ""
		}
		return Detail(r), nil
	}
}

// Preserve the proposal-only CLI/MCP receipt. The returned thread is from
// the same mutation: a subsequent read could already include another edit.
func (q *Request) proposal(t *session.Thread) (SuggestionResult, error) {
	if q.Op == "suggest" {
		if t.ID == q.ID && len(t.Suggestions) != 0 {
			s := t.Suggestions[len(t.Suggestions)-1]
			if s.Status == "pending" && s.Replacement == q.Replacement {
				return SuggestionResult{Suggestion: s, Diff: s.Diff()}, nil
			}
		}
	} else {
		for _, s := range t.Suggestions {
			if s.ID == q.ID && s.Status == q.Op+"ed" {
				return SuggestionResult{Suggestion: s, Diff: s.Diff()}, nil
			}
		}
	}
	return SuggestionResult{}, errors.New("session result is missing the updated suggestion")
}
