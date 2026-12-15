package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

type terminalInput struct {
	*os.File
	model *model
}

func (in *terminalInput) handoff(m *model) *terminalInput {
	return &terminalInput{File: in.File, model: m}
}

// Bubble Tea splits native console reads into key events without exposing
// their boundaries. Only an explicit Esc can end a refused text entry.
func (in *terminalInput) option() tea.ProgramOption {
	in.model.console = &inputRead{}
	return tea.WithInput(in.File)
}
