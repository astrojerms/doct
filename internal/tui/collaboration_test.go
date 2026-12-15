package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestReviewRequestIsNotAReplyOrDecision(t *testing.T) {
	m := discussion(t, "Review this, @Ada")
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	enterField(t, m, "=Ada")
	deliver(t, m, runes("i"))
	if v := m.View(); !strings.Contains(v, "Assigned to Ada") || !strings.Contains(v, "mention @Ada") {
		t.Fatal(v)
	}
	deliver(t, m, enter)
	deliver(t, m, runes("-"))
	enterField(t, m, "QAda")
	enterField(t, m, "Who checked?")
	request := m.current().Messages[1]
	enterField(t, m, "rapproved")
	enterField(t, m, "+replacement")
	deliver(t, m, runes("x"))
	deliver(t, m, runes("S"))
	if v := m.View(); !strings.Contains(v, "outstanding") || !strings.Contains(v, request.ID) || !strings.Contains(v, "resolved") {
		t.Fatal(v)
	}
	deliver(t, m, enter)
	deliver(t, m, runes("ma"))
	if m.draft != nil || strings.Contains(m.View(), "a Approve") {
		t.Fatal("answered a resolved discussion")
	}
	deliver(t, m, esc)
	deliver(t, m, runes("x"))
	deliver(t, m, runes("In")) // Mention then request; unassignment removed its own reason.
	if v := m.View(); !strings.Contains(v, "Who checked?") || !strings.Contains(v, request.ID) {
		t.Fatal(v)
	}
	deliver(t, m, enter)
	deliver(t, m, runes("m"))
	if v := m.View(); !strings.Contains(v, "a Approve") || strings.Contains(v, "E Edit") {
		t.Fatal(v)
	}
	enterField(t, m, "aI checked the worker")
	thread := m.current()
	if thread.Assignee != "" || len(thread.Messages) != 4 || thread.Status != "open" || thread.Suggestions[0].Status != "pending" || m.view.Markdown != "Passage" {
		t.Fatalf("approval changed unrelated state: %+v", thread)
	}
	answer := thread.Messages[3]
	if answer.Response == nil || answer.Response.RequestID != request.ID || answer.Response.Outcome != "approve" || answer.Body != "I checked the worker" {
		t.Fatalf("wrong evidence: %+v", answer)
	}
	deliver(t, m, runes("S"))
	if v := m.View(); !strings.Contains(v, "approve") || !strings.Contains(v, answer.ID) || !strings.Contains(v, request.ID) {
		t.Fatal(v)
	}
	if err := os.WriteFile(m.target, []byte("Passage\n\nNew paragraph"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if v := m.View(); !strings.Contains(v, "stale") || !strings.Contains(v, answer.ID) {
		t.Fatal(v)
	}
}

func TestProposalRequiresContiguousDiffAndDistinctConfirmation(t *testing.T) {
	m := discussion(t, "question")
	const hostile = "<script>\r\n\x1b]52;c;bad\a\u202e"
	replacement := hostile + strings.Repeat("review me ", 80) + "final text"
	deliver(t, m, runes("+"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(replacement)})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, tea.WindowSizeMsg{Width: 44, Height: 10})
	deliver(t, m, runes("pa")) // Opening a panel in a burst is not reviewing the diff.
	if v := m.View(); strings.Contains(v, "y confirm") || !strings.Contains(v, "Space next page") {
		t.Fatal(v)
	}
	deliver(t, m, runes("G"))
	if v := m.View(); !strings.Contains(v, "final text") || strings.Contains(v, "a Accept") {
		t.Fatal(v)
	}
	deliver(t, m, runes("ay"))
	if strings.Contains(m.View(), "y confirm") {
		t.Fatal("skipped from first to last page")
	}
	sawEscaped := false
	for range 20 {
		deliver(t, m, tea.KeyMsg{Type: tea.KeySpace})
		v := m.View()
		if strings.ContainsAny(v, "\a\u202e") || strings.Contains(v, "\x1b]") {
			t.Fatal("proposal emitted terminal controls")
		}
		sawEscaped = sawEscaped || strings.Contains(v, `+ "<script>\r\n\x1b]52;c;bad\a\u202e`)
		if strings.Contains(v, "a Accept") {
			break
		}
	}
	deliver(t, m, runes("ay"))
	if v := m.View(); !sawEscaped || !strings.Contains(v, "Accept proposal?") || !strings.Contains(v, "y confirm") {
		t.Fatal(v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("y")})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if v, err := session.LocalView(m.target); err != nil || v.Markdown != "Passage" || v.Threads[0].Suggestions[0].Status != "pending" {
		t.Fatalf("cancelled proposal applied: %v", err)
	}
}

func TestDeleteOneOccurrenceAndRejectStaleNeighbor(t *testing.T) {
	const prefix = "é go\r\n"
	m := localModel(t, prefix+"go")
	enterField(t, m, "Gvhcsecond")
	enterField(t, m, "+first proposal")
	enterField(t, m, "+")
	if v := m.View(); !strings.Contains(v, "y propose deletion") {
		t.Fatal(v)
	}
	deliver(t, m, runes("y"))
	selected := m.current().Suggestions[1].ID
	deliver(t, m, runes("Sn"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); !strings.Contains(v, selected) || !strings.Contains(v, "bytes [7,9)") || !strings.Contains(v, `+ "" (deletion)`) {
		t.Fatal(v)
	}
	deliver(t, m, runes("a"))
	deliver(t, m, runes("y"))
	if v, err := session.LocalView(m.target); err != nil || v.Markdown != prefix || v.Threads[0].Suggestions[0].Status != "pending" || v.Threads[0].Suggestions[1].Status != "accepted" {
		t.Fatalf("incorrect acceptance: %v\n%s", err, m.View())
	}
	deliver(t, m, runes("p"))
	if v := m.View(); !strings.Contains(v, "stale") || strings.Contains(v, "a Accept") || !strings.Contains(v, "r Reject") {
		t.Fatal(v)
	}
	deliver(t, m, runes("a"))
	deliver(t, m, runes("y"))
	deliver(t, m, runes("r"))
	deliver(t, m, runes("y"))
	if m.current().Suggestions[0].Status != "rejected" || m.view.Markdown != prefix {
		t.Fatal(m.View())
	}
}

func TestMoveToIdenticalOccurrenceInvalidatesReviewAndDecision(t *testing.T) {
	m := localModel(t, "go go")
	enterField(t, m, "$vhcsecond")
	enterField(t, m, "QAda")
	enterField(t, m, "Who tested?")
	enterField(t, m, "mncI did")
	enterField(t, m, "+change")
	deliver(t, m, runes("p"))
	if !strings.Contains(m.View(), "a Accept") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("a"))
	start := 0
	if _, err := session.LocalApply(m.target, session.Action{
		Op: "reattach", ID: m.current().ID, Start: &start, Quote: "go",
	}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("y"))
	if v := m.View(); !strings.Contains(v, "Action stale") || m.view.Markdown != "go go" {
		t.Fatal(v)
	}
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, esc)
	deliver(t, m, runes("S"))
	if v := m.View(); !strings.Contains(v, "stale · complete") || !strings.Contains(v, "I did") {
		t.Fatal(v)
	}
	deliver(t, m, esc)
	deliver(t, m, runes("p"))
	if v := m.View(); strings.Contains(v, "a Accept") || !strings.Contains(v, "stale: moved") || !strings.Contains(v, "r Reject") {
		t.Fatal(v)
	}
}

