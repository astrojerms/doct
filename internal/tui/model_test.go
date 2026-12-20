package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func localModel(t *testing.T, text string) *model {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a plan.md")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), path, "Ada")
	// Shared review journeys start with the document and discussion visible.
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	deliver(t, m, connectionMsg{true})
	return m
}

func runes(text string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}
}

func deliver(t *testing.T, m *model, msg tea.Msg) {
	t.Helper()
	for range 5 {
		_, cmd := m.Update(msg)
		if m.fatal != nil {
			t.Fatal(m.fatal)
		}
		if cmd == nil {
			if m.panel != nil && m.panel.activity == "Proposal" || m.compare != nil && m.compare.confirm != "" {
				flushProposal(t, m)
			}
			return
		}
		msg = cmd()
	}
	t.Fatal("unexpected repeated command")
}

func TestSelectionAndThreadLifecycle(t *testing.T) {
	m := localModel(t, "é go *go*\n")
	deliver(t, m, runes("$vhcWhye\u0301"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	deliver(t, m, tea.KeyMsg{Type: tea.KeySpace})
	deliver(t, m, runes("café?"))
	if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("draft initialized review: %v", err)
	}

	// The read starts before the write, but arrives after its response.
	_, read := m.Update(connectionMsg{true})
	old := read()
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, old)
	t1 := m.current()
	if t1 == nil || t1.Anchor.Quote != "go" || t1.Anchor.Start != 7 || t1.Author != "Ada" || len(t1.Messages) != 1 || t1.Messages[0].Body != "Why café?" {
		t.Fatalf("wrong placement or text: %+v", t1)
	}
	deliver(t, m, runes("gvH"))
	t2 := m.current()
	if t2 == nil || t2.ID == t1.ID || t2.Anchor.Quote != "é" || len(t2.Messages) != 0 {
		t.Fatalf("highlight: %+v", t2)
	}
	deliver(t, m, runes("["))
	if m.current().ID != t1.ID || cell(m.rows, m.cursor).Start != 7 {
		t.Fatalf("did not follow %q", t1.ID)
	}
	deliver(t, m, runes("x"))
	deliver(t, m, runes("r"))
	if m.current().Status != "resolved" || m.draft != nil {
		t.Fatal("cannot reply until reopened")
	}
	deliver(t, m, runes("x"))
	deliver(t, m, runes("rResumedक्"))
	deliver(t, m, runes("त")) // The conjunct can arrive in separate terminal reads.
	deliver(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: t1.ID, Author: "Kai", Body: "External"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, connectionMsg{true})
	thread := m.current()
	if thread.ID != t1.ID || thread.Status != "open" || len(thread.Messages) != 3 || thread.Messages[1].Body != "External" || thread.Messages[2].Body != "Resumed" {
		t.Fatalf("reply lost, duplicated or retargeted: %+v", thread)
	}
}

func requireQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("no quit command")
	}
	if msg := cmd(); msg != (tea.QuitMsg{}) {
		t.Fatalf("expected quit, got %T", msg)
	}
}

func TestQuitIgnoresQueuedKeys(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}
	for _, tc := range []struct {
		name         string
		quit, queued tea.KeyMsg
	}{
		{"interrupt then submit", ctrlC, tea.KeyMsg{Type: tea.KeyEnter}},
		{"interrupt then edit", ctrlC, runes("e")},
		{"quit then highlight", runes("q"), runes("vH")},
		{"quit then edit", runes("q"), runes("e")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := localModel(t, "Passage")
			var quit tea.Cmd
			if tc.queued.Type == tea.KeyEnter {
				deliver(t, m, runes("vcUnsent"))
				if m.draft == nil || m.draft.Body != "Unsent" {
					t.Fatal("expected a pending comment")
				}
				deliver(t, m, tc.quit)
				quit = answerDraftQuit(t, m)
			} else {
				_, quit = m.Update(tc.quit)
			}
			// Bubble Tea runs commands asynchronously. Let the next input
			// reach Update before the quit command delivers its message.
			deliver(t, m, tc.queued)
			requireQuit(t, quit)
			if m.editor != nil {
				t.Fatalf("queued key requested editor after quit: %v", m.editor.Args)
			}
			if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("queued key wrote a review after quit: %v", err)
			}
		})
	}
}

