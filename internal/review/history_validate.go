package review

import (
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
)

// Validate the ordered index before using binary search. File.Validate checks
// that every entry was consumed exactly once, including retired descendants.
func (f *File) validateIndex(ids map[string]bool) error {
	if len(f.History) == 0 {
		return nil
	}
	doc := stateDigest(f.DocumentID)
	for i, h := range f.History {
		if !validText(h.Target) || i > 0 && f.History[i-1].Target >= h.Target {
			return errors.New("invalid or unordered history target")
		}
		if h.Owner != "" && !validDigest(h.Owner) || len(h.Steps) == 0 && (h.Owner == "" || h.Steps != nil) || h.Retired != nil && len(h.Retired) == 0 {
			return errors.New("invalid history record")
		}
		root := stateDigest([2]string{doc, h.Target})
		var prev step
		for j, s := range h.Steps {
			if !validDigest(s.Before) || !validDigest(s.After) || j > 0 && prev.After != s.Before ||
				ids[s.ID] || s.ID != s.actionID(root, prev.ID) || !validNonce(s) {
				return fmt.Errorf("history %d: invalid action or predecessor at %d", i, j)
			}
			ids[s.ID] = true
			prev = s
		}
	}
	return nil
}

func validNonce(s step) bool {
	if s.Op == "archive" {
		return s.Nonce == ""
	}
	return len(s.Nonce) == 32 && strings.Trim(s.Nonce, "0123456789abcdef") == ""
}

func (m Message) validState(deleted, edited bool) bool {
	if !validText(m.Author) || m.Deleted != deleted {
		return false
	}
	if deleted {
		return m.Body == "" && m.EditedAt == nil && m.EditedBy == ""
	}
	if !validText(m.Body) {
		return false
	}
	if edited {
		return m.EditedAt != nil && validTime(*m.EditedAt) && validText(m.EditedBy)
	}
	return m.EditedAt == nil && m.EditedBy == ""
}

// A nil message denotes a retired child: only its final digest survives.
func (h history) validateMessage(m *Message, current string) error {
	if h.Saved != nil || h.Retired != nil || h.Origin != "" || m == nil && h.Owner != "" {
		return errors.New("unexpected message history data")
	}
	if m != nil && (m.typed() && h.Target != "" || m.Agent && h.Owner != "") {
		return errors.New("unexpected management history for review contribution")
	}
	if len(h.Steps) == 0 {
		if m != nil && !m.validState(false, false) {
			return errors.New("invalid original message")
		}
		return nil
	}
	lastRemoval := len(h.Steps)
	// Every withdrawal has the same immutable identity and empty body.
	// Redacted chains can contain many withdrawals but store the author once.
	var withdrawal string
	if m != nil {
		current = msgDigest(*m)
		if m.Deleted {
			withdrawal = current // validState checks the final message below.
		}
		for lastRemoval--; lastRemoval >= 0; lastRemoval-- {
			op := h.Steps[lastRemoval].Op
			if op == "purge" || op == "archive" {
				break
			}
		}
	}
	var edited, deleted, priorEdited, retained bool
	var prev step
	for i, s := range h.Steps {
		change := s.Op == "edit" || s.Op == "delete"
		if s.Snapshot != "" || s.Own && (!change || m != nil && h.Owner == "") || (s.Prior != nil) != (change && i > lastRemoval) {
			return errors.New("invalid message recovery data")
		}
		if p := s.Prior; p != nil {
			if p.typed() || p.Agent != m.Agent || p.ID != m.ID || p.Author != m.Author ||
				!p.CreatedAt.Equal(m.CreatedAt) || !p.validState(false, edited) || msgDigest(*p) != s.Before {
				return errors.New("message recovery does not match its action")
			}
		}
		switch s.Op {
		case "edit", "delete":
			if deleted || s.Before == s.After {
				return errors.New("invalid message change")
			}
			priorEdited, edited, deleted, retained = edited, s.Op == "edit", s.Op == "delete", true
			if deleted && m != nil {
				if withdrawal == "" {
					withdrawal = msgDigest(Message{ID: m.ID, Author: m.Author, CreatedAt: m.CreatedAt, Deleted: true, Agent: m.Agent})
				}
				if s.After != withdrawal {
					return errors.New("invalid withdrawal state")
				}
			}
		case "undo":
			if prev.Op != "edit" && prev.Op != "delete" || s.After != prev.Before {
				return errors.New("invalid message undo")
			}
			edited, deleted = priorEdited, false
		case "purge", "archive":
			if !retained || s.Before != s.After {
				return errors.New("invalid message redaction")
			}
			retained = false
		default:
			return errors.New("unexpected message operation")
		}
		prev = s
	}
	if prev.After != current || m != nil && !m.validState(deleted, edited) {
		return errors.New("message does not match its history")
	}
	return nil
}

