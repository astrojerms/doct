package tui

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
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
