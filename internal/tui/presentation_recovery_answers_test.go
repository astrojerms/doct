//go:build darwin || linux

package tui

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

const recoveryQuestions = `Passage

~~~doct-question
version: 1
id: priorities
kind: rank
prompt: Rank the changes
option: speed Shorter delay
option: safety No loss
~~~

~~~doct-question
version: 1
id: approve
kind: approve
prompt: Accept?
~~~

~~~doct-question
version: 1
id: retries
kind: parameter
prompt: How many?
type: integer
min: 0
max: 10
~~~

~~~doct-question
version: 1
id: checked
kind: checklist
prompt: Checked?
option: counts Counts match
~~~`

func recoverySource(v session.View, text string) session.View {
	v.Markdown = text
	v.Revision = (document.Snapshot{Markdown: []byte(text)}).Revision()
	inv := question.Scan(v.Path, []byte(text))
	v.QuestionScan, v.Questions = inv.QuestionScan, inv.Questions
	return v
}

func recoveryAnswers(t *testing.T) (session.View, *model) {
	t.Helper()
	v := recoverySource(recoveryView(t), recoveryQuestions)
	m := recoveryClient(t, v)
	enterField(t, m, "rPrivate follow-up")
	deliver(t, m, runes("Pa"))
	composeKeys(t, m, tea.KeyTab)
	enterField(t, m, "Original reason")
	deliver(t, m, runes("na"))
	composeKeys(t, m, tea.KeyDown, tea.KeySpace, tea.KeyEnter)
	enterField(t, m, "na0")
	enterField(t, m, "na")
	enterField(t, m, "VNReview together")
	if !m.batch.preview || len(m.batch.comments) != 5 || m.batch.note != "Review together" {
		t.Fatal("could not queue a mixed review")
	}
	return v, m
}

func TestPresentationRecoveryAnswerRevision(t *testing.T) {
	v, m := recoveryAnswers(t)
	for range m.batch.comments {
		if m.batch.index == 1 {
			break
		}
		deliver(t, m, runes("n"))
	}
	deliver(t, m, runes("e-"))
	composeKeys(t, m, tea.KeyTab, tea.KeyCtrlU)
	deliver(t, m, runes("Unfinished reason"))
	composeKeys(t, m, tea.KeyCtrlJ)
	deliver(t, m, runes("Café"))
	composeKeys(t, m, tea.KeyLeft)
	code := protectDraft(t, m)
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	e := m.batch.answer
	if e == nil || !e.Revise || e.Stale || !e.Explain || !slices.Equal(e.Picks, []string{"safety", "speed"}) ||
		e.Body != "Unfinished reason\nCafé" || e.BodyTail != len("é") || !strings.Contains(m.View(), "Unfinished reason") {
		t.Fatal("lost ranking, explanation, focus or caret during recovery")
	}
	deliver(t, m, runes("!"))
	if e.Body != "Unfinished reason\nCaf!é" {
		t.Fatal("continued at the wrong caret")
	}
	composeKeys(t, m, tea.KeyEsc)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	b := m.batch
	if !b.preview || b.answer != nil || b.index != 1 || len(b.comments) != 5 || b.comments[0].Guard != threadGuard(&v.Threads[0]) ||
		b.comments[1].Body != "Original reason" || b.note != "Review together" || strings.Contains(m.View(), "Unfinished reason") {
		t.Fatal("cancel did not restore the mixed preview at its original position")
	}
	for i, value := range []any{[]string{"speed", "safety"}, false, 0, []string{}} {
		c, q := b.comments[i+1], v.Questions[i]
		if c.Answer == nil || !reflect.DeepEqual(c.Answer.Value.Data, value) || c.Answer.Digest != q.Digest || c.Quote != q.Quote || c.Start != q.Start || i > 0 && c.Body != "" {
			t.Fatalf("lost original evidence or typed intent for %s", q.ID)
		}
	}
}

