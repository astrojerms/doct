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
	deliver(t, m, runes("rResumed"))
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

func TestInspectUnconfirmedComment(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(fmt.Sprintf("saved=%t", saved), func(t *testing.T) {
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
			if saved {
				if err := send().(appliedMsg).err; err != nil {
					t.Fatal(err)
				}
			}
			deliver(t, m, appliedMsg{err: errors.New("connection lost")})
			deliver(t, m, enter)
			if v := m.View(); !strings.Contains(v, "Esc keep") || !strings.Contains(v, "Question") {
				t.Fatal(v)
			}
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			deliver(t, m, esc)
			if !strings.Contains(m.View(), "[ ] check") {
				t.Fatal(m.View())
			}
			deliver(t, m, runes("]G"))
			if v := m.View(); strings.Contains(v, "Ada: Question") != saved || (m.current().ID != first) != saved {
				t.Fatalf("cannot inspect the result:\n%s", v)
			}
			deliver(t, m, esc) // Return to the document and choose a target.
			deliver(t, m, runes("$vc"))
			if !strings.Contains(m.View(), "Comment: Question") {
				t.Fatal(m.View())
			}
			if saved {
				deliver(t, m, esc) // Discard the recovered copy.
			} else {
				deliver(t, m, enter)
			}
			if th := m.current(); len(m.view.Threads) != 2 || th.Anchor.Quote != "B" || len(th.Messages) != 1 || th.Messages[0].Body != "Question" {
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
	if posts.Load() != 1 || !strings.Contains(m.View(), "stale") {
		t.Fatalf("posts=%d\n%s", posts.Load(), m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("r!"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("x"))
	if th := m.current(); posts.Load() != 3 || th.Status != "resolved" || len(th.Messages) != 2 || th.Messages[1].Body != "Hold on!" {
		t.Fatalf("unexpected discussion: %+v", th)
	}
}
