//go:build darwin || linux

package server

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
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

func answeredWorkspace(t *testing.T, protected bool) (serverWorkspace, *site, session.View, review.Submission, review.Receipt) {
	t.Helper()
	workspace := serveReviews(t, protected)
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
	return workspace, presented, v, req, submitBatch(t, presented, req, 200)
}

func TestLegacySourceAfterLastQuestionRemoved(t *testing.T) {
	workspace, presented, v, req, receipt := answeredWorkspace(t, true)
	path := presented.path
	q, answer := v.Questions[0], req.Comments[0].Answer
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

func TestRenderedAnswerNegotiation(t *testing.T) {
	workspace, presented, _, req, _ := answeredWorkspace(t, true)
	ordinary := newHandler(presented.path, workspace.host)
	workspacePrivateFile(t, presented.path, "Plain prose.")
	for _, tc := range []struct {
		name, route, token string
		s                  *site
	}{
		{"ordinary", "/api/document", "", ordinary},
		{"presentation", "/api/document", "", presented},
		{"workspace", "/d/A/api/document", workspace.agent, workspace.site},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tc.s.origin+tc.route, nil)
			if tc.token != "" {
				request(t, tc.s, r, 401)
				bearer(r, tc.token)
			}
			for _, versions := range [][]string{nil, {"1", "1"}, {"1, 1"}, {"2"}} {
				r.Header.Del("Doct-Questions")
				for _, version := range versions {
					r.Header.Add("Doct-Questions", version)
				}
				w := request(t, tc.s, r, 400)
				var problem map[string]string
				if json.Unmarshal(w.Body.Bytes(), &problem) != nil || len(problem) != 1 ||
					!strings.Contains(problem["error"], "reload") || w.Header().Get("Doct-Article") != "" {
					t.Fatal("expected reload guidance without any snapshot data")
				}
			}
			r.Header.Set("Doct-Questions", "1")
			var v session.View
			if err := json.Unmarshal(request(t, tc.s, r, 200).Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			if len(v.Questions) != 0 || len(v.Threads) != 2 || v.Threads[1].AnswerSelection == nil ||
				!v.Threads[1].AnswerSelection.Stale || !reflect.DeepEqual(v.Threads[1].Messages[0].Answer, req.Comments[0].Answer) {
				t.Fatal("lost the stale answer after the last question was removed")
			}
		})
	}
}

