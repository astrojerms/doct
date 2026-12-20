package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func privateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	return home
}

func profileModel(t *testing.T, target, author string) *model {
	t.Helper()
	m := newModel(t.Context(), target, author)
	m.persist = true
	deliver(t, m, connectionMsg{true})
	return m
}

func TestDraftQuitChecksLatestCheckpoint(t *testing.T) {
	for _, scenario := range []string{"saved", "replaced", "removed", "stale"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			ctrlC, esc := tea.KeyMsg{Type: tea.KeyCtrlC}, tea.KeyMsg{Type: tea.KeyEsc}
			target := localModel(t, "go *go*").target
			open := func() *model { return profileModel(t, target, "Ada") }
			m := open()
			deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
			deliver(t, m, runes("$vhcSecond go"))
			deliver(t, m, tea.KeyMsg{Type: tea.KeyLeft})
			switch scenario {
			case "replaced", "removed":
				peer := open()
				deliver(t, peer, runes("B"))
				if scenario == "replaced" {
					deliver(t, peer, runes("r"))
					deliver(t, peer, runes(" elsewhere"))
				} else {
					deliver(t, peer, runes("d"))
				}
			case "stale":
				if err := os.WriteFile(target, []byte("go *go* and more"), 0600); err != nil {
					t.Fatal(err)
				}
				deliver(t, m, connectionMsg{true})
			}
			before := m.View()
			_, cmd := m.Update(ctrlC)
			if cmd == nil || strings.Contains(m.View(), draftQuitWarning) {
				t.Fatal("expected a fresh checkpoint check without a discard warning")
			}
			_, cmd = m.Update(cmd())
			if scenario == "saved" {
				requireQuit(t, cmd)
				fresh := open()
				deliver(t, fresh, runes("B"))
				deliver(t, fresh, runes("r"))
				if d := fresh.draft; d == nil || d.Body != "Second go" || d.Start == nil || *d.Start != 4 {
					t.Fatalf("did not recover exact comment: %+v", d)
				}
				return
			}
			if v := m.View(); cmd != nil || !strings.Contains(v, "Unsaved draft text will be lost.") ||
				!strings.Contains(v, "to discard") || !strings.Contains(v, "Cancel") {
				t.Fatalf("want a discard warning without quitting (command=%t):\n%s", cmd != nil, v)
			}
			deliver(t, m, esc)
			if v := m.View(); v != before {
				t.Fatalf("cancel did not restore the same view:\n%s\nwant:\n%s", v, before)
			}
			d := m.draft
			if d == nil || d.Body != "Second go" || d.Start == nil || *d.Start != 4 || d.caret() != len("Second g") {
				t.Fatalf("cancel changed draft text, target or caret: %+v", d)
			}
			deliver(t, m, ctrlC)
			requireQuit(t, answerDraftQuit(t, m))
			if scenario == "replaced" {
				fresh := open()
				deliver(t, fresh, runes("B"))
				deliver(t, fresh, runes("r"))
				if d := fresh.draft; d == nil || d.Body != "Second go elsewhere" {
					t.Fatalf("quit changed the other terminal's checkpoint: %+v", d)
				}
			}
		})
	}
}

