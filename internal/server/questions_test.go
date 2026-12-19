//go:build darwin || linux

package server

import (
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const questionFence = "~~~doct-question\r\nversion: 1\r\nid: go\r\nkind: approve\r\nprompt: Go?\r\nrecommend: yes\r\n~~~  "
const questionMarkdown = "Café\r\n\r\n  " + questionFence

func TestQuestionSnapshotNegotiation(t *testing.T) {
	workspace := serveReviews(t, true)
	ordinary := newSite(t)
	presented := presentationSite(t, nil)
	for _, tc := range []struct {
		name, path, route, token string
		s                        *site
	}{
		{"ordinary", ordinary.path, "/api/document", "", ordinary},
		{"presentation", presented.path, "/api/document", "", presented},
		{"workspace", filepath.Join(workspace.root, "a/notes.md"), "/d/A/api/document", workspace.agent, workspace.site},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(tc.path, []byte(questionMarkdown), 0600); err != nil {
				t.Fatal(err)
			}
			for _, mode := range []struct {
				source                  bool
				questions, work         []string
				wantQuestions, wantWork bool
			}{
				{false, nil, nil, true, true},
				{true, nil, nil, false, false},
				{true, []string{"1"}, nil, true, false},
				{true, nil, []string{"1"}, false, true},
				{true, []string{"1"}, []string{"1"}, true, true},
				{true, []string{"1", "1"}, []string{"1"}, false, true},
				{true, []string{"1"}, []string{"1", "1"}, true, false},
				{true, []string{"1, 1"}, []string{"2"}, false, false},
			} {
				r := httptest.NewRequest("GET", tc.s.origin+tc.route, nil)
				if mode.source {
					r.Header.Set("Doct-View", "source")
				}
				for _, value := range mode.questions {
					r.Header.Add("Doct-Questions", value)
				}
				for _, value := range mode.work {
					r.Header.Add("Doct-Work", value)
				}
				if tc.token != "" {
					bearer(r, tc.token)
				}
				w := request(t, tc.s, r, 200)
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
					t.Fatal(err)
				}
				for field, want := range map[string]bool{"work": mode.wantWork, "question_scan": mode.wantQuestions, "questions": mode.wantQuestions, "summary": !mode.source, "html": !mode.source, "headings": !mode.source} {
					if (fields[field] != nil) != want {
						t.Fatalf("unexpected %s presence for %+v", field, mode)
					}
				}
				var view session.View
				if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || view.Markdown != questionMarkdown ||
					view.Presentation != nil && mode.source && view.Presentation.SubmissionKey != "" {
					t.Fatalf("wrong snapshot or leaked key: %v", err)
				}
				if mode.wantQuestions && (view.QuestionScan != question.Complete || len(view.Questions) != 1 || view.Questions[0].Quote != questionFence ||
					view.Questions[0].Start != len(questionMarkdown)-len(questionFence) || view.Questions[0].End != len(questionMarkdown)) {
					t.Fatal("lost exact CRLF question evidence")
				}
			}
		})
	}
	if _, err := os.Stat(ordinary.path + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("reading questions initialized a review")
	}
}

func TestLegacySourceAfterLastQuestionRemoved(t *testing.T) {
	workspace := serveReviews(t, true)
	path := filepath.Join(workspace.root, "a/notes.md")
	workspacePrivateFile(t, path, questionMarkdown)
	store, err := workspace.project.Store("A")
	if err != nil {
		t.Fatal(err)
	}
	presented := newHandler(path, workspace.host)
	presented.presentation, err = newPresentation(store, session.Presentation{ReviewID: rand.Text(), Title: "Plan", Author: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	v := getView(t, presented)
	q := v.Questions[0]
	answer := &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: false}}
	req := batchFor(v)
	req.Comments = []review.DraftComment{{Start: q.Start, Quote: q.Quote, Answer: answer, Body: "Only after staging."}}
	receipt := submitBatch(t, presented, req, 200)
	workspacePrivateFile(t, path, "Plain prose.")

	for _, tc := range []struct {
		name, route, token string
		s                  *site
	}{
		{"ordinary", "/api/document", "", newHandler(path, workspace.host)},
		{"presentation", "/api/document", "", presented},
		{"workspace", "/d/A/api/document", workspace.agent, workspace.site},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tc.s.origin+tc.route, nil)
			r.Header.Set("Doct-View", "source")
			r.Header.Set("Doct-Work", "1")
			if tc.token != "" {
				bearer(r, tc.token)
			}
			w := request(t, tc.s, r, 200)
			var view session.View
			if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
				t.Fatal(err)
			}
			if view.QuestionScan != "" || view.Questions != nil || view.Artifacts == nil || len(view.Artifacts) != 0 {
				t.Fatal("expected explicit empty artifact inventory without question discovery")
			}
			if view.Markdown != "Plain prose." || len(view.Threads) != 2 {
				t.Fatal("expected both discussions after removing the last question")
			}
			th := &view.Threads[1]
			want := session.AnswerSelection{Revision: v.Revision, Start: q.Start, End: q.End, Stale: true}
			if th.ID != receipt.ThreadIDs[0] || th.AnswerSelection == nil || *th.AnswerSelection != want ||
				th.OriginalQuote != q.Quote || !reflect.DeepEqual(th.Messages[0].Answer, answer) || th.Messages[0].Body != req.Comments[0].Body {
				t.Fatal("lost the original decision or confused it with its explanation")
			}
		})
	}
}

