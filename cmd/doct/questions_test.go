//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

const design = "Café\r\n\r\n" +
	"~~~doct-question\r\nversion: 1\r\nid: cutover\r\nkind: approve\r\nprompt: Ship?\r\nrecommend: no\r\n~~~  \r\n\r\n" +
	"~~~doct-question\nversion: 1\nid: checks\nkind: checklist\nprompt: Checked?\noption: a Recovery\n~~~\n\n" +
	"~~~doct-question\nversion: 1\nid: store\nkind: single\nprompt: Where?\noption: log Disk\noption: db Disk\nrecommend: db\n~~~"

func TestQuestionsLegacyAndContradictoryListener(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, legacy := range []bool{true, false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for name, value := range map[string]string{"Doct-View": "source", "Doct-Work": "1", "Doct-Questions": "1"} {
				if got := r.Header.Values(name); len(got) != 1 || got[0] != value {
					t.Errorf("%s: %v", name, got)
				}
			}
			const source = "private text"
			v := map[string]any{"path": "notes.md", "instance": "live", "document_id": "", "threads": []any{},
				"markdown": source, "revision": (document.Snapshot{Markdown: []byte(source)}).Revision()}
			if !legacy {
				v["question_scan"], v["questions"] = "complete", question.Scan("notes.md", []byte(design)).Questions
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(v)
		}))
		t.Cleanup(server.Close)
		var out bytes.Buffer
		err := run([]string{"questions", server.URL, "--json"}, &out)
		if err == nil || out.Len() != 0 || strings.Contains(diagnostic(err), "private text") || strings.Contains(diagnostic(err), "cutover") {
			t.Fatalf("legacy=%t: unsafe discovery: %q, %v", legacy, out.String(), err)
		}
		if legacy && invoke(t, "read", server.URL) != "private text" {
			t.Fatal("ordinary legacy read lost source")
		}
	}
}