func TestPresentationRecoveryReselectsOnlyTheEdit(t *testing.T) {
	v, m := recoveryAnswers(t)
	deliver(t, m, runes("ne-"))
	code := protectDraft(t, m)
	changed := recoverySource(v, "Introduction\n\n"+v.Markdown)
	m = recoveryClient(t, changed)
	unlockDraft(t, m, code)
	if e := m.batch.answer; e == nil || !e.Stale || !m.batch.comments[1].Stale {
		t.Fatal("intervening save did not stale both versions of the answer")
	}
	composeKeys(t, m, tea.KeyCtrlR)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	m = recoveryClient(t, changed)
	unlockDraft(t, m, code)
	b := m.batch
	if e := b.answer; e == nil || e.Stale || e.Start != changed.Questions[0].Start || e.Revision != changed.Revision ||
		!b.comments[1].Stale || b.comments[1].Start != v.Questions[0].Start || b.comments[1].Revision != v.Revision {
		t.Fatal("reselecting an edit lost the previous queued evidence")
	}
	composeKeys(t, m, tea.KeyEnter)
	if b.answer != nil || len(b.comments) != 5 || b.comments[1].Stale || !b.comments[2].Stale || !b.noteStale ||
		!reflect.DeepEqual(b.comments[1].Answer.Value.Data, []string{"safety", "speed"}) {
		t.Fatal("accepting the recovered edit lost the revision or renewed another item")
	}
}

func TestPresentationRecoveryUnfinishedAnswer(t *testing.T) {
	v := recoverySource(recoveryView(t), recoveryQuestions)
	m := recoveryClient(t, v)
	deliver(t, m, runes("Pnna-0"))
	composeKeys(t, m, tea.KeyEnter, tea.KeyTab)
	deliver(t, m, runes(" "))
	code := protectDraft(t, m)
	changed := recoverySource(v, strings.Replace(v.Markdown, "max: 10", "max: 5", 1))
	m = recoveryClient(t, changed)
	unlockDraft(t, m, code)
	if e := m.batch.answer; e == nil || !e.Stale || e.Text != "-0" || e.Body != " " || e.Revision != v.Revision ||
		e.Quote != v.Questions[2].Quote || !strings.Contains(m.View(), "STALE") || len(m.batch.comments) != 0 {
		t.Fatal("changed question lost or silently accepted invalid input")
	}
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if m.batch.answer == nil || !m.batch.answer.Stale {
		t.Fatal("source reversion silently renewed unfinished work")
	}
	composeKeys(t, m, tea.KeyCtrlU, tea.KeyTab, tea.KeyCtrlU)
	deliver(t, m, runes("0"))
	if !m.batch.answer.Stale {
		t.Fatal("editing the value silently renewed the target")
	}
}

