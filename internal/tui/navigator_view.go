package tui

import (
	"fmt"
	"strings"
)

func (m *model) navHelp() []string {
	var lines []string
	for _, s := range []string{
		"Workspace · keyboard",
		"j/k or arrows move · g/G first/last · Enter open",
		"l details: full path, IDs and revision · j/k scroll · Esc close",
		"/ search source and discussion · empty lists discussions",
		"f author · a assignee · s any/open/resolved · C clear",
		"i combined inbox · [ ] previous/next page",
		"b bookmarks · R recent documents · d remove selected",
		"F follow a pasted fragment · Enter check and open",
		"Esc or W tree · q quit · Ctrl+C quit from any mode",
		"In review: L copy link · b bookmark · Tab targets thread · v targets passage · m targets message",
		"Ctrl+W returns to tree even during a save. Check the original review before retrying. Protected drafts are lost on switch.",
	} {
		lines = wrap(lines, s, m.width)
	}
	return lines
}

func (m *model) navDetails(row *navRow) []string {
	lines := wrap(nil, Safe(row.label), m.width)
	if row.summary != "" {
		lines = wrap(lines, Safe(row.summary), m.width)
		if row.revision != "" {
			lines = wrap(lines, "Revision "+Safe(row.revision), m.width)
		}
		if row.snippet != "" {
			lines = wrap(lines, "Text: "+Safe(row.snippet), m.width)
		}
		lines = wrap(lines, Safe(row.fragment), m.width)
	}
	return lines
}

func (m *model) navView() string {
	n := m.nav
	rows := make([]string, m.height)
	header := "Workspace · " + n.mode
	if len(n.rows) != 0 {
		header += fmt.Sprintf(" %d/%d", max(0, n.index+1), len(n.rows))
	}
	if n.offset != 0 || n.more {
		header += fmt.Sprintf(" · from %d", n.offset+1)
		if n.more {
			header += " · ] more"
		}
	}
	if m.work.initialized {
		name := m.work.actor
		if name == "" {
			name = m.work.author
		}
		header += " · as " + Safe(name)
		if m.work.store == nil {
			header += " · memory only"
		}
	}
	rows[0] = title + line(header, m.width) + reset
	height := max(0, m.height-3)
	status := "j/k move · Enter open · l details · ? help · q quit"
	hint := "/ search · i inbox · b bookmarks · R recent · F follow link"
	switch {
	case m.help:
		copy(rows[1:], m.navHelp()[m.helpTop:])
		status, hint = "j/k scroll · Esc close", "? help · q quit"
	case n.details && n.selected() != nil:
		lines := m.navDetails(n.selected())
		top := min(n.top, max(0, len(lines)-height))
		copy(rows[1:], lines[top:])
		status, hint = "j/k scroll · Esc back", "Enter open · F follow link"
	default:
		switch n.mode {
		case searchMode:
			q := n.filter
			status = fmt.Sprintf("/%s · by %s · for %s · %s", q.Query, orAny(q.Author), orAny(q.Assignee), orAny(q.Status))
			hint = "f author · a assignee · s status · [ ] page · Enter open · Esc tree"
		case inboxMode:
			hint = "[ ] page · Esc tree · F follow link"
		case bookmarkMode, recentMode:
			hint = "d remove · Esc tree · F follow link"
		}
		if height > 0 {
			m.drawRows(rows[1 : height+1])
		}
	}
	if m.notice != "" {
		status = m.notice
	}
	if n.partial {
		status = "Partial results · link too long · " + status
	}
	if m.height >= 2 {
		rows[m.height-2] = line(Safe(status), m.width)
	}
	if m.height >= 3 {
		rows[m.height-1] = line(hint, m.width)
	}
	return strings.Join(rows, "\n")
}

// Keep the selected document (not a directory heading or the end of a long
// snippet) in view. Full-width metadata is reachable via the details screen.
func (m *model) drawRows(lines []string) {
	n := m.nav
	if len(n.rows) == 0 {
		switch {
		case n.loading:
			lines[0] = "Loading…"
		case n.mode == treeMode:
			lines[0] = "No readable documents"
		case n.mode == bookmarkMode:
			lines[0] = "No bookmarks"
		case n.mode == recentMode:
			lines[0] = "No recent documents"
		default:
			lines[0] = "No matches"
		}
		lines[0] = line(lines[0], m.width)
		return
	}
	start, before := 0, 0
	for i := range n.index {
		before += n.rows[i].height()
	}
	if r := n.selected(); r != nil {
		start = max(0, before+r.height()-len(lines))
		start = min(start, before+len(r.branches))
	}
	at := -start
	add := func(prefix, text, style string) {
		if at >= 0 && at < len(lines) {
			lines[at] = style + line(prefix+Safe(text), m.width) + reset
		}
		at++
	}
	for i := range n.rows {
		if at >= len(lines) {
			break
		}
		r := &n.rows[i]
		if at+r.height() <= 0 {
			at += r.height()
			continue
		}
		for _, branch := range r.branches {
			add("  ", branch, dim)
		}
		if i == n.index {
			add("> ", r.label, cursorStyle)
		} else {
			add("  ", r.label, "")
		}
		if r.summary != "" {
			add("    ", r.summary, title)
		}
		if r.snippet != "" {
			add("    “", r.snippet+"”", "")
		}
	}
}

func (r *navRow) height() int {
	h := 1 + len(r.branches)
	if r.summary != "" {
		h++
	}
	if r.snippet != "" {
		h++
	}
	return h
}
