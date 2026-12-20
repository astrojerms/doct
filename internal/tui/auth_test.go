package tui

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func actorModel(t *testing.T, role string) *model {
	t.Helper()
	m := newModel(t.Context(), "https://localhost", "Fake")
	if strings.Contains(m.View(), "Fake") {
		t.Fatal("displayed unverified author while connecting")
	}
	var thread session.Thread
	thread.ID, thread.Status, thread.Location.State = "t", "open", "detached"
	v := session.View{
		Path: "note.md", Instance: "server", Revision: "r", Markdown: "Private text",
		Actor: &session.Actor{Name: "Alice", Role: role}, Threads: []session.Thread{thread},
	}
	m.streaming = true
	deliver(t, m, snapshotMsg{view: v})
	if screen := m.View(); !strings.Contains(screen, "as Alice ("+role+")") || strings.Contains(screen, "Fake") {
		t.Fatalf("wrong authenticated banner:\n%s", screen)
	}
	return m
}

func TestTerminalRoleControls(t *testing.T) {
	reader := actorModel(t, "reader")
	for _, key := range []string{"v", "c", "H", "r", "x"} {
		if cmd := reader.command(key); cmd != nil || reader.mark != nil || reader.draft != nil || !strings.Contains(reader.notice, "Read-only") {
			t.Errorf("reader could activate %q", key)
		}
	}
	deliver(t, reader, runes("?"))
	if v := reader.View(); strings.Contains(v, "comment / highlight") || strings.Contains(v, "resolve") || !strings.Contains(v, "previous / next thread") {
		t.Fatal(v)
	}
	commenter := actorModel(t, "commenter")
	if cmd := commenter.command("x"); cmd != nil || !strings.Contains(commenter.notice, "editors") {
		t.Fatal("commenter could change thread status")
	}
	for _, keys := range []string{"vcQuestion", "rResponse"} {
		deliver(t, commenter, runes(keys))
		d := commenter.draft
		if d == nil || d.Author != "" || d.Instance != "server" || d.Revision != "r" {
			t.Fatal("authenticated draft needs both guards and no local display author")
		}
		deliver(t, commenter, tea.KeyMsg{Type: tea.KeyEsc})
	}
	editor := actorModel(t, "editor")
	if cmd := editor.command("x"); cmd == nil || editor.task != "resolve" {
		t.Fatal("discussion editor cannot resolve an open thread")
	}
}

func TestTerminalEndsSessionOnAccessLoss(t *testing.T) {
	for _, cause := range []string{"replacement login", "renamed", "demoted", "anonymous", "revoked stream", "revoked snapshot", "revoked write"} {
		t.Run(cause, func(t *testing.T) {
			m := actorModel(t, "editor")
			deliver(t, m, runes("vcPrivate draft"))
			var msg tea.Msg
			switch cause {
			case "revoked stream":
				msg = stoppedMsg{err: session.ErrAccess}
			case "revoked snapshot":
				m.obsolete = true
				msg = snapshotMsg{err: session.ErrAccess}
			case "revoked write":
				m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				msg = appliedMsg{err: session.ErrAccess}
			default:
				v := m.view
				switch cause {
				case "replacement login":
					v.Instance = "replacement"
				case "renamed":
					v.Actor = &session.Actor{Name: "Bob", Role: "editor"}
				case "demoted":
					v.Actor = &session.Actor{Name: "Alice", Role: "reader"}
				case "anonymous":
					v.Actor = nil
				}
				msg = snapshotMsg{view: v}
			}
			_, quit := m.Update(msg)
			requireQuit(t, quit)
			if m.fatal == nil || strings.Contains(m.View(), "Private") {
				t.Fatal("terminal retained protected content after losing its identity")
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil {
				t.Fatal("queued Enter reused a draft under a different identity")
			}
		})
	}
}

func TestTerminalAccessLossSettlesDefinitelyUnsentDraft(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, tc := range []struct {
		name        string
		deniedFirst bool
		postStarted bool
	}{
		{name: "interrupt during preflight"},
		{name: "preflight denied before interrupt", deniedFirst: true},
		{name: "unverifiable receipt after POST", postStarted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			privateHome(t)
			v := session.View{
				Path: "plan.md", Markdown: "Private source", Instance: "server",
				Revision: "r", DocumentID: "doc", Threads: []session.Thread{},
			}
			held, release := make(chan struct{}), make(chan struct{}, 1)
			var reads, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/document":
					if reads.Add(1) == 2 && !tc.postStarted {
						close(held)
						<-release
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					json.NewEncoder(w).Encode(v)
				case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
					posts.Add(1)
					if tc.postStarted {
						close(held)
						<-release
					}
					// A response for the wrong document revokes access but
					// cannot prove the POST had no effect.
					json.NewEncoder(w).Encode(session.Result{
						Revision: v.Revision, DocumentID: "different", Thread: &session.Thread{},
					})
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			defer close(release)
			m := profileModel(t, server.URL, "Ada")
			deliver(t, m, runes("vcPrivate draft"))
			if m.draft == nil || m.draft.record.Key == "" {
				t.Fatal("expected an existing draft checkpoint")
			}
			store, key := m.store, m.draft.record.Key
			checkpoint := func(unconfirmed bool) {
				t.Helper()
				drafts, err := store.Load(nil)
				if err != nil {
					t.Fatal(err)
				}
				if len(drafts) != 1 || drafts[0].Key != key || drafts[0].Body != "Private draft" ||
					drafts[0].Unconfirmed != unconfirmed {
					t.Fatalf("want original checkpoint with Unconfirmed=%t, got %+v", unconfirmed, drafts)
				}
			}

			_, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if send == nil {
				t.Fatal("expected a draft submission")
			}
			checkpoint(true)
			receipt := make(chan tea.Msg, 1)
			go func() { receipt <- send() }()
			select {
			case <-held:
			case msg := <-receipt:
				t.Fatalf("submission settled before the server reached the held request: %T", msg)
			}
			var msg tea.Msg
			if tc.deniedFirst {
				release <- struct{}{}
				msg = <-receipt
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
			requireScreen(t, m, "Waiting for receipt")
			if !tc.deniedFirst {
				release <- struct{}{}
				msg = <-receipt
			}
			_, quit := m.Update(msg)
			if !errors.Is(m.fatal, session.ErrAccess) || m.draft != nil || m.View() != "" {
				t.Fatal("access loss did not immediately hide the review and draft")
			}
			checkpoint(true) // Revocation must not wait on the draft directory lock.
			requireQuit(t, quit)
			if n := posts.Load(); n > 1 || (n == 1) != tc.postStarted {
				t.Fatalf("unexpected POST count: %d", n)
			}
			checkpoint(tc.postStarted)
		})
	}
}

func TestEditorDoesNotInheritSessionToken(t *testing.T) {
	token := rand.Text() + rand.Text()
	t.Setenv("DOCT_TOKEN", token)
	t.Setenv("EDITOR_SETTING", "preserve")
	cmd, err := editorCommand("vi", "local.md", 1)
	if err != nil {
		t.Fatal(err)
	}
	env := strings.Join(cmd.Environ(), "\n")
	if strings.Contains(env, token) || !strings.Contains(env, "EDITOR_SETTING=preserve") {
		t.Fatal("editor must keep its settings but not the session credential")
	}
}