func TestPresentationRecoveryAnswerBindingAndConflict(t *testing.T) {
	v, owner := recoveryAnswers(t)
	code := protectDraft(t, owner)
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := filepath.WalkDir(config, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, secret := range []string{code, "Private follow-up", "Original reason", "Review together", "priorities", "Shorter delay"} {
			if strings.Contains(path, secret) || bytes.Contains(data, []byte(secret)) {
				t.Fatal("saved readable private input or recovery code")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{"code", "reviewer", "document", "presentation"} {
		bad, key := v, code
		switch wrong {
		case "code":
			key = strings.Repeat("A", 43)
		case "document":
			bad.DocumentID = rand.Text()
		case "presentation":
			p := *v.Presentation
			p.ReviewID = rand.Text()
			bad.Presentation = &p
		}
		other := recoveryClient(t, bad)
		if wrong == "reviewer" {
			other.author = "jo"
		}
		unlockDraft(t, other, key)
		if !strings.Contains(other.View(), "Cannot unlock") || other.unsent() || strings.Contains(other.View(), "Original reason") {
			t.Fatalf("wrong %s exposed private answers", wrong)
		}
	}
	other := recoveryClient(t, v)
	unlockDraft(t, other, code)
	enterField(t, owner, "N updated")
	flushProposal(t, other)
	if _, cmd := other.Update(runes("s")); cmd != nil || other.batch.pending != nil || !strings.Contains(other.View(), "conflict") {
		t.Fatal("obsolete answer checkpoint allowed transmission")
	}
	dir := filepath.Join(config, "doct", "recovery")
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	enterField(t, owner, "N unsaved")
	flushProposal(t, owner)
	if _, cmd := owner.Update(runes("s")); cmd != nil || owner.batch.pending != nil || !strings.Contains(owner.View(), "Not sent") {
		t.Fatal("failed checkpoint allowed transmission")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	fresh := recoveryClient(t, v)
	unlockDraft(t, fresh, code)
	if fresh.batch.note != "Review together updated" || len(fresh.batch.comments) != 5 || fresh.batch.pending != nil {
		t.Fatal("competing or failed save replaced the last complete draft")
	}
}

func TestPresentationRecoveryAnswerAttempt(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, outcome := range []string{"receipt", "rejection"} {
		t.Run(outcome, func(t *testing.T) {
			v, m := recoveryAnswers(t)
			code := protectDraft(t, m)
			flushProposal(t, m)
			if _, cmd := m.Update(runes("s")); cmd == nil || m.batch.pending == nil {
				t.Fatal("could not checkpoint the reviewed attempt")
			}
			original := *m.batch.pending // Stop before the first transport command runs.
			resumed := recoverySource(v, "Changed plan")
			p := *v.Presentation
			p.Cursor, p.Finished = 7, true
			resumed.Presentation, resumed.Instance, resumed.Threads = &p, rand.Text(), []session.Thread{}
			original.request.Instance = resumed.Instance
			wire, err := json.Marshal(original.request)
			if err != nil || bytes.Contains(wire, []byte(`"body":""`)) {
				t.Fatal("absent explanations were not omitted")
			}
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					json.NewEncoder(w).Encode(resumed)
					return
				}
				data, err := io.ReadAll(r.Body)
				if err != nil || !bytes.Equal(data, wire) {
					t.Error("retry substituted the original intent")
				}
				if posts.Add(1) == 1 {
					w.WriteHeader(http.StatusBadRequest)
					io.WriteString(w, `{"error":"unchecked"}`)
				} else if outcome == "rejection" {
					w.WriteHeader(http.StatusConflict)
					io.WriteString(w, `{"error":"changed","code":"submission_rejected"}`)
				} else {
					json.NewEncoder(w).Encode(review.Receipt{ReviewID: p.ReviewID, DocumentID: resumed.DocumentID, Instance: resumed.Instance,
						Revision: v.Revision, SubmissionID: original.request.SubmissionID, Cursor: 4, ThreadIDs: []string{"a", "b", "c", "d"}, ReplyIDs: []string{"reply"}})
				}
			}))
			defer server.Close()
			m = recoveryClient(t, resumed)
			unlockDraft(t, m, code)
			if m.unsent() || strings.Contains(flushProposal(t, m), "Original reason") || m.batch.prompt != "rebind" {
				t.Fatal("disclosed pending answers before trusting the new listener")
			}
			deliver(t, m, runes("y"))
			for i := range 2 {
				// The new binding must itself survive interruption before retry.
				m = recoveryClient(t, resumed)
				unlockDraft(t, m, code)
				m.target = server.URL
				deliver(t, m, runes("e"))
				if !reflect.DeepEqual(m.batch.pending, &original) || m.batch.answer != nil || m.draft != nil || posts.Load() != int32(i) {
					t.Fatal("reopened, resent or changed a frozen operation")
				}
				flushProposal(t, m)
				_, retry := m.Update(runes("s"))
				if retry == nil {
					t.Fatal("could not retry after source change and finish")
				}
				m.Update(retry())
				if posts.Load() != int32(i+1) || i == 0 && m.batch.pending == nil {
					t.Fatal("unchecked refusal thawed the attempt or triggered an automatic retry")
				}
			}
			if outcome == "receipt" {
				_, _, err := preferences.UnlockReview(p.ReviewID, resumed.DocumentID, m.author, code)
				if m.unsent() || m.view.Presentation.Cursor != 7 || !errors.Is(err, preferences.ErrUnlock) {
					t.Fatal("matching receipt failed to retire the saved operation")
				}
			} else {
				m = recoveryClient(t, resumed)
				unlockDraft(t, m, code)
				if m.batch.pending != nil || len(m.batch.comments) != 5 || !m.batch.comments[1].Stale || m.batch.comments[1].Body != "Original reason" {
					t.Fatal("checked rejection did not preserve the stale preview for repair")
				}
			}
		})
	}
}

