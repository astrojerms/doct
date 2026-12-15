package session

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/review"
)

func TestSummaryFollowsReviewedOccurrence(t *testing.T) {
	const source = "λ λ\r\n"
	selection := anchor.Anchor{Revision: "current", Start: len("λ "), Quote: "λ"}
	request := func(id string) review.Message {
		return review.Message{ID: id, Author: "Sam", Body: "Check?", Request: &review.ReviewRequest{
			To: "Jo", Revision: selection.Revision, Start: selection.Start, Quote: selection.Quote,
		}}
	}
	v := View{Revision: selection.Revision, Markdown: source, Threads: []Thread{{
		Thread: review.Thread{
			ID: "discussion", Status: "resolved", Anchor: selection,
			Messages: []review.Message{
				request("first"), request("second"), request("third"),
				{ID: "prose", Author: "Jo", Body: "approved"},
				{ID: "approval", Author: "Jo", Body: "evidence", Agent: true, Response: &review.ReviewResponse{RequestID: "third", Outcome: "approve"}},
				{ID: "work", Author: "Jo", Body: "evidence", Response: &review.ReviewResponse{RequestID: "first", Outcome: "complete"}},
			},
			Suggestions: []review.Suggestion{
				{ID: "past", Status: "rejected", Anchor: selection},
				{ID: "deletion", Status: "pending", Anchor: selection, Author: "Jo", Agent: true},
				{ID: "final", Status: "accepted", Anchor: selection},
			},
		},
		Location: selection.Locate([]byte(source), selection.Revision),
		Controls: []review.Control{{ID: "discussion", Guard: "thread-guard"}, {ID: "first", Guard: "message-guard"}},
	}}}
	completed := ReviewItem{RequestID: "first", Author: "Sam", To: "Jo", Revision: "current", ResponseID: "work", Outcome: "complete", Responder: "Jo"}
	open := ReviewItem{RequestID: "second", Author: "Sam", To: "Jo", Revision: "current"}
	approved := ReviewItem{RequestID: "third", Author: "Sam", To: "Jo", Revision: "current", ResponseID: "approval", Outcome: "approve", Responder: "Jo", Agent: true}
	pending := PendingItem{SuggestionID: "deletion", Revision: "current", Author: "Jo", Agent: true, Guard: "thread-guard"}
	want := []ReviewSummary{{ThreadID: "discussion", Completions: []ReviewItem{completed}, Outstanding: []ReviewItem{open}, Approvals: []ReviewItem{approved}, Stale: []ReviewItem{}, Pending: []PendingItem{pending}}}
	if got := Summary(v); !reflect.DeepEqual(got, want) {
		t.Fatalf("outcomes on resolved discussion: %+v", got)
	}

	pending.Stale = true
	want = []ReviewSummary{{ThreadID: "discussion", Stale: []ReviewItem{completed, open, approved}, Outstanding: []ReviewItem{}, Completions: []ReviewItem{}, Approvals: []ReviewItem{}, Pending: []PendingItem{pending}}}
	for _, tc := range []struct {
		name, revision, quote string
		location              anchor.Location
	}{
		{"unrelated save", "new", "λ", v.Threads[0].Location},
		{"another copy", "current", "λ", (anchor.Anchor{Revision: "current", Quote: "λ"}).Locate([]byte(source), "current")},
		{"another quote", "current", "η", v.Threads[0].Location},
		{"unplaced", "current", "λ", anchor.Location{State: "ambiguous"}},
	} {
		changed := v
		changed.Threads = slices.Clone(v.Threads)
		changed.Revision, changed.Threads[0].Anchor.Quote, changed.Threads[0].Location = tc.revision, tc.quote, tc.location
		if got := Summary(changed); !reflect.DeepEqual(got, want) {
			t.Errorf("%s transferred approval or lost pending decision: %+v", tc.name, got)
		}
	}
	// The thread may have relocated before these requests were posted.
	v.Threads[0].Anchor.Start, v.Threads[0].Anchor.Revision = 0, "older"
	v.Threads[0].Suggestions[1].Status = "rejected"
	if got := Summary(v); len(got) != 1 || !slices.Equal(got[0].Approvals, []ReviewItem{approved}) || len(got[0].Pending) != 0 {
		t.Fatalf("lost approval at current location or kept decided proposal: %+v", got)
	}
}