func TestDraftQuitFreshReplySnapshot(t *testing.T) {
	for _, scenario := range []string{"no invalidation", "older read in flight", "cancel and retry"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			m := profileModel(t, discussion(t, "Opening").target, "Ada")
			deliver(t, m, runes("rUnsent answer"))
			ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			var old tea.Msg
			if scenario == "older read in flight" {
				_, read := m.Update(connectionMsg{true})
				old = read() // Contains an open thread, but is not yet installed.
			} else if scenario == "cancel and retry" {
				_, read := m.Update(ctrlC)
				old = read()
				deliver(t, m, esc)
				if v := m.View(); !strings.Contains(v, "Unsent answer") {
					t.Fatalf("Escape did not restore the editor:\n%s", v)
				}
			}
			if _, err := session.LocalApply(m.target, session.Action{Op: "resolve", ID: m.current().ID}); err != nil {
				t.Fatal(err)
			}

			// The watcher has not observed the peer write.
			_, read := m.Update(ctrlC)
			if !strings.Contains(m.View(), "Checking saved draft") || (read == nil) != (old != nil) {
				t.Fatal("expected an authoritative quit check")
			}
			if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
				t.Fatal("Enter submitted a reply during the quit check")
			}
			if old != nil {
				_, read = m.Update(old)
			}
			if read == nil {
				t.Fatal("no fresh read after the quit request")
			}
			_, quit := m.Update(read())
			if v := m.View(); quit != nil || !strings.Contains(v, draftQuitWarning) {
				t.Fatalf("quit trusted the open thread from an older snapshot:\n%s", v)
			}
			deliver(t, m, esc)
			if v := m.View(); !strings.Contains(v, "Unsent answer") {
				t.Fatalf("cancel did not retain the reply after resolution:\n%s", v)
			}
			_, read = m.Update(ctrlC)
			if read == nil {
				t.Fatal("expected a new check on the stale reply")
			}
			_, quit = m.Update(read())
			if v := m.View(); quit != nil || !strings.Contains(v, draftQuitWarning) {
				t.Fatalf("still-resolved reply did not warn:\n%s", v)
			}
		})
	}
}

func TestDraftQuitReopenedReplyChecksSavedVersion(t *testing.T) {
	for _, scenario := range []string{"observed reopen", "unobserved reopen", "replaced checkpoint"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			target := discussion(t, "Opening").target
			m := profileModel(t, target, "Ada")
			deliver(t, m, runes("rOriginal reply"))
			id := m.current().ID
			apply := func(op string) {
				t.Helper()
				if _, err := session.LocalApply(target, session.Action{Op: op, ID: id}); err != nil {
					t.Fatal(err)
				}
			}
			apply("resolve")
			deliver(t, m, connectionMsg{true})
			apply("reopen")
			if scenario != "unobserved reopen" {
				deliver(t, m, connectionMsg{true})
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil {
				t.Fatal("reopening allowed the stale editor to post")
			}
			if scenario == "replaced checkpoint" {
				peer := profileModel(t, target, "Ada")
				deliver(t, peer, runes("B"))
				deliver(t, peer, runes("r"))
				deliver(t, peer, runes(" elsewhere"))
			}

			_, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if read == nil {
				t.Fatal("expected a fresh target check for the saved reply")
			}
			_, quit := m.Update(read())
			if scenario == "replaced checkpoint" {
				if quit != nil || m.ctx.Err() != nil {
					t.Fatal("quit after another terminal replaced the checkpoint")
				}
				requireScreen(t, m, draftQuitWarning, "Esc Cancel")
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				requireScreen(t, m, "Original reply")
				return
			}
			requireQuit(t, quit)
			fresh := profileModel(t, target, "Ada")
			deliver(t, fresh, runes("B"))
			deliver(t, fresh, runes("r"))
			requireScreen(t, fresh, "Reply: Original reply")
		})
	}
}

func TestDraftQuitCancelDoesNotExitWhenSnapshotArrives(t *testing.T) {
	privateHome(t)
	m := profileModel(t, localModel(t, "Passage").target, "Ada")
	deliver(t, m, runes("vcUnsaved"))
	_, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if read == nil {
		t.Fatal("no fresh read for the saved draft")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, read())
	deliver(t, m, runes(" more"))
	if v := m.View(); m.ctx.Err() != nil || !strings.Contains(v, "Unsaved more") {
		t.Fatalf("cancelled quit did not return to the editor:\n%s", v)
	}
}

