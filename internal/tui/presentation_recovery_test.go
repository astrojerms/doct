//go:build darwin || linux

package tui

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func recoveryView(t *testing.T) session.View {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	v := discussion(t, "Question").view
	v.Instance = rand.Text()
	v.Presentation = &session.Presentation{ReviewID: rand.Text(), Title: "Plan", Author: "Ada", Cursor: 3}
	return v
}

func recoveryClient(t *testing.T, v session.View) *model {
	t.Helper()
	m := newModel(t.Context(), "http://127.0.0.1:7331", "Jo")
	m.persist, m.streaming = true, true
	deliver(t, m, snapshotMsg{view: v})
	return m
}

func protectDraft(t *testing.T, m *model) string {
	t.Helper()
	if m.privateEditor() || m.batch.answer != nil {
		deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlK})
	} else {
		deliver(t, m, runes("K"))
	}
	code := m.batch.dialog.code
	if code == "" || !strings.Contains(flushProposal(t, m), code) {
		t.Fatal("no private code shown")
	}
	deliver(t, m, runes("y"))
	if !strings.Contains(m.View(), "Saved locally") || strings.Contains(m.View(), code) {
		t.Fatal("recovery not confirmed privately")
	}
	return code
}

// Supply the transport's fresh snapshot after Enter without starting a
// listener. An unlock may never run an action or send a submission.
func unlockDraft(t *testing.T, m *model, code string) {
	t.Helper()
	deliver(t, m, runes("Vu"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(code), Paste: true})
	if strings.Contains(m.View(), code) {
		t.Fatal("echoed recovery code")
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !m.loading || m.task != "" {
		t.Fatal("did not recheck binding before uncovering work")
	}
	deliver(t, m, snapshotMsg{view: m.view})
	if m.task != "" {
		t.Fatal("unlock started a mutation")
	}
}

func TestNarrowRecoveryNeedsDisplayedCode(t *testing.T) {
	m := recoveryClient(t, recoveryView(t))
	m.resize(23, 8)
	deliver(t, m, runes("rDraft"))
	composeKeys(t, m, tea.KeyCtrlK)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if m.batch.prompt != "protect" || m.batch.recovery.store != nil {
		t.Fatal("enrolled before the recovery code was visible")
	}
	for range 5 {
		deliver(t, m, runes(" "))
		if strings.Contains(flushProposal(t, m), "y confirm") {
			break
		}
	}
	deliver(t, m, runes("y"))
	if m.batch.recovery.store == nil || m.batch.recovery.problem != "" || m.draft.Body != "Draft" {
		t.Fatal("could not protect an active reply in a compact terminal")
	}
}

func TestPresentationPrivateReplyRecovery(t *testing.T) {
	v := recoveryView(t)
	m := recoveryClient(t, v)
	deliver(t, m, runes("rUnqueued reply"))
	m.loadDrafts(nil)
	if m.draft.store != nil || len(m.saved) != 0 || !strings.Contains(m.View(), "Enter queue") {
		t.Fatal("presentation reply reached ordinary checkpoints")
	}
	code := protectDraft(t, m)
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if !m.privateEditor() || m.draft.Body != "Unqueued reply" || m.draft.ID != v.Threads[0].ID || m.draft.Guard != threadGuard(&v.Threads[0]) || m.draft.store != nil {
		t.Fatal("lost exact private composition")
	}
	composeKeys(t, m, tea.KeyEnter)
	enterField(t, m, "rSecond")
	enterField(t, m, "VNCheck both")
	deliver(t, m, runes("ne unfinished"))
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if !m.privateEditor() || m.draft.Body != "Second unfinished" || m.batch.index != 1 || m.batch.note != "Check both" {
		t.Fatal("lost unfinished edit or cover note")
	}
	composeKeys(t, m, tea.KeyEsc)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if m.batch.comments[1].Body != "Second" || strings.Contains(m.View(), "unfinished") {
		t.Fatal("cancel failed to recover original preview")
	}
	changed := v
	changed.Revision, changed.Markdown = "changed", v.Markdown+"!"
	m = recoveryClient(t, changed)
	unlockDraft(t, m, code)
	if !m.batch.noteStale || !m.batch.comments[0].Stale || !m.batch.comments[1].Stale {
		t.Fatal("restoring accepted a changed revision")
	}
	enterField(t, m, "N")
	if m.batch.noteStale || !m.batch.comments[0].Stale {
		t.Fatal("renewing a note changed the replies")
	}
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if !m.batch.noteStale || !m.batch.comments[0].Stale {
		t.Fatal("restoring erased prior staleness on a reverted source")
	}
	deliver(t, m, runes("D"))
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if m.unsent() || !strings.Contains(m.View(), "Draft discarded") {
		t.Fatal("discard did not remove the active draft")
	}
	m = recoveryClient(t, v)
	unlockDraft(t, m, code)
	if !strings.Contains(m.View(), "Cannot unlock") || m.unsent() {
		t.Fatal("discarded draft returned")
	}
}

func TestPresentationRecoveryConflictAndFailedStorage(t *testing.T) {
	v := recoveryView(t)
	owner := recoveryClient(t, v)
	enterField(t, owner, "VNOriginal note")
	code := protectDraft(t, owner)
	other := recoveryClient(t, v)
	unlockDraft(t, other, code)
	enterField(t, owner, "N updated")
	flushProposal(t, other)
	if _, cmd := other.Update(runes("s")); cmd != nil || other.batch.pending != nil || !strings.Contains(other.View(), "conflict") || other.batch.note != "Original note" {
		t.Fatal("sent from competing copy or lost private text")
	}
	deliver(t, other, runes("D"))
	flushProposal(t, other)
	deliver(t, other, runes("y"))
	if !strings.Contains(other.View(), "Could not discard") {
		t.Fatal("claimed discard of competing update")
	}
	fresh := recoveryClient(t, v)
	unlockDraft(t, fresh, code)
	if fresh.batch.note != "Original note updated" {
		t.Fatal("competing discard affected current saved generation")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "doct", "recovery"), 0755); err != nil {
		t.Fatal(err)
	}
	deliver(t, owner, runes("N more"))
	if !strings.Contains(owner.View(), "Unsaved") || !strings.Contains(owner.View(), "updated more") {
		t.Fatal("storage failure hidden from composer")
	}
	composeKeys(t, owner, tea.KeyEnter)
	flushProposal(t, owner)
	if _, cmd := owner.Update(runes("s")); cmd != nil || owner.batch.pending != nil || !strings.Contains(owner.View(), "Not sent") {
		t.Fatal("transmitted before saving intent")
	}
	deliver(t, owner, runes("q"))
	if !strings.Contains(flushProposal(t, owner), "unsaved changes") {
		t.Fatal("quit hid unsaved work")
	}
}

