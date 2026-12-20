package tui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

func TestConcurrentDraftRecovery(t *testing.T) {
	for _, action := range []string{"discard", "cancel", "clear", "edit", "post"} {
		t.Run(action, func(t *testing.T) {
			privateHome(t)
			target := discussion(t, "opening").target
			open := func() *model { return profileModel(t, target, "Ada") }
			deliver(t, open(), runes("rAnswer"))
			a, b := open(), open()
			deliver(t, a, runes("B"))
			if action != "discard" {
				deliver(t, a, runes("r"))
			}
			deliver(t, b, runes("B"))
			deliver(t, b, runes("r"))
			deliver(t, b, runes(" from B"))
			deliver(t, b, tea.KeyMsg{Type: tea.KeyCtrlC})

			// A still sees the original draft, not B's newer checkpoint.
			want := map[string]bool{"Answer from B": false}
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			switch action {
			case "discard":
				deliver(t, a, runes("d"))
			case "cancel":
				deliver(t, a, tea.KeyMsg{Type: tea.KeyEsc})
			case "clear":
				deliver(t, a, tea.KeyMsg{Type: tea.KeyCtrlU})
			case "edit":
				deliver(t, a, runes(" from A"))
				deliver(t, a, runes("!"))
				want["Answer from A!"] = false
			case "post":
				deliver(t, a, enter)
			}

			fresh := open()
			deliver(t, fresh, runes("B"))
			if len(fresh.saved) != len(want) {
				t.Fatalf("saved drafts: %+v, want bodies and uncertainty %v", fresh.saved, want)
			}
			for _, d := range fresh.saved {
				if uncertain, ok := want[d.Body]; !ok || d.Unconfirmed != uncertain {
					t.Fatalf("unexpected draft: %+v, remaining %v", d, want)
				}
				delete(want, d.Body)
			}
			messages := fresh.current().Messages
			if len(messages) != 1 {
				t.Fatalf("unexpected post: %+v", messages)
			}
			if (action == "discard" || action == "post") && !strings.Contains(a.View(), "Draft changed") {
				t.Fatal(a.View())
			}
		})
	}
}

func TestConcurrentDraftSenders(t *testing.T) {
	privateHome(t)
	target := discussion(t, "opening").target
	a := profileModel(t, target, "Ada")
	deliver(t, a, runes("rAnswer"))
	b := profileModel(t, target, "Ada")
	deliver(t, b, runes("B"))
	deliver(t, b, runes("r"))

	// B sends an older copy while A's request is pending. B succeeds,
	// then the thread closes before A can post.
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	_, send := a.Update(enter)
	if send == nil {
		t.Fatal("no submission")
	}
	deliver(t, b, enter)
	deliver(t, b, runes("x"))
	result := send().(appliedMsg)
	if !result.unsent || !errors.Is(result.err, session.ErrStale) {
		t.Fatalf("expected rejected reply: %v", result.err)
	}
	deliver(t, a, result)
	if a.draft == nil || a.draft.Body != "Answer" || a.draft.unconfirmed {
		t.Fatal("rejected sender lost its editable text or marked it unconfirmed")
	}
	deliver(t, b, runes("x")) // Reopen the original thread.

	fresh := profileModel(t, target, "Ada")
	deliver(t, fresh, runes("B"))
	if got := fresh.current().Messages; len(got) != 2 || got[1].Body != "Answer" {
		t.Fatalf("wrong replies: %+v", got)
	}
	requireScreen(t, fresh, "No saved drafts")
}

// Hold the actual discard behind a channel rather than a kernel lock so
// synctest can tell when shutdown is blocked on the outstanding receipt.
type heldDraftStore struct {
	*preferences.Terminal
	started, release, done chan struct{}
}

func (s heldDraftStore) Discard(d preferences.Draft) error {
	close(s.started)
	defer close(s.done)
	<-s.release
	return s.Terminal.Discard(d)
}