func TestDetachedDraftViewerWarnsOnQuit(t *testing.T) {
	ctrlC, esc := tea.KeyMsg{Type: tea.KeyCtrlC}, tea.KeyMsg{Type: tea.KeyEsc}
	for _, key := range []tea.KeyMsg{runes("q"), ctrlC} {
		t.Run(key.String(), func(t *testing.T) {
			m := discussion(t, "Old review")
			deliver(t, m, tea.WindowSizeMsg{Width: 64, Height: 10})
			deliver(t, m, runes("rFirst line\n"+strings.Repeat("More text\n", 8)+"Last line"))

			replacement := discussion(t, "New review")
			if err := os.Rename(replacement.target+".doct.json", m.target+".doct.json"); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			deliver(t, m, esc)
			requireScreen(t, m, "read-only · previous review", "First line", "Esc dismiss text")
			deliver(t, m, runes("G"))
			requireScreen(t, m, "Last line")
			before := m.View()

			if _, cmd := m.Update(key); cmd != nil || m.ctx.Err() != nil {
				t.Fatal("quit without warning from the detached draft viewer")
			}
			requireScreen(t, m, draftQuitWarning, "Esc Cancel", "to discard")
			deliver(t, m, esc)
			if v := m.View(); v != before {
				t.Fatalf("cancel did not return to the same scrolled viewer:\n%s\nwant:\n%s", v, before)
			}

			deliver(t, m, esc)
			requireScreen(t, m, "Dismissed previous draft")
			_, cmd := m.Update(key)
			requireQuit(t, cmd)
		})
	}
}

