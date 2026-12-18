package session

import (
	"strings"

	"github.com/astrojerms/doct/internal/review"
)

// Allowed checks the principal's role for a mutation. Target-specific checks
// (ownership, recipient and current guards) still run under the review lock.
func Allowed(access review.Access, op string) bool {
	if access.Agent {
		switch op {
		case "comment", "reply", "address", "complete", "approve":
			return access.Role == "commenter" || access.Role == "proposer"
		case "suggest":
			return access.Role == "proposer"
		}
		return false
	}

	local := access.Role == ""
	editor := local || access.Role == "open" || access.Role == "editor"
	switch op {
	case "highlight", "comment", "reply", "address", "complete", "approve", "suggest", "edit", "delete", "undo":
		return editor || access.Role == "commenter"
	case "init", "resolve", "reopen", "reattach", "unhighlight", "delete-thread", "assign", "unassign", "request", "reject":
		return editor
	case "accept":
		return local || access.Role == "editor" && access.SourceWrite && strings.TrimSpace(access.Name) != ""
	case "purge":
		return local
	}
	return false
}

// Allowed presents role capabilities to clients. Use nil for a direct file,
// and an explicit Role of "open" for anonymous loopback sessions.
func (a *Actor) Allowed(op string) bool {
	if a == nil {
		return Allowed(review.Access{}, op)
	}
	return a.Role != "" && Allowed(review.Access{
		Role: a.Role, Name: a.Name, Agent: a.Agent, SourceWrite: a.SourceWrite,
	}, op)
}

func checkAccess(a review.Access, documentID string) error {
	if (a.Agent || a.DocumentID != "") && (documentID == "" || a.DocumentID != documentID) {
		return ErrAccess
	}
	if a.Active != nil && !a.Active() {
		return ErrAccess
	}
	return nil
}
