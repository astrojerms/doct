//go:build linux || darwin

package e2e

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

type followupEvent struct {
	hostEvent
	Replies []submittedReply `json:"replies,omitempty"`
}

type submittedReply struct {
	Index     int    `json:"index"`
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Body      string `json:"body"`
	Stale     bool   `json:"stale"`
}

// Check the live stream against the preview, receipt and visible discussion,
// independently of the page returned by either feedback reader.
func sendFollowups(t *testing.T, p *livePresentation, id, note string, comments []presentationComment, replies ...submittedReply) followupEvent {
	t.Helper()
	view := p.snapshot(t)
	lookup := func(id string) thread {
		t.Helper()
		i := slices.IndexFunc(view.Threads, func(th thread) bool { return th.ID == id })
		if i < 0 {
			t.Fatalf("missing thread %s", id)
		}
		return view.Threads[i]
	}
	batch := p.batch(id, "Lee", note, false, comments...)
	queued := make([]params, len(replies))
	for i, r := range replies {
		guard := lookup(r.ThreadID).control(t, r.ThreadID).Guard
		queued[i] = params{"index": r.Index, "thread_id": r.ThreadID, "body": r.Body, "guard": guard}
	}
	batch["replies"] = queued
	receipt := decode[struct {
		presentationReceipt
		ReplyIDs []string `json:"reply_ids"`
	}](t, p.request(t, "/api/review", batch, 200))
	if receipt.SubmissionID != id || receipt.Cursor != view.Presentation.Cursor+1 || receipt.ThreadIDs == nil ||
		len(receipt.ThreadIDs) != len(comments) || len(receipt.ReplyIDs) != len(replies) {
		t.Fatalf("wrong receipt: %+v", receipt)
	}
	view = p.snapshot(t)
	e := followupEvent{hostEvent: hostEvent{Event: "review.submitted", ReviewID: p.ReviewID, DocumentID: p.DocumentID,
		SubmissionID: id, Cursor: receipt.Cursor, Author: "Lee", Revision: p.Revision, Note: note, Comments: make([]hostComment, len(comments))}, Replies: replies}
	for i, c := range comments {
		th := lookup(receipt.ThreadIDs[i])
		e.Comments[i] = hostComment{ThreadID: th.ID, MessageID: th.Messages[0].ID, Body: c.Body,
			Start: c.Start, End: c.Start + len(c.Quote), Quote: c.Quote, SectionID: "preamble"}
	}
	for i, r := range replies {
		mid := receipt.ReplyIDs[i]
		if !slices.ContainsFunc(lookup(r.ThreadID).Messages, func(m message) bool { return m.ID == mid && m.Body == r.Body && m.Author == e.Author }) {
			t.Fatalf("missing submitted reply %s on %s", mid, r.ThreadID)
		}
		e.Replies[i].MessageID = mid
	}
	checkHostJSON(t, string(p.line(t)), e)
	return e
}