func TestKeptCommentWarnsOnQuit(t *testing.T) {
	m := localModel(t, "Passage")
	deliver(t, m, runes("vcKept comment"))
	if err := os.WriteFile(m.target, []byte("New passage"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	requireScreen(t, m, "Draft kept", "R read-only")

	deliver(t, m, runes("q"))
	requireScreen(t, m, draftQuitWarning)
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("R"))
	requireScreen(t, m, "Kept comment", "read-only")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	requireScreen(t, m, draftQuitWarning)
	requireQuit(t, answerDraftQuit(t, m))
}

func TestKeptReplyQuitChecksAllCheckpoints(t *testing.T) {
	for _, scenario := range []string{"recoverable", "resolved", "earlier checkpoint removed"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			m := profileModel(t, discussion(t, "Opening").target, "Ada")
			id := m.current().ID
			peer := func(op, thread string) {
				t.Helper()
				if _, err := session.LocalApply(m.target, session.Action{Op: op, ID: thread}); err != nil {
					t.Fatal(err)
				}
			}
			keep := func(body string) {
				deliver(t, m, runes("r"+body))
				peer("resolve", m.current().ID)
				deliver(t, m, connectionMsg{true})
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				requireScreen(t, m, "Draft kept", "R read-only")
			}
			keep("First reply")
			peer("reopen", id)
			if scenario == "earlier checkpoint removed" {
				start := 1
				second, err := session.LocalApply(m.target, session.Action{
					Op: "comment", Start: &start, Quote: "a", Author: "Kai", Body: "Another opening",
				})
				if err != nil {
					t.Fatal(err)
				}
				deliver(t, m, connectionMsg{true})
				m.selectThread(m.threadIndex(second.Thread.ID), messageFocus{})
				keep("Second reply")
				peer("reopen", second.Thread.ID)
			}
			_, read := m.Update(runes("q"))
			if read == nil {
				t.Fatal("no fresh read for kept checkpoints")
			}
			switch scenario {
			case "resolved":
				peer("resolve", id)
			case "earlier checkpoint removed":
				saved, err := m.store.Load(nil)
				if err != nil || len(saved) != 2 {
					t.Fatalf("want two distinct kept checkpoints, got %+v (%v)", saved, err)
				}
				for _, d := range saved {
					if d.Body == "First reply" {
						if err := m.store.Discard(d); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			_, quit := m.Update(read())
			if scenario == "recoverable" {
				requireQuit(t, quit)
			} else {
				if quit != nil {
					t.Fatal("quit with a kept reply that cannot be restored")
				}
				requireScreen(t, m, draftQuitWarning)
				requireQuit(t, answerDraftQuit(t, m))
			}
		})
	}
}

func TestDraftRecoveryChecksAgainAfterPreview(t *testing.T) {
	privateHome(t)
	m := localModel(t, "é go *go*")
	m = profileModel(t, m.target, "Ada")
	deliver(t, m, runes("$vhcSecond go"))
	// A fresh process can see the checkpoint even after abrupt exit.
	m = profileModel(t, m.target, "Ada")
	deliver(t, m, runes("B"))
	if v := m.View(); !strings.Contains(v, "byte 7") || !strings.Contains(v, "Second go") {
		t.Fatal(v)
	}
	if err := os.WriteFile(m.target, []byte("é go *go* and more"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, runes("r")) // No watcher event before the explicit choice.
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.draft != nil || strings.Contains(m.View(), "Second go") {
		t.Fatalf("stale preview turned into a new selection:\n%s", m.View())
	}
	if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recovery created or changed a review: %v", err)
	}
}

func TestRestoreDoesNotInheritFirstReviewID(t *testing.T) {
	privateHome(t)
	m := localModel(t, "go *go*")
	m = profileModel(t, m.target, "Ada")
	deliver(t, m, runes("$vhcSecond"))
	active := profileModel(t, m.target, "Ada")
	deliver(t, active, runes("B"))
	deliver(t, active, runes("r"))
	if d := active.draft; d == nil || d.Start == nil || *d.Start != 4 || d.ExpectedDocumentID == nil || *d.ExpectedDocumentID != "" {
		t.Fatalf("wrong original target: %+v", d)
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "init"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, active, connectionMsg{true})
	deliver(t, active, runes(" not for this review"))
	deliver(t, active, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(active.View(), "Draft stale") || len(active.view.Threads) != 0 {
		t.Fatal(active.View())
	}
	// A still-live, never-restored selection has seen the first writer's
	// identity and can post against that exact ID. Its cache cannot migrate.
	deliver(t, m, connectionMsg{true})
	if d := m.draft; d.stale || *d.ExpectedDocumentID != m.view.DocumentID {
		t.Fatal("live selection did not adopt the displayed review guard")
	}
	other := profileModel(t, m.target, "Ada")
	deliver(t, other, runes("B"))
	if !strings.Contains(other.View(), "No saved drafts") {
		t.Fatal(other.View())
	}
}

func TestLiveInputAfterFirstInitialization(t *testing.T) {
	for _, prefix := range []string{"", "Before and "} {
		t.Run(prefix+"after", func(t *testing.T) {
			privateHome(t)
			target := localModel(t, "go *go*").target
			m := profileModel(t, target, "Ada")
			deliver(t, m, runes("$vhc"+prefix))
			if _, err := session.LocalApply(target, session.Action{Op: "init"}); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			// The refresh alone must not promote an earlier checkpoint.
			other := profileModel(t, target, "Ada")
			deliver(t, other, runes("B"))
			if !strings.Contains(other.View(), "No saved drafts") {
				t.Fatal(other.View())
			}
			deliver(t, m, runes("after"))
			m = profileModel(t, target, "Ada")
			deliver(t, m, runes("B"))
			deliver(t, m, runes("r"))
			if d := m.draft; d == nil || d.Body != prefix+"after" || d.Start == nil || *d.Start != 4 ||
				d.Quote != "go" || d.ExpectedDocumentID == nil || *d.ExpectedDocumentID != m.view.DocumentID || len(m.view.Threads) != 0 {
				t.Fatalf("did not recover the live input on its exact selection:\n%s", m.View())
			}
		})
	}
}

func TestReplyRecoveryKeepsUnrelatedDraftAndRequiresSeparateSend(t *testing.T) {
	privateHome(t)
	original := discussion(t, "opening")
	id := original.current().ID
	for _, keys := range []string{"rFirst answer", "rAnother answer"} {
		m := profileModel(t, original.target, "Ada")
		deliver(t, m, runes(keys))
	}
	m := profileModel(t, original.target, "Ada")
	m.reader.Confirm = true
	deliver(t, m, runes("B"))
	deliver(t, m, runes("r"))
	if m.draft == nil || m.draft.ID != id || len(m.current().Messages) != 1 {
		t.Fatal(m.View())
	}
	body := m.draft.Body
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	deliver(t, m, enter)
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("y")})
	if !strings.Contains(m.View(), "y send") || len(m.current().Messages) != 1 {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("y"))
	m = profileModel(t, original.target, "Ada")
	deliver(t, m, runes("B"))
	if got := m.current().Messages; len(got) != 2 || got[1].Body != body || len(m.saved) != 1 || m.saved[0].Body == body {
		t.Fatalf("posted the wrong reply or discarded unrelated work: %s", m.View())
	}
	deliver(t, m, runes("d"))
	m = profileModel(t, original.target, "Ada")
	deliver(t, m, runes("B"))
	if !strings.Contains(m.View(), "No saved drafts") || len(m.current().Messages) != 2 {
		t.Fatal(m.View())
	}
}

func TestUncertainSubmissionSurvivesInterruptWithoutReplay(t *testing.T) {
	privateHome(t)
	m := discussion(t, "First")
	m = profileModel(t, m.target, "Ada")
	deliver(t, m, runes("rOnly once"))
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	_, post := m.Update(enter)
	if msg := post().(appliedMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	// Stop before the client has received confirmation.
	m = profileModel(t, m.target, "Ada")
	deliver(t, m, runes("B"))
	deliver(t, m, runes("r"))
	deliver(t, m, enter)
	if v := m.View(); !strings.Contains(v, "Unconfirmed") || !strings.Contains(v, "Only once") || len(m.current().Messages) != 2 {
		t.Fatal(v)
	}
}

func TestStaleReplyDoesNotPrefillNeighbor(t *testing.T) {
	m := discussion(t, "First")
	deliver(t, m, runes("$vH"))
	id := m.current().ID
	deliver(t, m, runes("rPrivate answer"))
	peerChange(t, m, "delete-thread", id, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("]r"))
	if m.draft == nil || m.draft.ID == id || m.draft.Body != "" {
		t.Fatalf("draft followed a neighbor:\n%s", m.View())
	}
}

func TestKeptCommentAcrossFirstInitialization(t *testing.T) {
	for _, timing := range []string{"before Escape", "after Escape", "reading kept text"} {
		t.Run(timing, func(t *testing.T) {
			privateHome(t)
			target := localModel(t, "go *go*").target
			m := profileModel(t, target, "Ada")
			deliver(t, m, runes("$vhcOld selection"))
			if err := os.WriteFile(target, []byte("go *go* again"), 0600); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			esc, enter := tea.KeyMsg{Type: tea.KeyEsc}, tea.KeyMsg{Type: tea.KeyEnter}
			if timing != "before Escape" {
				deliver(t, m, esc)
			}
			if timing == "reading kept text" {
				deliver(t, m, runes("R"))
			}
			if _, err := session.LocalApply(target, session.Action{Op: "init"}); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			if timing == "before Escape" {
				deliver(t, m, esc)
			}
			if timing != "reading kept text" {
				if strings.Contains(m.View(), "v then c") {
					t.Fatalf("offered to reuse a prior selection:\n%s", m.View())
				}
				deliver(t, m, runes("R"))
			}
			if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Old selection") {
				t.Fatal(screen)
			}
			deliver(t, m, enter)
			deliver(t, m, esc)
			deliver(t, m, runes("g0vlc"))
			deliver(t, m, enter)
			if m.draft == nil || m.draft.Body != "" || len(m.view.Threads) != 0 {
				t.Fatalf("old text followed a repeated quote:\n%s", m.View())
			}
			deliver(t, m, esc)
			deliver(t, m, runes("R"))
			if !strings.Contains(m.View(), "Old selection") {
				t.Fatal(m.View())
			}
			other := profileModel(t, target, "Ada")
			deliver(t, other, runes("B"))
			if !strings.Contains(other.View(), "No saved drafts") {
				t.Fatalf("checkpoint migrated to the new review:\n%s", other.View())
			}
		})
	}
}

func TestFirstPostDoesNotConsumeUnrelatedKeptComment(t *testing.T) {
	privateHome(t)
	target := localModel(t, "old").target
	m := profileModel(t, target, "Ada")
	deliver(t, m, runes("vcKeep this"))
	if err := os.WriteFile(target, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, profileModel(t, target, "Ada"), runes("v$cPost this"))
	deliver(t, m, runes("B"))
	deliver(t, m, runes("r"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if th := m.current(); th == nil || th.Anchor.Quote != "new" || len(th.Messages) != 1 || th.Messages[0].Body != "Post this" {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Keep this") {
		t.Fatalf("posting another draft lost kept text:\n%s", screen)
	}
}

func TestProtectedKeptCommentEndsWithLogin(t *testing.T) {
	m := actorModel(t, "commenter")
	v := m.view
	v.Threads = nil
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("vcProtected question"))
	v.Revision, v.Markdown = "new", "Private text again"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	v.DocumentID = "first"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("vcNew question"))
	v.Revision, v.Markdown = "later", "Private text once more"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "New question") || strings.Contains(screen, "Protected question") {
		t.Fatalf("a fresh draft inherited old text:\n%s", screen)
	}
	deliver(t, m, runes("p"))
	if !strings.Contains(m.View(), "Protected question") {
		t.Fatal(m.View())
	}
	v.Instance = "next login"
	_, quit := m.Update(snapshotMsg{view: v})
	requireQuit(t, quit)
	if m.View() != "" || m.panel != nil || m.keptCount() != 0 {
		t.Fatal("kept text survived a replacement login")
	}
}