func TestInterruptBeforeSubmissionStarts(t *testing.T) {
	for _, scenario := range []string{"memory only", "saved", "peer resolves"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			m := discussion(t, "Opening")
			if scenario != "memory only" {
				m = profileModel(t, m.target, "Ada")
			}
			id := m.current().ID
			deliver(t, m, runes("rUnsent"))
			_, submit := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if submit == nil {
				t.Fatal("expected a pending submission")
			}
			// Enter reached Update first, but the writer hasn't claimed the
			// post. Exit must start checking without running that worker.
			_, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if scenario == "memory only" {
				requireScreen(t, m, draftQuitWarning, "Esc Cancel")
			} else {
				requireScreen(t, m, "Checking saved draft", "Esc Cancel")
			}
			if scenario == "peer resolves" {
				if _, err := session.LocalApply(m.target, session.Action{Op: "resolve", ID: id}); err != nil {
					t.Fatal(err)
				}
			}
			if _, cmd := m.Update(submit()); cmd != nil {
				t.Fatal("a fenced worker dispatched new work")
			}
			var quit tea.Cmd
			if read != nil {
				_, quit = m.Update(read())
			} else if scenario != "memory only" {
				t.Fatal("expected a fresh snapshot for the saved reply")
			}
			if scenario != "saved" {
				if quit != nil {
					t.Fatal("quit before warning about loss of the reply")
				}
				requireScreen(t, m, draftQuitWarning)
				quit = answerDraftQuit(t, m)
			}
			requireQuit(t, quit)

			fresh := profileModel(t, m.target, "Ada")
			if th := fresh.current(); th == nil || len(th.Messages) != 1 || th.Messages[0].Body != "Opening" {
				t.Fatalf("queued post reached storage after interrupt: %+v", th)
			}
			if scenario == "saved" {
				deliver(t, fresh, runes("B"))
				requireScreen(t, fresh, "Saved draft", "Unsent")
				deliver(t, fresh, runes("r"))
				requireScreen(t, fresh, "Reply: Unsent")
				if strings.Contains(fresh.View(), "Unconfirmed") {
					t.Fatal("skipped post incorrectly restored as unconfirmed")
				}
			}
		})
	}
}

func TestFencedSubmissionResultDoesNotSettleNewAttempt(t *testing.T) {
	privateHome(t)
	m := profileModel(t, discussion(t, "Opening").target, "Ada")
	deliver(t, m, runes("rUnsent"))
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	_, first := m.Update(enter)
	_, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if first == nil || read == nil {
		t.Fatal("expected a queued submission followed by a fresh quit check")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, read())
	_, second := m.Update(enter)
	if second == nil {
		t.Fatal("canceling exit did not let the reviewer retry")
	}
	if _, cmd := m.Update(first()); cmd != nil {
		t.Fatal("fenced worker affected the retry")
	}
	deliver(t, m, second())
	requireScreen(t, m, "Saved reply")
	if msgs := m.current().Messages; len(msgs) != 2 || msgs[1].Body != "Unsent" {
		t.Fatalf("wrong replies after retry: %+v", msgs)
	}
}

func TestDraftQuitAfterSubmissionReceipt(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%t", cancel), func(t *testing.T) {
			privateHome(t)
			m := profileModel(t, discussion(t, "Opening").target, "Ada")
			deliver(t, m, runes("rSent once"))
			_, submit := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if submit == nil {
				t.Fatal("expected a pending submission")
			}
			receipt := submit() // The write has started, but the model has no receipt yet.
			deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
			deliver(t, m, tea.WindowSizeMsg{Width: 50, Height: 10})
			requireScreen(t, m, "Waiting for receipt", "Esc Cancel")
			deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
			deliver(t, m, runes("123456"))
			if v := m.View(); m.ctx.Err() != nil || strings.Contains(v, draftQuitWarning) || strings.Contains(v, "to discard") {
				t.Fatalf("exposed a discard path before the receipt:\n%s", v)
			}
			if cancel {
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				deliver(t, m, receipt)
				requireScreen(t, m, "Saved reply", "Sent once")
				if m.ctx.Err() != nil {
					t.Fatal("receipt exited after Escape")
				}
			} else {
				_, discard := m.Update(receipt)
				if discard == nil {
					t.Fatal("confirmed write did not settle the saved draft")
				}
				requireScreen(t, m, "Waiting for receipt")
				_, quit := m.Update(discard())
				requireQuit(t, quit)
				if v := m.View(); strings.Contains(v, draftQuitWarning) || strings.Contains(v, "Waiting for receipt") {
					t.Fatalf("successful exit still renders a draft prompt:\n%s", v)
				}
			}

			fresh := profileModel(t, m.target, "Ada")
			if th := fresh.current(); th == nil || len(th.Messages) != 2 || th.Messages[1].Body != "Sent once" {
				t.Fatalf("unexpected discussion after receipt: %+v", th)
			}
			deliver(t, fresh, runes("B"))
			requireScreen(t, fresh, "No saved drafts")
		})
	}
}

