package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestReviewMessageControlsAndRetirement(t *testing.T) {
	f := answeredReview(t)
	th := &f.Threads[0]
	before := storedDiscussion(t, f)
	for _, a := range []Access{{}, {Role: "open"}, {Role: "editor", Name: "Ada"}, {Role: "commenter", Name: "agent.sam", Agent: true}} {
		controls := f.Controls(th, a)
		for _, c := range controls[3:] {
			if c.Manage || c.Purge || c.Undo != "" || c.Guard == "" {
				t.Fatalf("incorrect controls for immutable message: %+v", c)
			}
			for _, action := range []struct{ op, undo, body string }{
				{"edit", "", "revised"}, {"delete", "", ""}, {"purge", "", ""}, {"undo", "forged", ""},
			} {
				if _, err := f.Manage(action.op, c.ID, c.Guard, action.undo, action.body, a); !errors.Is(err, ErrDenied) {
					t.Fatalf("%s on review message: %v", action.op, err)
				}
			}
		}
	}
	if !bytes.Equal(before, storedDiscussion(t, f)) {
		t.Fatal("denied actions changed review")
	}
	localChange(t, &f, "edit", f.Controls(th, Access{})[1], "new ordinary body")
	original := reloadDiscussion(t, f)
	requestID := th.Messages[2].ID
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	f = reloadDiscussion(t, f)
	if _, _, err := f.FindRequest(requestID); err == nil {
		t.Fatal("hidden request still available")
	}
	trash := f.Trash(Access{})[0]
	private := []string{"private passage", "private question", "agent.sam", "private evidence", "private opener", "new ordinary body", "complete"}
	projection, err := json.Marshal([]any{f.Threads, trash})
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, projection, private...)
	shared := f.SharingCopy()
	th = localChange(t, &f, "undo", trash, "")
	if f.Version != 3 || !reflect.DeepEqual(th, &original.Threads[0]) {
		t.Fatal("whole-thread recovery changed review evidence")
	}
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	for _, retired := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, retired), private...)
		retired = reloadDiscussion(t, retired)
		if retired.Version != 3 || len(retired.Trash(Access{})) != 0 {
			t.Fatal("retired discussion lost its version or retained recovery data")
		}
		retired.Version = 2
		if retired.Validate() == nil {
			t.Fatal("accepted a downgrade of immutable retired evidence")
		}
	}
}

func TestReviewMessageRecoveryValidation(t *testing.T) {
	f := answeredReview(t)
	th := &f.Threads[0]
	localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
	f = reloadDiscussion(t, f)
	f.Version = 2
	if f.Validate() == nil {
		t.Fatal("accepted v3 metadata inside a v2 recovery payload")
	}
	f.Version = 3
	h := &f.History[0]
	// Forge a coherent deletion snapshot. Its hidden discussion must still
	// obey the same request/answer rules as a visible discussion.
	h.Saved.Messages[3].Response.RequestID = h.Saved.Messages[0].ID
	deletion := h.last()
	deletion.Snapshot = stateDigest(h.Saved)
	h.Steps = nil
	f.record(h, deletion)
	if f.Validate() == nil {
		t.Fatal("accepted a broken response inside a saved thread")
	}

	for _, kind := range []string{"request", "response", "prior request", "prior agent"} {
		t.Run(kind, func(t *testing.T) {
			f := answeredReview(t)
			th := &f.Threads[0]
			m := &th.Messages[0]
			switch kind {
			case "request":
				m = &th.Messages[2]
			case "response":
				m = &th.Messages[3]
			}
			prior := *m
			if kind == "prior request" {
				prior.Request = th.Messages[2].Request
			}
			if kind == "prior agent" {
				prior.Agent = true
			}
			m.EditedAt, m.EditedBy, m.Body = &m.CreatedAt, "local", "replacement"
			f.record(f.ensureHistory(m.ID), step{Op: "edit", Prior: &prior, Before: msgDigest(prior), After: msgDigest(*m)})
			if f.Validate() == nil {
				t.Fatal("accepted forged review history with valid hashes")
			}
		})
	}
}

func TestAgentContributionsDoNotConferOwnership(t *testing.T) {
	account := Access{Role: "commenter", Name: "Ben", Key: []byte("test account proof")}
	agent := account
	agent.Agent = true
	f := managementFixture(t)
	th := &f.Threads[0]
	f.Stamp(th, account)
	if err := th.Reply(agent.Name, "remote agent"); err != nil {
		t.Fatal(err)
	}
	f.Stamp(th, agent)
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	if f.Version != 3 || th.Messages[1].Agent || !th.Messages[2].Agent || f.history(th.Messages[2].ID).Target != "" {
		t.Fatal("agent attribution changed ownership or failed to persist")
	}
	human := f.Controls(th, account)
	if !human[2].Manage || human[3].Manage {
		t.Fatal("account ownership crossed agent boundary")
	}
	for _, c := range f.Controls(th, agent) {
		if c.Manage || c.Purge || c.Undo != "" {
			t.Fatal("agent received moderation controls")
		}
		if _, err := f.Manage("delete", c.ID, c.Guard, "", "", agent); !errors.Is(err, ErrDenied) {
			t.Fatalf("agent management: %v", err)
		}
	}
	f.Version = 2
	if f.Validate() == nil {
		t.Fatal("accepted an agent reply under v2")
	}
	f.Version = 3
	localChange(t, &f, "delete", human[3], "")
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	if !th.Messages[2].Deleted || !th.Messages[2].Agent {
		t.Fatal("withdrawal lost agent identity")
	}
	localChange(t, &f, "undo", f.Controls(th, Access{})[3], "")
	if !th.Messages[2].Agent || th.Messages[2].Body != "remote agent" {
		t.Fatal("undo changed agent attribution")
	}
	f.ensureHistory(th.Messages[2].ID).Owner = f.history(th.Messages[1].ID).Owner
	if f.Validate() == nil {
		t.Fatal("accepted human proof on agent message")
	}
}

func TestFirstAgentContributionRequiresVersionThree(t *testing.T) {
	for _, kind := range []string{"comment", "suggestion"} {
		t.Run(kind, func(t *testing.T) {
			f := NewFile()
			agent := Access{Agent: true, Name: "bot", Role: "proposer"}
			th, err := f.Add(modelSelection(t, "target"), "bot", "comment")
			if err != nil {
				t.Fatal(err)
			}
			if kind == "comment" {
				f.Stamp(th, agent)
			} else {
				s, err := th.Suggest(th.Anchor, "bot", "")
				if err != nil {
					t.Fatal(err)
				}
				f.StampSuggestion(s, agent)
			}
			if err := th.Reply("bot", "same display name, local human"); err != nil {
				t.Fatal(err)
			}
			f = reloadDiscussion(t, f)
			th = &f.Threads[0]
			if f.Version != 3 || th.Messages[1].Agent || th.Messages[0].Agent != (kind == "comment") ||
				kind == "suggestion" && !th.Suggestions[0].Agent {
				t.Fatalf("incorrect contribution attribution: %+v", th)
			}
			f.Version = 1
			if f.Validate() == nil {
				t.Fatal("accepted agent contribution under v1")
			}
		})
	}
}
