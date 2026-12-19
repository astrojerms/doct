package review

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/strictjson"
)

const batchApproval = "~~~doct-question\r\nversion: 1\r\nid: cutover\r\nkind: approve\r\nprompt: Ready?\r\n~~~  "

func batchAnswer(start int, quote, id, kind string, value any) DraftComment {
	return DraftComment{Start: start, Quote: quote, Answer: &question.Answer{
		QuestionID: id, Digest: digest([]byte(quote)), Kind: kind, Value: question.Value{Data: value},
	}}
}

func batchVote(documentID string) (document.Snapshot, Submission) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(batchApproval)}
	return doc, Submission{
		ReviewID: storageReview, DocumentID: documentID, Instance: "live", Revision: doc.Revision(),
		SubmissionID: "vote-0123456789_", Author: "Jo",
		Comments: []DraftComment{batchAnswer(0, batchApproval, "cutover", "approve", false)},
	}
}

func TestPresentationBatchAnswerWire(t *testing.T) {
	f := NewFile()
	doc, req := batchVote(f.DocumentID)
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, data, `"body"`, `"target"`)
	var decoded Submission
	if err := strictjson.Decode(data, &decoded, CheckSubmissionField); err != nil || !reflect.DeepEqual(decoded, req) {
		t.Fatalf("lost omitted explanation or false value: %v", err)
	}
	for _, change := range [][2]string{
		{`"start":0,`, ""}, {`"start":0`, `"start":null`},
		{`"answer":`, `"body":"","answer":`}, {`"answer":`, `"body":"\n ","answer":`},
		{`"answer":`, `"body":null,"answer":`}, {`"answer":`, `"answer":null,"answer":`},
		{`"value":false`, `"value":null`}, {`"value":false`, `"value":false,"value":true`},
		{`"value":false`, `"Value":false`}, {`"value":false`, `"value":"false"`},
		{`"value":false`, `"value":false,"action":"go"`}, {`,"value":false`, ""},
		{`"cutover"`, `"\ud800"`}, {`"comments":`, `"note":"","comments":`},
	} {
		bad := strings.Replace(string(data), change[0], change[1], 1)
		var operation Submission
		if err := strictjson.Decode([]byte(bad), &operation, CheckSubmissionField); err == nil && operation.Validate() == nil {
			t.Errorf("accepted ambiguous request: %v", change)
		}
	}
	r, write, err := f.Submit(doc, decoded, preambleSection)
	if err != nil || !write || r.Cursor != 1 || r.Finish || len(r.ThreadIDs) != 1 || r.ReplyIDs != nil || decoded.Comments[0].Body != "" {
		t.Fatalf("answer only: %+v, write=%v, err=%v", r, write, err)
	}
	f = reloadDiscussion(t, f)
	m := f.Threads[0].Messages[0]
	if m.Body != "Answer to `cutover` (approve): `false`" || !reflect.DeepEqual(m.Answer, req.Comments[0].Answer) {
		t.Fatalf("wrong answer or summary: %+v", m)
	}
	for _, v := range []any{r, f.Deliveries} {
		wire, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		requireAbsent(t, wire, "cutover", "Ready?", `"answer"`, `"body"`, `"quote"`, `"answer_ids"`)
	}
	// Nonblank supplied text is a different intent, even if the stored body
	// would be identical. Omitting the annotation must not become a replay.
	req.Comments[0].Body = m.Body
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	req.Comments[0].Answer = nil
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	req.Comments[0] = batchAnswer(0, batchApproval, "cutover", "approve", true)
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	req.SubmissionID += "2"
	second, write, err := f.Submit(doc, req, preambleSection)
	if err != nil || !write || second.Cursor != 2 || second.ThreadIDs[0] == r.ThreadIDs[0] || len(f.Threads) != 2 ||
		f.Threads[0].Messages[0].Answer.Value.Data != false || f.Threads[1].Messages[0].Answer.Value.Data != true {
		t.Fatalf("second answer replaced the first: %+v, %v", second, err)
	}
}

