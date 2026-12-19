//go:build darwin || linux

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	docfile "github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestPresentationMCPQuestionsAndFeedbackHaveDifferentScopes(t *testing.T) {
	l, previous := publishedReview(t)
	defer l.Close()
	const source = "~~~doct-question\nversion: 1\nid: cutover\nkind: approve\nprompt: Ship?\n~~~"
	if err := os.WriteFile(l.Path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	q, err := question.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	const other = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var ids []string
	for _, id := range []string{l.ReviewID, other} {
		err := l.Store.UpdateChecked(nil, func(doc docfile.Snapshot, f *review.File) (bool, error) {
			a := &question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: id == other}}
			receipt, write, err := f.Submit(doc, review.Submission{
				ReviewID: id, DocumentID: l.DocumentID, Instance: "live", Revision: doc.Revision(), Author: "Jo",
				SubmissionID: "decision-submission", Comments: []review.DraftComment{{Quote: source, Answer: a}},
			}, func(int) (string, int) { return "preamble", 0 })
			if err == nil {
				ids = append(ids, receipt.ThreadIDs[0])
			}
			return write, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	args := fmt.Sprintf(`{"id":%q}`, ids[0])
	r := presentationConversation(t, l.Record, "reader", workspaceInput(initialize, ready,
		invoke(1, "questions", `{}`), invoke(2, "feedback", `{"after":1}`), invoke(3, "thread", args),
		invoke(4, "questions", `{"after":1}`), invoke(5, "questions", `{"review_id":"other"}`)))
	data := r[1].content(t, false)
	var results agentops.QuestionsResult
	if err := json.Unmarshal(data, &results); err != nil || results.DocumentID != previous.DocumentID || len(results.Answers) != 2 ||
		results.Answers[0].ThreadID != ids[0] || results.Answers[1].ThreadID != ids[1] || results.Answers[0].Answer.Value.Data != false || results.Answers[1].Answer.Value.Data != true ||
		bytes.Contains(data, []byte("submission_id")) || bytes.Contains(data, []byte("answer_digest")) || bytes.Contains(data, []byte("cover note")) {
		t.Fatalf("document read lost an answer or exposed delivery data: %s", data)
	}
	if unbound := conversation(t, l.Path, "reader", initialize, ready, invoke(1, "questions", `{}`))[1].content(t, false); !bytes.Equal(data, unbound) {
		t.Fatal("presentation binding filtered the document's visible choices")
	}
	var page presentation.Page
	if err := json.Unmarshal(r[2].content(t, false), &page); err != nil || len(page.Events) != 1 || page.Cursor != 2 || len(page.Events[0].Comments) != 1 {
		t.Fatalf("poll crossed presentation boundary: %+v", page)
	}
	var detail struct {
		agentops.ReviewResult
		session.ThreadEvidence
	}
	if err := json.Unmarshal(r[3].content(t, false), &detail); err != nil || detail.Thread == nil || detail.Reattached || len(detail.SubmittedMessageIDs) != 1 {
		t.Fatal("missing bound opener identity")
	}
	th := detail.Thread
	c := page.Events[0].Comments[0]
	if c.ThreadID != ids[0] || c.MessageID != detail.SubmittedMessageIDs[0] || c.MessageID != results.Answers[0].MessageID || c.Quote != source ||
		c.Stale || c.CurrentRevision != detail.Revision || c.Answer.Value.Data != false || th.AnswerSelection.Stale || th.Messages[0].Answer.Value.Data != false {
		t.Fatal("bound thread, inventory and presentation evidence disagree")
	}
	r[4].content(t, true)
	r[5].content(t, true)
	// None of the ordinary discussion tools can introduce or change the
	// answer, even if all other fields and the moderator's guards are valid.
	extra, err := json.Marshal(results.Answers[1].Answer)
	if err != nil {
		t.Fatal(err)
	}
	denied := presentationConversation(t, l.Record, "editor", workspaceInput(initialize, ready,
		invoke(1, "comment", fmt.Sprintf(`{"quote":%q,"body":"no","answer":%s}`, source, extra)),
		invoke(2, "reply", fmt.Sprintf(`{"id":%q,"body":"no","answer":%s}`, th.ID, extra)),
		invoke(3, "edit", fmt.Sprintf(`{"id":%q,"guard":%q,"body":"no","answer":%s}`, c.MessageID, th.Controls[1].Guard, extra))))
	for _, response := range denied[1:] {
		response.content(t, true)
	}
	guarded := fmt.Sprintf(`{"id":%q,"guard":%q,"revision":%q,"body":"Why?"}`, th.ID, th.Controls[0].Guard, detail.Revision)
	r = presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready,
		invoke(1, "reply", guarded), invoke(2, "feedback", `{"after":2}`), invoke(3, "questions", `{}`)))
	answered := toolThread(t, r[1])
	if answered.ID != th.ID || len(answered.Messages) != 2 || answered.Messages[1].Answer != nil || answered.Messages[0].Answer.Value.Data != false ||
		answered.AnswerSelection == nil || answered.AnswerSelection.Stale || !bytes.Contains(r[2].content(t, false), []byte(`"events":[]`)) || !bytes.Equal(data, r[3].content(t, false)) {
		t.Fatal("guarded reply changed a decision, redirected or created another delivery")
	}
}
