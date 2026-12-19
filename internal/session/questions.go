package session

import (
	"reflect"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

// QuestionInventory preserves the distinction between an older listener
// without this extension and a completed scan with no eligible questions.
func (v *View) QuestionInventory() question.Inventory {
	return question.Inventory{QuestionScan: v.QuestionScan, Questions: v.Questions}
}

// AnswerSelection identifies the original question, not the current mark.
// Its quote is the visible thread's OriginalQuote, even after reattachment.
type AnswerSelection struct {
	Revision string `json:"revision"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Stale    bool   `json:"stale"`
}

// SelectAnswer projects a validated delivery slot for a visible opener.
// Source validation already checked the exact question on a matching,
// complete inventory. An unavailable inventory cannot establish freshness.
func SelectAnswer(doc *review.Source, t *review.Thread, reviewed string, start int, loc anchor.Location) *AnswerSelection {
	s := &AnswerSelection{Revision: reviewed, Start: start, End: start + len(t.OriginalQuote)}
	s.Stale = !s.attached(t, doc.Revision(), loc) || doc.Questions().QuestionScan != question.Complete
	return s
}

func (s *AnswerSelection) attached(t *review.Thread, revision string, loc anchor.Location) bool {
	return t.Anchor.Revision == s.Revision && t.Anchor.Start == s.Start &&
		review.MatchesTarget(revision, loc, t.Anchor.Quote, s.Revision, s.Start, t.OriginalQuote)
}

// A complete inventory must be the entire source-ordered list, including
// recommendations and labels. Don't derive a missing list on a peer's behalf.
func (v *View) checkQuestions(source []byte) error {
	if v.Questions == nil && v.QuestionScan == "" {
		return nil
	}
	if strings.TrimSpace(v.Instance) == "" || v.Path == "" || v.HTML != "" ||
		!reflect.DeepEqual(v.QuestionInventory(), question.Scan(v.Path, source)) {
		return ErrAccess
	}
	return nil
}

// The visible delivery and moderation history never travel on the wire.
// Verify what an authorized snapshot can establish independently: a single
// attributed opener, its original fence and slot, and today's exact placement.
func (t *Thread) checkAnswer(revision string, source []byte, inventory question.Inventory) error {
	if t.ValidateAnswer() != nil {
		return ErrAccess
	}
	s := t.AnswerSelection
	if len(t.Messages) == 0 || t.Messages[0].Answer == nil {
		if s != nil {
			return ErrAccess
		}
		return nil
	}
	if s == nil || !t.validControls() {
		return ErrAccess
	}
	slot := review.AnswerSlot{Revision: s.Revision, Start: s.Start}
	if !slot.Valid(t.OriginalQuote) || s.End != s.Start+len(t.OriginalQuote) {
		return ErrAccess
	}
	attached := s.attached(&t.Thread, revision, t.Location)
	if source == nil {
		// A mutation result carries neither source nor inventory. It can
		// contradict attachment, but can't establish a complete scan.
		if !s.Stale && !attached {
			return ErrAccess
		}
		return nil
	}
	if inventory.QuestionScan == "" || !sameLocation(t.Location, t.Anchor.Locate(source, revision)) {
		return ErrAccess
	}
	complete := inventory.QuestionScan == question.Complete
	if complete && s.Revision == revision && inventory.ValidateAnswer(s.Start, t.OriginalQuote, t.Messages[0].Answer) != nil {
		return ErrAccess
	}
	if s.Stale != (!complete || !attached) {
		return ErrAccess
	}
	return nil
}

// An immediate operation may return an existing answer discussion. It can
// never create one or substitute another thread for the requested target.
func (a *Action) matchesAnswerThread(r *Result) bool {
	if r.Instance == "" || a.Instance != "" && r.Instance != a.Instance ||
		a.Op != "accept" && a.Revision != r.Revision {
		return false
	}
	t := r.Thread
	switch a.Op {
	case "comment", "highlight":
		return false
	case "reply":
		if len(t.Messages) < 2 || t.Messages[len(t.Messages)-1].Body != a.Body {
			return false
		}
	}
	return a.targets(t)
}

// Results identify a particular opener and discussion, even for reviewers
// with identical names. Reject collisions with ordinary records as well.
func (v *View) checkAnswerIDs() error {
	if strings.TrimSpace(v.DocumentID) == "" {
		return ErrAccess
	}
	seen := map[string]bool{v.DocumentID: true}
	add := func(id string) bool {
		if seen[id] || strings.TrimSpace(id) == "" {
			return false
		}
		seen[id] = true
		return true
	}
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.Hidden() || !add(t.ID) {
			return ErrAccess
		}
		for j := range t.Messages {
			if !add(t.Messages[j].ID) {
				return ErrAccess
			}
		}
		for j := range t.Suggestions {
			if !add(t.Suggestions[j].ID) {
				return ErrAccess
			}
		}
	}
	for i := range v.Trash {
		if !add(v.Trash[i].ID) {
			return ErrAccess
		}
	}
	return nil
}