func TestReadProtectedReplyAfterThreadLoss(t *testing.T) {
	m := actorModel(t, "commenter")
	deliver(t, m, tea.WindowSizeMsg{Width: 32, Height: 10})
	deliver(t, m, runes("rFirst private line\n"+strings.Repeat("more\n", 20)+"Last private line"))
	v := m.view
	v.Threads = nil
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "First private line") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("rEudyYG"))
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.draft != nil || !strings.Contains(m.View(), "Last private line") {
		t.Fatalf("expected read-only access to the whole draft:\n%s", m.View())
	}
	v.Instance = "replacement"
	_, quit := m.Update(snapshotMsg{view: v})
	requireQuit(t, quit)
	if m.View() != "" || m.panel != nil || len(m.kept) != 0 {
		t.Fatal("the new login inherited the reply")
	}
}

func TestReviewLossWhileComposing(t *testing.T) {
	for _, change := range []string{"removed", "replaced"} {
		for _, keys := range []string{"r", "vc", "mE"} {
			t.Run(change+"/"+keys, func(t *testing.T) {
				m := discussion(t, "Published")
				original := m.view
				deliver(t, m, tea.WindowSizeMsg{Width: 32, Height: 9})
				deliver(t, m, runes(keys+"First line\n"+strings.Repeat("still typing\n", 20)+"Last line"))
				v := original
				if change == "removed" {
					v.DocumentID, v.Threads = "", nil
				} else {
					v.DocumentID = "replacement"
				}
				deliver(t, m, snapshotMsg{view: v})
				if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
					t.Fatal("stale action could submit to another review")
				}
				deliver(t, m, runes("!"))
				if screen := m.View(); !strings.Contains(screen, "Esc read-only") || strings.Contains(screen, "Esc keep") {
					t.Fatalf("misleading stale instructions:\n%s", screen)
				}
				esc := tea.KeyMsg{Type: tea.KeyEsc}
				deliver(t, m, esc)
				if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "First line") || strings.Contains(screen, "Published") {
					t.Fatalf("lost the beginning or carried over the prefill:\n%s", screen)
				}
				deliver(t, m, runes("rEudyYPG"))
				if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || !strings.Contains(m.View(), "Last line!") {
					t.Fatalf("unable to inspect the end read-only:\n%s", m.View())
				}
				// The original IDs and even the original document can reappear
				// without reviving an action or closing the text viewer.
				deliver(t, m, snapshotMsg{view: original})
				deliver(t, m, runes("g"))
				if !strings.Contains(m.View(), "First line") {
					t.Fatal(m.View())
				}
				deliver(t, m, esc)
				deliver(t, m, runes("R"))
				if !strings.Contains(m.View(), "No kept drafts") {
					t.Fatalf("dismissed text joined a new profile:\n%s", m.View())
				}
				deliver(t, m, runes("]"+keys))
				want := ""
				if keys == "mE" {
					want = "Published"
				}
				if m.draft == nil || m.draft.Body != want {
					t.Fatalf("draft followed a reused target:\n%s", m.View())
				}
			})
		}
	}
}

