package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestConcurrentDraftRecovery(t *testing.T) {
	for _, action := range []string{"discard", "cancel", "clear", "edit", "post", "failed send"} {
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
			case "failed send":
				_, send := a.Update(enter)
				if send == nil {
					t.Fatal("no submission")
				}
				deliver(t, a, appliedMsg{err: errors.New("connection lost")})
				deliver(t, a, enter) // A second Enter must not retry an uncertain send.
				want["Answer"] = true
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
			if action == "post" {
				if len(messages) != 2 || messages[1].Body != "Answer" {
					t.Fatalf("wrong reply posted: %+v", messages)
				}
			} else if len(messages) != 1 {
				t.Fatalf("unexpected post: %+v", messages)
			}
			if action == "discard" && !strings.Contains(a.View(), "Draft changed") {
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
	if !errors.Is(result.err, session.ErrStale) {
		t.Fatalf("expected rejected reply: %v", result.err)
	}
	deliver(t, a, result)
	deliver(t, b, runes("x")) // Reopen the original thread.

	fresh := profileModel(t, target, "Ada")
	deliver(t, fresh, runes("B"))
	if got := fresh.current().Messages; len(got) != 2 || got[1].Body != "Answer" {
		t.Fatalf("wrong replies: %+v", got)
	}
	if len(fresh.saved) != 1 || fresh.saved[0].Body != "Answer" {
		t.Fatalf("lost rejected sender's draft: %+v", fresh.saved)
	}
}

func TestNewerDraftDuringPost(t *testing.T) {
	privateHome(t)
	target := discussion(t, "opening").target
	a := profileModel(t, target, "Ada")
	deliver(t, a, runes("rAnswer"))
	_, send := a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if send == nil {
		t.Fatal("no submission")
	}
	// Another terminal edits the unconfirmed checkpoint while A is posting.
	b := profileModel(t, target, "Ada")
	deliver(t, b, runes("B"))
	deliver(t, b, runes("r"))
	deliver(t, b, runes(" with more detail"))
	deliver(t, a, send())

	fresh := profileModel(t, target, "Ada")
	deliver(t, fresh, runes("B"))
	if got := fresh.current().Messages; len(got) != 2 || got[1].Body != "Answer" {
		t.Fatalf("wrong reply posted: %+v", got)
	}
	if len(fresh.saved) != 1 || fresh.saved[0].Body != "Answer with more detail" || !fresh.saved[0].Unconfirmed {
		t.Fatalf("successful post lost another terminal's work: %+v", fresh.saved)
	}
}
