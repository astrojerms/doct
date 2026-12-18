//go:build linux || darwin

package e2e

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"
)

// Scripted fixtures for the review-rounds journeys. Everything below these
// inputs is checked against what the real binary returned or wrote; the
// journeys log what they executed separately with t.Log.
const (
	roundStorage   = "Use one database per worker."
	roundWorkers   = "Workers run in separate processes."
	roundAlerts    = "Page the on-call engineer when the queue stalls."
	roundOwners    = "The platform team owns the queue."
	roundRecovery  = "Replay the journal after a crash."
	roundRetention = "Keep completed jobs for seven days."
	// Revision A, then B (the batch limit only), then C: a deleted section
	// and a separate replacement. Storage, Alerts and Owners keep their
	// surrounding bytes, so their discussions stay attached.
	roundHead = "# Queue design\n\n## Storage\n\n" + roundStorage + "\n\n## Workers\n\n" + roundWorkers +
		"\n\n## Alerts\n\n" + roundAlerts + "\n\n## Owners\n\n" + roundOwners + "\n\n## Scaling\n\nAdd workers as load grows.\n\n"
	roundA = roundHead + "## Recovery\n\n" + roundRecovery + "\n\n## Limits\n\nCap each batch at 500 items.\n\n" +
		"## Retention\n\n" + roundRetention + "\n"
	roundB = roundHead + "## Recovery\n\n" + roundRecovery + "\n\n## Limits\n\nCap each batch at 200 items.\n\n" +
		"## Retention\n\n" + roundRetention + "\n"
	roundKept = "Keep completed jobs for fourteen days."
	roundC    = roundHead + "## Limits\n\nCap each batch at 200 items.\n\n## Retention\n\n" + roundKept + "\n"
)

// The complete remaining-work projection as a CLI or MCP consumer reads it.
type workItem struct {
	Kind         string
	MessageID    string `json:"message_id"`
	RequestID    string `json:"request_id"`
	To           string
	AddressID    string `json:"address_id"`
	SuggestionID string `json:"suggestion_id"`
	Author       string
	Agent        bool
	Revision     string
	Start, End   *int
	Reason       string
	Detail       string
	Stale        bool
	AddressedBy  []string `json:"addressed_by"`
}

type decidedItem struct {
	SuggestionID    string `json:"suggestion_id"`
	Status, Result  string
	AppliedRevision string `json:"applied_revision"`
	Author          string
	Agent           bool
}

type workGroup struct {
	ThreadID          string `json:"thread_id"`
	Status, Placement string
	Kinds             []string
	Items             []workItem
	Decided           []decidedItem
}

func workFor(t *testing.T, work []workGroup, threadID string) workGroup {
	t.Helper()
	for _, g := range work {
		if g.ThreadID == threadID {
			return g
		}
	}
	t.Fatalf("thread %s missing from work %+v", threadID, work)
	return workGroup{}
}

// Supplement TestRoundCLIInterruptedMark with the state a crash leaves at the
// pass's temporary name. Neither a partial nor a complete unrenamed record is
// ever read; a retry with a fresh guard reuses the checkpoint an interrupted
// mark already published and clears the leftover.
func TestRoundJourneyInterruptedMark(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, roundA)
	d.ok(t, "init", path)
	d.json(t, "comment", path, "--quote", roundStorage, "--author", "Jo", "--body", "Who coordinates writes?", "--json")
	previous := d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)
	pass := cliPassFiles(t)[0]
	record, err := os.ReadFile(pass)
	if err != nil {
		t.Fatal(err)
	}
	plant := func(body []byte) {
		t.Helper()
		if err := os.WriteFile(pass+".new", body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	cleared := func() {
		t.Helper()
		if _, err := os.Stat(pass + ".new"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a mark kept the leftover replacement: %v", err)
		}
	}

	// Interrupted after publishing B's checkpoint and while writing the
	// replacement: the previous pass still applies, with a fresh guard.
	d.writeFixture(t, path, roundB)
	stale := d.cliRound(t, "Jo")
	published := d.checkpoint(t)
	plant([]byte(`{"version":`))
	retry := d.cliRound(t, "Jo")
	retry.available(t, previous.Entry)
	if retry.Guard == stale.Guard {
		t.Fatal("a published checkpoint must refresh the guard")
	}
	d.reject(t, "round", path, "--as", "Jo", "--mark-reviewed", stale.Guard)
	history := d.revisions(t).Entries
	reused := d.cliMark(t, "Jo", retry.Guard)
	if reused.Checkpointed || reused.Entry.ID != published.ID || !reflect.DeepEqual(d.revisions(t).Entries, history) {
		t.Fatalf("the retry must reuse the published checkpoint: %+v", reused)
	}
	cleared()
	d.cliRound(t, "Jo").available(t, published)

	// A complete record that was never renamed, here the earlier pass, is
	// not the pass either; the next mark replaces the real one and clears it.
	plant(record)
	current := d.cliRound(t, "Jo")
	current.available(t, published)
	if len(current.Comparison.Inline) != 0 {
		t.Fatalf("an unrenamed record changed the baseline: %+v", current)
	}
	d.writeFixture(t, path, roundC)
	latest := d.cliMark(t, "Jo", d.cliRound(t, "Jo").Guard)
	cleared()
	if got, _ := os.ReadFile(pass); bytes.Equal(got, record) {
		t.Fatal("the mark did not replace the pass")
	}
	d.cliRound(t, "Jo").available(t, latest.Entry)
	t.Logf("executed: partial and unrenamed records ignored; retry reused %s; next mark at %s cleared the leftover",
		published.ID, latest.Entry.ID)
}