func TestKeptTextSurvivesReviewButNotAuthorChange(t *testing.T) {
	privateHome(t)
	m := profileModel(t, discussion(t, "Published").target, "")
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	v := m.view
	deliver(t, m, runes("mE Private edit"))
	v.Revision, v.Markdown = "new", "New passage"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, esc)
	deliver(t, m, runes("rPrivate reply"))
	v.Revision, v.Markdown = "later", "Another passage"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, esc)
	deliver(t, m, runes("R"))
	v.DocumentID = "another-review"
	deliver(t, m, snapshotMsg{view: v})
	if screen := m.View(); !strings.Contains(screen, "Private reply") || !strings.Contains(screen, "read-only") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("p"))
	if screen := m.View(); !strings.Contains(screen, "Private edit") || strings.Contains(screen, "Published") {
		t.Fatal(screen)
	}
	deliver(t, m, esc)
	for _, keys := range []string{"]r", "mE"} {
		deliver(t, m, runes(keys))
		if m.draft == nil || strings.Contains(m.draft.Body, "Private") {
			t.Fatalf("reused text from a different review:\n%s", m.View())
		}
		deliver(t, m, esc)
	}
	deliver(t, m, runes("AAnother"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("R"))
	if !strings.Contains(m.View(), "No kept drafts") {
		t.Fatalf("another author could recover text:\n%s", m.View())
	}
}