func TestPresentationBatchAnswerValues(t *testing.T) {
	f := NewFile()
	doc, req := batchVote(f.DocumentID)
	want := []string{"Answer to `cutover` (approve): `false`"}
	for _, tc := range []struct {
		id, kind, fields string
		value            any
		json             string
	}{
		{"limit", "parameter", "type: integer\nmin: 0\nmax: 10\n", 0, `0`},
		{"checked", "checklist", "option: run Run\n", []string{}, `[]`},
		{"order", "rank", "option: a First\noption: b Second\n", []string{"b", "a"}, `["b","a"]`},
		{"details", "clarify", "", "é <&> `@Ada` \"why?\" \\", `"é <&> \u0060\u0040Ada\u0060 \"why?\" \\"`},
	} {
		quote := "```doct-question\nversion: 1\nid: " + tc.id + "\nkind: " + tc.kind + "\nprompt: Choose\n" + tc.fields + "```"
		doc.Markdown = append(doc.Markdown, '\n', '\n')
		req.Comments = append(req.Comments, batchAnswer(len(doc.Markdown), quote, tc.id, tc.kind, tc.value))
		doc.Markdown = append(doc.Markdown, quote...)
		want = append(want, "Answer to `"+tc.id+"` ("+tc.kind+"): `"+tc.json+"`")
	}
	req.Revision = doc.Revision()
	if _, write, err := f.Submit(doc, req, preambleSection); err != nil || !write {
		t.Fatalf("answer values: write=%v, err=%v", write, err)
	}
	f = reloadDiscussion(t, f)
	for i, c := range req.Comments {
		m := f.Threads[i].Messages[0]
		if m.Body != want[i] || !reflect.DeepEqual(m.Answer, c.Answer) {
			t.Fatalf("%s: got %q and %+v", c.Answer.Kind, m.Body, m.Answer)
		}
	}
	if len(Inbox(f.Threads, "Ada")) != 0 {
		t.Fatal("generated answer mentioned a reviewer")
	}
}

func TestPresentationBatchAnswerRejectsWholeSend(t *testing.T) {
	for _, problem := range []string{"duplicate answer", "wrong start", "partial", "different ID", "different kind", "digest", "wrong type", "with target", "blank", "finish", "nested", "duplicate claim", "incomplete", "HTML", "stale", "stale guard", "101 items"} {
		t.Run(problem, func(t *testing.T) {
			f := NewFile()
			doc, _, req := mixedBatch(t, f.DocumentID)
			target := req.Comments[3]
			req.Comments = req.Comments[:1]
			if _, _, err := f.Submit(doc, req, preambleSection); err != nil {
				t.Fatal(err)
			}
			req.SubmissionID += "2"
			if problem == "nested" {
				doc.Markdown = append(doc.Markdown, "````example\n"...)
			}
			c := batchAnswer(len(doc.Markdown), batchApproval, "cutover", "approve", false)
			doc.Markdown = append(doc.Markdown, batchApproval...)
			want := ErrInvalidSubmission
			req.Replies = []DraftReply{inspectedReply(&f, 0, 1, "Why?")}
			switch problem {
			case "duplicate answer":
				req.Comments = append(req.Comments, c)
			case "wrong start":
				c.Start++
			case "partial":
				c.Quote = strings.TrimSpace(c.Quote)
				c.Answer.Digest = digest([]byte(c.Quote))
			case "different ID":
				c.Answer.QuestionID = "another"
			case "different kind":
				c.Answer.Kind = "rank"
			case "digest":
				c.Answer.Digest = doc.Revision()
			case "wrong type":
				c.Answer.Value.Data = "false"
			case "with target":
				c.Target = target.Target
			case "blank":
				c.Body = "\n\t "
			case "finish":
				req.Finish = true
			case "nested":
				doc.Markdown = append(doc.Markdown, "\n````"...)
			case "duplicate claim":
				doc.Markdown = append(doc.Markdown, "\n```DOCT-QUESTION\nID: Cutover\n```"...)
			case "incomplete":
				doc.Markdown = append(doc.Markdown, strings.Repeat("\n```doct-question\n```", question.MaxQuestions)...)
			case "HTML":
				doc.Path = "plan.html"
			case "stale guard":
				req.Replies[0].Guard = "stale"
				want = ErrSubmissionConflict
			case "101 items":
				req.Comments = slices.Repeat(req.Comments, 99)
			}
			req.Revision = doc.Revision()
			if problem == "stale" {
				doc.Markdown = append(doc.Markdown, '\n')
				want = ErrSubmissionConflict
			}
			req.Comments = append(req.Comments, c)
			rejectBatch(t, &f, doc, req, want)
			if problem == "nested" || problem == "duplicate claim" || problem == "incomplete" || problem == "HTML" || problem == "101 items" {
				if problem == "101 items" {
					req.Comments = req.Comments[1:]
				} else {
					last := &req.Comments[len(req.Comments)-1]
					last.Answer, last.Body = nil, "Ordinary comment"
				}
				r, write, err := f.Submit(doc, req, preambleSection)
				if err != nil || !write || len(r.ThreadIDs) != len(req.Comments) || (f.Version == 8) != (problem == "101 items") {
					t.Fatalf("eligible batch after rejection: %+v, write=%t, err=%v", r, write, err)
				}
			}
		})
	}
}

