// Package offline reconciles a trusted local checkout with its original review.
// Preview never publishes changes. Only the exact plan and a complete set of
// decisions can start an exchange; an interrupted exchange needs Recover.
package offline

import (
	"errors"

	"github.com/astrojerms/doct/internal/question"
)

var (
	ErrPending     = errors.New("interrupted sync; recover the original checkout and hub with doct sync recover WORK HUB")
	ErrStalePlan   = errors.New("stale sync plan; preview again before deciding")
	ErrUnsupported = errors.New("unsupported offline change")
)

// Result is the public record of one operation. Revisions describe the two
// Markdown files, not their discussions; only Plan can confirm a preview.
type Result struct {
	Work         string     `json:"work"`
	Hub          string     `json:"hub"`
	DocumentID   string     `json:"document_id"`
	State        string     `json:"state"`
	WorkRevision string     `json:"work_revision"`
	HubRevision  string     `json:"hub_revision"`
	Plan         string     `json:"plan"`
	Deferral     string     `json:"deferral"`
	Conflicts    []Conflict `json:"conflicts"`
	Changes      []Change   `json:"changes"`
}

// Conflict gives two exact replacements. An empty alternative is a deletion
// or unassignment. Source ranges start at 1 in the common Markdown; a zero
// line count denotes the gap before StartLine.
type Conflict struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Work      string `json:"work"`
	Hub       string `json:"hub"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Base      string `json:"base"`
	StartLine int    `json:"start_line"`
	LineCount int    `json:"line_count"`
	ThreadID  string `json:"thread_id"`
	Quote     string `json:"quote"`
}

// Change describes compatible work that survives every resolution. Direction
// is work-to-hub, hub-to-work, or both for an independently shared change.
// For a visible answer, Quote is the original fence and Value the current
// explanation. A discussion can move without changing either the question
// answered or the typed choice.
type Change struct {
	Direction string           `json:"direction"`
	Kind      string           `json:"kind"`
	Base      string           `json:"base"`
	Value     string           `json:"value"`
	StartLine int              `json:"start_line"`
	LineCount int              `json:"line_count"`
	ThreadID  string           `json:"thread_id"`
	Quote     string           `json:"quote"`
	ID        string           `json:"id"`
	Author    string           `json:"author"`
	Agent     bool             `json:"agent"`
	Answer    *question.Answer `json:"answer,omitempty"`
}