func TestProposalGuardRaceAndRecoveryOfUnsentEvidence(t *testing.T) {
	m := discussion(t, "question")
	enterField(t, m, "QAda")
	enterField(t, m, "What changed?")
	enterField(t, m, "+new text")
	intervene := func() {
		t.Helper()
		if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: m.current().ID, Author: "Jo", Body: "Other evidence"}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, m, runes("mncUnsent evidence"))
	intervene()
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, esc)
	deliver(t, m, runes("R"))
	if v := m.View(); !strings.Contains(v, "Unsent evidence") || len(m.current().Messages) != 3 {
		t.Fatal(v)
	}
	deliver(t, m, esc)
	deliver(t, m, runes("p"))
	if !strings.Contains(m.View(), "a Accept") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("a"))
	intervene() // The event has not arrived, but the locked guard must fail.
	deliver(t, m, runes("y"))
	deliver(t, m, runes("y"))
	if v := m.View(); !strings.Contains(v, "Action stale") || m.view.Markdown != "Passage" || m.current().Suggestions[0].Status != "pending" || len(m.current().Messages) != 4 {
		t.Fatal(v)
	}
}

func TestRemoteProposalAndAgentShortcutsRespectRoles(t *testing.T) {
	local := discussion(t, "question")
	enterField(t, local, "+proposed")
	for _, tc := range []struct {
		name           string
		actor          *session.Actor
		reject, accept bool
	}{
		{"open", nil, true, false},
		{"reader", &session.Actor{Name: "Ada", Role: "reader"}, false, false},
		{"editor", &session.Actor{Name: "Ada", Role: "editor"}, true, false},
		{"writer", &session.Actor{Name: "Ada", Role: "editor", SourceWrite: true}, true, true},
		{"agent", &session.Actor{Name: "Ada", Role: "proposer", Agent: true}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newModel(t.Context(), "https://localhost", "Fake")
			m.streaming = true
			v := local.view
			v.Actor, v.Instance = tc.actor, "live"
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, runes("p"))
			if screen := m.View(); strings.Contains(screen, "a Accept") != tc.accept || strings.Contains(screen, "r Reject") != tc.reject || strings.Contains(screen, "local editor") == tc.accept {
				t.Fatal(screen)
			}
			if !tc.accept {
				deliver(t, m, runes("a"))
				if strings.Contains(m.View(), "y confirm") {
					t.Fatal("unauthorized acceptance shortcut")
				}
			}
			if !tc.reject {
				deliver(t, m, runes("r"))
				if strings.Contains(m.View(), "y confirm") {
					t.Fatal("unauthorized rejection shortcut")
				}
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				for _, key := range []string{"=", "-", "Q", "x", "v", "H"} {
					if cmd := m.command(key); cmd != nil || m.draft != nil {
						t.Fatalf("unauthorized shortcut %q", key)
					}
				}
			}
		})
	}
}
