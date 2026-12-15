package session

import (
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/review"
)

// Collaboration operations use the guard for the entire discussion, even
// when ID identifies a request or a proposal rather than the thread itself.
func (a Action) Collaboration() bool {
	switch a.Op {
	case "assign", "unassign", "request", "complete", "approve", "suggest", "accept", "reject":
		return true
	}
	return false
}

func (a Action) authored() bool {
	switch a.Op {
	case "highlight", "comment", "reply", "request", "complete", "approve", "suggest":
		return true
	}
	return false
}

// A local CLI operation need not supply a thread guard, but a response
// always identifies the source revision its author reviewed.
func (a Action) checkCollaboration() error {
	response := a.Op == "complete" || a.Op == "approve"
	switch {
	case strings.TrimSpace(a.ID) == "":
		return fmt.Errorf("%s requires a target ID", a.Op)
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

	switch a.Op {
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