func TestNotificationsAndInboxHaveIndependentReasons(t *testing.T) {
	v := View{Threads: []Thread{{Thread: review.Thread{
		ID: "one", Status: "open", Assignee: "Sam", Author: "Lee",
		Messages: []review.Message{
			{ID: "opener", Author: "Lee", Body: `"Support @Sam"@example.org @sam @Sam.ops <x@Sam>`},
			{ID: "question", Author: "Sam", Body: "Explain?", Request: &review.ReviewRequest{To: "Jo"}},
			{ID: "reply", Author: "Lee", Body: "**@Sam** and @Sam: look"},
			{ID: "mine", Author: "Sam", Body: "Thanks"},
			{ID: "answer", Author: "Jo", Agent: true, Body: "Evidence", Response: &review.ReviewResponse{RequestID: "question", Outcome: "approve"}},
		},
	}}, {Thread: review.Thread{ID: "other", Author: "Pat", Status: "open", Messages: []review.Message{{ID: "other-opener", Author: "Pat", Body: "unrelated"}}}}}}
	assignment := Notification{Reason: "assignment"}
	mention := Notification{Reason: "mention", MessageID: "reply", Author: "Lee"}
	reply := Notification{Reason: "reply", MessageID: "reply", Author: "Lee"}
	response := Notification{Reason: "response", MessageID: "answer", Author: "Jo", Agent: true, RequestID: "question", Outcome: "approve"}
	check := func(wantInbox bool, want ...Notification) {
		t.Helper()
		got := Notifications(v, "Sam")
		if len(got) != 1 || got[0].ThreadID != "one" || !slices.Equal(got[0].Items, want) {
			t.Fatalf("notifications: got %+v, want %+v", got, want)
		}
		matches := Inbox(v, "Sam")
		if wantInbox && (len(matches) != 1 || matches[0].ID != "one") || !wantInbox && len(matches) != 0 {
			t.Fatalf("unexpected inbox: %+v", matches)
		}
	}
	check(true, assignment, mention, reply, response)
	check(true, assignment, mention, reply, response)
	th := &v.Threads[0]
	th.Status = "resolved"
	check(false, assignment, mention, reply, response)
	th.Status, th.Assignee = "open", ""
	check(true, mention, reply, response)
	th.Messages[2].Body = "edited without a mention"
	check(false, reply, response)
	th.Messages[2].Deleted, th.Messages[2].Body = true, ""
	check(false, response)
	if got := Notifications(v, "Jo"); len(got) != 1 || !slices.Equal(got[0].Items, []Notification{
		{Reason: "request", MessageID: "question", RequestID: "question", Author: "Sam"},
		{Reason: "reply", MessageID: "mine", Author: "Sam"},
	}) || len(Inbox(v, "Jo")) != 0 {
		t.Fatalf("typed question routed as an assignment or answer echoed: %+v", got)
	}
	if got := Notifications(v, "Pat"); len(got) != 0 {
		t.Fatalf("unrelated participant received notifications: %+v", got)
	}
	th.Assignee = "Sam"
	v.Actor = &Actor{Name: "Jo", Agent: true}
	if len(Inbox(v, "Sam")) != 0 || len(Notifications(v, "Sam")) != 0 || len(Notifications(v, "Jo")) != 1 {
		t.Fatal("agent handle filter not bound to authenticated identity")
	}
}

func TestReplyParticipationOnHighlight(t *testing.T) {
	v := View{Threads: []Thread{{Thread: review.Thread{
		ID: "highlight", Author: "Ada", CreatedAt: time.Unix(1, 0),
		Messages: []review.Message{
			{ID: "first", Author: "Ada", CreatedAt: time.Unix(2, 0), Body: "later reply"},
			{ID: "second", Author: "Ben", CreatedAt: time.Unix(3, 0), Deleted: true},
		},
		Suggestions: []review.Suggestion{{ID: "proposal", Author: "Cal", Status: "pending"}},
	}}}}
	if got := Notifications(v, "Cal"); len(got) != 1 || !slices.Equal(got[0].Items, []Notification{{Reason: "reply", MessageID: "first", Author: "Ada"}}) {
		t.Fatalf("proposal author missed first reply on highlight: %+v", got)
	}
	if got := Notifications(v, "Ben"); len(got) != 0 {
		t.Fatalf("withdrawn message counted as participation: %+v", got)
	}
}
