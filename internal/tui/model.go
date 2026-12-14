// Package tui provides a keyboard-driven review of one document.
package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"runtime"
	"time"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

// Run owns the terminal until the user quits. Only the Bubble Tea update loop
// mutates the model; commands capture the target and the exact submitted intent.
func Run(target, author string, out io.Writer) error {
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(file.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("tui requires a terminal for input and output")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := newModel(ctx, target, author)
	opts := []tea.ProgramOption{tea.WithOutput(out), tea.WithAltScreen()}
	if runtime.GOOS != "windows" { // The Windows console supplies native key events.
		input := &terminalInput{File: os.Stdin}
		opts = append(opts, tea.WithInput(input), tea.WithFilter(input.decode))
	}
	p := tea.NewProgram(m, opts...)
	m.send = p.Send
	if _, err := p.Run(); err != nil {
		return err
	}
	return m.fatal
}

type model struct {
	ctx                                context.Context
	send                               func(tea.Msg)
	target, author                     string
	remote                             bool
	view                               session.View
	fatal, refreshErr                  error
	streaming, loading, dirty, syncing bool
	obsolete                           bool
	task, savedID, savedOp             string
	notice, noticeHint                 string

	geometry
	rows               Rows
	cursor             point
	mark               *point
	top, column        int
	raw, threads, help bool
	helpTop            int
	highlights         projections
	active, threadTop  int
	discussion         []string
	draft              *draft
	kept               map[string]string
}

func newModel(ctx context.Context, target, author string) *model {
	return &model{ctx: ctx, target: target, author: author, remote: session.Remote(target),
		geometry: panes(80, 24), syncing: true, kept: make(map[string]string)}
}

type connectionMsg struct{ online bool }
type stoppedMsg struct{ err error }
type retryMsg struct{ watch bool }
type snapshotMsg struct {
	view session.View
	err  error
}
type appliedMsg struct {
	result session.Result
	err    error
}
type editorMsg struct{ err error }

func (m *model) Init() tea.Cmd {
	ctx, target, send := m.ctx, m.target, m.send
	return func() tea.Msg {
		return stoppedMsg{session.WatchConnection(ctx, target,
			func() { send(connectionMsg{true}) },
			func() { send(connectionMsg{false}) })}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tea.KeyMsg:
		return m, m.keys(msg)
	case connectionMsg:
		m.streaming = msg.online
		if !msg.online {
			m.syncing, m.obsolete = true, m.loading
			break
		}
		return m, m.refresh()
	case stoppedMsg:
		m.streaming, m.obsolete = false, m.loading
		return m, m.retry(msg.err)
	case retryMsg:
		if msg.watch {
			return m, m.Init()
		}
		if m.refreshErr != nil && m.streaming && !m.loading {
			return m, m.refresh()
		}
	case snapshotMsg:
		obsolete := m.obsolete
		m.loading, m.obsolete = false, false
		if !m.streaming || m.task != "" {
			break // the next connection or task completion will request a snapshot
		}
		if obsolete {
			return m, m.refresh() // this read predates the write, edit or reconnect
		}
		if msg.err != nil {
			return m, m.retry(msg.err)
		}
		m.refreshErr, m.syncing = nil, false
		m.install(msg.view)
		if m.dirty {
			return m, m.refresh()
		}
	case appliedMsg:
		if msg.err != nil {
			if errors.Is(msg.err, session.ErrStale) {
				m.invalidate()
			} else if m.draft != nil {
				// A second Enter could duplicate a write that actually succeeded.
				m.draft.unconfirmed = true
			}
			m.notice = "Check review before retry: " + msg.err.Error()
		} else {
			m.savedOp, m.savedID = m.task, msg.result.Thread.ID
			m.mark, m.draft = nil, nil
		}
		m.task = ""
		return m, m.refresh()
	case editorMsg:
		m.task, m.notice = "", "Editor closed"
		if msg.err != nil {
			m.notice = "Editor failed: " + msg.err.Error()
		}
		return m, m.refresh()
	}
	return m, nil
}

func (m *model) retry(err error) tea.Cmd {
	if m.view.Revision == "" {
		m.fatal = err
		return tea.Quit
	}
	m.refreshErr, m.syncing = err, true
	retry := retryMsg{watch: !m.streaming}
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return retry })
}

// Treat notifications as invalidations, not as individual changes. Serialize
// reads, coalescing notifications during a request or an interactive editor.
func (m *model) refresh() tea.Cmd {
	if !m.streaming {
		return nil
	}
	if m.loading || m.task != "" {
		m.dirty = true
		return nil
	}
	m.loading, m.dirty = true, false
	ctx, target, remote := m.ctx, m.target, m.remote
	return func() tea.Msg {
		v, err := session.Read(ctx, target)
		if err == nil && remote && v.Instance == "" {
			err = errors.New("session document has no server instance")
		}
		return snapshotMsg{v, err}
	}
}

func (m *model) submit(a session.Action) tea.Cmd {
	if m.syncing {
		// The footer already reflects the live connection and refresh state.
		return nil
	}
	m.task, m.syncing, m.obsolete = a.Op, true, m.loading
	ctx, target := m.ctx, m.target
	return func() tea.Msg {
		result, err := session.Apply(ctx, target, a)
		return appliedMsg{result, err}
	}
}

func (m *model) invalidate() {
	if m.draft != nil {
		// Losing the target doesn't resolve an earlier write failure.
		m.draft.stale = true
	} else if m.mark != nil {
		m.notice = "Selection stale; use v to select again"
	}
	m.mark = nil
}

func (m *model) install(v session.View) {
	v.HTML = "" // Layout works from the authoritative Markdown in both modes.
	old := m.view
	if m.savedOp == "" && reflect.DeepEqual(old, v) {
		return // An idle heartbeat need not rebuild projections or discussion rows.
	}
	changed := old.Revision != v.Revision || old.Markdown != v.Markdown
	switched := old.Instance != v.Instance || old.DocumentID != "" && old.DocumentID != v.DocumentID
	if changed || switched {
		m.invalidate()
	}
	id, messages := "", 0
	if t := m.current(); t != nil && !switched {
		id, messages = t.ID, len(t.Messages)
	}
	if m.savedID != "" && !switched {
		id = m.savedID
	}
	m.view, m.active = v, 0
	for i := range v.Threads {
		if v.Threads[i].ID == id {
			m.active = i
			break
		}
	}
	if changed || len(m.rows) == 0 {
		m.reflow()
	} else {
		m.project()
	}
	t := m.current()
	if t == nil || t.ID != id || m.savedID != "" || switched {
		m.threadTop = 0
	}
	m.wrapDiscussion()
	if d := m.draft; d != nil && d.Op == "reply" {
		if t == nil || t.ID != d.ID || t.Status != "open" {
			d.stale = true
		} else if !d.stale && len(t.Messages) > messages {
			// Reveal new replies even when the metadata alone filled the pane.
			// Updates to other threads must not interrupt reading older messages.
			m.scrollDraft("end")
		}
	}
	if m.savedOp == "reply" && !switched {
		m.threadTop = m.lastThreadPage()
	}
	if m.savedOp != "" {
		m.notice = "Saved " + m.savedOp
		m.savedID, m.savedOp = "", ""
	}
}
