package tui

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/dirlock"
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
	deliver(t, reader, tea.WindowSizeMsg{Width: 80, Height: 40})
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
		name           string
		deniedFirst    bool
		postStarted    bool
		peerChange     string
		refreshRevokes bool
		noInterrupt    bool
	}{
		{name: "interrupt during preflight"},
		{name: "preflight denied before interrupt", deniedFirst: true},
		{name: "peer discards during preflight", peerChange: "discard"},
		{name: "peer replaces during preflight", peerChange: "replace"},
		{name: "unverifiable receipt after POST", postStarted: true},
		{name: "refresh revokes fenced preflight", refreshRevokes: true},
		{name: "refresh fences queued preflight", refreshRevokes: true, noInterrupt: true},
		{name: "refresh revokes after POST", refreshRevokes: true, postStarted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			privateHome(t)
			v := session.View{
				Path: "plan.md", Markdown: "Private source", Instance: "server",
				Revision: "r", DocumentID: "doc", Threads: []session.Thread{},
			}
			held, release := make(chan struct{}), make(chan struct{}, 1)
			refreshHeld, revokeRefresh := make(chan struct{}), make(chan struct{}, 1)
			preflight := int32(2)
			if tc.refreshRevokes {
				preflight++
			}
			var reads, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/document":
					read := reads.Add(1)
					if tc.refreshRevokes && read == 2 {
						close(refreshHeld)
						<-revokeRefresh
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					if read == preflight && !tc.postStarted {
						close(held)
						<-release
						if !tc.refreshRevokes {
							w.WriteHeader(http.StatusUnauthorized)
							return
						}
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
			defer close(revokeRefresh)
			m := profileModel(t, server.URL, "Ada")
			deliver(t, m, runes("vcPrivate draft"))
			if m.draft == nil || m.draft.record.Key == "" {
				t.Fatal("expected an existing draft checkpoint")
			}
			store, key := m.store, m.draft.record.Key
			checkpoint := func(body string, unconfirmed bool) {
				t.Helper()
				drafts, err := store.Load(nil)
				if err != nil {
					t.Fatal(err)
				}
				if body == "" {
					if len(drafts) != 0 {
						t.Fatalf("discarded checkpoint reappeared: %+v", drafts)
					}
					return
				}
				if len(drafts) != 1 || drafts[0].Key != key || drafts[0].Body != body ||
					drafts[0].Unconfirmed != unconfirmed {
					t.Fatalf("want only %q at the original key with Unconfirmed=%t, got %+v", body, unconfirmed, drafts)
				}
			}

			var refreshed chan tea.Msg
			if tc.refreshRevokes {
				_, refresh := m.Update(connectionMsg{true})
				if refresh == nil {
					t.Fatal("expected a separate refresh")
				}
				refreshed = make(chan tea.Msg, 1)
				go func() { refreshed <- refresh() }()
				select {
				case <-refreshHeld:
				case msg := <-refreshed:
					t.Fatalf("refresh completed before reaching the held request: %T", msg)
				}
			}
			_, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if send == nil {
				t.Fatal("expected a draft submission")
			}
			body := "Private draft"
			checkpoint(body, false)
			receipt := make(chan tea.Msg, 1)
			go func() { receipt <- send() }()
			select {
			case <-held:
			case msg := <-receipt:
				t.Fatalf("submission settled before the server reached the held request: %T", msg)
			}
			checkpoint(body, tc.postStarted)
			if tc.peerChange != "" {
				peer := profileModel(t, server.URL, "Ada")
				deliver(t, peer, runes("B"))
				if tc.peerChange == "discard" {
					deliver(t, peer, runes("d"))
					body = ""
				} else {
					deliver(t, peer, runes("r"))
					deliver(t, peer, runes(" with more detail"))
					body += " with more detail"
				}
				checkpoint(body, false)
			}
			var msg tea.Msg
			if tc.deniedFirst {
				release <- struct{}{}
				msg = <-receipt
			}
			if !tc.noInterrupt {
				m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
				if tc.postStarted {
					requireScreen(t, m, "Waiting for receipt")
				} else {
					requireScreen(t, m, "Checking saved draft")
				}
			}
			if tc.refreshRevokes {
				revokeRefresh <- struct{}{}
				msg = <-refreshed
			} else if !tc.deniedFirst {
				release <- struct{}{}
				msg = <-receipt
			}
			_, quit := m.Update(msg)
			if !errors.Is(m.fatal, session.ErrAccess) || m.draft != nil || m.View() != "" {
				t.Fatal("access loss did not immediately hide the review and draft")
			}
			checkpoint(body, tc.postStarted)
			if tc.refreshRevokes {
				release <- struct{}{}
				if _, cmd := m.Update(<-receipt); cmd != nil {
					t.Fatal("a late worker result dispatched work after revocation")
				}
				checkpoint(body, tc.postStarted)
			}
			requireQuit(t, quit)
			if n := posts.Load(); n > 1 || (n == 1) != tc.postStarted {
				t.Fatalf("unexpected POST count: %d", n)
			}
			checkpoint(body, tc.postStarted)
		})
	}
}

