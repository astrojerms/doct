//go:build darwin || linux

package session

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

const approvalFence = "~~~doct-question\r\nversion: 1\r\nid: ok\r\nkind: approve\r\nprompt: Ready?\r\nrecommend: yes\r\n~~~  "
const questionSource = approvalFence + "\r\n\r\nCafé\n\n```doct-question\nversion: 1\nid: checks\nkind: checklist\nprompt: Checked?\noption: a First\nrecommend: []\n```"

func answerBatch(t *testing.T, v View) review.Submission {
	t.Helper()
	if v.QuestionScan != question.Complete || len(v.Questions) != 2 {
		t.Fatal("missing answerable inventory")
	}
	req := reviewRequest()
	req.DocumentID, req.Revision = v.DocumentID, v.Revision
	for i, value := range []any{false, []string{}} {
		q := v.Questions[i]
		req.Comments[i] = review.DraftComment{Start: q.Start, Quote: q.Quote, Answer: &question.Answer{
			QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: value},
		}}
	}
	req.Comments[1].Body = "Reviewed; not run"
	return req
}

func answeredReview(t *testing.T) (*review.Store, string, View) {
	t.Helper()
	store, path := boundReview(t, project.Adjacent)
	if err := os.WriteFile(path, []byte(questionSource), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := BoundViewAs(store, review.Access{})
	if err != nil {
		t.Fatal(err)
	}
	req := answerBatch(t, v)
	err = store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
		_, write, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		return write, err
	})
	if err != nil {
		t.Fatal(err)
	}
	v, err = BoundViewAs(store, review.Access{Role: "open"})
	if err != nil || len(v.Threads) != 2 {
		t.Fatalf("missing submitted discussions: %v", err)
	}
	v.Instance = req.Instance
	return store, path, v
}

