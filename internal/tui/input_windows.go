package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// The Windows console supplies native key events, not ANSI input.
func withTerminalInput(file *os.File, _ *model) tea.ProgramOption {
	return tea.WithInput(file)
}
