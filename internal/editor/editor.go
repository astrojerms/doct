// Package editor is the interactive local Markdown source editor.
package editor

import (
	"errors"
	"os"
	"strings"

	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/revisiontext"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

// Run opens only on the caller's terminal. In particular, never fall back to
// /dev/tty when one of the streams was redirected.
func Run(opts revision.Options) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("doct edit requires an interactive terminal on stdin and stdout")
	}
	m, err := openEditor(opts)
	if err != nil {
		return err
	}
	return runTerminal(m)
}

type model struct {
	file          *revision.Editor
	path          string
	draft         *buffer
	width, height int
	page          *pager
	prompt        string
	status        string
	problem       string
}

func openEditor(opts revision.Options) (*model, error) {
	file, err := revision.OpenEditor(opts)
	if err != nil {
		return nil, err
	}
	return &model{file: file, path: revisiontext.Safe(opts.Path), draft: newBuffer(file.Source())}, nil
}

const (
	discardQuit   = "Discard draft and quit?"
	discardReload = "Discard draft and reload?"
)

// Commands, typed runs and bracketed pastes are disjoint. In particular a
// pasted y cannot answer a discard prompt, even if it is the entire paste.
type key struct {
	kind  tea.KeyType
	text  string
	paste bool
}

func (m *model) handle(k key) (quit bool) {
	if m.tooSmall() {
		return !m.draft.dirty() && (k.kind == tea.KeyCtrlQ || k.kind == tea.KeyCtrlC)
	}
	if m.page != nil {
		if k.kind == tea.KeyEsc {
			m.page = nil
			m.status = "Back to editor"
		} else {
			m.page.scroll(k.kind, m.height-2)
		}
		return false
	}
	if m.prompt != "" {
		if k.paste {
			return false
		}
		switch {
		case k.kind == tea.KeyEsc || k.kind == tea.KeyCtrlC || strings.EqualFold(k.text, "n"):
			m.prompt, m.status = "", "Draft kept"
		case strings.EqualFold(k.text, "y"):
			if m.prompt == discardQuit {
				return true
			}
			m.prompt = ""
			m.reload()
		}
		return false
	}
	b := m.draft
	m.status = ""
	switch k.kind {
	case tea.KeyCtrlQ, tea.KeyCtrlC:
		if !b.dirty() {
			return true
		}
		m.prompt = discardQuit
	case tea.KeyCtrlR:
		if b.dirty() {
			m.prompt = discardReload
		} else {
			m.reload()
		}
	case tea.KeyCtrlD:
		c, err := m.file.Compare(m.snapshot())
		if err != nil {
			m.failure("Compare", err)
		} else {
			m.show("Disk vs draft", revisiontext.Compare(c))
		}
	case tea.KeyCtrlS:
		record, err := m.file.Save(m.snapshot())
		if err != nil {
			m.failure("Save", err)
			break
		}
		b.saved(m.file.Source())
		m.problem = ""
		m.status = "No changes"
		if record.Entry.ID != "" {
			m.status = "Saved  " + revisiontext.Safe(record.Entry.ID)
		}
	case tea.KeyCtrlG:
		info := "File: " + m.path + "\n\n" + help
		if m.problem != "" {
			info = m.problem + "\nDraft kept. Check the original file and review, then compare or reload. Reapply edits manually after reload.\n\n" + info
		}
		m.show("Keyboard help", info)
	case tea.KeyUp:
		b.vertical(-1)
	case tea.KeyDown:
		b.vertical(1)
	case tea.KeyPgUp:
		b.vertical(-m.bodyHeight())
	case tea.KeyPgDown:
		b.vertical(m.bodyHeight())
	case tea.KeyLeft:
		b.left()
	case tea.KeyRight:
		b.right()
	case tea.KeyHome:
		b.home()
	case tea.KeyEnd:
		b.end()
	case tea.KeyCtrlHome:
		b.start()
	case tea.KeyCtrlEnd:
		b.finish()
	case tea.KeyBackspace, tea.KeyCtrlH:
		b.backspace()
	case tea.KeyDelete:
		b.delete()
	case tea.KeyEnter, tea.KeyCtrlJ, tea.KeyTab, tea.KeyRunes:
		if k.kind == tea.KeyTab {
			k.text = "\t"
		} else if k.kind != tea.KeyRunes {
			k.text = "\n"
		}
		if err := b.insert(k.text); err != nil {
			m.failure("Insert", err)
		}
	}
	return false
}

func (m *model) snapshot() []byte {
	if !m.draft.dirty() {
		return m.file.Source()
	}
	return m.draft.bytes()
}

func (m *model) reload() {
	if err := m.file.Reload(); err != nil {
		m.failure("Reload", err)
		return
	}
	m.draft = newBuffer(m.file.Source())
	m.status, m.problem = "Reloaded", ""
}

func (m *model) failure(action string, err error) {
	m.problem = action + " failed: " + revisiontext.Safe(err.Error())
	m.status = m.problem
}

const help = `Arrows        Move by character or line
Home / End    Line start / end
Ctrl+Home / Ctrl+End   File start / end
PgUp / PgDn   Move by a screen
Enter / Tab   Insert a line break / tab
Backspace     Remove previous character
Delete        Remove next character

Ctrl+D   Compare disk (-) to draft (+)
Ctrl+S   Save Markdown. Changes keep both versions and referenced granted images in private local history.
Ctrl+R   Reload disk; discards your draft only after confirmation and a successful read.
Ctrl+Q   Quit. Nothing saves automatically.
Esc      Cancel a prompt or return from a page.

If disk changed, compare first. Reload and reapply your correction. No forced overwrite.`