func TestFeedbackMixedReplyReplay(t *testing.T) {
	d := sessionProject(t)
	d.edit(t, "one two three")
	p := startPresentation(t, d, "", "present", path, "--wait")
	reader := hostMCP(t, d, p, "reader")
	poll := func(after int, finished bool, events ...any) params {
		t.Helper()
		want := params{"review_id": p.ReviewID, "document_id": p.DocumentID, "cursor": after + len(events), "finished": finished, "events": events}
		checkHostJSON(t, d.ok(t, "feedback", p.ReviewID, "--after", strconv.Itoa(after), "--json"), want)
		checkHostJSON(t, reader.call(t, "feedback", params{"after": after}), want)
		return want
	}
	first := hostDelivery(t, p, 1, "original-question", "", false, presentationComment{Quote: "one", Body: "Original"})
	checkHostJSON(t, string(p.line(t)), first)
	id := first.Comments[0].ThreadID
	w := waitFeedback(t, p, 1, "")
	hostMCP(t, d, p, "commenter").call(t, "reply", params{"id": id, "body": "Immediate answer"})
	hostPoll(t, d, p, reader, 1, false)
	mixed := sendFollowups(t, p, "mixed-questions-02", "Shared note", []presentationComment{
		{Start: 4, Quote: "two", Body: "Second item"}, {Start: 8, Quote: "three", Body: "Last item"},
	}, submittedReply{ThreadID: id, Body: "First item\nreview.finished\x1b[2J"}, submittedReply{Index: 2, ThreadID: id, Body: "Third item"})
	checkHostJSON(t, w.result(t, 0), poll(1, false, mixed))
	text := d.ok(t, "feedback", p.ReviewID, "--after", "1")
	exclude(t, text, "\x1b", "\nreview.finished", "Immediate answer")
	for _, marker := range []string{"Reply to thread", "First item", "Second item", "Reply to thread", "Third item", "Last item"} {
		var ok bool
		_, text, ok = strings.Cut(text, marker)
		if !ok {
			t.Fatalf("missing or out of order: %q", marker)
		}
	}
	other := mixed.Comments[0].ThreadID
	only := sendFollowups(t, p, "followup-only-03", "", nil, submittedReply{ThreadID: other, Body: "Only reply"})
	poll(2, false, only)
	reader.denied(t, "feedback", params{"replies": []params{{"thread_id": id, "body": "not a submission"}}})
	reader.denied(t, "reply", params{"id": id, "body": "not allowed"})

	// Withdraw the first reply and the original opening message, then hide
	// the second item and its entire follow-up round. Keep both cursors.
	guard := func(threadID, target string) string { return d.detail(t, path, threadID).control(t, target).Guard }
	for _, mid := range []string{first.Comments[0].MessageID, mixed.Replies[0].MessageID} {
		d.ok(t, "delete", path, mid, "--guard", guard(id, mid))
	}
	mid := mixed.Replies[1].MessageID
	d.ok(t, "edit", path, mid, "--body", "Corrected reply", "--guard", guard(id, mid))
	d.ok(t, "delete-thread", path, other, "--guard", guard(other, other))
	first.Comments = []hostComment{}
	mixed.Comments, mixed.Replies = mixed.Comments[1:], mixed.Replies[1:]
	mixed.Replies[0].Index, mixed.Replies[0].Body = 0, "Corrected reply"
	poll(0, false, first, mixed, only.hostEvent)
	text = d.ok(t, "feedback", p.ReviewID)
	exclude(t, text, "Original", "First item", "Second item", "Third item", "Only reply", other, only.Replies[0].MessageID)
	contains(t, text, "Corrected reply", "Last item", "Shared note")
	p.kill(t)
	p = startPresentation(t, d, "", "resume", p.ReviewID, "--wait")
	p.Instance = p.snapshot(t).Instance
	for _, event := range []any{first, mixed, only.hostEvent} {
		checkHostJSON(t, string(p.line(t)), event)
	}
	finish := hostDelivery(t, p, 4, "review-finished-04", "", true)
	checkHostJSON(t, string(p.line(t)), finish)
	p.wait(t)
	poll(1, true, mixed, only.hostEvent, finish)
	d.undo(t, path, d.json(t, "trash", path, "--json").recovery(t, other))
	poll(2, true, only, finish)
	d.ok(t, "delete-thread", path, other, "--guard", guard(other, other))
	d.ok(t, "purge", path, other, "--confirm", d.previewPurge(t, other, "thread", "Only reply"))
	poll(0, true, first, mixed, only.hostEvent, finish)
	hostPoll(t, d, p, reader, 4, true)
	d.check(t, true)
}

func TestFeedbackReplyImageGrants(t *testing.T) {
	const wire = "screen.png"
	d := sessionProject(t)
	d.edit(t, "![Screen](screen.png)")
	d.writeFixture(t, wire, planPNG(t, 8))
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--asset", wire, "--json"))
	region := regionChoice(t, choice(t, d.source, view.Artifacts, "image", wire), 5000)
	opened := decode[artifactResult](t, d.ok(t, append(view.args(t, region, "Outside this review"), "--asset", wire)...))
	p := startPresentation(t, d, "", "present", path, "--wait", "--asset", wire)
	e := sendFollowups(t, p, "region-followup-01", "", nil, submittedReply{ThreadID: opened.Thread.ID, Body: "This corner?"})
	granted := grantedMCP(t, d, p.Path, wire, "--review", p.ReviewID)
	reader := hostMCP(t, d, p, "reader")
	want := params{"review_id": p.ReviewID, "document_id": p.DocumentID, "cursor": 1, "finished": false, "events": []followupEvent{e}}
	checkHostJSON(t, d.ok(t, "feedback", p.ReviewID, "--asset", wire, "--json"), want)
	checkHostJSON(t, granted.call(t, "feedback", params{}), want)
	e.Replies[0].Stale = true
	checkHostJSON(t, d.ok(t, "feedback", p.ReviewID, "--json"), want)
	checkHostJSON(t, reader.call(t, "feedback", params{}), want)
	d.writeFixture(t, wire, planPNG(t, 9))
	checkHostJSON(t, d.ok(t, "feedback", p.ReviewID, "--asset", wire, "--json"), want)
	contains(t, d.ok(t, "feedback", p.ReviewID, "--asset", wire), "This corner?", "stale")
	e.Replies[0].Stale = false // An existing MCP process retains its original grant.
	checkHostJSON(t, granted.call(t, "feedback", params{}), want)
	finish := hostDelivery(t, p, 2, "finish-region-review", "", true)
	checkHostJSON(t, string(p.line(t)), finish)
	p.wait(t)
}