func TestPresentationProtectedPreflightConflict(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, mode := range []string{"send", "retry"} {
		t.Run(mode, func(t *testing.T) {
			v := recoveryView(t)
			v.Path, v.Threads = "plan.md", []session.Thread{}
			changed := v
			changed.Markdown += "!"
			changed.Revision = (document.Snapshot{Markdown: []byte(changed.Markdown)}).Revision()

			held, release := make(chan struct{}), make(chan struct{}, 1)
			var reads, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					if reads.Add(1) == 1 {
						close(held)
						<-release
						json.NewEncoder(w).Encode(v)
					} else {
						json.NewEncoder(w).Encode(changed)
					}
					return
				}
				posts.Add(1)
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"error":"revision changed","code":"submission_rejected"}`))
			}))
			defer server.Close()
			defer close(release)
			prepare := func(m *model) tea.Cmd {
				t.Helper()
				m.target = server.URL
				flushProposal(t, m)
				_, cmd := m.Update(runes("s"))
				if cmd == nil || m.batch.pending == nil {
					t.Fatalf("failed to prepare protected send:\n%s", m.View())
				}
				return cmd
			}

			m := recoveryClient(t, v)
			enterField(t, m, "VNPrivate question")
			code := protectDraft(t, m)
			if mode == "retry" {
				prepare(m) // Interrupt after saving intent but before transmission.
				m = recoveryClient(t, v)
				unlockDraft(t, m, code)
			}
			send := prepare(m)
			attempt := m.batch.pending
			result := make(chan tea.Msg, 1)
			go func() { result <- send() }()
			select {
			case <-held:
			case <-result:
				t.Fatal("send ended without preflight")
			}

			// A second terminal unlocks the latest generation, reconciles
			// against the changed source and deliberately discards the draft.
			other := recoveryClient(t, changed)
			unlockDraft(t, other, code)
			if !reflect.DeepEqual(other.batch.pending, attempt) {
				t.Fatal("competing terminal did not recover the exact operation")
			}
			retry := prepare(other)
			other.Update(retry())
			if posts.Load() != 1 || other.batch.pending != nil {
				t.Fatalf("competing terminal did not reconcile the checked rejection:\n%s", other.View())
			}
			deliver(t, other, runes("D"))
			flushProposal(t, other)
			deliver(t, other, runes("y"))
			if other.unsent() || !strings.Contains(other.View(), "Draft discarded") {
				t.Fatal("competing terminal could not discard rejected work")
			}

			// Release a valid original snapshot. No POST may leave the
			// obsolete terminal, even though that revision now matches.
			release <- struct{}{}
			m.Update(<-result)
			if posts.Load() != 1 || m.batch.pending != attempt || m.batch.note != "Private question" ||
				!strings.Contains(m.View(), "draft conflict") {
				t.Fatalf("obsolete draft sent, thawed or lost after preflight (%d POSTs):\n%s", posts.Load(), m.View())
			}
			if _, _, err := preferences.UnlockReview(v.Presentation.ReviewID, v.DocumentID, m.author, code); !errors.Is(err, preferences.ErrUnlock) {
				t.Fatal("delayed send recreated discarded recovery data")
			}
		})
	}
}

func TestPresentationProtectedDraftAndUnsavedReply(t *testing.T) {
	v := recoveryView(t)
	m := recoveryClient(t, v)
	enterField(t, m, "rPrivate follow-up")
	deliver(t, m, runes("V"))
	code := protectDraft(t, m)
	composeKeys(t, m, tea.KeyEsc)
	finished := *v.Presentation
	finished.Finished, finished.Cursor = true, finished.Cursor+1
	v.Presentation = &finished
	deliver(t, m, snapshotMsg{view: v})

	// An unsafe ordinary profile must not affect the private recovery store.
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	terminal := filepath.Join(dir, "doct", "terminal")
	if err := os.MkdirAll(terminal, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(terminal, 0755); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, runes("rImmediate answer"))
	if screen := m.View(); !strings.Contains(screen, "Memory only: reply") || !strings.Contains(screen, "Private draft: Saved locally") {
		t.Fatal(screen)
	}
	m.resize(26, 8)
	if !strings.Contains(m.View(), "Memory only: reply") {
		t.Fatal("compact banner hid the failed reply checkpoint")
	}
	composeKeys(t, m, tea.KeyCtrlC)
	if screen := flushProposal(t, m); !strings.Contains(screen, "Reply will be lost") || strings.Contains(screen, "keep saved draft") {
		t.Fatal(screen)
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("!"))
	if m.draft == nil || m.draft.Body != "Immediate answer!" {
		t.Fatal("canceling quit lost the immediate reply")
	}
	m.resize(80, 24)
	composeKeys(t, m, tea.KeyCtrlC)
	if screen := flushProposal(t, m); !strings.Contains(screen, "Reply will be lost") || !strings.Contains(screen, "Private draft: Saved locally") {
		t.Fatal(screen)
	}
	_, quit := m.Update(runes("y"))
	requireQuit(t, quit)

	if err := os.Chmod(terminal, 0700); err != nil {
		t.Fatal(err)
	}
	fresh := recoveryClient(t, v)
	unlockDraft(t, fresh, code)
	if len(fresh.saved) != 0 || fresh.draft != nil || len(fresh.batch.comments) != 1 || fresh.batch.comments[0].Body != "Private follow-up" {
		t.Fatal("reopening must recover only the protected queue")
	}
}

func TestPresentationOversizedProtectedIntent(t *testing.T) {
	for _, kind := range []string{"combined", "escaped"} {
		t.Run(kind, func(t *testing.T) {
			v := recoveryView(t)
			m := recoveryClient(t, v)
			enterField(t, m, "gv$cNew question")
			var body string
			switch kind {
			case "combined":
				body = strings.Repeat("a", 530000)
				enterField(t, m, "r"+body)
			case "escaped":
				// Size the mixed request with a same-length submission ID.
				// HTML escaping pushes it one byte over the JSON limit.
				enterField(t, m, "rFollow-up")
				req := review.Submission{ReviewID: v.Presentation.ReviewID, DocumentID: v.DocumentID,
					Instance: v.Instance, Revision: v.Revision, Author: m.author, SubmissionID: rand.Text()}
				m.batch.fillRequest(&req)
				req.Replies = append(req.Replies, review.DraftReply{Index: 2, ThreadID: m.current().ID, Guard: threadGuard(m.current())})
				data, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				n := 1<<20 - len(data)
				body = strings.Repeat("<", n/6) + strings.Repeat("x", n%6) + "!"
			}
			enterField(t, m, "r"+body)
			deliver(t, m, runes("V"))
			code := protectDraft(t, m)
			flushProposal(t, m)
			_, cmd := m.Update(runes("s"))
			if cmd != nil || m.batch.pending != nil || !strings.Contains(m.View(), "1 MiB") {
				t.Fatal("oversized request prepared for transmission or frozen")
			}

			// Interrupt before any transport result could thaw the draft.
			fresh := recoveryClient(t, v)
			unlockDraft(t, fresh, code)
			if fresh.batch.pending != nil || len(fresh.batch.comments) != 3 || fresh.batch.comments[2].Body != body {
				t.Fatal("did not recover the original editable preview")
			}
			deliver(t, fresh, runes("pe"))
			composeKeys(t, fresh, tea.KeyBackspace, tea.KeyEnter)
			if fresh.batch.comments[2].Body != body[:len(body)-1] {
				t.Fatal("could not edit recovered oversized reply")
			}
			if kind == "escaped" {
				flushProposal(t, fresh)
				_, cmd := fresh.Update(runes("s"))
				if cmd == nil || fresh.batch.pending == nil {
					t.Fatal("rejected a request exactly at the encoded limit")
				}
				data, err := json.Marshal(fresh.batch.pending.request)
				if err != nil || len(data) != 1<<20 {
					t.Fatalf("expected exactly 1 MiB of JSON, got %d bytes: %v", len(data), err)
				}
			}
		})
	}
}

func TestPresentationInterruptedProtectedIntent(t *testing.T) {
	for _, kind := range []string{"send", "finish"} {
		t.Run(kind, func(t *testing.T) {
			v := recoveryView(t)
			m := recoveryClient(t, v)
			if kind == "send" {
				enterField(t, m, "rFollow up")
			}
			deliver(t, m, runes("V"))
			code := protectDraft(t, m)
			key := "s"
			if kind == "finish" {
				deliver(t, m, runes("f"))
				key = "y"
			}
			flushProposal(t, m)
			_, cmd := m.Update(runes(key))
			if cmd == nil || m.batch.pending == nil {
				t.Fatal("failed to prepare operation")
			}
			// Stop before running the command. The checkpoint must already
			// say uncertain, even though the POST may not have left the client.
			original := *m.batch.pending
			changed := v
			p := *changed.Presentation
			p.Finished, p.Cursor = true, 7
			changed.Presentation, changed.Instance, changed.Revision = &p, rand.Text(), "next"
			fresh := recoveryClient(t, changed)
			unlockDraft(t, fresh, code)
			if fresh.batch.pending != nil || strings.Contains(fresh.View(), "Follow up") || !strings.Contains(flushProposal(t, fresh), "Confirm new listener?") {
				t.Fatal("automatic rebind or private disclosure")
			}
			deliver(t, fresh, runes("y"))
			original.request.Instance = changed.Instance
			if !reflect.DeepEqual(fresh.batch.pending, &original) || !strings.Contains(fresh.View(), "Unconfirmed") {
				t.Fatal("lost original frozen intent or floor")
			}
			deliver(t, fresh, runes("D"))
			if fresh.batch.prompt != "" || fresh.batch.pending == nil {
				t.Fatal("offered to discard uncertain work")
			}
			flushProposal(t, fresh)
			_, cmd = fresh.Update(runes("s"))
			if cmd == nil || !reflect.DeepEqual(fresh.batch.pending, &original) {
				t.Fatal("retry changed saved intent")
			}
			attempt := fresh.batch.pending
			fresh.Update(deliveryMsg{attempt: m.batch.pending, receipt: review.Receipt{Cursor: 4}})
			if fresh.batch.pending != attempt {
				t.Fatal("old listener cleared retry")
			}
			r := review.Receipt{ReviewID: p.ReviewID, DocumentID: v.DocumentID, Instance: changed.Instance, Revision: v.Revision, SubmissionID: original.request.SubmissionID, Cursor: 4, ThreadIDs: []string{}, Finish: kind == "finish"}
			if kind == "send" {
				r.ReplyIDs = []string{"message"}
			}
			fresh.Update(deliveryMsg{attempt: attempt, receipt: r})
			if fresh.unsent() || fresh.batch.recovery.store != nil || fresh.view.Presentation.Cursor != 7 {
				t.Fatal("matching confirmation did not retire only that operation")
			}
			if _, _, err := preferences.UnlockReview(p.ReviewID, v.DocumentID, m.author, code); !errors.Is(err, preferences.ErrUnlock) {
				t.Fatal("confirmed generation was recoverable")
			}
		})
	}
}