func TestEditorFailureDuringRefresh(t *testing.T) {
	t.Setenv("EDITOR", filepath.Join(t.TempDir(), "missing-editor"))
	m := localModel(t, "Top\n\nBefore")
	deliver(t, m, runes("tG0v"))
	// The pending read belongs to the outgoing program. Its result will
	// never arrive, even if another client changes the file in the meantime.
	m.Update(connectionMsg{true})
	_, quit := m.Update(runes("e"))
	editor := m.editor
	if editor == nil {
		t.Fatal("no editor requested")
	}
	// In the reverse order the handoff has already started. Input from
	// the outgoing program must not cancel it or disable the next one.
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	deliver(t, m, runes("q"))
	requireQuit(t, quit)
	if m.editor != editor {
		t.Fatal("queued input changed the pending editor")
	}
	m.runEditor(os.Stdout)
	if !strings.Contains(m.View(), "Editor failed:") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("H")) // No writes until the new subscription catches up.
	if err := os.WriteFile(m.target, []byte("Top\n\nAfter"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if v := m.View(); !strings.Contains(v, "Selection stale") || m.current() != nil {
		t.Fatalf("did not reconcile the outstanding snapshot:\n%s", v)
	}
	deliver(t, m, runes("vH"))
	if th := m.current(); !m.raw || th == nil || th.Anchor.Start != 5 || th.Anchor.Quote != "A" {
		t.Fatalf("lost the source cursor or could not write after restart:\n%s", m.View())
	}
}

func TestDraftRequiresFreshSelectionAfterEdit(t *testing.T) {
	for _, notify := range []bool{false, true} {
		t.Run(fmt.Sprintf("notified=%t", notify), func(t *testing.T) {
			m := localModel(t, "Old paragraph")
			deliver(t, m, runes("v$cKeep me"))
			if err := os.WriteFile(m.target, []byte("New paragraph"), 0600); err != nil {
				t.Fatal(err)
			}
			if notify {
				deliver(t, m, connectionMsg{true})
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			// Whether the watcher or the apply guard wins, a second Enter
			// cannot post using a silently updated revision.
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stale draft reached storage: %v", err)
			}
			if !strings.Contains(m.View(), "stale") || !strings.Contains(m.View(), "Keep me") {
				t.Fatal(m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			deliver(t, m, runes("g0v$c!"))
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if th := m.current(); th == nil || th.Anchor.Quote != "New paragraph" || th.Messages[0].Body != "Keep me!" {
				t.Fatalf("could not recover draft: %+v", th)
			}
		})
	}
}

func showsPostedMessage(view, author, body string) bool {
	// Ignore the banner, which can name the same reviewer as the message.
	_, pane, _ := strings.Cut(view, "\n")
	_, after, found := strings.Cut(pane, author)
	return found && strings.Contains(after, body)
}

func TestInspectUnconfirmedComment(t *testing.T) {
	for _, tc := range []struct{ saved, edited bool }{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		t.Run(fmt.Sprintf("saved=%t/edited=%t", tc.saved, tc.edited), func(t *testing.T) {
			m := localModel(t, "A B")
			deliver(t, m, tea.WindowSizeMsg{Width: 22, Height: 7})
			deliver(t, m, runes("vH"))
			first := m.current().ID
			deliver(t, m, runes("$vcQuestion"))
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			_, send := m.Update(enter)
			if send == nil {
				t.Fatal("no initial submission")
			}
			// The same lost response can follow a committed or a missed write.
			if tc.saved {
				if err := send().(appliedMsg).err; err != nil {
					t.Fatal(err)
				}
			}
			if tc.edited {
				if err := os.WriteFile(m.target, []byte("A C"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			deliver(t, m, appliedMsg{post: m.draftPost, err: errors.New("connection lost")})
			deliver(t, m, enter)
			if v := m.View(); !strings.Contains(v, "Unconfirmed") || !strings.Contains(v, "Esc keep") ||
				!strings.Contains(v, "Question") || strings.Contains(v, "stale") != tc.edited {
				t.Fatal(v)
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 7})
			if v := m.View(); !strings.Contains(v, "before retry") || !strings.Contains(v, "connection lost") {
				t.Fatal(v)
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 22, Height: 7})
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			deliver(t, m, esc)
			if v := m.View(); !strings.Contains(v, "Threads focus") || !strings.Contains(v, "[ ] check") ||
				!strings.Contains(v, "G latest") || !strings.Contains(v, "Draft kept") || !strings.Contains(v, "v then c") {
				t.Fatal(v)
			}
			deliver(t, m, runes("]G"))
			if v := m.View(); showsPostedMessage(v, "Ada", "Question") != tc.saved || (m.current().ID != first) != tc.saved {
				t.Fatalf("cannot inspect the result:\n%s", v)
			}
			deliver(t, m, esc) // Return to the document and choose a target.
			deliver(t, m, runes("c"))
			if !strings.Contains(m.View(), "Use v") {
				t.Fatalf("old selection was reused:\n%s", m.View())
			}
			deliver(t, m, runes("$vc"))
			if !strings.Contains(m.View(), "Comment: Question") {
				t.Fatal(m.View())
			}
			quote := "B"
			if tc.saved {
				deliver(t, m, esc) // Discard the recovered copy.
			} else {
				if tc.edited {
					quote = "C"
				}
				deliver(t, m, enter)
			}
			if th := m.current(); len(m.view.Threads) != 2 || th.Anchor.Quote != quote || len(th.Messages) != 1 || th.Messages[0].Body != "Question" {
				t.Fatalf("lost or duplicated the comment: %+v", m.view.Threads)
			}
		})
	}
}

func TestReplyAfterReconnect(t *testing.T) {
	m := localModel(t, "Passage")
	deliver(t, m, runes("vH"))
	deliver(t, m, runes("rStill here"))
	deliver(t, m, connectionMsg{false})
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	deliver(t, m, enter)
	if v := m.View(); !strings.Contains(v, "Waiting for connection") || !strings.Contains(v, "Still here") {
		t.Fatal(v)
	}
	deliver(t, m, connectionMsg{true})
	if v := m.View(); !strings.Contains(v, "Enter send") || len(m.current().Messages) != 0 {
		t.Fatalf("unchanged snapshot should enable, not send, the draft:\n%s", v)
	}
	deliver(t, m, enter)
	if msgs := m.current().Messages; len(msgs) != 1 || msgs[0].Body != "Still here" {
		t.Fatalf("unexpected replies: %+v", msgs)
	}
}

func TestLostPostAndReplacementServer(t *testing.T) {
	local := localModel(t, "Same document")
	if _, err := session.LocalApply(local.target, session.Action{Op: "highlight", Quote: "Same", Author: "Kai"}); err != nil {
		t.Fatal(err)
	}
	var generation, posts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		instance := fmt.Sprint(generation.Load())
		switch r.URL.Path {
		case "/api/document":
			v, err := session.LocalView(local.target)
			if err != nil {
				t.Error(err)
				return
			}
			v.Instance = instance
			json.NewEncoder(w).Encode(v)
		case "/api/threads":
			var a session.Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
				t.Error(err)
				return
			}
			if a.Instance != instance || a.Revision != local.view.Revision {
				t.Errorf("wrong guards: %+v", a)
				return
			}
			result, err := session.LocalApply(local.target, a)
			if err != nil {
				t.Error(err)
				return
			}
			if posts.Add(1) == 1 {
				fmt.Fprint(w, "{")
				return
			} // committed, but response was truncated
			json.NewEncoder(w).Encode(result)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	m := newModel(t.Context(), s.URL, "Ada")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("rHold on"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, connectionMsg{true})
	if m.draft == nil || m.draft.Body != "Hold on" || !strings.Contains(m.View(), "before retry") || len(m.current().Messages) != 1 {
		t.Fatal(m.View())
	}
	deliver(t, m, connectionMsg{false})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, connectionMsg{true})
	if posts.Load() != 1 || !strings.Contains(m.View(), "before retry") {
		t.Fatalf("lost response warning should survive reconnection:\n%s", m.View())
	}
	deliver(t, m, connectionMsg{false})
	generation.Add(1)
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); posts.Load() != 1 || !strings.Contains(v, "stale") ||
		!strings.Contains(v, "Unconfirmed") || !strings.Contains(v, "before retry") {
		t.Fatalf("posts=%d\n%s", posts.Load(), v)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 22, Height: 7})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if v := m.View(); !strings.Contains(v, "Threads focus") || !strings.Contains(v, "[ ] check") || !strings.Contains(v, "Draft kept · r") {
		t.Fatal(v)
	}
	deliver(t, m, runes("G"))
	if v := m.View(); !showsPostedMessage(v, "Ada", "Hold on") || posts.Load() != 1 {
		t.Fatalf("could not inspect the saved reply:\n%s", v)
	}
	deliver(t, m, runes("r!"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("x"))
	if th := m.current(); posts.Load() != 3 || th.Status != "resolved" || len(th.Messages) != 2 || th.Messages[1].Body != "Hold on!" {
		t.Fatalf("unexpected discussion: %+v", th)
	}
}