func acceptHeldReply(t *testing.T, m *model, receipt appliedMsg) (heldDraftStore, tea.Cmd) {
	t.Helper()
	store := heldDraftStore{m.draft.store, make(chan struct{}), make(chan struct{}, 1), make(chan struct{})}
	t.Cleanup(func() { close(store.release) })
	receipt.checkpoint.store = store
	_, discard := m.Update(receipt)
	if discard == nil {
		t.Fatal("accepted reply did not schedule its checkpoint cleanup")
	}
	synctest.Wait()
	select {
	case <-store.started:
	default:
		t.Fatal("cleanup did not start on acceptance without command delivery")
	}
	return store, discard
}

// Simulate Bubble Tea dropping the old program's command. Only final
// terminal shutdown should wait for the blocked discard.
func (s heldDraftStore) finishRun(t *testing.T, final *model) {
	t.Helper()
	closed := make(chan struct{})
	go func() {
		final.finishRun()
		close(closed)
	}()
	synctest.Wait()
	select {
	case <-closed:
		t.Error("terminal exited before the accepted checkpoint settled")
	default:
	}
	s.release <- struct{}{}
	<-closed
	select {
	case <-s.done:
	default:
		t.Fatal("terminal returned without completing the discard")
	}
}

func TestAcceptedStandaloneReplyRetiresCheckpointAfterRevocation(t *testing.T) {
	privateHome(t)
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	held, revoke := make(chan struct{}), make(chan struct{}, 1)
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/document":
			if reads.Add(1) == 2 {
				close(held)
				<-revoke
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeQuitReplySnapshot(w, "open", "r")
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
			w.Write([]byte(`{"document_id":"A","instance":"live","revision":"r","path":"plan.md","thread":{"id":"t","status":"open","location":{"state":"detached"}}}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	defer close(revoke)
	m := profileModel(t, server.URL, "Ada")
	deliver(t, m, runes("rPublished"))
	_, refresh := m.Update(connectionMsg{true})
	if refresh == nil {
		t.Fatal("expected a separate refresh")
	}
	refreshed := make(chan tea.Msg, 1)
	go func() { refreshed <- refresh() }()
	select {
	case <-held:
	case msg := <-refreshed:
		t.Fatalf("refresh settled before reaching the held request: %T", msg)
	}
	_, submit := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if submit == nil {
		t.Fatal("expected a reply submission during refresh")
	}
	receipt := submit().(appliedMsg)
	if receipt.err != nil || receipt.unsent || receipt.checkpoint == nil {
		t.Fatalf("saved reply was not accepted: %+v", receipt)
	}

	synctest.Test(t, func(t *testing.T) {
		store, discard := acceptHeldReply(t, m, receipt)
		revoke <- struct{}{}
		_, quit := m.Update(<-refreshed)
		requireQuit(t, quit)
		if !errors.Is(m.fatal, session.ErrAccess) || m.View() != "" {
			t.Fatal("obsolete refresh did not hide the revoked view immediately")
		}
		store.finishRun(t, m)
		if _, cmd := m.Update(discard()); cmd != nil || m.View() != "" {
			t.Fatal("late cleanup affected the revoked review")
		}
	})
	fresh := profileModel(t, server.URL, "Ada")
	deliver(t, fresh, runes("B"))
	requireScreen(t, fresh, "No saved drafts")
}

func TestAcceptedWorkspaceReplyRetiresCheckpointAfterHandoff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		leave   tea.Msg
		replace bool
	}{
		{"switch document", tea.KeyMsg{Type: tea.KeyCtrlW}, false},
		{"document unavailable", watchedView{err: catalog.ErrUnavailable}, false},
		{"workspace revoked", watchedView{err: session.ErrAccess}, false},
		{"peer replaces checkpoint", tea.KeyMsg{Type: tea.KeyCtrlW}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/d/A/api/document":
					writeQuitReplySnapshot(w, "open", "r")
				case r.Method == http.MethodPost && r.URL.Path == "/d/A/api/threads":
					w.Write([]byte(`{"document_id":"A","instance":"live","revision":"r","path":"plan.md","thread":{"id":"t","status":"open","location":{"state":"detached"}}}`))
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			m := workspaceReply(t, server.URL, nil)
			v, key := m.view, m.draft.record.Key
			_, submit := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if submit == nil {
				t.Fatal("expected a workspace reply submission")
			}
			receipt := submit().(appliedMsg)
			if receipt.err != nil || receipt.unsent {
				t.Fatalf("workspace reply was not accepted: %+v", receipt)
			}
			synctest.Test(t, func(t *testing.T) {
				store, discard := acceptHeldReply(t, m, receipt)
				final := m
				if loss, ok := tc.leave.(watchedView); ok && errors.Is(loss.err, session.ErrAccess) {
					_, quit := m.Update(loss)
					requireQuit(t, quit)
					if m.View() != "" || m.next != nil {
						t.Fatal("revocation retained a view while storage was blocked")
					}
				} else {
					leaveWorkspaceView(t, m, tc.leave)
					if tc.replace {
						peer := openWorkspaceView(t, m.work, v)
						chooseWorkspaceDraft(t, peer, key, "r")
						requireScreen(t, peer, "Unconfirmed", "Unsent")
						deliver(t, peer, runes(" with more detail"))
					}
					final = m.next
					_, quit := final.Update(runes("q"))
					requireQuit(t, quit)
				}

				store.finishRun(t, final)

				client, err := workspace.Open(server.URL)
				if err != nil {
					t.Fatal(err)
				}
				reopened := &workspaceState{client: client, target: server.URL, author: m.author}
				defer reopened.close()
				fresh := openWorkspaceView(t, reopened, v)
				fresh.Update(runes("B"))
				deliver(t, fresh, snapshotMsg{view: v})
				if tc.replace {
					requireScreen(t, fresh, "Saved draft 1/1", "Unsent with more detail")
				} else {
					requireScreen(t, fresh, "No saved drafts")
				}

				result := discard()
				notice := fresh.notice
				if _, cmd := fresh.Update(result); cmd != nil || fresh.notice != notice {
					t.Fatal("cleanup result affected the reopened review")
				}
				m.Update(result)
			})
		})
	}
}

func TestNewerDraftDuringPost(t *testing.T) {
	privateHome(t)
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	local := discussion(t, "opening")
	posted, release := make(chan struct{}), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/document":
			view, err := session.Read(t.Context(), local.target)
			if err != nil {
				t.Error(err)
				http.Error(w, "read failed", http.StatusInternalServerError)
				return
			}
			view.Instance = "server"
			json.NewEncoder(w).Encode(view)
		case r.Method == http.MethodPost && r.URL.Path == "/api/threads":
			close(posted)
			<-release
			var action session.Action
			if err := json.NewDecoder(r.Body).Decode(&action); err != nil {
				t.Error(err)
				http.Error(w, "invalid action", http.StatusBadRequest)
				return
			}
			action.Instance = ""
			result, err := session.LocalApply(local.target, action)
			if err != nil {
				t.Error(err)
				http.Error(w, "write failed", http.StatusInternalServerError)
				return
			}
			json.NewEncoder(w).Encode(result)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	defer close(release)
	a := profileModel(t, server.URL, "Ada")
	deliver(t, a, runes("rAnswer"))
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	_, send := a.Update(enter)
	if send == nil {
		t.Fatal("no submission")
	}
	receipt := make(chan tea.Msg, 1)
	go func() { receipt <- send() }()
	select {
	case <-posted:
	case msg := <-receipt:
		t.Fatalf("submission settled before POST: %+v", msg)
	}

	// Another terminal cannot resend the now-uncertain record but can edit
	// its own checkpoint. The successful POST must not discard that edit.
	b := profileModel(t, server.URL, "Ada")
	deliver(t, b, runes("B"))
	deliver(t, b, runes("r"))
	requireScreen(t, b, "Unconfirmed", "Answer")
	if _, cmd := b.Update(enter); cmd != nil {
		t.Fatal("interrupted checkpoint could be posted twice")
	}
	deliver(t, b, runes(" with more detail"))
	release <- struct{}{}
	deliver(t, a, <-receipt)

	fresh := profileModel(t, server.URL, "Ada")
	deliver(t, fresh, runes("B"))
	if got := fresh.current().Messages; len(got) != 2 || got[1].Body != "Answer" {
		t.Fatalf("wrong reply posted: %+v", got)
	}
	if len(fresh.saved) != 1 || fresh.saved[0].Body != "Answer with more detail" || !fresh.saved[0].Unconfirmed {
		t.Fatalf("successful post lost another terminal's work: %+v", fresh.saved)
	}
}