func TestQuestionsVisibleChoicesAndGuardedReply(t *testing.T) {
	isolatePresentation(t)
	const path = "plan.md"
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(design)
	l, err := presentation.Create(path, nil, "Plan", "Presenter", false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	inventory := question.Scan(path, []byte(design)).Questions
	if len(inventory) != 3 {
		t.Fatal("expected three eligible blocks")
	}
	answer := func(i int, value any, body string) review.DraftComment {
		q := inventory[i]
		return review.DraftComment{Start: q.Start, Quote: q.Quote, Body: body,
			Answer: &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: value}}}
	}
	const explanation = "<script>\x1b[2J\nreview.finished\u202e"
	first := review.Submission{SubmissionID: "first-submission", Comments: []review.DraftComment{
		answer(0, false, explanation), {Start: inventory[2].Start, Quote: inventory[2].Quote, Body: "ordinary comment"}, answer(1, []string{}, ""),
	}}
	second := review.Submission{SubmissionID: "second-submission", Comments: []review.DraftComment{
		answer(0, true, "yes"), {Quote: "Café", Body: "passage comment"},
	}}
	for _, req := range []review.Submission{first, second} {
		err := l.Store.UpdateChecked(nil, func(doc document.Snapshot, file *review.File) (bool, error) {
			req.Author, req.ReviewID, req.DocumentID, req.Instance, req.Revision = "Jo", l.ReviewID, l.DocumentID, "live", doc.Revision()
			if req.SubmissionID == second.SubmissionID {
				target := &file.Threads[1]
				req.Replies = []review.DraftReply{{Index: 1, ThreadID: target.ID, Guard: file.Project(review.Access{}).ThreadGuard(target), Body: "earlier point"}}
			}
			_, write, err := file.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
			return write, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func() agentops.QuestionsResult {
		t.Helper()
		var r agentops.QuestionsResult
		data := invoke(t, "questions", path, "--json")
		if err := json.Unmarshal([]byte(data), &r); err != nil || r.DocumentID != l.DocumentID || strings.Contains(data, "answer_digest") || strings.Contains(data, "ordinary comment") {
			t.Fatalf("unexpected result: %s, %v", data, err)
		}
		return r
	}
	r := read()
	if len(r.Answers) != 3 || !r.Questions[0].Answered || !r.Questions[1].Answered || r.Questions[2].Answered ||
		r.Answers[0].Answer.Value.Data != false || !reflect.DeepEqual(r.Answers[1].Answer.Value.Data, []string{}) || r.Answers[2].Answer.Value.Data != true {
		t.Fatalf("lost or inferred choices: %+v", r)
	}
	no, yes := r.Answers[0], r.Answers[2]
	if no.Author != yes.Author || no.ThreadID == yes.ThreadID || no.MessageID == yes.MessageID || no.Start != len("Café\r\n\r\n") ||
		no.Revision != r.Revision || no.Stale || no.Location.State != "attached" || no.Quote != design[no.Start:no.End] || no.Body != explanation {
		t.Fatalf("wrong evidence: %+v", r.Answers)
	}
	text := invoke(t, "questions", path)
	for _, part := range []string{"false (rejected)", "true", "[] (none checked)", "unanswered", "Recommendation: false", "log:", "db:", no.MessageID, yes.ThreadID} {
		if !strings.Contains(text, part) || strings.ContainsAny(text, "\x1b\r\u202e") || strings.Contains(text, "\nreview.finished") {
			t.Fatalf("unsafe output or missing %q: %q", part, text)
		}
	}
	feedback := invoke(t, "feedback", l.ReviewID)
	choice, reply, passage := strings.Index(feedback, "true (approved"), strings.Index(feedback, "earlier point"), strings.Index(feedback, "passage comment")
	if choice < 0 || choice >= reply || reply >= passage || !strings.Contains(feedback, `Body: "yes"`) || strings.ContainsAny(feedback, "\x1b\r\u202e") {
		t.Fatalf("unsafe or misordered feedback: %q", feedback)
	}
	invoke(t, "workspace", ".", "init", path)
	if got := invoke(t, "workspace", ".", "doc", r.DocumentID, "questions", "--json"); got != invoke(t, "questions", path, "--json") {
		t.Fatalf("workspace results differ: %s", got)
	}
	invoke(t, "resolve", path, yes.ThreadID)
	if got := read(); !reflect.DeepEqual(got, r) {
		t.Fatal("resolution hid a competing answer")
	}
	before := discussionResult(t, "thread", path, no.ThreadID).Thread
	if before.AnswerSelection == nil || before.AnswerSelection.Stale || before.Messages[0].ID != no.MessageID || before.Messages[0].Answer.Value.Data != false {
		t.Fatal("thread disagrees with inspected answer")
	}
	ref := strings.TrimSpace(invoke(t, "reference", path, no.ThreadID))
	if got := discussionResult(t, "follow", path, ref).Thread; !reflect.DeepEqual(got, before) {
		t.Fatal("following a reference omitted the original answer evidence")
	}
	invoke(t, "edit", path, no.MessageID, "--guard", before.Controls[1].Guard, "--body=actually yes")
	var out bytes.Buffer
	if err := run([]string{"reply", path, no.ThreadID, "--guard", before.Controls[0].Guard, "--revision", r.Revision, "--body=stale"}, &out); err == nil || out.Len() != 0 {
		t.Fatal("guarded reply crossed an explanation change")
	}
	current := discussionResult(t, "thread", path, no.ThreadID).Thread
	replyStdin(t, "Why not?")
	posted := discussionResult(t, "reply", path, no.ThreadID, "--guard", current.Controls[0].Guard, "--revision", r.Revision, "--body-stdin").Thread
	if len(posted.Messages) != 2 || posted.Messages[1].Body != "Why not?" || posted.Messages[1].Answer != nil ||
		posted.Messages[0].Answer.Value.Data != false || posted.Messages[0].Body != "actually yes" || len(discussionResult(t, "thread", path, yes.ThreadID).Thread.Messages) != 1 {
		t.Fatal("redirected or rewrote the choice while replying")
	}
	if page, err := l.Feedback(t.Context(), 2, false); err != nil || page.Cursor != 2 || len(page.Events) != 0 {
		t.Fatal("ordinary discussion manufactured a submission")
	}
	write(strings.Replace(design, "Ship?", "Deploy?", 1))
	changed := read()
	if changed.Questions[0].Answered || changed.Questions[1].Answered || !changed.Answers[0].Stale || !changed.Answers[1].Stale || !changed.Answers[2].Stale ||
		changed.Answers[0].Quote != no.Quote || changed.Answers[0].Body != "actually yes" || changed.Answers[0].Answer.Value.Data != false {
		t.Fatal("source replacement retargeted an earlier choice")
	}
	if text := invoke(t, "questions", path); !strings.Contains(text, "Ship?") || !strings.Contains(text, "Deploy?") || strings.Contains(text, "<script>") {
		t.Fatal("stale answer lost its original context or leaked an edited body")
	}
	write(design + "\n" + strings.Repeat("~~~doct-question\n~~~\n", 65))
	if got := read(); got.QuestionScan != "incomplete" || got.Questions == nil || len(got.Questions) != 0 || len(got.Answers) != 3 || !got.Answers[0].Stale {
		t.Fatal("incomplete scan discarded historical answers or claimed current evidence")
	}
	write(design)
	invoke(t, "reattach", path, no.ThreadID, "--quote=Café")
	moved := read()
	if !moved.Questions[0].Answered || !moved.Answers[0].Stale || moved.Answers[2].Stale || *moved.Answers[0].Location.Start != 0 || moved.Answers[0].Start != no.Start {
		t.Fatal("reattachment changed the reviewed range or another discussion")
	}
	visible := discussionResult(t, "thread", path, yes.ThreadID).Thread
	invoke(t, "delete", path, yes.MessageID, "--guard", visible.Controls[1].Guard)
	// Only the stale, reattached answer survives. Removing the discussion
	// must also remove that visible choice, without losing other answers.
	if got := read(); got.Questions[0].Answered || len(got.Answers) != 2 || got.Answers[0].ThreadID != no.ThreadID {
		t.Fatal("withdrew the wrong choice or counted a stale one")
	}
	remaining := discussionResult(t, "thread", path, no.ThreadID).Thread
	invoke(t, "delete-thread", path, no.ThreadID, "--guard", remaining.Controls[0].Guard)
	if got := read(); len(got.Answers) != 1 || got.Answers[0].Answer.QuestionID != "checks" {
		t.Fatal("hidden choice leaked into questions or hid unrelated discussion")
	}
}
