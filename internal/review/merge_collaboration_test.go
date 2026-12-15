package review

import "testing"

func mergeQuestion(f *File, id string, second int) {
	t := &f.Threads[0]
	m := mergeReply(id, second)
	m.Request = &ReviewRequest{To: "sam", Revision: t.Anchor.Revision, Start: t.Anchor.Start, Quote: t.Anchor.Quote}
	t.Messages = append(t.Messages, m)
	f.Version = 3
}

func mergeAnswer(f *File, id, request, outcome string) {
	t := &f.Threads[0]
	m := mergeReply(id, 5)
	m.Author, m.Body, m.Agent = "sam", "checked both workers", true
	m.Response = &ReviewResponse{RequestID: request, Outcome: outcome}
	t.Messages = append(t.Messages, m)
}

func TestMergeReviewEvidenceAndIndependentChanges(t *testing.T) {
	base := mergeExample(t)
	for range 2 {
		left, right := mergeSnapshot(t, base), mergeSnapshot(t, base)
		mergeQuestion(&left, "ask", 2)
		mergeAnswer(&left, "answer", "ask", "approve")
		right.Threads[0].Messages = append(right.Threads[0].Messages, mergeReply("other", 3))
		got, _ := mergeBothWays(t, base, left, right, false)
		msgs := got.Threads[0].Messages
		if got.Version != 3 || got.DocumentID != base.DocumentID || len(msgs) != 4 || msgs[0].Body != base.Threads[0].Messages[0].Body ||
			msgs[1].ID != "ask" || msgs[1].Request == nil || *msgs[1].Request != *left.Threads[0].Messages[1].Request ||
			msgs[2].ID != "other" || msgs[3].ID != "answer" || !msgs[3].Agent || msgs[3].Response == nil ||
			*msgs[3].Response != *left.Threads[0].Messages[2].Response {
			t.Fatal("merge lost a request, answer, attribution or independent reply")
		}
		// A shared pair is one contribution, even if both sides have added
		// other work since that pair was made.
		peer := mergeSnapshot(t, left)
		peer.Threads[0].Messages = append(peer.Threads[0].Messages, mergeReply("last", 6))
		shared, _ := mergeBothWays(t, base, got, peer, false)
		if m := shared.Threads[0].Messages; len(m) != 5 || m[1].ID != "ask" || m[3].ID != "answer" || m[4].ID != "last" {
			t.Fatal("shared evidence was lost or repeated")
		}
		if base.Version == 1 {
			mergeAction(t, &base, "edit", "first", "corrected opener")
		}
	}
}

func TestMergeCompetingResponsesAndIndependentMove(t *testing.T) {
	base := mergeExample(t)
	mergeQuestion(&base, "ask", 2)
	left := mergeSnapshot(t, base)
	mergeAnswer(&left, "answer", "ask", "complete")
	for _, outcome := range []string{"complete", "approve"} {
		right := mergeSnapshot(t, base)
		mergeAnswer(&right, "other", "ask", outcome)
		mergeBothWays(t, base, left, right, true)
	}
	collision := mergeSnapshot(t, left)
	collision.Threads[0].Messages[2].Response.Outcome = "approve"
	mergeBothWays(t, base, left, collision, true)
	moved := mergeSnapshot(t, base)
	if err := moved.Reattach(&moved.Threads[0], modelSelection(t, "another passage")); err != nil {
		t.Fatal(err)
	}
	got, _ := mergeBothWays(t, base, left, moved, false)
	th := got.Threads[0]
	if th.Anchor != moved.Threads[0].Anchor || *th.Messages[1].Request != *base.Threads[0].Messages[1].Request ||
		th.Messages[2].Response.RequestID != "ask" || th.Messages[2].Response.Outcome != "complete" {
		t.Fatal("independent reattachment rebased or lost the reviewed target")
	}
}

