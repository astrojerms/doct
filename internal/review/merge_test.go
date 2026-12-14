package review

import (
	"bytes"
	"testing"
	"time"
)

func mergeTime(second int) time.Time {
	return time.Date(2026, 1, 2, 3, 4, second, 0, time.UTC)
}

func mergeReply(id string, second int) Message {
	return Message{ID: id, Author: "Ada", CreatedAt: mergeTime(second), Body: "reply " + id}
}

func mergeExample(t *testing.T) File {
	t.Helper()
	a := modelSelection(t, "café")
	return File{Version: 1, DocumentID: "doc", Threads: []Thread{{
		ID: "topic", Author: "Bo", CreatedAt: mergeTime(0), Status: "open", Assignee: "sam",
		OriginalQuote: a.Quote, Anchor: a, Messages: []Message{mergeReply("first", 0)},
		Suggestions: []Suggestion{
			{ID: "one", Author: "Bo", CreatedAt: mergeTime(1), Anchor: a, Replacement: "cafe", Status: "pending"},
			{ID: "two", Author: "Ada", CreatedAt: mergeTime(2), Anchor: a, Replacement: "", Status: "pending"},
		},
	}}}
}

func checkMerged(t *testing.T, base, ours, theirs, want File) {
	t.Helper()
	expected, err := encodeReview(&want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := mergeReviews(base, ours, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, expected) {
		t.Fatalf("merged review:\n%s\nwant:\n%s", got, expected)
	}
}

func TestMergeConcurrentHistories(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		base, ours, theirs, want := mergeExample(t), mergeExample(t), mergeExample(t), mergeExample(t)
		a, b, result := &ours.Threads[0], &theirs.Threads[0], &want.Threads[0]
		a.Assignee, result.Assignee = "", ""
		a.Status, result.Status = "resolved", "resolved"
		b.Anchor = modelSelection(t, "coffee")
		result.Anchor = b.Anchor

		// Preserve each conversation's order even with tied and skewed clocks.
		x, y, z := mergeReply("x", 7), mergeReply("y", 6), mergeReply("z", 7)
		shared := mergeReply("shared", 5)
		a.Messages = append(a.Messages, x, y, shared, mergeReply("later", 8))
		b.Messages = append(b.Messages, z, shared)
		result.Messages = append(result.Messages, x, y, z, shared, mergeReply("later", 8))

		a.Suggestions[0].Status, result.Suggestions[0].Status = "accepted", "accepted"
		b.Suggestions[1].Status, result.Suggestions[1].Status = "rejected", "rejected"
		third, fourth := base.Threads[0].Suggestions[0], base.Threads[0].Suggestions[1]
		third.ID, third.CreatedAt = "third", mergeTime(3)
		fourth.ID, fourth.CreatedAt = "fourth", mergeTime(4)
		a.Suggestions = append(a.Suggestions, fourth)
		b.Suggestions = append(b.Suggestions, third)
		result.Suggestions = append(result.Suggestions, third, fourth)

		left := Thread{ID: "left", Author: "A", CreatedAt: mergeTime(6), Status: "open",
			OriginalQuote: a.Anchor.Quote, Anchor: a.Anchor, Messages: []Message{}}
		right := left
		right.ID, right.CreatedAt = "right", mergeTime(5)
		ours.Threads = append(ours.Threads, left)
		theirs.Threads = append(theirs.Threads, right)
		want.Threads = append(want.Threads, right, left)
		if reverse {
			ours, theirs = theirs, ours
		}
		checkMerged(t, base, ours, theirs, want)
	}
}

func TestMergeSharedChangesAndInterleavedBase(t *testing.T) {
	base, ours, theirs, want := mergeExample(t), mergeExample(t), mergeExample(t), mergeExample(t)
	base.Threads[0].Status = "resolved"
	last := mergeReply("old", 8)
	base.Threads[0].Messages = append(base.Threads[0].Messages, last)
	// An earlier merge inserted an independent reply before the old tail.
	before, after := mergeReply("before", 4), mergeReply("after", 3)
	ours.Threads[0].Messages = append(ours.Threads[0].Messages, before, last)
	theirs.Threads[0].Messages = append(theirs.Threads[0].Messages, last, after)
	want.Threads[0].Messages = append(want.Threads[0].Messages, before, last, after)
	for _, f := range []*File{&ours, &theirs, &want} {
		f.Threads[0].Assignee = "zoe"
		f.Threads[0].Suggestions[0].Status = "rejected"
	}
	checkMerged(t, base, ours, theirs, want)
}

func TestMergeIdenticalNewThreadOnce(t *testing.T) {
	base := File{Version: 1, DocumentID: "doc", Threads: []Thread{}}
	ours, theirs := mergeExample(t), mergeExample(t)
	// The same instant represented with a different UTC zone is not an edit.
	theirs.Threads[0].CreatedAt = theirs.Threads[0].CreatedAt.In(time.FixedZone("UTC", 0))
	checkMerged(t, base, ours, theirs, mergeExample(t))
}
