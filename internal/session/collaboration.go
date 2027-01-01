package session

import (
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/review"
)

// Collaboration operations use the guard for the entire discussion, even
// when ID identifies a request or a proposal rather than the thread itself.
func (a Action) Collaboration() bool {
	switch a.Op {
	case "assign", "unassign", "request", "complete", "approve", "suggest", "accept", "reject", "address":
		return true
	}
	return false
}

func (a Action) authored() bool {
	switch a.Op {
	case "highlight", "comment", "reply", "request", "complete", "approve", "suggest", "address":
		return true
	}
	return false
}

// A local CLI operation need not supply a thread guard, but a response
// always identifies the source revision its author reviewed.
func (a Action) checkCollaboration() error {
	if a.Op == "address" {
		return a.checkAddress()
	}
	response := a.Op == "complete" || a.Op == "approve"
	switch {
	case strings.TrimSpace(a.ID) == "":
		return fmt.Errorf("%s requires a target ID", a.Op)
	case a.MessageID != "" || a.SuggestionID != "" || a.End != nil:
		return fmt.Errorf("%s does not take address evidence", a.Op)
	case a.Undo != "" || a.Start != nil || a.Quote != "":
		return fmt.Errorf("%s does not take an undo action or selection", a.Op)
	case a.Author != "" && !a.authored():
		return fmt.Errorf("%s does not take an author", a.Op)
	case response && strings.TrimSpace(a.Revision) == "":
		return fmt.Errorf("%s requires the reviewed revision", a.Op)
	case a.Op == "suggest" && a.Replacement == nil:
		return fmt.Errorf("%s requires an explicit replacement", a.Op)
	case a.Op != "suggest" && a.Replacement != nil:
		return fmt.Errorf("%s does not take a replacement", a.Op)
	case (a.Op == "request" || response) && strings.TrimSpace(a.Body) == "":
		return fmt.Errorf("%s requires a nonblank body", a.Op)
	case a.Op != "request" && !response && a.Body != "":
		return fmt.Errorf("%s does not take a body", a.Op)
	case a.Op == "request" || a.Op == "assign":
		if !review.ValidHandle(a.Assignee) {
			return fmt.Errorf("%s requires a valid handle", a.Op)
		}
	case a.Assignee != "":
		return fmt.Errorf("%s does not take an assignee", a.Op)
	}
	return nil
}

// Address evidence is never implied: every caller, local or remote, names
// the inspected revision and whole-thread guard. Only one link is allowed,
// and an omitted range endpoint is never read as zero.
func (a Action) checkAddress() error {
	switch {
	case strings.TrimSpace(a.ID) == "":
		return errors.New("address requires a thread ID")
	case strings.TrimSpace(a.MessageID) == "":
		return errors.New("address requires the addressed message ID")
	case strings.TrimSpace(a.Revision) == "":
		return errors.New("address requires the reviewed revision")
	case strings.TrimSpace(a.Guard) == "":
		return errors.New("address requires the whole-thread guard")
	case strings.TrimSpace(a.Body) == "":
		return errors.New("address requires nonblank evidence")
	case a.Undo != "" || a.Quote != "" || a.Assignee != "" || a.Replacement != nil:
		return errors.New("address does not take an undo action, quote, assignee or replacement")
	case (a.Start == nil) != (a.End == nil):
		return errors.New("address range requires both start and end")
	case a.Start != nil && a.SuggestionID != "":
		return errors.New("address takes either a suggestion or a range, not both")
	case a.Start != nil && (*a.Start < 0 || *a.End < *a.Start):
		return errors.New("invalid address range")
	}
	return nil
}

// The caller holds the directory lock. A false write result lets an exact
// response retry return the original message without replacing the sidecar.
// Source-changing acceptance uses the separate two-file publication protocol.
func (a Action) collaborate(file *review.File, source []byte, revision string, access review.Access) (*review.Thread, bool, error) {
	var t *review.Thread
	var s *review.Suggestion
	var err error
	switch a.Op {
	case "reject":
		t, s, err = file.Suggestion(a.ID)
	case "complete", "approve":
		t, _, err = file.FindRequest(a.ID)
	default:
		t, err = file.Find(a.ID)
	}
	if a.Guard != "" && (err != nil || a.Guard != file.Project(access).ThreadGuard(t)) {
		return nil, false, review.ErrStale
	}
	if err != nil {
		return nil, false, err
	}
	if err := access.CheckTargetCompatibility(t.Target); err != nil {
		return nil, false, err
	}

	switch a.Op {
	case "address":
		// applyAs already required Revision to equal the locked source.
		link := review.AddressLink{SuggestionID: a.SuggestionID, Start: a.Start, End: a.End}
		_, err = file.Address(t, a.Author, access.Agent, a.Body, a.MessageID, revision, link, source)
		return t, true, err
	case "assign", "unassign":
		err = t.Assign(a.Assignee)
	case "reject":
		err = s.Reject()
	case "complete", "approve":
		loc := t.Anchor.Locate(source, revision)
		_, added, err := file.Respond(t, a.ID, a.Author, a.Op, a.Body, access.Agent, revision, loc)
		return t, added, err
	case "request", "suggest":
		selection, err := t.Selection(source, revision)
		if err != nil {
			return nil, false, err
		}
		if a.Op == "request" {
			_, err = file.Request(t, selection, a.Author, a.Assignee, a.Body)
		} else {
			s, err = t.Suggest(selection, a.Author, *a.Replacement)
			if err == nil {
				file.StampSuggestion(s, access)
			}
		}
		return t, true, err
	}
	return t, true, err
}
