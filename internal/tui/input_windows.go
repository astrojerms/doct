package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// Bubble Tea splits native console reads into key events without exposing
// their boundaries. Only an explicit Esc can end a refused text entry.
func withTerminalInput(file *os.File, m *model) tea.ProgramOption {
	m.console = &inputRead{}
	return tea.WithInput(file)
}
