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

func TestConsoleInputDuringDraftSave(t *testing.T) {
	for _, tc := range []struct {
		name, draft, blocked string
	}{
		{"reply then replacement", "rAnswer", "+"},
		{"completion then request", "mncChecked", "Q"},
		{"approval then palette", "mnaChecked", ":"},
		{"replacement then evidence", "+New passage", "mna"},
		{"edit then reply", "mE!", "r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := discussion(t, "Question")
			enterField(t, m, "QAda")
			enterField(t, m, "Checks?")
			enterField(t, m, "=Jo")
			m.console = &inputRead{}
			deliver(t, m, runes(tc.draft))
			_, save := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if save == nil {
				t.Fatal("expected draft submission")
			}
			for _, key := range tc.blocked {
				deliver(t, m, runes(string(key)))
			}
			deliver(t, m, save())
			deliver(t, m, runes("-"))
			deliver(t, m, runes(" item"))
			if got := m.current().Assignee; got != "Jo" {
				t.Fatalf("refused text changed assignee from Jo to %q", got)
			}
			if !strings.Contains(m.View(), "Esc to resume") {
				t.Fatalf("missing resume instructions:\n%s", m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			deliver(t, m, runes("-"))
			if m.current().Assignee != "" {
				t.Fatal("deliberate unassignment ignored after Esc")
			}
		})
	}
}

func TestConsoleNonEntryDuringDraftSave(t *testing.T) {
	m := discussion(t, "Question")
	enterField(t, m, "=Jo")
	m.console = &inputRead{}
	deliver(t, m, runes("rAnswer"))
	_, save := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if save == nil {
		t.Fatal("expected reply submission")
	}
	deliver(t, m, runes("j"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("+")})
	deliver(t, m, save())
	deliver(t, m, runes("-"))
	if m.current().Assignee != "" {
		t.Fatal("navigation or pasted text paused independent commands")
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
