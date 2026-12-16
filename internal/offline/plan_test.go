package offline

import (
	"strings"
	"testing"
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
}