func TestPresentationBatchAnswerUpgrade(t *testing.T) {
	check := func(f File, version int) {
		t.Helper()
		f = reloadDiscussion(t, f)
		if f.Version != version {
			t.Fatalf("expected version %d before upgrade, got %d", version, f.Version)
		}
		doc, req := batchVote(f.DocumentID)
		before := storedDiscussion(t, f)
		bad := req
		bad.Comments = slices.Repeat(req.Comments, 2)
		rejectBatch(t, &f, doc, bad, ErrInvalidSubmission)
		if _, write, err := f.Submit(doc, req, preambleSection); err != nil || !write || f.Version != 8 {
			t.Fatalf("v%d upgrade: write=%v, err=%v", version, write, err)
		}
		f = reloadDiscussion(t, f)
		f.Version = version
		f.Threads = f.Threads[:len(f.Threads)-1]
		f.Deliveries = f.Deliveries[:len(f.Deliveries)-1]
		if len(f.Deliveries) == 0 {
			f.Deliveries = nil
		}
		if !bytes.Equal(before, storedDiscussion(t, f)) {
			t.Fatalf("v%d upgrade rewrote earlier discussion or history", version)
		}
	}
	f := managementFixture(t)
	check(f, 1)
	localChange(t, &f, "edit", f.Controls(&f.Threads[0], Access{})[1], "Corrected")
	check(f, 2)
	check(answeredReview(t), 3)
	f = storedBatch(t)
	check(f, 4)
	doc, images, region := mixedBatch(t, f.DocumentID)
	if _, _, err := f.SubmitWithAssets(doc, region, preambleSection, images); err != nil {
		t.Fatal(err)
	}
	check(f, 5)
	reply := region
	reply.Comments, reply.SubmissionID = nil, "reply-to-diagram"
	reply.Replies = []DraftReply{inspectedReply(&f, len(f.Threads)-1, 0, "Why?")}
	r, _, err := f.Submit(doc, reply, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(f, 6)
	if _, err := f.Address(&f.Threads[len(f.Threads)-1], "Ada", false, "Updated", r.ReplyIDs[0], doc.Revision(), AddressLink{}, doc.Markdown); err != nil {
		t.Fatal(err)
	}
	check(f, 7)
}

func TestPresentationBatchAnswerPreservesReplyIntent(t *testing.T) {
	f := mergeExample(t)
	req, want := submitFollowups(t, &f, storageReview)
	// v6/v7 digest input, including both reply positions and the old opener.
	guard := req.Replies[0].Guard
	intent := `{"review_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","document_id":"doc","instance":"","revision":"` + req.Revision +
		`","submission_id":"send-0123456789_","author":"Ada","note":"permanent note","comments":[{"start":0,"quote":"Review","body":"new opener"}],` +
		`"replies":[{"index":0,"thread_id":"topic","guard":"` + guard + `","body":"first private question"},` +
		`{"index":2,"thread_id":"topic","guard":"` + guard + `","body":"second private question"}]}`
	if f.Deliveries[0].Digest != digest([]byte(intent)) {
		t.Fatal("changed the normalized request of an answer-free submission")
	}
	doc, answer := batchVote(f.DocumentID)
	if _, write, err := f.Submit(doc, answer, preambleSection); err != nil || !write {
		t.Fatalf("upgrade: write=%v, err=%v", write, err)
	}
	f = reloadDiscussion(t, f)
	got, write, err := f.Submit(doc, req, nil)
	if err != nil || write || !reflect.DeepEqual(got, want) {
		t.Fatalf("lost pre-v8 receipt: %+v, write=%v, err=%v", got, write, err)
	}
}

func TestPresentationBatchAnswerMixedReplay(t *testing.T) {
	f := NewFile()
	doc, images, first := mixedBatch(t, f.DocumentID)
	region := first.Comments[1]
	first.Comments = first.Comments[:1]
	opened, _, err := f.Submit(doc, first, preambleSection)
	if err != nil {
		t.Fatal(err)
	}
	const rank = "```doct-question\nversion: 1\nid: storage\nkind: rank\nprompt: Which first?\noption: log Log\noption: db Database\n```"
	order := []string{"log", "db"}
	choice := batchAnswer(len(doc.Markdown), rank, "storage", "rank", order)
	choice.Body = "  Preserve the log.\r\nNext, migrate. "
	doc.Markdown = append(doc.Markdown, rank+"\n\n"...)
	vote := batchAnswer(len(doc.Markdown), batchApproval, "cutover", "approve", false)
	doc.Markdown = append(doc.Markdown, batchApproval...)
	req := first
	req.SubmissionID, req.Revision = "another-question", doc.Revision()
	req.Comments = []DraftComment{choice, first.Comments[0], vote, region}
	req.Replies = []DraftReply{inspectedReply(&f, 0, 1, "When?")}
	r, write, err := f.SubmitWithAssets(doc, req, preambleSection, images)
	if err != nil || !write || r.Cursor != 2 || r.Finish || len(r.ThreadIDs) != 4 || len(r.ReplyIDs) != 1 {
		t.Fatalf("mixed send: %+v, write=%v, err=%v", r, write, err)
	}
	// Reusing a mutable draft cannot change an already committed answer.
	slices.Reverse(order)
	rejectBatch(t, &f, doc, req, ErrSubmissionConflict)
	if ids := f.Threads[1].Messages[0].Answer.Value.Data.([]string); !slices.Equal(ids, []string{"log", "db"}) {
		t.Fatal("changing the draft changed the submitted ranking")
	}
	slices.Reverse(order)
	f = reloadDiscussion(t, f)
	d := f.Deliveries[1]
	if f.Version != 8 || len(f.Deliveries) != 2 || len(f.Threads) != 5 || d.Note != req.Note ||
		!reflect.DeepEqual(d.Replies, []DeliveryReply{{Index: 1, ThreadID: opened.ThreadIDs[0], MessageID: r.ReplyIDs[0]}}) {
		t.Fatal("expected one combined delivery with the original reply index")
	}
	for i, c := range req.Comments {
		th, item := &f.Threads[i+1], d.Items[i]
		m := th.Messages[0]
		if th.ID != r.ThreadIDs[i] || item.ThreadID != th.ID || item.MessageID != m.ID ||
			item.Start != c.Start || th.OriginalQuote != c.Quote || th.Target != c.Target ||
			(item.TargetDigest == "") != c.Target.IsZero() || (item.AnswerDigest != "") != (c.Answer != nil) ||
			m.Author != req.Author || c.Body != "" && m.Body != c.Body || !reflect.DeepEqual(m.Answer, c.Answer) {
			t.Fatalf("wrong selection or answer on mixed opener %d", i)
		}
	}
	reordered := req
	reordered.Comments = slices.Clone(req.Comments)
	reordered.Comments[0], reordered.Comments[2] = reordered.Comments[2], reordered.Comments[0]
	rejectBatch(t, &f, doc, reordered, ErrSubmissionConflict)

	// Neither a moved discussion nor a change in visible text, image access,
	// listener, revision or terminal state can invalidate a committed send.
	if err := f.Reattach(&f.Threads[1], f.Threads[2].Anchor); err != nil {
		t.Fatal(err)
	}
	doc.Markdown = []byte("A different document")
	finish := Submission{DocumentID: f.DocumentID, ReviewID: req.ReviewID, Revision: doc.Revision(),
		Instance: req.Instance, SubmissionID: "finish-012345678", Author: "Lee", Finish: true}
	if _, _, err := f.Submit(doc, finish, nil); err != nil {
		t.Fatal(err)
	}
	first.Instance, opened.Instance, req.Instance, r.Instance = "resumed", "resumed", "resumed", "resumed"
	replay := func(file File) {
		t.Helper()
		file = reloadDiscussion(t, file)
		before := stateDigest(file)
		for i, retry := range []Submission{first, req} {
			got, write, err := file.Submit(doc, retry, nil)
			if err != nil || write || !reflect.DeepEqual(got, []Receipt{opened, r}[i]) || file.Version != 8 || before != stateDigest(file) {
				t.Fatalf("retry %d: %+v, write=%v, err=%v", i, got, write, err)
			}
		}
	}
	control := func(i, j int) Control { return f.Controls(&f.Threads[i], Access{})[j] }
	localChange(t, &f, "edit", control(1, 1), "Changed my reasoning")
	localChange(t, &f, "edit", control(3, 1), "Not yet")
	localChange(t, &f, "edit", control(0, 2), "Updated reply")
	replay(f)
	localChange(t, &f, "delete", control(1, 1), "")
	localChange(t, &f, "delete-thread", control(3, 0), "")
	replay(f)
	replay(f.SharingCopy())
	localChange(t, &f, "purge", control(1, 1), "")
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	replay(f)
	localChange(t, &f, "delete-thread", control(1, 0), "")
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	requireAbsent(t, storedDiscussion(t, f), "Changed my reasoning", "Not yet", "Preserve the log", "cutover", "Which first?", `"answer"`)
	replay(f)
}

func TestPresentationBatchAnswerUnconfirmed(t *testing.T) {
	for _, problem := range []string{"different body", "edited back", "purged", "different answer"} {
		t.Run(problem, func(t *testing.T) {
			f := NewFile()
			doc, req := batchVote(f.DocumentID)
			if _, _, err := f.Submit(doc, req, preambleSection); err != nil {
				t.Fatal(err)
			}
			// Keep the request digest but rewrite otherwise consistent evidence.
			th := &f.Threads[0]
			m := &th.Messages[0]
			if problem == "different answer" {
				other := *m.Answer
				other.Value.Data = true
				f.Deliveries[0].bindAnswer(0, th, &other)
			} else {
				original := m.Body
				m.Body = "A different explanation"
				switch problem {
				case "edited back":
					localChange(t, &f, "edit", f.Controls(th, Access{})[1], original)
					f = f.SharingCopy()
				case "purged":
					localChange(t, &f, "delete-thread", f.Controls(th, Access{})[0], "")
					f = f.SharingCopy()
				}
			}
			f = reloadDiscussion(t, f)
			rejectBatch(t, &f, doc, req, ErrPublicationUncertain)
		})
	}
}
