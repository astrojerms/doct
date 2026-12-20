package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	treeMode     = "Tree"
	searchMode   = "Search"
	inboxMode    = "Inbox"
	bookmarkMode = "Bookmarks"
	recentMode   = "Recent"
)

type navigator struct {
	mode          string
	filter        catalog.Query
	offset        int
	rows          []navRow
	reselect      string // Only the reference survives an interrupted query.
	index, top    int
	details       bool
	more, partial bool
	loading       bool
	generation    uint64
	cancel        context.CancelFunc
}

type navRow struct {
	fragment, label, summary, revision, snippet string
	// Branches introduced by this document, not separate selectable rows.
	branches []string
}

type queryResult struct {
	generation uint64
	result     catalog.Result
	err        error
}

type queryTick uint64

func (m *model) initNavigator() tea.Cmd {
	if m.quitPending {
		if !m.quitOffscreenWarning {
			return m.checkDraftQuit()
		}
		return nil
	}
	return m.query()
}

func (m *model) query() tea.Cmd {
	n := m.nav
	if m.quitPending && n.generation == 0 {
		// A handoff retired the previous view during exit. Do not
		// start browsing the workspace unless the reviewer cancels.
		return nil
	}
	if n.cancel != nil {
		n.cancel()
	}
	n.generation++
	n.loading = true
	q := catalog.Query{Op: "list"}
	switch n.mode {
	case searchMode:
		q = n.filter
		q.Op, q.Offset = "search", n.offset
	case inboxMode:
		q.Op, q.Offset, q.As = "inbox", n.offset, m.work.author
	}
	generation, client := n.generation, m.work.client
	ctx, cancel := context.WithTimeout(m.ctx, 15*time.Second)
	n.cancel = cancel
	return m.work.request(ctx, func() tea.Msg {
		defer cancel()
		result, err := client.Query(ctx, q)
		return queryResult{generation, result, err}
	})
}

func (m *model) navigate(msg tea.Msg) tea.Cmd {
	n := m.nav
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		n.top, m.helpTop = 0, 0
	case tea.FocusMsg:
		return m.query()
	case queryTick:
		if uint64(msg) == n.generation {
			return m.query()
		}
	case queryResult:
		if errors.Is(msg.err, session.ErrAccess) {
			return m.unavailable(msg.err)
		}
		if msg.generation != n.generation {
			return nil
		}
		n.loading = msg.err != nil
		if msg.err != nil {
			if !errors.Is(msg.err, session.ErrSnapshotInterrupted) && !errors.Is(msg.err, context.DeadlineExceeded) {
				return m.fail(errors.New("workspace unavailable; review settings and reopen"))
			}
			if row := n.selected(); row != nil {
				n.reselect = row.fragment
			}
			n.rows, n.details, n.more, n.partial = nil, false, false, false
			m.notice = "Workspace unavailable · retrying"
		} else {
			if err := m.work.profile(msg.result.Instance, msg.result.Actor); err != nil {
				return m.fail(err)
			}
			if m.notice == "Workspace unavailable · retrying" {
				m.notice = ""
			}
			m.populate(msg.result)
		}
		tick := queryTick(msg.generation)
		return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return tick })
	case inputKey:
		return m.inputKey(msg)
	case tea.KeyMsg:
		return m.keys(msg)
	}
	return nil
}

func (m *model) showPage(mode string, offset int) tea.Cmd {
	n := m.nav
	n.mode, n.offset, n.index, n.top, n.reselect = mode, offset, 0, 0, ""
	n.rows, n.more, n.partial, n.details = nil, false, false, false
	m.notice = ""
	return m.query()
}

func (n *navigator) selected() *navRow {
	if n.index < 0 || n.index >= len(n.rows) {
		return nil
	}
	return &n.rows[n.index]
}

