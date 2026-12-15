package tui

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestMessageFocusSurvivesFilters(t *testing.T) {
	for _, tc := range []struct{ name, selection, filter string }{
		{"status", "Sn", "s"},
		{"author", "In", "fAda"},
		{"assignee", "Sn", "aJo"},
		{"clear", "/Which", "C"},
		{"clear search", "/Which", "/"},
		{"source hit", "Sn", "/Passage"},
		{"quote hit", "Sn", "s/Passage"},
		{"unread", "Sn", "w"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := twoRequests(t)
			if tc.filter == "aJo" {
				enterField(t, m, "=Jo")
			}
			second := m.current().Messages[1].ID
			enterField(t, m, tc.selection)
			switch tc.filter {
			case "w":
				// An intervening reply makes the visited thread unread again.
				enterField(t, m, "rChecking now")
				deliver(t, m, runes("w"))
			case "/":
				deliver(t, m, runes("/"))
				deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			case "s", "C":
				deliver(t, m, runes(tc.filter))
			default:
				enterField(t, m, tc.filter)
			}
			enterField(t, m, "maChecks passed")
			if m.current() == nil {
				t.Fatal(m.View())
			}
			messages := m.current().Messages
			answer := messages[len(messages)-1].Response
			if answer == nil || answer.RequestID != second || answer.Outcome != "approve" {
				t.Fatalf("selected %s, recorded %+v", second, answer)
			}
		})
	}
}

func TestMessageFocusFollowsExplicitNavigation(t *testing.T) {
	m := twoRequests(t)
	first, second := m.current().Messages[0].ID, m.current().Messages[1].ID
	enterField(t, m, "Sn")
	enterField(t, m, "/Who")
	deliver(t, m, runes("m"))
	if m.panel == nil || m.panel.id != first {
		t.Fatalf("did not follow the matching message: %s", m.View())
	}
	deliver(t, m, runes("na"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("Cm"))
	if m.panel == nil || m.panel.id != second {
		t.Fatalf("lost the newly selected answer target: %s", m.View())
	}
}

func TestMessageFocusSurvivesDisplayAndReplyRecovery(t *testing.T) {
	privateHome(t)
	m := twoRequests(t)
	second := m.current().Messages[1].ID
	deliver(t, profileModel(t, m.target, "Ada"), runes("rChecking now"))
	m = profileModel(t, m.target, "")
	enterField(t, m, "Sn")
	enterField(t, m, "AAda")
	deliver(t, m, runes("tm"))
	if m.panel == nil || m.panel.id != second {
		t.Errorf("display change moved the selection: %s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	enterField(t, m, "Sn")
	deliver(t, m, runes("B"))
	deliver(t, m, runes("r"))
	if m.draft == nil || m.draft.Body != "Checking now" {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("m"))
	if m.panel == nil || m.panel.id != second {
		t.Fatalf("restoring a reply moved the selection: %s", m.View())
	}
}

func TestMessageFocusLostRequiresReselection(t *testing.T) {
	for _, loss := range []string{"message", "review", "filtered out"} {
		t.Run(loss, func(t *testing.T) {
			m := twoRequests(t)
			first := m.current().Messages[0].ID
			enterField(t, m, "Sn")
			v := m.view
			switch loss {
			case "message":
				v.Threads = []session.Thread{*m.current()}
				v.Threads[0].Messages = v.Threads[0].Messages[:1]
				m.install(v)
			case "review":
				v.DocumentID = "replacement"
				m.install(v)
			case "filtered out":
				deliver(t, m, runes("ss")) // Only resolved threads.
			}
			deliver(t, m, runes("Csm"))
			if m.panel != nil {
				t.Fatalf("filters silently selected another message: %s", m.View())
			}
			if loss == "message" && !strings.Contains(m.View(), "choose again") {
				t.Fatal(m.View())
			}
			deliver(t, m, runes("]m"))
			if m.panel == nil || m.panel.id != first {
				t.Fatalf("explicit thread selection did not reset message focus: %s", m.View())
			}
		})
	}
}
