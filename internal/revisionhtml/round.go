package revisionhtml

import (
	_ "embed"
	"io"
	"time"

	"github.com/astrojerms/doct/internal/revision"
)

//go:embed round.html
var roundPage string

// Round is everything a private round report may show. It carries no guard,
// other checkpoints, discussion bodies, quotes or storage paths.
type Round struct {
	Handle         string
	Baseline       string // missing, available, unavailable
	BaselineReason string
	GeneratedAt    time.Time
	// Current is the after side, shown in full whatever the baseline.
	Current revision.Side
	// Comparison selects the pass side and current side; only when available.
	Comparison *revision.Comparison
	Decisions  []DecisionGroup
	Work       []WorkGroup
}

// DecisionGroup lists new or changed decisions independently of work.
type DecisionGroup struct {
	ThreadID string
	Items    []Decision
}

type Decision struct {
	New             bool
	SuggestionID    string
	Status          string
	AppliedRevision string
}

// WorkGroup names the owning thread once, regardless of its ID length.
type WorkGroup struct {
	ThreadID string
	Status   string
	Items    []WorkItem
}

// WorkItem includes only the IDs needed to find this work in its thread.
type WorkItem struct {
	Kind         string
	MessageID    string
	RequestID    string
	AddressID    string
	SuggestionID string
}

// WriteRound publishes a new private report, like Write.
func WriteRound(dest string, r Round) error {
	return publish(dest, "round report", func(w io.Writer) error { return renderRound(w, r) })
}

func renderRound(w io.Writer, r Round) error {
	t, err := parse("round", roundPage)
	if err != nil {
		return err
	}
	var view *inline
	if c := r.Comparison; c != nil {
		r.Current = c.After
		v := inlineComparison(*c)
		view = &v
	}
	return t.Execute(w, struct {
		Round
		Generated string
		Inline    *inline
		assets
	}{r, r.GeneratedAt.UTC().Format(time.RFC3339), view, pageAssets()})
}