func (m *model) navCommand(key string) tea.Cmd {
	n := m.nav
	row := n.selected()
	if key == "q" {
		return m.leaveOrdinaryReview()
	}
	if key == "?" || key == "esc" && m.help {
		m.help, m.helpTop = !m.help, 0
		return nil
	}
	if m.help {
		m.helpTop = scroll(key, m.helpTop, max(0, len(m.navHelp())-max(0, m.height-3)))
		return nil
	}
	m.notice = ""
	if n.details && row != nil {
		switch key {
		case "esc", "h", "left":
			n.details, n.top = false, 0
			return nil
		case "enter", "ctrl+j", "W", "F":
		default:
			n.top = scroll(key, n.top, max(0, len(m.navDetails(row))-max(0, m.height-3)))
			return nil
		}
	}
	switch key {
	case "W", "esc":
		n.filter = catalog.Query{}
		return m.showPage(treeMode, 0)
	case "b":
		return m.showPage(bookmarkMode, 0)
	case "R":
		return m.showPage(recentMode, 0)
	case "i":
		if !m.work.initialized {
			m.notice = "Waiting for workspace"
			return nil
		}
		if m.work.actor == "" && !review.ValidHandle(m.work.author) {
			m.notice = "Inbox requires --author HANDLE"
			return nil
		}
		return m.showPage(inboxMode, 0)
	case "F":
		m.promptLink("")
	case "/":
		m.find.dialog = &findDialog{mode: key, label: "Search", text: n.filter.Query}
	case "f":
		m.find.dialog = &findDialog{mode: key, label: "Author", text: n.filter.Author}
	case "a":
		m.find.dialog = &findDialog{mode: key, label: "Assignee", text: n.filter.Assignee}
	case "s":
		switch n.filter.Status {
		case "":
			n.filter.Status = "open"
		case "open":
			n.filter.Status = "resolved"
		case "resolved":
			n.filter.Status = ""
		}
		return m.showPage(searchMode, 0)
	case "C":
		n.filter = catalog.Query{}
		return m.showPage(searchMode, 0)
	case "d":
		if row != nil && (n.mode == bookmarkMode || n.mode == recentMode) {
			m.work.remember(row.fragment, n.mode == bookmarkMode, true)
			return m.showPage(n.mode, 0)
		}
	case "l", "right":
		n.details = row != nil
	case "enter", "ctrl+j":
		if row != nil {
			return m.followLink(row.fragment)
		}
	case "]":
		if n.more {
			return m.showPage(n.mode, n.offset+len(n.rows))
		}
	case "[":
		if n.offset > 0 {
			return m.showPage(n.mode, max(0, n.offset-catalog.PageSize))
		}
	case "j", "k", "up", "down", "g", "G", "home", "end":
		n.index = scroll(key, n.index, max(0, len(n.rows)-1))
	}
	return nil
}

func (m *model) populate(result catalog.Result) {
	n := m.nav
	prev := n.reselect
	n.reselect = ""
	if selected := n.selected(); selected != nil {
		prev = selected.fragment
	}
	n.more, n.partial = result.HasMore, result.Partial
	clear(n.rows)
	n.rows = n.rows[:0]
	switch n.mode {
	case treeMode:
		var previous []string
		for _, d := range result.Documents {
			fragment, _ := (catalog.Target{Kind: "document", DocumentID: d.DocumentID}).Fragment()
			r := navRow{fragment: fragment, label: d.Path, revision: d.Revision,
				summary: fmt.Sprintf("#%s · %d open / %d total", d.DocumentID, d.Open, d.Threads)}
			parts := strings.Split(d.Path, "/")
			parents := parts[:len(parts)-1]
			for i, dir := range parents {
				if i >= len(previous) || dir != previous[i] {
					previous = nil
					r.branches = append(r.branches, strings.Repeat("  ", i)+dir+"/")
				}
			}
			previous = parents
			n.rows = append(n.rows, r)
		}
	case searchMode, inboxMode:
		for _, hit := range result.Matches {
			t := catalog.Target{Kind: hit.Kind, DocumentID: hit.DocumentID, ThreadID: hit.ThreadID,
				MessageID: hit.MessageID, Start: hit.Start, End: hit.End}
			r := navRow{fragment: hit.Fragment, label: hit.Path, summary: targetLabel(t), revision: hit.Revision, snippet: hit.Snippet}
			if len(hit.Reasons) != 0 {
				r.summary = strings.Join(hit.Reasons, ", ") + " · " + r.summary
			}
			n.rows = append(n.rows, r)
		}
	case bookmarkMode, recentMode:
		// The lists hold references, not old snippets. Supply a name only
		// from this authorized tree; resolve discussion membership on open.
		refs := m.work.personal.Bookmarks
		if n.mode == recentMode {
			refs = m.work.personal.Recent
		}
		for _, fragment := range refs {
			r := navRow{fragment: fragment, label: "Unavailable"}
			t, err := catalog.Parse(fragment)
			if err == nil {
				for _, doc := range result.Documents {
					if doc.DocumentID == t.DocumentID {
						r.label, r.summary = doc.Path, targetLabel(t)
						if t.Kind == "passage" && doc.Revision != t.Revision {
							r.summary = "Stale passage · " + r.summary
						}
						break
					}
				}
			}
			n.rows = append(n.rows, r)
		}
	}
	if prev != "" {
		n.index = slices.IndexFunc(n.rows, func(r navRow) bool { return r.fragment == prev })
		if n.index < 0 {
			n.details = false
			m.notice = "Unavailable · j/k choose again"
		}
	}
}

func targetLabel(t catalog.Target) string {
	prefix := "#" + t.DocumentID
	switch t.Kind {
	case "passage":
		return fmt.Sprintf("%s · bytes [%d,%d)", prefix, t.Start, t.End)
	case "thread":
		return prefix + " · Thread #" + t.ThreadID
	case "message":
		return prefix + " · Message #" + t.MessageID + " · Thread #" + t.ThreadID
	}
	return prefix
}