func TestAnswerSelectionFollowsDeliveryNotPlacement(t *testing.T) {
	store, path, v := answeredReview(t)
	th := &v.Threads[0]
	want := AnswerSelection{Revision: v.Revision, Start: 0, End: len(approvalFence)}
	check := func(got *Thread, stale bool) {
		t.Helper()
		want.Stale = stale
		if got.ID != th.ID || got.AnswerSelection == nil || *got.AnswerSelection != want || got.OriginalQuote != approvalFence ||
			got.Messages[0].Answer == nil || got.Messages[0].Answer.Value.Data != false {
			t.Fatalf("lost original choice or wrong staleness: %+v", got.AnswerSelection)
		}
	}
	check(th, false)
	for _, change := range []struct{ source, scan string }{
		{questionSource + "\n\nUnrelated save", question.Complete},
		{questionSource + "\n\n" + approvalFence, question.Complete},
		{questionSource + strings.Repeat("\n\n"+approvalFence, question.MaxQuestions), question.Incomplete},
		{questionSource, question.Complete},
	} {
		if err := os.WriteFile(path, []byte(change.source), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := LocalView(path)
		if err != nil || got.QuestionScan != change.scan || change.scan == question.Incomplete && len(got.Questions) != 0 {
			t.Fatalf("updated view: %s, %v", got.QuestionScan, err)
		}
		check(&got.Threads[0], change.source != questionSource)
	}
	apply := func(a Action) *Thread {
		t.Helper()
		r, err := LocalApply(path, a)
		if err != nil {
			t.Fatal(err)
		}
		return r.Thread
	}
	check(apply(Action{Op: "unhighlight", ID: th.ID, Guard: th.Controls[0].Guard}), false)
	check(apply(Action{Op: "resolve", ID: th.ID}), false)
	moved := apply(Action{Op: "reattach", ID: th.ID, Quote: "Café"})
	check(moved, true)
	r, _, err := BoundPresentationThread(store, th.ID, review.Access{}, nil)
	if err != nil || r.Thread.Anchor.Quote != "Café" || r.Thread.Location.State != "attached" {
		t.Fatalf("lost current discussion placement: %v", err)
	}
	check(r.Thread, true)
	back := apply(Action{Op: "reattach", ID: th.ID, Quote: approvalFence})
	check(back, false)
	edited := apply(Action{Op: "edit", ID: back.Messages[0].ID, Guard: back.Controls[1].Guard, Body: "Now I say yes"})
	check(edited, false)
	deleted := apply(Action{Op: "delete", ID: edited.Messages[0].ID, Guard: edited.Controls[1].Guard})
	if deleted.AnswerSelection != nil || deleted.Messages[0].Answer != nil || !deleted.Messages[0].Deleted {
		t.Fatal("withdrawal left typed evidence on a visible slot")
	}
}

func TestRemoteAnswerEvidenceBeforeFiltering(t *testing.T) {
	_, _, initial := answeredReview(t)
	marshal := func(v View) string {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	wire := marshal(initial)
	var response atomic.Value
	response.Store(wire)
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if !reflect.DeepEqual(r.Header.Values("Doct-Questions"), []string{"1"}) || !reflect.DeepEqual(r.Header.Values("Doct-Work"), []string{"1"}) || r.Header.Get("Doct-View") != "source" {
			t.Error("missing or duplicated negotiation header")
		}
		io.WriteString(w, response.Load().(string))
	})
	workspace, err := ConnectWorkspace(url)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := workspace.Bind(initial.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	for _, read := range []func() (View, error){func() (View, error) { return Read(t.Context(), url) }, func() (View, error) { return doc.Read(t.Context()) }} {
		got, err := read()
		if err != nil || marshal(got) != wire || len(Work(got)) != 2 {
			t.Fatalf("valid checked snapshot with locally derived work: %v", err)
		}
	}
	reject := func(t *testing.T, data string) {
		t.Helper()
		response.Store(data)
		got, err := ReadThreads(t.Context(), url, ThreadFilter{SourceOnly: true})
		if err == nil || got.Markdown != "" || got.Questions != nil || strings.Contains(err.Error(), "Reviewed") {
			t.Fatalf("disclosed mismatched evidence: %v", err)
		}
		if got, err := doc.Read(t.Context()); err == nil || got.Threads != nil {
			t.Fatal("workspace accepted mismatched evidence")
		}
	}
	for name, mutate := range map[string]func(*View){
		"missing extension":   func(v *View) { v.QuestionScan, v.Questions = "", nil },
		"incomplete list":     func(v *View) { v.Questions = v.Questions[:1] },
		"unknown status":      func(v *View) { v.QuestionScan = "partial" },
		"substituted label":   func(v *View) { v.Questions[1].Options[0].Label = "changed" },
		"lost recommendation": func(v *View) { v.Questions[1].Recommend = nil },
		"missing selection":   func(v *View) { v.Threads[0].AnswerSelection = nil },
		"missing choice":      func(v *View) { v.Threads[0].Messages[0].Answer = nil },
		"changed start": func(v *View) {
			v.Threads[0].AnswerSelection.Start++
			v.Threads[0].AnswerSelection.End++
			v.Threads[0].AnswerSelection.Stale = true
		},
		"contradictory stale": func(v *View) { v.Threads[0].AnswerSelection.Stale = true },
		"missing instance":    func(v *View) { v.Instance = "" },
		"changed source":      func(v *View) { v.Markdown += "added" },
		"forged placement":    func(v *View) { *v.Threads[1].Location.Start++ },
		"substituted value":   func(v *View) { v.Threads[1].Messages[0].Answer.Value.Data = []string{"absent"} },
		"reply carrying choice": func(v *View) {
			th := &v.Threads[0]
			m := th.Messages[0]
			m.ID = "reply"
			th.Messages = append(th.Messages, m)
			th.Controls = append(th.Controls, review.Control{ID: m.ID, Guard: "ok"})
		},
		"removed":            func(v *View) { v.Threads[0].Messages[0].Deleted = true; v.Threads[0].Messages[0].Body = "" },
		"duplicate identity": func(v *View) { v.Threads = append(v.Threads, v.Threads[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			var v View
			if err := json.Unmarshal([]byte(wire), &v); err != nil {
				t.Fatal(err)
			}
			mutate(&v)
			reject(t, marshal(v))
		})
	}
	for _, edit := range [][2]string{
		{`"start":0,`, ``}, {`,"stale":false`, ``}, {`"value":false`, `"value":false,"value":true`},
		{`"questions":`, `"questions":null,"questions":`}, {`"question_scan":`, `"Question_scan":`},
	} {
		reject(t, strings.Replace(wire, edit[0], edit[1], 1))
	}
}

func TestRemoteReplyRetainsAnswerEvidence(t *testing.T) {
	_, path, v := answeredReview(t)
	a := Action{Op: "reply", ID: v.Threads[0].ID, Author: "Lee", Body: "Why not?", Revision: v.Revision, Instance: v.Instance}
	result, err := LocalApply(path, a)
	if err != nil {
		t.Fatal(err)
	}
	result.Instance = a.Instance
	wire, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var response atomic.Value
	response.Store(wire)
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/threads" {
			t.Error("unexpected precondition refresh")
		}
		w.Write(response.Load().([]byte))
	})
	got, err := Apply(t.Context(), url, a)
	if err != nil || got.Thread.AnswerSelection == nil || got.Thread.AnswerSelection.Stale ||
		got.Thread.Messages[0].Answer.Value.Data != false || got.Thread.Messages[1].Answer != nil {
		t.Fatalf("lost existing answer on ordinary reply: %v", err)
	}
	for _, mutate := range []func(*Result){
		func(r *Result) { r.Instance = "other" },
		func(r *Result) { r.Thread.AnswerSelection = nil },
		func(r *Result) { r.Thread.AnswerSelection.End-- },
		func(r *Result) { r.Thread.AnswerSelection.Revision = "not-a-digest" },
		func(r *Result) { r.Thread.Messages[0].Agent = true },
		func(r *Result) { r.Thread.Messages[0].Answer.QuestionID = "other" },
		func(r *Result) { r.Thread.Messages[0].Answer = nil; r.Thread.AnswerSelection = nil },
	} {
		var forged Result
		if err := json.Unmarshal(wire, &forged); err != nil {
			t.Fatal(err)
		}
		mutate(&forged)
		changed, err := json.Marshal(forged)
		if err != nil {
			t.Fatal(err)
		}
		response.Store(changed)
		if got, err := Apply(t.Context(), url, a); err == nil || got.Thread != nil {
			t.Fatal("accepted a substituted answer receipt")
		}
	}
}

