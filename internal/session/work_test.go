package session

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/review"
)

func TestWorkAddressDoesNotClearRequestPlacement(t *testing.T) {
	const id = "check-alpha"
	saved := "sha256:" + strings.Repeat("a", 64)
	th := Thread{Thread: review.Thread{
		ID: "alpha", Status: "open", Anchor: anchor.Anchor{Revision: saved, Quote: "alpha"},
		Messages: []review.Message{{
			ID: id, Author: "lee", Body: "Check alpha?",
			Request: &review.ReviewRequest{To: "sam", Revision: saved, Quote: "alpha"},
		}},
	}}
	var f review.File
	report, err := f.Address(&th.Thread, "jo", true, "Checked.", id, saved, review.AddressLink{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	another, err := f.Address(&th.Thread, "sam", false, "Confirmed.", id, saved, review.AddressLink{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start, end := 5, 10
	th.Location = anchor.Location{State: "attached", Start: &start, End: &end}
	work := Work(View{Revision: "new", Threads: []Thread{th}})
	want := []WorkItem{
		{Kind: WorkPlacementCheck, MessageID: id, RequestID: id, To: "sam", Author: "lee", Revision: saved, Reason: "moved"},
		{Kind: WorkAwaitingVerification, MessageID: id, RequestID: id, AddressID: report.ID, Author: "jo", Agent: true, Revision: saved},
		{Kind: WorkAwaitingVerification, MessageID: id, RequestID: id, AddressID: another.ID, Author: "sam", Revision: saved},
	}
	if len(work) != 1 || !reflect.DeepEqual(work[0].Items, want) ||
		!reflect.DeepEqual(work[0].Kinds, []string{WorkAwaitingVerification, WorkPlacementCheck}) {
		t.Fatalf("work for a moved request with an unlinked report: %+v", work)
	}
}

func TestWorkKindsRegardlessOfPlacementOrState(t *testing.T) {
	const source = "alpha beta beta\n"
	at := func(start, end int) anchor.Location {
		return anchor.Location{State: "attached", Start: &start, End: &end}
	}
	current := anchor.Anchor{Revision: "r2", Start: 0, Quote: "alpha"}
	older := anchor.Anchor{Revision: "r1", Start: 4, Quote: "alpha"}
	comment := func(id string) review.Message { return review.Message{ID: id, Author: "lee", Body: "Why?"} }
	request := func(id, revision string) review.Message {
		return review.Message{ID: id, Author: "lee", Body: "Check?", Request: &review.ReviewRequest{To: "sam", Revision: revision, Start: 0, Quote: "alpha"}}
	}
	pending := func(id string, a anchor.Anchor) review.Suggestion {
		return review.Suggestion{ID: id, Author: "jo", Agent: true, Anchor: a, Status: "pending"}
	}
	thread := func(id, status string, loc anchor.Location, a anchor.Anchor, messages []review.Message, suggestions ...review.Suggestion) Thread {
		return Thread{Thread: review.Thread{ID: id, Status: status, Anchor: a, Messages: messages, Suggestions: suggestions}, Location: loc}
	}
	withdrawn := comment("gone")
	withdrawn.Deleted = true
	hidden := thread("hidden", "open", at(0, 5), current, []review.Message{comment("h")})
	hidden.Deleted = true
	v := View{Revision: "r2", Markdown: source, Threads: []Thread{
		thread("bare", "open", at(0, 5), current, nil),
		// An edit above the passage relocated it by context: confident, not work.
		thread("relocated", "open", at(0, 5), older, []review.Message{comment("m")}),
		thread("lost", "open", anchor.Location{State: "detached"}, older, []review.Message{comment("l")}, pending("p-lost", older)),
		thread("repeated", "open", anchor.Location{State: "ambiguous"}, older, []review.Message{comment("r")}),
		thread("diagram", "open", anchor.Location{State: "detached", Reason: "unverified image"}, current, []review.Message{comment("d")}),
		thread("closed", "resolved", at(0, 5), current, []review.Message{comment("c")}, pending("p-closed", current)),
		thread("done", "resolved", at(0, 5), current, []review.Message{comment("x")},
			review.Suggestion{ID: "old", Author: "jo", Anchor: current, Status: "accepted"}),
		hidden,
		thread("withdrawn", "open", at(0, 5), current, []review.Message{withdrawn}),
		thread("asked", "open", at(0, 5), current, []review.Message{
			request("q-open", "r2"), request("q-done", "r2"), request("q-stale", "r1"),
			{ID: "answer", Author: "sam", Body: "Done.", Response: &review.ReviewResponse{RequestID: "q-done", Outcome: "complete"}},
		},
			review.Suggestion{ID: "applied", Author: "jo", Anchor: current, Status: "accepted", AppliedRevision: "r2"},
			review.Suggestion{ID: "legacy", Author: "jo", Anchor: current, Status: "accepted"},
			review.Suggestion{ID: "no", Author: "jo", Agent: true, Anchor: current, Status: "rejected"},
		),
	}}
	need := func(id string) WorkItem { return WorkItem{Kind: WorkNeedsResponse, MessageID: id, Author: "lee"} }
	group := func(id, status, placement string, kinds []string, items ...WorkItem) WorkGroup {
		return WorkGroup{ThreadID: id, Status: status, Placement: placement, Kinds: kinds, Items: items, Decided: []DecidedItem{}}
	}
	nr, pc, pd := WorkNeedsResponse, WorkPlacementCheck, WorkPendingDecision
	asked := group("asked", "open", "attached", []string{nr, pc},
		WorkItem{Kind: nr, MessageID: "q-open", RequestID: "q-open", To: "sam", Author: "lee", Revision: "r2"},
		WorkItem{Kind: pc, MessageID: "q-stale", RequestID: "q-stale", To: "sam", Author: "lee", Revision: "r1", Reason: "stale"})
	asked.Decided = []DecidedItem{
		{SuggestionID: "applied", Status: "accepted", Result: "applied", AppliedRevision: "r2", Author: "jo"},
		{SuggestionID: "legacy", Status: "accepted", Result: "unknown", Author: "jo"},
		{SuggestionID: "no", Status: "rejected", Result: "rejected", Author: "jo", Agent: true},
	}
	want := []WorkGroup{
		group("bare", "open", "attached", []string{nr}, WorkItem{Kind: nr}),
		group("relocated", "open", "attached", []string{nr}, need("m")),
		group("lost", "open", "detached", []string{nr, pc, pd},
			WorkItem{Kind: pc, Reason: "detached"}, need("l"),
			WorkItem{Kind: pc, SuggestionID: "p-lost", Author: "jo", Agent: true, Revision: "r1", Reason: "unplaced"},
			WorkItem{Kind: pd, SuggestionID: "p-lost", Author: "jo", Agent: true, Revision: "r1", Stale: true}),
		group("repeated", "open", "ambiguous", []string{nr, pc}, WorkItem{Kind: pc, Reason: "ambiguous"}, need("r")),
		group("diagram", "open", "detached", []string{nr, pc}, WorkItem{Kind: pc, Reason: "detached", Detail: "unverified image"}, need("d")),
		group("closed", "resolved", "attached", []string{pd},
			WorkItem{Kind: pd, SuggestionID: "p-closed", Author: "jo", Agent: true, Revision: "r2"}),
		group("withdrawn", "open", "attached", []string{nr}, WorkItem{Kind: nr}),
		asked,
	}
	if got := Work(v); !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", " ")
		t.Fatalf("work:\n%s", gotJSON)
	}

	data, err := json.Marshal(struct {
		Work []WorkGroup `json:"work"`
	}{Work(View{Revision: "r2"})})
	if err != nil || string(data) != `{"work":[]}` {
		t.Fatalf("empty review work = %s, %v", data, err)
	}
}
