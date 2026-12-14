package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

type draft struct {
	session.Action
	stale bool
}

func (m *model) keys(k tea.KeyMsg) tea.Cmd {
	if k.Type == tea.KeyCtrlC {
		return tea.Quit
	}
	if k.Alt || m.task != "" {
		return nil
	}
	if k.Type == tea.KeyRunes {
		// One terminal read can contain a whole sequence of commands followed
		// by the start of a message. Pasted text is never a command sequence.
		for i, r := range k.Runes {
			if m.draft != nil {
				m.draft.Body += string(k.Runes[i:])
				return nil
			}
			if k.Paste {
				return nil
			}
			if cmd := m.command(string(r)); cmd != nil {
				return cmd
			}
		}
		return nil
	}
	if m.draft != nil {
		return m.compose(k.Type)
	}
	return m.command(k.String())
}

func (m *model) compose(key tea.KeyType) tea.Cmd {
	d := m.draft
	switch key {
	case tea.KeyEsc:
		m.notice = "Cancelled"
		if d.stale && d.Body != "" {
			m.kept[d.Op] = d.Body
			m.notice = "Draft kept; select again with v then c"
			if d.Op == "reply" {
				m.notice = "Draft kept; choose a thread and press r"
			}
		}
		m.mark, m.draft = nil, nil
	case tea.KeyEnter, tea.KeyCtrlJ:
		if d.stale {
			return nil
		}
		if strings.TrimSpace(d.Body) == "" {
			m.notice = "Message cannot be blank"
			return nil
		}
		return m.submit(d.Action)
	case tea.KeySpace:
		d.Body += " "
	case tea.KeyBackspace, tea.KeyCtrlH:
		if d.Body != "" {
			g := uniseg.NewGraphemes(d.Body)
			for g.Next() {
				if start, end := g.Positions(); end == len(d.Body) {
					d.Body = d.Body[:start]
					break
				}
			}
		}
	}
	return nil
}

func (m *model) command(key string) tea.Cmd {
	if key == "q" {
		return tea.Quit
	}
	if key == "?" || m.help && key == "esc" {
		m.help, m.helpTop = !m.help, 0
		return nil
	}
	if m.help {
		m.helpTop = scroll(key, m.helpTop, max(0, len(m.helpLines())-max(0, m.height-4)))
		return nil
	}
	if len(m.rows) == 0 {
		return nil
	}
	m.notice = ""
	switch key {
	case "esc":
		m.mark, m.threads = nil, false
	case "tab":
		m.mark, m.threads = nil, !m.threads
	case "t":
		m.raw = !m.raw
		m.reflow()
		if m.threads && m.current() != nil {
			m.cycle(0)
		}
	case "v":
		m.threads = false
		if cell(m.rows, m.cursor).Start < 0 {
			m.notice = "Select mapped text, or press t for raw source"
			break
		}
		start := m.cursor
		m.mark = &start
	case "c", "H":
		if m.mark == nil {
			m.notice = "Use v to select a passage first"
			break
		}
		start, end, err := m.rows.Range(m.mark.row, m.mark.col, m.cursor.row, m.cursor.col)
		if err != nil {
			m.notice = err.Error()
			break
		}
		a := m.action("comment")
		a.Start, a.Quote = &start, m.view.Markdown[start:end]
		if key == "H" {
			a.Op = "highlight"
			return m.submit(a)
		}
		m.beginDraft(a)
	case "[", "]", "r", "x":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			break
		}
		t := m.current()
		if t == nil {
			m.notice = "No threads"
			break
		}
		switch key {
		case "[":
			m.cycle(-1)
		case "]":
			m.cycle(1)
		case "r":
			if t.Status != "open" {
				m.notice = "Thread resolved; x to reopen"
				break
			}
			a := m.action("reply")
			a.ID = t.ID
			m.beginDraft(a)
		case "x":
			a := m.action("resolve")
			if t.Status == "resolved" {
				a.Op = "reopen"
			}
			a.ID, a.Author = t.ID, ""
			return m.submit(a)
		}
	case "e":
		return m.edit()
	default:
		if m.threads {
			m.threadTop = scroll(key, m.threadTop, m.lastThreadPage())
		} else {
			m.move(key)
		}
	}
	return nil
}

func (m *model) action(op string) session.Action {
	return session.Action{Op: op, Author: m.author, Revision: m.view.Revision, Instance: m.view.Instance}
}

func (m *model) beginDraft(a session.Action) {
	a.Body = m.kept[a.Op]
	delete(m.kept, a.Op)
	m.draft = &draft{Action: a}
}

func (m *model) edit() tea.Cmd {
	if m.remote {
		m.notice = "Editor is local only"
		return nil
	}
	p := m.cursor
	if m.mark != nil && m.mark.before(p) {
		p = *m.mark
	}
	offset := cell(m.rows, p).Start
	if t := m.current(); m.threads && t != nil && t.Location.State == "attached" {
		offset = *t.Location.Start
	}
	if offset < 0 {
		for _, ch := range m.rows[p.row] {
			if ch.Start >= 0 {
				offset = ch.Start
				break
			}
		}
	}
	line := 1 + strings.Count(m.view.Markdown[:max(0, offset)], "\n")
	cmd, err := editorCommand(os.Getenv("EDITOR"), m.target, line)
	if err != nil {
		m.notice = "Editor failed: " + err.Error()
		return nil
	}
	m.task, m.syncing, m.obsolete = "editor", true, m.loading
	// ExecProcess releases raw mode and the alternate screen, including on a
	// failed exec, then restores them and rechecks the terminal size.
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorMsg{err} })
}

func editorCommand(editor, target string, line int) (*exec.Cmd, error) {
	args := strings.Fields(editor)
	if len(args) == 0 {
		return nil, errors.New("set EDITOR to an executable")
	}
	// Do not pass the path through a shell or reinterpret a leading + as a
	// command. Preserve path components (including .. across symlinks).
	if !filepath.IsAbs(target) {
		dir, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		target = dir + string(filepath.Separator) + target
	}
	return exec.Command(args[0], append(args[1:], fmt.Sprintf("+%d", line), target)...), nil
}