func TestPresentationRecoveryAnswerValidation(t *testing.T) {
	v, m := recoveryAnswers(t)
	q := v.Questions[0]
	s := savedReview{Version: 1, Instance: v.Instance, Items: m.batch.comments, Index: 1,
		Answer: &savedAnswerEdit{Revision: v.Revision, Start: q.Start, Quote: q.Quote, Revise: true,
			Picks: []string{"safety", "speed"}, Body: "é", BodyTail: 2}}
	encode := func() string {
		t.Helper()
		data, err := json.Marshal(s)
		if err != nil || !m.decodeSavedReview(data, new(savedReview)) {
			t.Fatal("failed to decode valid checkpoint")
		}
		return string(data)
	}
	reject := func(data, from, to string) {
		t.Helper()
		bad := strings.Replace(data, from, to, 1)
		if bad == data || m.decodeSavedReview([]byte(bad), new(savedReview)) {
			t.Errorf("checkpoint did not reject change %s to %s", from, to)
		}
	}
	data := encode()
	reject(data, `"revise":true`, `"revise":false`)
	reject(data, `"index":1`, `"index":2`)
	reject(data, `"body_tail":2`, `"body_tail":1`)
	reject(data, `"cursor":0`, `"cursor":2`)
	reject(data, `"picks":["safety","speed"]`, `"picks":["safety","safety"]`)
	reject(data, `"picks":["safety","speed"]`, `"picks":["safety"]`)
	reject(data, `"picks":["safety","speed"]`, `"picks":["safety","missing"]`)
	reject(data, `"explain":false,`, "")
	reject(data, `"text":""`, `"text":"ignored"`)
	reject(data, `"value":false`, `"value":"false"`)
	reject(data, `"value":0`, `"value":-0`)
	reject(data, `"value":[]`, `"value":null`)
	reject(data, `"value":[]`, `"value":["missing"]`)
	reject(data, `"value":[]`, `"value":[],"value":[]`)
	reject(data, q.Digest, v.Questions[1].Digest)
	reject(data, `"answer":`, `"thread":"","answer":`)
	reject(data, `"answer":`, `"target":{},"answer":`)
	reject(data, `"body":"Original reason"`, `"body":" "`)
	s.Answer = nil
	s.Items = append(s.Items, s.Items[1])
	duplicate, err := json.Marshal(s)
	if err != nil || m.decodeSavedReview(duplicate, new(savedReview)) {
		t.Fatal("accepted two queued answers to one question")
	}
	s.Items = m.batch.comments
	s.Pending = &review.Submission{ReviewID: v.Presentation.ReviewID, DocumentID: v.DocumentID, Author: m.author,
		Instance: v.Instance, Revision: v.Revision, SubmissionID: rand.Text()}
	(&privateReview{comments: s.Items}).fillRequest(s.Pending)
	data = encode()
	prefix, pending, ok := strings.Cut(data, `"pending":`)
	if !ok {
		t.Fatal("missing pending operation")
	}
	rejectPending := func(from, to string) {
		t.Helper()
		changed := strings.Replace(pending, from, to, 1)
		if changed == pending || m.decodeSavedReview([]byte(prefix+`"pending":`+changed), new(savedReview)) {
			t.Errorf("accepted invalid pending change %s to %s", from, to)
		}
	}
	rejectPending(`"value":false`, `"value":true`)
	rejectPending(`"value":0`, `"value":1`)
	rejectPending(`"value":[]`, `"value":["counts"]`)
	rejectPending(`"value":["speed","safety"]`, `"value":["safety","speed"]`)
	rejectPending(`"question_id":"approve"`, `"question_id":"retries"`)
	rejectPending(`"answer":{"question_id":"approve"`, `"body":"","answer":{"question_id":"approve"`)
	rejectPending(`"index":0,`, "")
	rejectPending(`"floor":0`, `"floor":-1`)
	rejectPending(v.Instance, rand.Text())
}

func TestPresentationRecoveryBeforeAnswers(t *testing.T) {
	v := recoverySource(recoveryView(t), recoveryQuestions)
	m := recoveryClient(t, v)
	store, code, err := preferences.ProtectReview(v.Presentation.ReviewID, v.DocumentID, m.author)
	if err != nil {
		t.Fatal(err)
	}
	// Pre-question editors always serialized body, including the empty string.
	quote, err := json.Marshal(v.Questions[0].Quote)
	if err != nil {
		t.Fatal(err)
	}
	legacy := fmt.Sprintf(`{"version":1,"instance":%q,"index":0,"note_stale":false,"floor":0,"editor":{"kind":"private","item":{"start":%d,"quote":%s,"revision":%q,"body":"","stale":false},"tail":0}}`, v.Instance, v.Questions[0].Start, quote, v.Revision)
	if err := store.Save([]byte(legacy)); err != nil {
		t.Fatal(err)
	}
	unlockDraft(t, m, code)
	if !m.privateEditor() || m.draft.Body != "" || m.batch.answer != nil || m.draft.Quote != v.Questions[0].Quote {
		t.Fatal("legacy empty editor was lost or converted to a structured answer")
	}
	deliver(t, m, runes("temporary"))
	composeKeys(t, m, tea.KeyCtrlU)
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if !m.privateEditor() || m.draft.Body != "" {
		t.Fatal("cleared editor was lost during the next save")
	}
	enterField(t, m, "ordinary comment")
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	if _, cmd := m.Update(runes("s")); cmd == nil || m.batch.pending == nil {
		t.Fatal("legacy comment could not be submitted")
	}
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if p := m.batch.pending; p == nil || len(p.request.Comments) != 1 || p.request.Comments[0].Answer != nil || p.request.Comments[0].Body != "ordinary comment" {
		t.Fatal("ordinary pending request became an answer")
	}
}
