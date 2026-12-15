package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

func workspaceReply(t *testing.T, origin string, actor *session.Actor) *model {
	t.Helper()
	privateHome(t)
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	client, err := workspace.Open(origin)
	if err != nil {
		t.Fatal(err)
	}
	w := &workspaceState{client: client, target: origin, author: "sam"}
	t.Cleanup(w.close)
	m := w.open("#document?document=A", "")
	t.Cleanup(m.cancel)
	m.persist = true
	var thread session.Thread
	thread.ID, thread.Status, thread.Location.State = "t", "open", "detached"
	deliver(t, m, watchedView{view: session.View{DocumentID: "A", Instance: "live", Revision: "r", Path: "plan.md",
		Markdown: "Passage", Actor: actor, Threads: []session.Thread{thread}}})
	deliver(t, m, runes("rUnsent"))
	if m.draft == nil || m.draft.ID != "t" || m.draft.Body != "Unsent" {
		t.Fatal(m.View())
	}
	return m
}

func TestWorkspaceReconnectProtectsReply(t *testing.T) {
	for _, change := range []string{"same", "new revision", "new login", "revoked", "lost receipt"} {
		t.Run(change, func(t *testing.T) {
			m := workspaceReply(t, "https://localhost", &session.Actor{Name: "jo", Role: "commenter"})
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			if change == "lost receipt" {
				if _, send := m.Update(enter); send == nil {
					t.Fatal("missing initial submission")
				}
			} else {
				m.Update(tea.FocusMsg{}) // A pre-disconnect read may arrive after reconnection.
			}
			if _, cmd := m.Update(watchedView{err: workspace.ErrDisconnected}); cmd != nil ||
				!strings.Contains(m.View(), "reconnecting") || !strings.Contains(m.View(), "Unsent") {
				t.Fatalf("temporary interruption abandoned the reply:\n%s", m.View())
			}
			if change == "lost receipt" {
				deliver(t, m, appliedMsg{err: fmt.Errorf("response lost")})
			}
			if _, send := m.Update(enter); send != nil {
				t.Fatal("sent during disconnection")
			}
			v := m.view
			switch change {
			case "new revision":
				v.Revision, v.Markdown = "edited", "Changed passage"
			case "new login", "revoked":
				var msg tea.Msg = stoppedMsg{err: session.ErrAccess}
				if change == "new login" {
					v.Instance = "replacement"
					msg = watchedView{view: v}
				}
				_, quit := m.Update(msg)
				requireQuit(t, quit)
				if m.View() != "" || m.draft != nil || len(m.work.personal.Recent) != 0 {
					t.Fatal("retained protected state after losing authority")
				}
				return
			}
			m.Update(watchedView{view: v})
			if change != "lost receipt" {
				m.Update(snapshotMsg{view: m.view})
				if _, send := m.Update(enter); send != nil {
					t.Fatal("an obsolete read re-enabled submission")
				}
			}
			if _, cmd := m.Update(snapshotMsg{view: v}); cmd != nil || m.draft == nil || m.draft.Body != "Unsent" ||
				m.draft.ID != "t" || m.draft.store != nil || m.view.Revision != v.Revision {
				t.Fatalf("lost, replayed or retargeted the reply:\n%s", m.View())
			}
			if _, send := m.Update(enter); (send != nil) != (change == "same") {
				t.Fatalf("incorrect submit eligibility after reconnect:\n%s", m.View())
			}
		})
	}
}

func TestWorkspaceInterruptedRefresh(t *testing.T) {
	for _, cause := range []string{"busy", "truncated", "unavailable", "revoked", "invalid"} {
		t.Run(cause, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/d/A/api/document" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				switch cause {
				case "busy":
					w.WriteHeader(http.StatusServiceUnavailable)
					fmt.Fprint(w, `{"error":"private diagnostic"}`)
				case "truncated":
					w.Header().Set("Content-Length", "1024")
					fmt.Fprint(w, `{"document_id":"A"`)
				case "unavailable":
					w.WriteHeader(http.StatusNotFound)
				case "revoked":
					w.WriteHeader(http.StatusUnauthorized)
				case "invalid":
					fmt.Fprint(w, `{"document_id":"A","instance":"live"}`)
				}
			}))
			defer s.Close()
			m := workspaceReply(t, s.URL, nil)
			_, read := m.Update(tea.FocusMsg{})
			_, next := m.Update(read())
			if cause == "unavailable" || cause == "revoked" || cause == "invalid" {
				requireQuit(t, next)
				if m.View() != "" || (m.fatal != nil) != (cause == "revoked") {
					t.Fatal("continued using an unauthorized or invalid view")
				}
				return
			}
			if v := m.View(); next == nil || !strings.Contains(v, "reconnecting") || !strings.Contains(v, "Unsent") || strings.Contains(v, "private diagnostic") {
				t.Fatalf("interrupted snapshot destroyed work or showed diagnostics:\n%s", v)
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil {
				t.Fatal("submitted before snapshot recovery")
			}
			if _, retry := m.Update(retryMsg{}); retry == nil {
				t.Fatal("did not retry interrupted read")
			}
			deliver(t, m, snapshotMsg{view: m.view})
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send == nil {
				t.Fatal("did not resume after snapshot recovery")
			}
		})
	}
}

func TestWorkspaceDraftStorageWarning(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	if strings.Contains(m.View(), "Memory only") {
		t.Fatal("unexpected warning with writable profile")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "doct", "workspaces")
	if err := os.Rename(root, root+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, nil, 0600); err != nil {
		t.Fatal(err)
	}
	m.resize(26, 8)
	deliver(t, m, runes(" text"))
	if v := m.View(); !strings.Contains(v, "Memory only") || !strings.Contains(v, "Unsent text") {
		t.Fatalf("no warning while composing without a checkpoint:\n%s", v)
	}
}
