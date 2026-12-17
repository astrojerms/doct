package review

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
)

func inspectedReply(f *File, thread, index int, body string) DraftReply {
	c := f.Controls(&f.Threads[thread], Access{Role: "open"})[0]
	return DraftReply{Index: index, ThreadID: c.ID, Guard: c.Guard, Body: body}
}

func replyBatchFixture(t *testing.T) (File, document.Snapshot, Submission) {
	t.Helper()
	f, doc, req := batchFixture()
	c := req.Comments[0]
	a, err := anchor.Select(doc.Markdown, doc.Revision(), c.Quote, &c.Start)
	if err != nil {
		t.Fatal(err)
	}
	th, err := f.Add(a, "Ada", "Original question")
	if err != nil {
		t.Fatal(err)
	}
	// Make reply timestamps distinct from the thread's, even on coarse clocks.
	th.CreatedAt = time.Unix(1, 0).UTC()
	th.Messages[0].CreatedAt = th.CreatedAt
	req.Comments = req.Comments[2:]
	req.Replies = []DraftReply{inspectedReply(&f, 0, 0, "First follow-up"), inspectedReply(&f, 0, 2, "Second follow-up")}
	return f, doc, req
}

func TestPresentationBatchReplyShape(t *testing.T) {
	for name, change := range map[string]func(*Submission){
		"negative":   func(r *Submission) { r.Replies[0].Index = -1 },
		"duplicate":  func(r *Submission) { r.Replies[1].Index = 0 },
		"decreasing": func(r *Submission) { slices.Reverse(r.Replies) },
		"past end":   func(r *Submission) { r.Replies[1].Index = 3 },
		"thread":     func(r *Submission) { r.Replies[1].ThreadID = "\t " },
		"guard":      func(r *Submission) { r.Replies[1].Guard = "" },
		"body":       func(r *Submission) { r.Replies[1].Body = " \n" },
		"encoding":   func(r *Submission) { r.Replies[0].Body = "\xff" },
		"blank note": func(r *Submission) { r.Note = "\t" },
		"finish": func(r *Submission) {
			r.Finish, r.Comments, r.Note, r.Replies = true, nil, "", r.Replies[:1]
		},
		"combined limit": func(r *Submission) { r.Comments = slices.Repeat(r.Comments, 99) },
	} {
		t.Run(name, func(t *testing.T) {
			f, doc, req := replyBatchFixture(t)
			change(&req)
			rejectBatch(t, &f, doc, req, ErrInvalidSubmission)
		})
	}
	f, doc, req := replyBatchFixture(t)
	req.Comments = slices.Repeat(req.Comments, 98)
	req.Replies[1].Index = 99
	r, write, err := f.Submit(doc, req, batchSection)
	if err != nil || !write || len(r.ReplyIDs) != 2 || len(r.ThreadIDs) != 98 {
		t.Fatalf("combined boundary: %+v, write=%t, err=%v", r, write, err)
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPresentationBatchReplyPreconditions(t *testing.T) {
	for _, change := range []string{"missing", "hidden", "resolved", "wrong second guard", "peer reply", "proposal", "undo", "reattach", "detached", "ambiguous"} {
		t.Run(change, func(t *testing.T) {
			f, doc, req := replyBatchFixture(t)
			th := &f.Threads[0]
			switch change {
			case "missing":
				req.Replies[1].ThreadID = "other"
			case "hidden":
				localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
			case "resolved":
				th.SetResolved(true)
				for i := range req.Replies {
					req.Replies[i].Guard = f.Controls(th, Access{})[0].Guard
				}
			case "wrong second guard":
				req.Replies[1].Guard = f.Controls(th, Access{})[1].Guard
			case "peer reply":
				if err := th.Reply("Lee", "Consider this"); err != nil {
					t.Fatal(err)
				}
			case "proposal":
				if _, err := th.Suggest(th.Anchor, "Lee", "proposal"); err != nil {
					t.Fatal(err)
				}
			case "undo":
				localChange(t, &f, "edit", f.Controls(th, Access{})[1], "temporary")
				localChange(t, &f, "undo", f.Controls(th, Access{})[1], "")
			case "reattach":
				if err := f.Reattach(th, th.Anchor); err != nil {
					t.Fatal(err)
				}
			case "detached", "ambiguous":
				doc.Markdown = []byte("éaaa\r\n")
				if change == "detached" {
					doc.Markdown = []byte("gone")
					req.Comments = []DraftComment{{Quote: "gone", Body: "Why?"}}
				}
				req.Revision = doc.Revision()
			}
			rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
		})
	}
}

func TestPresentationBatchReplyToHighlight(t *testing.T) {
	f, doc, req := batchFixture()
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "éaaa", nil)
	if err != nil {
		t.Fatal(err)
	}
	th, err := f.Add(a, "Ada", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := th.Assign("Lee"); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "unhighlight", f.Controls(th, Access{})[0], "")
	req.Comments, req.Note = nil, ""
	req.Replies = []DraftReply{inspectedReply(&f, 0, 0, "Why this passage?")}
	got, write, err := f.Submit(doc, req, nil)
	if err != nil || !write || len(got.ReplyIDs) != 1 || got.ThreadIDs == nil || len(got.ThreadIDs) != 0 {
		t.Fatalf("reply as first message: %+v, write=%t, err=%v", got, write, err)
	}
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	if th.Author != "Ada" || th.Assignee != "Lee" || !th.Unhighlighted || th.Anchor != a || th.Status != "open" ||
		len(th.Messages) != 1 || th.Messages[0].ID != got.ReplyIDs[0] || th.Messages[0].Author != req.Author {
		t.Fatalf("first message changed its parent: %+v", th)
	}
}

func TestPresentationBatchReplyRollback(t *testing.T) {
	f, doc, req := replyBatchFixture(t)
	before := stateDigest(f)
	// A failure deriving the opener's section occurs after checking the
	// repeated reply target. No part of that discussion may have changed.
	r, write, err := f.Submit(doc, req, func(int) (string, int) { return "", -1 })
	if err == nil || write || !reflect.DeepEqual(r, Receipt{}) || before != stateDigest(f) {
		t.Fatalf("failed send changed the discussion: %+v, write=%t, err=%v", r, write, err)
	}
}

func TestPresentationBatchMixedReplyTargets(t *testing.T) {
	f := NewFile()
	doc, images, first := mixedBatch(t, f.DocumentID)
	opening, _, err := f.SubmitWithAssets(doc, first, preambleSection, images)
	if err != nil {
		t.Fatal(err)
	}
	f = reloadDiscussion(t, f)
	req := first
	req.SubmissionID, req.Author = "mixed-follow-ups", "Ada"
	req.Comments = []DraftComment{first.Comments[0], first.Comments[3]}
	req.Replies = []DraftReply{
		inspectedReply(&f, 3, 0, "Same edge?"), inspectedReply(&f, 3, 2, "Same edge?"),
		inspectedReply(&f, 1, 4, "This region?"),
	}
	// The current source still contains the exact quoted statement, but a
	// second identical diagram makes its parent ambiguous.
	duplicated := doc
	duplicated.Markdown = slices.Repeat(doc.Markdown, 2)
	edge := req
	edge.Revision, edge.Comments, edge.Replies = duplicated.Revision(), nil, req.Replies[:1]
	rejectBatch(t, &f, duplicated, edge, ErrSubmissionConflict)

	// Even identical Markdown and a matching guard cannot supply image access.
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	changed, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="21" height="10"><rect width="21" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	before := stateDigest(f)
	if _, write, err := f.SubmitWithAssets(doc, req, preambleSection, asset.Set{"private.svg": changed}); !errors.Is(err, ErrSubmissionConflict) || write || stateDigest(f) != before {
		t.Fatalf("changed image: write=%t, err=%v", write, err)
	}
	got, write, err := f.SubmitWithAssets(doc, req, preambleSection, images)
	if err != nil || !write || got.Cursor != 2 || got.Finish || len(got.ThreadIDs) != 2 || len(got.ReplyIDs) != 3 {
		t.Fatalf("mixed send: %+v, write=%t, err=%v", got, write, err)
	}
	f = reloadDiscussion(t, f)
	if f.Version != 6 || len(f.Deliveries) != 2 || len(f.Threads) != 7 || len(f.Threads[3].Messages) != 3 || len(f.Threads[1].Messages) != 2 {
		t.Fatal("expected one new delivery with two new threads and three replies")
	}
	d := f.Deliveries[1]
	if d.Note != req.Note || len(d.Replies) != 3 || len(d.Items) != 2 {
		t.Fatalf("wrong mixed delivery: %+v", d)
	}
	for i, c := range req.Comments {
		th := f.Threads[5+i]
		if th.ID != got.ThreadIDs[i] || th.ID != d.Items[i].ThreadID || th.Target != c.Target || th.Messages[0].Body != c.Body {
			t.Fatalf("wrong opener %d: %+v", i, th)
		}
	}
	for i, m := range []Message{f.Threads[3].Messages[1], f.Threads[3].Messages[2], f.Threads[1].Messages[1]} {
		r := req.Replies[i]
		want := DeliveryReply{Index: r.Index, ThreadID: r.ThreadID, MessageID: m.ID}
		if d.Replies[i] != want || m.ID != got.ReplyIDs[i] || m.Body != r.Body || m.Author != req.Author || m.Agent || m.typed() {
			t.Fatalf("wrong reply %d: %+v, %+v", i, m, d.Replies[i])
		}
	}
	// The v5 and v6 intents both reconcile after an upgrade and loss of grants.
	for i, retry := range []Submission{first, req} {
		want := []Receipt{opening, got}[i]
		r, write, err := f.Submit(doc, retry, nil)
		if err != nil || write || !reflect.DeepEqual(r, want) {
			t.Fatalf("retry %d: %+v, write=%t, err=%v", i, r, write, err)
		}
	}
}

func TestPresentationBatchReplyOnlyAndReplay(t *testing.T) {
	f, doc, req := replyBatchFixture(t)
	req.Note, req.Comments = "", nil
	req.Replies[1].Index = 1
	got, write, err := f.Submit(doc, req, nil)
	if err != nil || !write || got.Cursor != 1 || got.Finish || got.ThreadIDs == nil || len(got.ThreadIDs) != 0 || len(got.ReplyIDs) != 2 {
		t.Fatalf("replies only: %+v, write=%t, err=%v", got, write, err)
	}
	for i, r := range req.Replies {
		if m := f.Threads[0].Messages[i+1]; m.ID != got.ReplyIDs[i] || m.Body != r.Body {
			t.Fatalf("out-of-order reply %d: %+v", i, m)
		}
	}
	finish := req
	finish.Finish, finish.Replies, finish.SubmissionID = true, nil, "finish-123456789"
	if r, write, err := f.Submit(doc, finish, nil); err != nil || !write || !r.Finish || r.Cursor != 2 || r.ReplyIDs != nil {
		t.Fatalf("finish: %+v, write=%t, err=%v", r, write, err)
	}
	doc.Markdown = []byte("edited source")
	req.Instance, got.Instance = "resumed", "resumed"
	replay := func(file File) {
		t.Helper()
		file = reloadDiscussion(t, file)
		before := stateDigest(file)
		r, write, err := file.Submit(doc, req, nil)
		if err != nil || write || !reflect.DeepEqual(r, got) || before != stateDigest(file) {
			t.Fatalf("replay: %+v, want %+v, write=%t, err=%v", r, got, write, err)
		}
	}
	control := func(i int) Control { return f.Controls(&f.Threads[0], Access{})[i] }
	localChange(t, &f, "edit", control(2), "corrected")
	replay(f)
	localChange(t, &f, "delete", control(2), "")
	replay(f.SharingCopy())
	localChange(t, &f, "purge", control(2), "")
	replay(f)
	localChange(t, &f, "delete-thread", control(0), "")
	replay(f)
	replay(f.SharingCopy())
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	replay(f)
	requireAbsent(t, storedDiscussion(t, f), req.Replies[0].Body, req.Replies[1].Body, "corrected")
}

func TestPresentationBatchReplyIntentAndEvidence(t *testing.T) {
	f, doc, req := replyBatchFixture(t)
	if _, _, err := f.Submit(doc, req, batchSection); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*DraftReply){
		"guard":  func(r *DraftReply) { r.Guard = "different" },
		"index":  func(r *DraftReply) { r.Index = 1 },
		"thread": func(r *DraftReply) { r.ThreadID = f.Threads[1].ID },
		"body":   func(r *DraftReply) { r.Body += "!" },
	} {
		t.Run(name, func(t *testing.T) {
			other := req
			other.Replies = slices.Clone(req.Replies)
			change(&other.Replies[0])
			rejectBatch(t, &f, doc, other, ErrSubmissionConflict)
		})
	}
	// Internally valid references that disagree with the committed intent
	// cannot confirm a receipt or prove that nothing was sent.
	for _, rewrite := range []string{"position", "missing reply", "visible body", "prior body", "retired body"} {
		t.Run(rewrite, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			d := &bad.Deliveries[0]
			th := &bad.Threads[0]
			switch rewrite {
			case "position":
				ref, msg := &d.Replies[0], &th.Messages[1]
				ref.Index = 1
				ref.MessageID = d.replyID(ref.Index, th.ID, bad.initialMark(th), msg.CreatedAt)
				msg.ID = ref.MessageID
			case "missing reply":
				d.Replies = d.Replies[:1]
			default:
				th.Messages[1].Body = "replacement"
				if rewrite == "prior body" {
					localChange(t, &bad, "edit", bad.Controls(th, Access{})[2], req.Replies[0].Body)
					bad = bad.SharingCopy()
				} else if rewrite == "retired body" {
					localChange(t, &bad, "delete-thread", bad.Controls(th, Access{})[0], "")
					bad = bad.SharingCopy()
				}
			}
			bad = reloadDiscussion(t, bad)
			rejectBatch(t, &bad, doc, req, ErrPublicationUncertain)
		})
	}
}