func TestReviewLossEndsWithLogin(t *testing.T) {
	for _, cause := range []string{"revocation", "new login", "different actor"} {
		t.Run(cause, func(t *testing.T) {
			m := actorModel(t, "commenter")
			v := m.view
			v.DocumentID = "original"
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, runes("rPrivate answer"))
			v.DocumentID = "replacement"
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			if !strings.Contains(m.View(), "Private answer") {
				t.Fatal(m.View())
			}
			var lost tea.Msg = stoppedMsg{err: session.ErrAccess}
			if cause == "new login" {
				v.Instance = "new"
				lost = snapshotMsg{view: v}
			} else if cause == "different actor" {
				v.Actor = &session.Actor{Name: "Bob", Role: "commenter"}
				lost = snapshotMsg{view: v}
			}
			_, quit := m.Update(lost)
			requireQuit(t, quit)
			if m.View() != "" || m.panel != nil || m.draft != nil || m.keptCount() != 0 {
				t.Fatal("private text survived loss of authority")
			}
		})
	}
}

func TestReadVisitsBindToProfileAndMessageIDs(t *testing.T) {
	privateHome(t)
	m := discussion(t, "First", "Withdraw me")
	m = profileModel(t, m.target, "Ada")
	if !m.unread(m.current()) {
		t.Fatal("initial rendering counted as a visit")
	}
	m.visit(m.current())
	other := profileModel(t, m.target, "Jo")
	m = profileModel(t, m.target, "Ada")
	if m.unread(m.current()) || !other.unread(other.current()) {
		t.Fatal("visit did not survive or leaked to another reviewer")
	}
	peerChange(t, m, "delete", m.current().Messages[1].ID, "")
	deliver(t, m, connectionMsg{true})
	if m.unread(m.current()) {
		t.Fatal("withdrawal alone is not a new reply")
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: m.current().ID, Author: "Jo", Body: "New"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if !m.unread(m.current()) {
		t.Fatal("refresh acknowledged a new message")
	}
}

func TestProtectedWorkAndEditsNeverReachProfile(t *testing.T) {
	home := privateHome(t)
	m := actorModel(t, "commenter")
	m.persist = true
	m.bindProfile()
	m.visit(m.current())
	deliver(t, m, runes("rProtected"))
	_, quit := m.Update(stoppedMsg{err: session.ErrAccess})
	requireQuit(t, quit)
	if m.draft != nil || len(m.visits) > 0 || m.View() != "" {
		t.Fatal("protected state outlived its login")
	}
	local := discussion(t, "published")
	local = profileModel(t, local.target, "Ada")
	// Start an edit directly: opening the message picker is itself a visit.
	msg := local.current().Messages[0]
	control, _ := local.view.Control(msg.ID)
	local.beginEdit(control, msg.Body)
	deliver(t, local, runes(" correction"))
	if err := filepath.WalkDir(home, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			t.Errorf("unexpected private record: %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