func TestMergeRejectsRewrittenEvidence(t *testing.T) {
	base := mergeExample(t)
	mergeQuestion(&base, "first-request", 2)
	mergeQuestion(&base, "second-request", 3)
	mergeAnswer(&base, "answer", "second-request", "complete")
	th := &base.Threads[0]
	th.Suggestions[0].Status, th.Suggestions[1].Status = "rejected", "accepted"
	th.Suggestions[0].Agent = true
	for name, change := range map[string]func(*Thread){
		"recipient":         func(t *Thread) { t.Messages[1].Request.To = "Jo" },
		"revision":          func(t *Thread) { t.Messages[1].Request.Revision = digest([]byte("other")) },
		"position":          func(t *Thread) { t.Messages[1].Request.Start++ },
		"quote":             func(t *Thread) { t.Messages[1].Request.Quote = "rewritten" },
		"question":          func(t *Thread) { t.Messages[1].Body = "rewritten" },
		"request reference": func(t *Thread) { t.Messages[3].Response.RequestID = "first-request" },
		"outcome":           func(t *Thread) { t.Messages[3].Response.Outcome = "approve" },
		"response body":     func(t *Thread) { t.Messages[3].Body = "rewritten" },
		"answer kind":       func(t *Thread) { t.Messages[3].Agent = false },
		"message kind":      func(t *Thread) { t.Messages[0].Agent = true },
		"proposal kind":     func(t *Thread) { t.Suggestions[0].Agent = false },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mergeSnapshot(t, base)
			change(&bad.Threads[0])
			mergeBothWays(t, base, bad, base, true)
			mergeBothWays(t, base, bad, bad, true)
			mergeAction(t, &bad, "delete-thread", "topic", "")
			mergeBothWays(t, base, bad, bad, true)
			retired := bad.SharingCopy()
			mergeBothWays(t, base, retired, retired, true)
		})
	}
}

func TestMergeCannotDisguiseTypedEditAsRedactedHistory(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Suggestions = nil
	mergeQuestion(&base, "request", 2)
	mergeAnswer(&base, "answer", "request", "approve")
	bad := mergeSnapshot(t, base)
	m := &bad.Threads[0].Messages[2]
	before := msgDigest(*m)
	now := mergeTime(7)
	m.Response, m.Body, m.EditedAt, m.EditedBy = nil, "different evidence", &now, "local"
	h := bad.ensureHistory(m.ID)
	bad.record(h, step{Op: "edit", Before: before, After: msgDigest(*m)})
	bad.redact(h, "archive")
	mergeBothWays(t, base, bad, bad, true)

	// Without the prior payload the edit is individually valid. Even when
	// the whole discussion is stripped and the old origin digest copied,
	// a merge still has the base to prove the change was impossible.
	mergeAction(t, &bad, "delete-thread", "topic", "")
	retired := bad.SharingCopy()
	parent := retired.ensureHistory("topic")
	parent.Retired[2].Origin = before
	last := parent.last()
	parent.Steps = parent.Steps[:len(parent.Steps)-1]
	last.Snapshot = stateDigest(parent.Retired)
	retired.record(parent, last)
	mergeBothWays(t, base, retired, retired, true)
}

func TestMergeRetiredReviewEvidence(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Suggestions = nil
	mergeQuestion(&base, "ask", 2)
	mergeAnswer(&base, "answer", "ask", "approve")
	hidden := mergeSnapshot(t, base)
	mergeAction(t, &hidden, "delete-thread", "topic", "")
	purged := mergeSnapshot(t, hidden)
	mergeAction(t, &purged, "purge", "topic", "")
	restored := mergeSnapshot(t, hidden)
	mergeAction(t, &restored, "undo", "topic", "")
	for _, retired := range []File{purged, hidden.SharingCopy()} {
		mergeBothWays(t, hidden, retired, restored, true)
		for _, peer := range []File{base, hidden} {
			merged, data := mergeBothWays(t, base, retired, peer, false)
			requireAbsent(t, data, "reply ask", "checked both workers", "café", `"response"`, `"request"`, `"agent"`, `"saved"`)
			r := merged.history("topic").Retired
			if merged.Version != 3 || len(merged.Trash(Access{})) != 0 || len(r) != 3 || r[1].ID != "ask" || r[2].ID != "answer" {
				t.Fatal("merge revived recovery or lost retired identities")
			}
		}
	}
}
