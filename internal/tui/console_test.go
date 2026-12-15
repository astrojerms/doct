package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestConsoleRefusedInput(t *testing.T) {
	m := discussion(t, "Question")
	enterField(t, m, "=Jo")
	deliver(t, m, runes("x"))
	// The console reports individual keys, even for one batch of text.
	m.console = &inputRead{}
	deliver(t, m, runes("+"))
	deliver(t, m, runes("-"))
	if m.current().Assignee != "Jo" {
		t.Fatal("refused replacement text cleared the assignment")
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc, Alt: true})
	deliver(t, m, runes("x"))
	if m.current().Status != "resolved" || !strings.Contains(m.View(), "Esc to resume") {
		t.Fatalf("commands should remain paused until Esc:\n%s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("-"))
	if m.current().Assignee != "" {
		t.Fatal("Esc did not restore commands")
	}
}

func TestConsoleInputDuringSave(t *testing.T) {
	m := discussion(t, "Question")
	enterField(t, m, "=Jo")
	m.console = &inputRead{}
	_, save := m.Update(runes("x"))
	if save == nil {
		t.Fatal("expected resolve to start")
	}
	deliver(t, m, runes("+"))
	deliver(t, m, save())
	deliver(t, m, runes("-"))
	if m.current().Assignee != "Jo" || !strings.Contains(m.View(), "Esc to resume") {
		t.Fatalf("save split a refused shortcut from its text:\n%s", m.View())
	}
}

func TestConsoleRefusedPanelInput(t *testing.T) {
	m := discussion(t, "Question")
	m.console = &inputRead{}
	deliver(t, m, runes("m"))
	deliver(t, m, runes("a")) // Ordinary message, not an approval request.
	deliver(t, m, runes("E"))
	if m.draft != nil || !strings.Contains(m.View(), "Esc to resume") {
		t.Fatalf("refused evidence should not edit the message:\n%s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if m.ctx.Err() == nil {
		t.Fatal("Ctrl+C did not quit while input was paused")
	}
}