func TestAnswerReplyNegotiation(t *testing.T) {
	t.Setenv("DOCT_TOKEN", "")
	t.Setenv("DOCT_ORIGIN", "")
	workspace, presented, v, req, receipt := answeredWorkspace(t, false)
	ordinary := newHandler(presented.path, workspace.host)
	action := session.Action{Op: "reply", ID: receipt.ThreadIDs[0], Body: "Why?", Author: "Lee"}
	// Like a guard-only preflight, the old client knows the revision but
	// hasn't decoded a single thread. Requesting work doesn't opt in.
	legacy := action
	legacy.Revision = v.Revision
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	for _, versions := range [][]string{nil, {"1", "1"}, {"1, 1"}, {"2"}} {
		r := post(ordinary, string(data))
		r.Header.Set("Doct-Work", "1")
		for _, version := range versions {
			r.Header.Add("Doct-Questions", version)
		}
		before := sidecar(t, ordinary)
		w := request(t, ordinary, r, 400)
		if sidecar(t, ordinary) != before || !strings.Contains(w.Body.String(), "Doct-Questions: 1") {
			t.Fatal("legacy reply committed or failed without upgrade guidance")
		}
	}
	// The same v8 review still accepts legacy writes on other discussions.
	plain := action
	plain.ID = v.Threads[0].ID
	if th := applyAs(t, ordinary, "", session.View{Revision: v.Revision}, plain, 200); th.ID != plain.ID || th.Messages[1].Body != plain.Body {
		t.Fatal("unrelated discussion was not updated")
	}
	serve := func(s *site) string {
		t.Helper()
		server := httptest.NewUnstartedServer(s)
		s.host = server.Listener.Addr().String()
		s.origin = "http://" + s.host
		server.Start()
		t.Cleanup(server.Close)
		return server.URL
	}
	check := func(result session.Result, err error) {
		t.Helper()
		th := result.Thread
		if err != nil || th == nil || th.ID != action.ID || th.AnswerSelection == nil || th.AnswerSelection.Revision != v.Revision ||
			!reflect.DeepEqual(th.Messages[0].Answer, req.Comments[0].Answer) || th.Messages[len(th.Messages)-1].Body != action.Body {
			t.Fatalf("current reply lost the reviewed decision: %v", err)
		}
	}
	check(session.Apply(t.Context(), serve(ordinary), action))
	client, err := session.ConnectWorkspace(serve(workspace.site))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := client.Bind(v.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	view, err := doc.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	action.Body = "And when?"
	if err := action.Bind(view); err != nil {
		t.Fatal(err)
	}
	wire, err := json.Marshal(struct {
		session.Action
		DocumentID string `json:"document_id"`
	}{action, view.DocumentID})
	if err != nil {
		t.Fatal(err)
	}
	before := sidecar(t, ordinary)
	workspace.call(t, "/d/A/api/threads", "", string(wire), 400, nil)
	if sidecar(t, ordinary) != before {
		t.Fatal("unnegotiated workspace reply committed")
	}
	check(doc.Apply(t.Context(), view, action))
}

// Try the same valid action with and without support for structured answers.
// A refusal must precede publication, not merely suppress the receipt.
func applyAnswerAction(t *testing.T, s *site, token string, v session.View, a session.Action) *session.Thread {
	t.Helper()
	a.Revision, a.Instance = v.Revision, v.Instance
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	before := sidecar(t, s)
	legacy, current := post(s, string(data)), post(s, string(data))
	if token != "" {
		bearer(legacy, token)
		bearer(current, token)
	}
	w := request(t, s, legacy, 400)
	source, err := os.ReadFile(s.path)
	if err != nil || string(source) != v.Markdown || sidecar(t, s) != before || !strings.Contains(w.Body.String(), "Doct-Questions: 1") {
		t.Fatalf("%s changed the review or failed without upgrade guidance: %v", a.Op, err)
	}
	current.Header.Set("Doct-Questions", "1")
	var result session.Result
	if err := json.Unmarshal(request(t, s, current, 200).Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Thread
}

func getAnswerView(t *testing.T, s *site, token string) session.View {
	t.Helper()
	r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
	r.Header.Set("Doct-Questions", "1")
	if token != "" {
		bearer(r, token)
	}
	var v session.View
	if err := json.Unmarshal(request(t, s, r, 200).Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAnswerManagementAndCollaborationNegotiation(t *testing.T) {
	workspace, presented, _, _, receipt := answeredWorkspace(t, false)
	s := newHandler(presented.path, workspace.host)
	v := getAnswerView(t, s, "")
	id := receipt.ThreadIDs[0]
	th := &v.Threads[1]
	apply := func(a session.Action) *session.Thread {
		t.Helper()
		return applyAnswerAction(t, s, "", v, a)
	}
	th = apply(session.Action{Op: "edit", ID: th.Messages[0].ID, Guard: th.Controls[1].Guard, Body: "Yes"})
	th = apply(session.Action{Op: "delete", ID: th.Messages[0].ID, Guard: th.Controls[1].Guard})
	th = apply(session.Action{Op: "reply", ID: id, Author: "Lee", Body: "Still needed?"})
	c := th.Controls[1]
	th = apply(session.Action{Op: "undo", ID: c.ID, Guard: c.Guard, Undo: c.Undo})
	if th.AnswerSelection == nil || th.Messages[0].Answer.Value.Data != false || th.Messages[0].Body != "Yes" {
		t.Fatal("restored the explanation without the rejection")
	}
	apply(session.Action{Op: "delete-thread", ID: id, Guard: th.Controls[0].Guard})
	// A hidden answer doesn't require support from a reader of the remaining threads.
	c = getView(t, s).Trash[0]
	th = apply(session.Action{Op: "undo", ID: c.ID, Guard: c.Guard, Undo: c.Undo})
	if th.AnswerSelection == nil || th.Messages[0].Answer.Value.Data != false {
		t.Fatal("trash restoration lost the rejection")
	}
	th = apply(session.Action{Op: "request", ID: id, Author: "Sam", Assignee: "Jo", Body: "Review this?",
		Guard: th.Controls[0].Guard, ExpectedDocumentID: &v.DocumentID})
	approve := session.Action{Op: "approve", ID: th.Messages[2].ID, Author: "Jo", Body: "Checked",
		Guard: th.Controls[0].Guard, ExpectedDocumentID: &v.DocumentID}
	th = apply(approve)
	approve.Guard = th.Controls[0].Guard
	before := sidecar(t, s)
	if again := apply(approve); again.AnswerSelection == nil || again.Messages[3].ID != th.Messages[3].ID || sidecar(t, s) != before {
		t.Fatal("response replay lost the decision or published twice")
	}
}

func TestAnswerSourceEditNegotiation(t *testing.T) {
	workspace, presented, _, _, receipt := answeredWorkspace(t, false)
	s := newHandler(presented.path, workspace.host)
	writer, editor := rand.Text()+rand.Text(), rand.Text()+rand.Text()
	startProtected(t, s, fmt.Sprintf(`{"users":[{"name":"Jo","role":"editor","source_write":true,"token":%q},
		{"name":"Pat","role":"editor","token":%q}]}`, writer, editor))
	v := getAnswerView(t, s, writer)
	replacement := "Approved?"
	th := applyAnswerAction(t, s, writer, v, session.Action{Op: "suggest", ID: receipt.ThreadIDs[0], Replacement: &replacement,
		Guard: v.Threads[1].Controls[0].Guard, ExpectedDocumentID: &v.DocumentID})
	decision := session.Action{Op: "accept", ID: th.Suggestions[0].ID, Revision: v.Revision, Instance: getAnswerView(t, s, editor).Instance,
		Guard: th.Controls[0].Guard, ExpectedDocumentID: &v.DocumentID}
	wire, err := json.Marshal(decision)
	if err != nil {
		t.Fatal(err)
	}
	r := bearer(post(s, string(wire)), editor)
	r.Header.Set("Doct-Questions", "1")
	request(t, s, r, 403)
	th = applyAnswerAction(t, s, writer, v, decision)
	source, err := os.ReadFile(s.path)
	if err != nil || string(source) != strings.Replace(questionMarkdown, questionFence, replacement, 1) ||
		th.Suggestions[0].Status != "accepted" || th.AnswerSelection == nil || !th.AnswerSelection.Stale {
		t.Fatalf("negotiated acceptance lost the decision or edit: %v", err)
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
		} else {
			r.Header.Set("Doct-Questions", "1")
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
	refresh := httptest.NewRequest("GET", s.origin+"/api/document", nil)
	refresh.Header.Set("Doct-Article", article)
	request(t, s, refresh, 400)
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
		r := post(s, string(wire))
		r.Header.Set("Doct-Questions", "1")
		request(t, s, r, 400)
	}
	if sidecar(t, s) != committed {
		t.Fatal("ordinary operation published a choice")
	}
	reply := applyAnswerAction(t, s, "", current, session.Action{Op: "reply", ID: th.ID, Author: "Pat", Body: "Why not?"})
	if reply.AnswerSelection == nil || *reply.AnswerSelection != want || reply.Messages[1].Answer != nil {
		t.Fatal("ordinary reply moved or dropped the choice")
	}
	applyAnswerAction(t, s, "", current, session.Action{Op: "delete", ID: th.Messages[0].ID, Guard: reply.Controls[1].Guard})
	request(t, s, refresh, 200)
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