func TestAnswerPreflightAndFrozenRetry(t *testing.T) {
	v := View{Path: "notes.md", Markdown: questionSource, Instance: "live", DocumentID: "doc", Threads: []Thread{}}
	setSource := func(source string) {
		v.Markdown = source
		v.Revision = (document.Snapshot{Markdown: []byte(source)}).Revision()
		inventory := question.Scan(v.Path, []byte(source))
		v.QuestionScan, v.Questions = inventory.QuestionScan, inventory.Questions
	}
	setSource(questionSource)
	req := answerBatch(t, v)
	req.Instance = v.Instance
	v.Presentation = &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada", Cursor: 2}
	v.QuestionScan, v.Questions = "", nil
	legacy := submissionServerFor(t, v, func(http.ResponseWriter, *http.Request) { t.Error("posted answer without negotiation") })
	if old, err := Read(t.Context(), legacy); err != nil || old.QuestionScan != "" || old.Questions != nil {
		t.Fatalf("ordinary legacy read: %v", err)
	}
	if _, err := SubmitReview(t.Context(), legacy, req, 2, false); !errors.Is(err, ErrStale) {
		t.Fatalf("legacy preflight: %v", err)
	}
	setSource(questionSource + "\n\n" + approvalFence)
	stale := req
	stale.Revision = v.Revision
	duplicate := submissionServerFor(t, v, func(http.ResponseWriter, *http.Request) { t.Error("posted duplicate question") })
	if _, err := SubmitReview(t.Context(), duplicate, stale, 2, false); !errors.Is(err, ErrStale) {
		t.Fatalf("ineligible question preflight: %v", err)
	}
	setSource(questionSource)
	var attempts atomic.Int32
	post := func(w http.ResponseWriter, r *http.Request) {
		var posted review.Submission
		if err := json.NewDecoder(r.Body).Decode(&posted); err != nil || !reflect.DeepEqual(posted, req) {
			t.Error("changed frozen request")
		}
		if attempts.Add(1) == 1 {
			return // Lost receipt.
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reviewReceipt(req))
	}
	url := submissionServerFor(t, v, post)
	if _, err := SubmitReview(t.Context(), url, req, 2, false); !errors.Is(err, ErrSubmissionUncertain) || attempts.Load() != 1 {
		t.Fatalf("lost receipt: %v", err)
	}
	setSource("Removed")
	v.Presentation = &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Ada", Cursor: 4, Finished: true}
	retry := submissionServerFor(t, v, post)
	if got, err := SubmitReview(t.Context(), retry, req, 2, true); err != nil || got.Cursor != 3 || attempts.Load() != 2 {
		t.Fatalf("frozen retry after finish: %v", err)
	}
}