func (h history) validateThread(t Thread) error {
	if h.Target == "" {
		if t.Hidden() || t.Unhighlighted {
			return errors.New("missing thread history")
		}
		return nil
	}
	if h.Owner != "" || !validDigest(h.Origin) {
		return errors.New("invalid thread history")
	}
	var hidden, unmarked, removed bool
	var prev step
	for _, s := range h.Steps {
		if removed || s.Own || s.Prior != nil || s.Op != "reattach" && s.Before != s.After {
			return errors.New("invalid thread action")
		}
		snapshot := s.Op == "delete-thread" || hidden && (s.Op == "purge" || s.Op == "archive")
		if snapshot && !validDigest(s.Snapshot) || !snapshot && s.Snapshot != "" {
			return errors.New("invalid thread snapshot")
		}
		switch s.Op {
		case "unhighlight":
			if hidden || unmarked {
				return errors.New("invalid highlight removal")
			}
			unmarked = true
		case "reattach":
			if hidden || !t.Target.IsZero() || h.Saved != nil && !h.Saved.Target.IsZero() {
				return errors.New("invalid reattachment")
			}
			unmarked = false
		case "delete-thread":
			if hidden {
				return errors.New("thread already deleted")
			}
			hidden = true
		case "undo":
			switch prev.Op {
			case "delete-thread":
				hidden = false
			case "unhighlight":
				unmarked = false
			default:
				return errors.New("invalid thread undo")
			}
		case "purge", "archive":
			if hidden {
				removed = true
			} else if s.Op != "archive" || prev.Op != "unhighlight" {
				return errors.New("invalid thread redaction")
			}
		default:
			return errors.New("unexpected thread operation")
		}
		prev = s
	}
	if hidden != t.Hidden() || (h.Saved != nil) != (hidden && !removed) || !removed && h.Retired != nil {
		return errors.New("thread visibility does not match its history")
	}
	if hidden {
		if t.Author != "" || t.Status != "" || t.OriginalQuote != "" || t.Anchor != (anchor.Anchor{}) || !t.Target.IsZero() ||
			t.Messages != nil || t.Assignee != "" || t.Suggestions != nil || t.Unhighlighted {
			return errors.New("deleted thread contains discussion data")
		}
		if removed {
			return h.validateRetired(prev.Snapshot)
		}
		if h.Saved.Hidden() || h.Saved.ID != t.ID || !h.Saved.CreatedAt.Equal(t.CreatedAt) || stateDigest(h.Saved) != prev.Snapshot {
			return errors.New("thread recovery does not match deletion")
		}
		t = *h.Saved
	}
	if h.Origin != threadOrigin(t) || prev.After != markDigest(t) || unmarked != t.Unhighlighted {
		return errors.New("thread does not match its history")
	}
	return nil
}

func (h history) validateRetired(snapshot string) error {
	if stateDigest(h.Retired) != snapshot {
		return errors.New("invalid retired child evidence")
	}
	proposals := false
	for _, r := range h.Retired {
		if !validDigest(r.Origin) {
			return errors.New("invalid retired origin")
		}
		if r.Decision == "" {
			if proposals || !validDigest(r.Current) || r.AppliedRevision != "" {
				return errors.New("invalid retired message")
			}
		} else {
			if r.Current != "" || r.Decision != "accepted" && r.Decision != "rejected" ||
				r.AppliedRevision != "" && (r.Decision != "accepted" || !validDigest(r.AppliedRevision)) {
				return errors.New("invalid retired proposal")
			}
			proposals = true
		}
	}
	return nil
}