func TestHTTPAnswerPublicationAndRefresh(t *testing.T) {
	s := presentationSite(t, nil)
	if err := os.WriteFile(s.path, []byte(questionMarkdown), 0600); err != nil {
		t.Fatal(err)
	}
	get := func(article string, source bool) (session.View, string) {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		if source {
			r.Header.Set("Doct-View", "source") // Even an old reader must see typed evidence.
		}
		if article != "" {
			r.Header.Set("Doct-Article", article)
		}
		w := request(t, s, r, 200)
		var view session.View
		if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || strings.Contains(w.Body.String(), `"answer_digest"`) {
			t.Fatalf("invalid or overexposed snapshot: %v", err)
		}
		return view, w.Header().Get("Doct-Article")
	}
	v, article := get("", false)
	if article == "" || len(v.Questions) != 1 {
		t.Fatal("missing article or question")
	}
	q := v.Questions[0]
	answer := &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: false}}
	req := batchFor(v)
	req.Comments = []review.DraftComment{{Start: q.Start, Quote: q.Quote, Answer: answer}, {Quote: "Café", Body: "Why?"}}
	body := batchBody(t, req)
	key := browserSubmissionKey(t, s)
	before := sidecar(t, s)
	for _, bad := range []string{
		strings.Replace(body, `"answer":`, `"body":"","answer":`, 1),
		strings.Replace(body, `"answer":`, `"body":null,"answer":`, 1),
		strings.Replace(body, `"value":false`, `"value":"false"`, 1),
		strings.Replace(body, `"value":false`, `"value":true,"value":false`, 1),
	} {
		request(t, s, browserPost(s, "/api/review", bad, nil), 400)
		request(t, s, sealedPost(s, sealReview(t, key, bad)), 400)
	}
	if sidecar(t, s) != before {
		t.Fatal("invalid answer published a neighboring comment")
	}
	sealed := sealReview(t, key, body)
	w := request(t, s, sealedPost(s, sealed), 200)
	var receipt review.Receipt
	if err := json.Unmarshal(w.Body.Bytes(), &receipt); err != nil || strings.Contains(w.Body.String(), "answer") || receipt.Cursor != 1 || len(receipt.ThreadIDs) != 2 {
		t.Fatalf("unexpected answer receipt: %v", err)
	}
	committed := sidecar(t, s)
	if replay := submitBatch(t, s, req, 200); !reflect.DeepEqual(replay, receipt) || sidecar(t, s) != committed {
		t.Fatal("public JSON did not reconcile the sealed intent")
	}
	current, echoed := get(article, false)
	if echoed != article || current.HTML != "" || !reflect.DeepEqual(v.Questions, current.Questions) || current.QuestionScan != v.QuestionScan || len(current.Threads) != 2 {
		t.Fatal("article reuse dropped inventory or discussion")
	}
	th := &current.Threads[0]
	want := session.AnswerSelection{Revision: v.Revision, Start: q.Start, End: q.End}
	if th.ID != receipt.ThreadIDs[0] || th.OriginalQuote != q.Quote || th.AnswerSelection == nil || *th.AnswerSelection != want ||
		!reflect.DeepEqual(th.Messages[0].Answer, answer) || th.Messages[0].Body != answer.Summary() || current.Threads[1].AnswerSelection != nil {
		t.Fatal("refresh lost the original submitted answer")
	}
	legacy, _ := get("", true)
	if legacy.QuestionScan != "" || legacy.Questions != nil || !reflect.DeepEqual(legacy.Threads, current.Threads) {
		t.Fatal("unnegotiated snapshot stripped visible answer evidence")
	}
	if len(legacy.Artifacts) == 0 || !reflect.DeepEqual(legacy.Artifacts, current.Artifacts) {
		t.Fatal("unnegotiated snapshot replaced the actual code artifact inventory")
	}
	ordinary := current.Threads[1]
	pending := applyAs(t, s, "", current, session.Action{Op: "request", ID: ordinary.ID, Guard: ordinary.Controls[0].Guard,
		ExpectedDocumentID: &v.DocumentID, Author: "Jo", Assignee: "Lee", Body: "Check this"}, 200)
	committed = sidecar(t, s)
	for _, op := range []string{"comment", "reply", "approve"} {
		a := session.Action{Op: op, Revision: v.Revision, Instance: v.Instance, ExpectedDocumentID: &v.DocumentID, Author: "Lee", Body: "Do not publish", ID: th.ID}
		if op == "comment" {
			a.ID, a.Quote = "", "Café"
		} else if op == "approve" {
			a.ID, a.Guard = pending.Messages[1].ID, pending.Controls[0].Guard
		}
		wire, err := json.Marshal(struct {
			session.Action
			Answer *question.Answer `json:"answer"`
		}{a, answer})
		if err != nil {
			t.Fatal(err)
		}
		request(t, s, post(s, string(wire)), 400)
	}
	if sidecar(t, s) != committed {
		t.Fatal("ordinary operation published a choice")
	}
	reply := applyAs(t, s, "", current, session.Action{Op: "reply", ID: th.ID, Author: "Pat", Body: "Why not?"}, 200)
	if reply.AnswerSelection == nil || *reply.AnswerSelection != want || reply.Messages[1].Answer != nil {
		t.Fatal("ordinary reply moved or dropped the choice")
	}
	applyAs(t, s, "", current, session.Action{Op: "delete", ID: th.Messages[0].ID, Guard: reply.Controls[1].Guard}, 200)
	redacted, _ := get(article, false)
	after := redacted.Threads[0]
	if after.AnswerSelection != nil || after.Messages[0].Answer != nil || after.Messages[1].Answer != nil || after.Messages[1].Body != "Why not?" {
		t.Fatal("withdrawal leaked evidence or hid an independent reply")
	}
	workspacePrivateFile(t, s.path, "Plain prose.")
	if withdrawn, _ := get("", true); withdrawn.Artifacts != nil {
		t.Fatal("withdrawal changed the answer-free source shape")
	}
}
