//go:build linux || darwin

package revision

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const roundQuestion = "~~~doct-question\r\nversion: 1\r\nid: rollout\r\nkind: clarify\r\nprompt: When should we deploy?\r\n~~~"

func answerRound(t *testing.T, opts Options) review.File {
	t.Helper()
	doc, err := document.Read(opts.Path)
	liveMust(t, err)
	q, err := question.Parse(roundQuestion)
	liveMust(t, err)
	f := roundReview(t, opts)
	answer := question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: "private-choice"}}
	req := review.Submission{
		ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: f.DocumentID, Instance: "listener",
		Revision: doc.Revision(), SubmissionID: "round-answer-post", Author: "Jo",
		Comments: []review.DraftComment{{Quote: roundQuestion, Body: "private-explanation", Answer: &answer}},
	}
	_, _, err = f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
	liveMust(t, err)
	roundSave(t, opts, f)
	return f
}

func TestRoundAnswerPassAndModeration(t *testing.T) {
	opts := actionFile(t, roundQuestion)
	mark(t, opts, "Sam")
	f := answerRound(t, opts)
	th := &f.Threads[0]
	m := &th.Messages[0]
	r := inspect(t, opts, "Sam")
	if !slices.Equal(ids(r.New), []string{th.ID, m.ID}) || r.New[1].Kind != "answer" || len(r.Changed) != 0 {
		t.Fatalf("new visible answer: %+v, %+v", r.New, r.Changed)
	}
	if len(r.Work) != 1 || len(r.Work[0].Items) != 1 || r.Work[0].Items[0].Kind != session.WorkNeedsResponse || r.Work[0].Items[0].MessageID != m.ID {
		t.Fatalf("answer is not ordinary feedback: %+v", r.Work)
	}
	// A live comparison must notice different values even on otherwise
	// identical projected records. A stored choice cannot be edited.
	prints := RecordFingerprints(f.Threads)
	other := *m.Answer
	other.Value.Data = "different choice"
	projected := *th
	projected.Messages = slices.Clone(th.Messages)
	projected.Messages[0].Answer = &other
	added, changed, err := prints.Classify([]review.Thread{projected})
	liveMust(t, err)
	if len(added) != 0 || !slices.Equal(ids(changed), []string{m.ID}) {
		t.Fatalf("answer-only difference lost: %+v, %+v", added, changed)
	}
	mark(t, opts, "Sam")
	pass, err := os.ReadFile(passFile(t, opts, "Sam"))
	liveMust(t, err)
	if bytes.Contains(pass, []byte("private-")) || bytes.Contains(pass, []byte("doct-question")) {
		t.Fatal("the private pass contains discussion or question text")
	}
	manage := func(index int, op, body string) {
		t.Helper()
		c := f.Controls(th, review.Access{})[index]
		_, err := f.Manage(op, c.ID, c.Guard, "", body, review.Access{})
		liveMust(t, err)
		roundSave(t, opts, f)
	}
	manage(1, "edit", "private-correction")
	r = inspect(t, opts, "Sam")
	if len(r.New) != 0 || !slices.Equal(ids(r.Changed), []string{m.ID}) || r.Changed[0].Kind != "answer" {
		t.Fatalf("correction changed the wrong record: %+v, %+v", r.New, r.Changed)
	}
	manage(1, "delete", "")
	manage(1, "purge", "")
	r = inspect(t, opts, "Sam")
	if r.VisibleRecords != 1 || len(r.New)+len(r.Changed) != 0 || r.Work[0].Items[0].MessageID != "" {
		t.Fatal("withdrawn answer persisted in a comparison or remaining work")
	}
	manage(0, "delete-thread", "")
	r = inspect(t, opts, "Sam")
	if r.VisibleRecords != 0 || len(r.Work)+len(r.Comparison.Placements)+len(r.New)+len(r.Changed) != 0 {
		t.Fatal("hidden answer returned through an earlier pass")
	}
}

func TestAnswerThroughSyncHistoryAndRestore(t *testing.T) {
	opts := actionFile(t, roundQuestion)
	f := answerRound(t, opts)
	before, err := os.ReadFile(opts.Path + ".doct.json")
	liveMust(t, err)
	const revised = "A different plan.\n"
	journal := syncPlan(t, opts, revised)
	prepare := func() { t.Helper(); liveMust(t, journal.Prepare([]byte(roundQuestion), []byte(revised))) }
	prepare()
	actionReplace(t, opts.Path, []byte(revised))
	// Recovery after a source rename must not record another revision or
	// snapshot the original review, even when retried after completion.
	for range 2 {
		prepare()
		liveMust(t, journal.Check())
		liveMust(t, journal.Finish(true))
	}
	h := actionHistory(t, opts, "before", "sync")
	first := h.Entries[0].ID
	syncShown(t, opts, first, roundQuestion)
	v, err := session.LocalView(opts.Path)
	liveMust(t, err)
	if a := v.Threads[0].AnswerSelection; a == nil || !a.Stale || a.Revision != h.Entries[0].Revision {
		t.Fatal("a source replacement lost or retargeted the answer")
	}
	c, err := Compare(opts, first, "current")
	liveMust(t, err)
	if len(c.Placements) != 1 || c.Placements[0].Change != "lost" {
		t.Fatal("comparison guessed the original question's current location")
	}
	data, err := json.Marshal(c)
	liveMust(t, err)
	if bytes.Contains(data, []byte("private-")) || bytes.Contains(data, []byte(f.Deliveries[0].Items[0].AnswerDigest)) {
		t.Fatal("comparison includes a private answer or delivery evidence")
	}
	preview, err := Restore(opts, first, "")
	liveMust(t, err)
	_, err = Restore(opts, first, preview.Guard)
	liveMust(t, err)
	liveExpect(t, opts.Path+".doct.json", string(before))
	v, err = session.LocalView(opts.Path)
	liveMust(t, err)
	if a := v.Threads[0].AnswerSelection; a == nil || a.Stale || v.Threads[0].Messages[0].Answer.Value.Data != "private-choice" {
		t.Fatal("exact restore did not verify the unchanged submitted choice")
	}

	// Exercise the extra check at comparison time: an old snapshot can
	// contradict the delivery even though the live revision cannot.
	f.Deliveries[0].Items[0].Start++
	for _, order := range [][2]Side{{c.Before, c.After}, {c.After, c.Before}} {
		if _, err := comparison(c.Meta, order[0], order[1], &f); err == nil || strings.Contains(err.Error(), "private-") {
			t.Fatal("accepted or disclosed an answer contradicted by a historical side")
		}
	}
}
