package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

func testWorkspace(t *testing.T, origin string) *workspaceState {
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
	return w
}

func workspaceReply(t *testing.T, origin string, actor *session.Actor) *model {
	t.Helper()
	w := testWorkspace(t, origin)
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
				m.draftPost.Store(draftPostStarted)
				deliver(t, m, appliedMsg{post: m.draftPost, err: fmt.Errorf("response lost")})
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

func TestWorkspaceRepeatedInterruption(t *testing.T) {
	m := workspaceReply(t, "https://localhost", &session.Actor{Name: "jo", Role: "commenter"})
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	blocked := func() {
		t.Helper()
		if _, send := m.Update(enter); send != nil || !strings.Contains(m.View(), "Unsent") {
			t.Fatalf("submitted or lost unvalidated reply:\n%s", m.View())
		}
	}
	m.Update(tea.FocusMsg{})
	for range 2 {
		deliver(t, m, watchedView{err: workspace.ErrDisconnected})
		blocked()
		m.Update(watchedView{view: m.view})
		// Discard the read started before this gap, even if it succeeded.
		if _, read := m.Update(snapshotMsg{view: m.view}); read == nil {
			t.Fatal("did not request a fresh snapshot")
		}
		blocked()
		if _, retry := m.Update(snapshotMsg{err: session.ErrSnapshotInterrupted}); retry == nil {
			t.Fatal("interrupted read was not retried")
		}
		blocked()
		if _, read := m.Update(retryMsg{}); read == nil {
			t.Fatal("no read after interruption")
		}
	}
	// A newer invalidation during the final read keeps submission disabled.
	changed := m.view
	changed.Markdown, changed.Revision = "Edited", "r2"
	m.Update(watchedView{view: changed})
	if _, read := m.Update(snapshotMsg{view: m.view}); read == nil {
		t.Fatal("dropped the pending invalidation")
	}
	blocked()
	if _, cmd := m.Update(snapshotMsg{view: changed}); cmd != nil {
		t.Fatal("recovery replayed a command")
	}
	blocked()
	if m.view.Revision != "r2" || m.draft == nil || !m.draft.stale {
		t.Fatalf("stale target became eligible:\n%s", m.View())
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

func blockWorkspaceStorage(t *testing.T) func() {
	t.Helper()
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
	return func() {
		t.Helper()
		if err := os.Remove(root); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(root+".old", root); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkspaceInterruptedCheckpointWriteFailure(t *testing.T) {
	w := testWorkspace(t, "http://localhost")
	v := session.View{DocumentID: "A", Instance: "live", Revision: "r", Markdown: "one or two"}
	m := openWorkspaceView(t, w, v)
	deliver(t, m, runes("vcQuestion"))
	changed := v
	changed.Revision, changed.Markdown = "new", "edited"
	deliver(t, m, snapshotMsg{view: changed})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, snapshotMsg{view: v})

	// Reuse the text at a different selection. The old checkpoint cannot
	// represent this comment even though its key, revision and body match.
	restore := blockWorkspaceStorage(t)
	deliver(t, m, runes("$vc"))
	if screen := m.View(); !strings.Contains(screen, "Memory only") || !strings.Contains(screen, "Question") ||
		m.draft.Start == nil || *m.draft.Start != len(v.Markdown)-1 {
		t.Fatal(screen)
	}
	leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
	restore()

	m = openWorkspaceView(t, w, v)
	m.Update(runes("B"))
	deliver(t, m, snapshotMsg{view: v})
	if !strings.Contains(m.View(), "Comment at byte 0") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("d"))
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Question") {
		t.Fatalf("discarding the old selection lost the unsaved comment:\n%s", screen)
	}
}

func TestWorkspaceDraftStorageWarning(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	if strings.Contains(m.View(), "Memory only") {
		t.Fatal("unexpected warning with writable profile")
	}
	blockWorkspaceStorage(t)
	m.resize(26, 8)
	deliver(t, m, runes(" text"))
	if v := m.View(); !strings.Contains(v, "Memory only") || !strings.Contains(v, "Unsent text") {
		t.Fatalf("no warning while composing without a checkpoint:\n%s", v)
	}
}
