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