func TestTerminalFencesPostWithLockedDraftDirectory(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, scenario := range []string{"interrupt", "watch revocation"} {
		t.Run(scenario, func(t *testing.T) {
			home := privateHome(t)
			view := session.View{Path: "plan.md", Markdown: "Source", Instance: "server",
				Revision: "r", DocumentID: "doc", Threads: []session.Thread{}}
			var reads, posts atomic.Int32
			preflight, release := make(chan struct{}), make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/api/document":
					if reads.Add(1) == 2 {
						close(preflight)
						select {
						case <-release:
						case <-r.Context().Done():
							return
						}
					}
					json.NewEncoder(w).Encode(view)
				case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
					posts.Add(1)
					http.Error(w, "must not post", http.StatusInternalServerError)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			defer close(release)
			m := profileModel(t, server.URL, "Ada")
			deliver(t, m, runes("vcUnsent"))
			if m.draft == nil || m.draft.store == nil || m.draft.record.Key == "" {
				t.Fatal("expected a stored draft before locking its profile")
			}
			store, record := m.draft.store, m.draft.record
			profiles, err := filepath.Glob(filepath.Join(home, "doct", "terminal", "*"))
			if err != nil || len(profiles) != 1 {
				t.Fatalf("expected one terminal profile: %v, %v", profiles, err)
			}
			lock, err := dirlock.Lock(profiles[0])
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Close()

			dispatched := make(chan tea.Cmd, 1)
			go func() {
				_, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				dispatched <- send
			}()
			var send tea.Cmd
			select {
			case send = <-dispatched:
				if send == nil {
					t.Fatal("expected a pending submission")
				}
			case <-time.After(time.Second):
				t.Fatal("submit dispatch blocked on the locked draft profile")
			}
			receipt := make(chan tea.Msg, 1)
			go func() { receipt <- send() }()
			select {
			case <-preflight:
				release <- struct{}{}
			case <-time.After(time.Second):
				t.Fatal("guarded preflight did not begin while storage was locked")
			}

			if scenario == "interrupt" {
				checked := make(chan tea.Cmd, 1)
				go func() {
					_, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
					if read == nil {
						checked <- nil
						return
					}
					_, quit := m.Update(read())
					checked <- quit
				}()
				select {
				case quit := <-checked:
					requireQuit(t, quit)
				case <-time.After(time.Second):
					t.Fatal("checking exit waited for the draft directory lock")
				}
			} else {
				_, quit := m.Update(stoppedMsg{err: session.ErrAccess})
				if !errors.Is(m.fatal, session.ErrAccess) || m.View() != "" || m.draft != nil || quit == nil {
					t.Fatal("revocation did not hide the review immediately")
				}
				done := make(chan tea.Msg, 1)
				go func() { done <- quit() }()
				select {
				case msg := <-done:
					if _, ok := msg.(tea.QuitMsg); !ok {
						t.Fatalf("expected quit, got %T", msg)
					}
				case <-time.After(time.Second):
					t.Fatal("revocation waited for the draft directory lock")
				}
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case msg := <-receipt:
				if _, next := m.Update(msg); next != nil {
					t.Fatal("late worker dispatched work after exit")
				}
			case <-time.After(time.Second):
				t.Fatal("worker did not settle after releasing the storage lock")
			}
			drafts, err := store.Load(nil)
			if err != nil || len(drafts) != 1 || !reflect.DeepEqual(drafts[0], record) || posts.Load() != 0 {
				t.Fatalf("fenced write changed saved work or posted: %+v, %v, POSTs=%d", drafts, err, posts.Load())
			}
		})
	}
}

func TestTerminalPreflightFailureSettlesDefinitelyUnsentReply(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, scenario := range []string{"continue editing", "interrupt after result"} {
		t.Run(scenario, func(t *testing.T) {
			privateHome(t)
			v := discussion(t, "Opening").view
			v.Instance = "server"
			var reads, posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					posts.Add(1)
				}
				if r.Method != http.MethodGet || r.URL.Path != "/api/document" {
					http.NotFound(w, r)
					return
				}
				if reads.Add(1) == 2 {
					http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
					return
				}
				json.NewEncoder(w).Encode(v)
			}))
			defer server.Close()
			m := profileModel(t, server.URL, "Ada")
			deliver(t, m, runes("rUnsent answer"))
			if m.draft == nil || m.draft.record.Key == "" {
				t.Fatal("expected a saved reply")
			}
			store, key := m.store, m.draft.record.Key
			_, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if send == nil {
				t.Fatal("expected a draft submission")
			}

			// The worker already returned the 503 before Ctrl+C could fence
			// it, but its undelivered error must not affect the quit check.
			result := send()
			var refresh tea.Cmd
			if scenario == "interrupt after result" {
				_, refresh = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
				requireScreen(t, m, "Checking saved draft")
				if _, cmd := m.Update(result); cmd != nil || strings.Contains(m.notice, "HTTP 503") {
					t.Fatal("fenced preflight error affected the quit check")
				}
			} else {
				_, refresh = m.Update(result)
				if !strings.Contains(m.notice, "HTTP 503") {
					t.Fatalf("preflight failure was not reported as unsent: %q\n%s", m.notice, m.View())
				}
			}
			if refresh == nil || m.draft == nil || m.draft.unconfirmed {
				t.Fatal("missing refresh or definitely unsent reply after failed preflight")
			}
			_, next := m.Update(refresh())
			if scenario == "interrupt after result" {
				requireQuit(t, next)
			} else if next != nil || m.ctx.Err() != nil {
				t.Fatal("preflight failure closed the review")
			}
			if n := posts.Load(); n != 0 {
				t.Fatalf("failed preflight caused %d POST requests", n)
			}
			drafts, err := store.Load(nil)
			if err != nil || len(drafts) != 1 || drafts[0].Key != key || drafts[0].Body != "Unsent answer" || drafts[0].Unconfirmed {
				t.Fatalf("reply not recoverable as definitely unsent: %+v, %v", drafts, err)
			}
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
