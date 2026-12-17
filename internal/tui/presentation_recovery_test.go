//go:build darwin || linux

package tui

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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
	if m.privateEditor() {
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
