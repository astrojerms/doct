package offline

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/question"
)

func TestPlanCompleteChoiceBudget(t *testing.T) {
	r := Result{Conflicts: make([]Conflict, 1024)}
	for i := range r.Conflicts {
		r.Conflicts[i] = Conflict{Kind: "source", StartLine: 2*i + 1, Work: "insert A\n", Hub: "insert B\n"}
	}
	if err := checkPreviewSize(r); err != nil {
		t.Fatal(err)
	}
	r.Conflicts = append(r.Conflicts, Conflict{Kind: "assignment", ThreadID: "thread", Work: "Ada", Hub: "Bo"})
	if err := checkPreviewSize(r); err == nil {
		t.Fatal("exceeded the command budget by appending a discussion decision")
	}
}

func TestPlanBudgetIncludesRepeatedContext(t *testing.T) {
	// The same visible selection can appear in thousands of reply records.
	// Count its cost each time, not once per thread or per input file.
	quote := strings.Repeat("a", (32<<10)-256-len("thread"))
	r := Result{Changes: make([]Change, 2047), Conflicts: []Conflict{{Kind: "assignment", ThreadID: "thread", Quote: quote}}}
	for i := range r.Changes {
		r.Changes[i] = Change{Kind: "reply", ThreadID: "thread", Quote: quote}
	}
	if err := checkPreviewSize(r); err != nil {
		t.Fatal(err)
	}
	r.Conflicts[0].Work = "x"
	if err := checkPreviewSize(r); err == nil {
		t.Fatal("accepted a preview over budget by one byte")
	}

	// A custom explanation does not account for the answer's ID,
	// fingerprint or array entries. Make the final option the excess byte.
	r.Conflicts[0].Work = ""
	a := &question.Answer{QuestionID: "plan", Digest: "sha256:" + strings.Repeat("0", 64), Kind: "rank",
		Value: question.Value{Data: []string{"first", "b"}}}
	c := &r.Changes[0]
	c.Kind, c.Answer, c.Quote = "answer", a, "original fence"
	c.Value = quote[:len(quote)-len(c.Quote)-len(a.QuestionID)-len(a.Digest)-len(a.Kind)-len("first")]
	if err := checkPreviewSize(r); err == nil {
		t.Fatal("a ranked answer exceeded the preview budget")
	}
}
