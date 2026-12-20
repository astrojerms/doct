package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/insight"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

type choice struct{ key, label, shortcut, aliases string }

const settingsAliases = "settings preferences"

type findDialog struct {
	mode, label, text, status, guard string
	index                            int
	stale, oversized, leaveOnly      bool
	commands                         []choice
	outline                          []insight.Section
}

func (m *model) findHelp(add func(string)) {
	add("/                   search source and discussion · n/N next/previous match")
	add("f / a               filter by author / assignee · Ctrl+U clear field")
	add("s / w / C           cycle status / toggle unread / clear filters")
	add("o / z               Markdown outline / next unread discussion")
}

func (m *model) openOutline() {
	switch strings.ToLower(filepath.Ext(m.view.Path)) {
	case ".htm", ".html":
		m.notice = "Outline is for Markdown only"
		return
	}
	sections := insight.Outline(m.view.Markdown)
	if len(sections) == 0 {
		m.notice = "No Markdown headings"
		return
	}
	m.find.dialog = &findDialog{mode: "o", label: "Outline", outline: sections}
}

// Menu items carry only a key. Selecting one goes through the same permission,
// selection, confirmation and task checks as typing it in the review.
func (m *model) openCommands() {
	d := &findDialog{mode: ":", label: "Commands"}
	m.find.dialog = d
	leave := choice{key: "presence:leave", label: "Leave presence", shortcut: "F8"}
	if m.savedOp != "" {
		d.leaveOnly = true
		d.commands = []choice{leave}
		return
	}
	add := func(key, label string) {
		d.commands = append(d.commands, choice{key: key, label: label, shortcut: key})
	}
	if m.work != nil {
		add("W", "Workspace tree")
		add("L", "Copy workspace link")
		add("b", "Bookmark workspace target")
		add("F", "Follow workspace link")
	}
	if m.mark != nil {
		if !m.readOnly() {
			if m.batch != nil {
				add("c", "Queue private comment or reselect")
				if !m.batch.reselect && m.allowed("highlight") {
					add("H", "Highlight selection immediately")
				}
			} else {
				add("c", "Comment on selection")
				if m.allowed("highlight") {
					add("H", "Highlight selection")
				}
			}
		}
		add("esc", "Cancel selection")
	} else {
		if m.batch != nil {
			add("V", "Review preview · cover note, Send review or Finish review")
			add("A", "Change reviewer for this session")
			add("J", "Jump to next new reply")
		}
		add("/", "Search")
		add("n", "Next match")
		add("N", "Previous match")
		add("o", "Heading outline")
		if len(m.view.Questions) != 0 && (m.batch == nil || !m.batch.reselect) {
			add("P", "Questions · inspect design questions and discussions")
		}
		if len(m.view.Artifacts) != 0 {
			add("Y", "Targets · artifacts, diagram elements and image regions")
		}
		add("z", "Next unread")
		add("i", "Inbox and mentions")
		add("I", "Notifications")
		add("S", "Review summary")
		add("O", "Compare since your pass")
		if m.localPath() {
			add("M", "Mark reviewed")
		}
		add("f", "Filter by author")
		add("s", "Cycle status: "+orAny(m.findStatus()))
		add("w", "Toggle unread filter")
		add("C", "Clear search and filters")
		add("]", "Next thread")
		add("[", "Previous thread")
		if t := m.current(); t != nil {
			d.status, d.guard = t.Status, threadGuard(t)
			if len(t.Suggestions) != 0 {
				add("p", "Proposals and diffs")
			}
			if m.allowed("assign") {
				add("=", "Assign thread")
				if t.Assignee != "" {
					add("-", "Unassign thread")
				}
			}
			if t.Target.IsZero() && t.Status == "open" && t.Location.State == "attached" {
				if m.allowed("request") {
					add("Q", "Request review")
				}
				if m.allowed("suggest") {
					add("+", "Suggest replacement or deletion")
				}
			}
			add("m", "Thread details and messages")
			add(">", "Evidence for this thread")
			if !m.readOnly() && t.Status == "open" {
				if m.batch != nil && !m.view.Presentation.Finished {
					add("r", "Queue a private reply")
				} else if m.batch != nil {
					add("r", "Reply immediately")
				} else {
					add("r", "Reply")
				}
			}
			if m.canResolve() {
				if t.Status == "open" {
					add("x", "Resolve thread")
				} else {
					add("x", "Reopen thread")
				}
				c, _ := m.view.Control(t.ID)
				if c.Manage && c.Guard != "" {
					if !t.Unhighlighted {
						add("U", "Remove highlight")
					}
					add("D", "Delete thread")
				}
				if c.Undo != "" {
					add("u", "Undo thread action")
				}
			}
		}
		add("a", "Filter by assignee")
		if !m.readOnly() || m.work != nil {
			add("v", "Select passage")
		}
		if !m.readOnly() {
			if m.work == nil || m.view.Actor == nil {
				add("B", "Recover draft")
			}
			add("R", "Read kept drafts and edits")
		}
		if m.canResolve() {
			add("T", "Trash")
		}
		if m.view.Actor == nil && m.work == nil && m.batch == nil {
			d.commands = append(d.commands, choice{key: "A", label: "Save display author", shortcut: "A", aliases: settingsAliases})
		}
	}
	add("tab", "Switch panes")
	add("ctrl+l", "Cycle views")
	options := func(name, current string, values ...string) {
		if current == "" {
			current = values[0]
		}
		for _, value := range values {
			marker := " "
			if value == current {
				marker = "*"
			}
			d.commands = append(d.commands, choice{
				key: strings.ToLower(name + ":" + value), label: name + ": " + value, shortcut: marker, aliases: settingsAliases,
			})
		}
	}
	options("View", m.modeName(), "Review", "Focus", "Reader")
	options("Density", m.reader.Density, "automatic", "comfortable", "compact")
	options("Theme", m.reader.Theme, "system", "light", "dark")
	if !m.remote && len(m.images) != 0 {
		label := "Hide image previews"
		if m.hidePreviews {
			label = "Show image previews"
		}
		d.commands = append(d.commands, choice{key: "images:toggle", label: label, aliases: settingsAliases})
	}
	add("t", "Toggle raw source")
	if !m.remote && m.work == nil {
		add("e", "Open editor")
	}
	if m.canParticipate() {
		switch {
		case m.presence.stop != nil:
			d.commands = append(d.commands, choice{key: "presence:list", label: "Live participants"}, leave)
		case m.presence.done == nil:
			d.commands = append(d.commands, choice{key: "presence:join", label: "Join presence"})
		}
	}
	add("?", "Keyboard help")
	if m.mark == nil && (m.batch == nil || !m.batch.reselect) {
		for i := range m.view.Questions {
			q := &m.view.Questions[i]
			d.commands = append(d.commands, choice{key: "question:" + q.ID, label: "Question " + q.ID + " · " + q.Kind, shortcut: "P"})
		}
	}
}

func (m *model) findTyping() bool {
	d := m.find.dialog
	return d != nil && d.mode != "o" && !d.stale
}

func (m *model) findText(text string) {
	d := m.find.dialog
	if (m.nav != nil || d.mode == "F") && (d.oversized || len(d.text)+len(text) > catalog.MaxFieldBytes) {
		d.oversized = true
		return
	}
	d.text += text
	d.index = 0
}

func (d *findDialog) choices() []choice {
	query := strings.ToLower(d.text)
	if query == "" {
		return d.commands
	}
	var matches []choice
	for _, item := range d.commands {
		if strings.Contains(strings.ToLower(item.label), query) || strings.Contains(item.aliases, query) {
			matches = append(matches, item)
		}
	}
	return matches
}

func (m *model) findKey(key string) tea.Cmd {
	f := &m.find
	d := f.dialog
	if key == "esc" {
		f.dialog = nil
		return nil
	}
	if d.stale {
		return nil
	}
	if m.findTyping() {
		switch key {
		case "ctrl+u":
			d.text, d.index, d.oversized = "", 0, false
			return nil
		case "backspace", "ctrl+h":
			last := 0
			for g := graphemes.FromString(d.text); g.Next(); {
				last = g.Start()
			}
			d.text, d.index = d.text[:last], 0
			return nil
		case " ":
			m.findText(" ")
			return nil
		}
	}
	n := len(d.outline)
	var choices []choice
	if d.mode == ":" {
		choices = d.choices()
		n = len(choices)
		if n == 0 {
			return nil
		}
	}
	if key != "enter" && key != "ctrl+j" {
		d.index = scroll(key, d.index, max(0, n-1))
		return nil
	}
	if d.oversized {
		return nil
	}
	f.dialog = nil
	if d.mode == "F" {
		return m.followLink(d.text)
	}
	if m.nav != nil {
		filter := m.nav.filter
		filter.Op = "search"
		switch d.mode {
		case "/":
			filter.Query = d.text
		case "f":
			filter.Author = d.text
		case "a":
			filter.Assignee = d.text
		}
		if filter.Validate() != nil {
			m.notice = "Invalid search filter"
			return nil
		}
		m.nav.filter = filter
		return m.showPage(searchMode, 0)
	}
	switch d.mode {
	case ":":
		if d.leaveOnly {
			// Reload may have completed while typing. Preserve the receipt
			// and never reinterpret the single choice against a new menu.
			if m.presence.stop != nil {
				m.presenceCommand("presence:leave")
			}
			return nil
		}
		key := choices[d.index].key
		if id, ok := strings.CutPrefix(key, "question:"); ok {
			for i := range m.view.Questions {
				if m.view.Questions[i].ID == id {
					m.chooseQuestion(i, "")
					return nil
				}
			}
			m.notice = "Question no longer available"
			return nil
		}
		return m.command(key)
	case "o":
		s := d.outline[d.index]
		line, _, _ := strings.Cut(m.view.Markdown[s.Start:s.End], "\n")
		m.seekSource(s.Start, s.Start+len(line), true)
		m.notice = fmt.Sprintf("Heading %d/%d · %s", d.index+1, n, s.Heading)
	case "/":
		f.filter.Query = d.text
		m.applyFilters("Search cleared")
		if d.text != "" {
			m.stepMatch(0)
		}
	case "f":
		f.filter.Author = d.text
		m.applyFilters("Author: " + orAny(d.text))
	case "a":
		f.filter.Assignee = d.text
		m.applyFilters("Assignee: " + orAny(d.text))
	}
	return nil
}

func (m *model) findView() string {
	d := m.find.dialog
	rows := make([]string, m.height)
	set := func(i int, text string) {
		if i < len(rows) {
			rows[i] = line(Safe(text), m.width)
		}
	}
	if d.stale {
		set(0, "Review changed · Esc to close")
		return strings.Join(rows, "\n")
	}
	if d.mode == "o" {
		set(0, fmt.Sprintf("Outline %d/%d", d.index+1, len(d.outline)))
	} else {
		set(0, d.label+": "+suffix(Safe(d.text), m.width-len(d.label)-3)+"▏")
	}
	hint := "Enter apply · Esc cancel · Ctrl+U clear"
	if d.mode == ":" || d.mode == "o" {
		hint = "↑↓ Enter · Esc cancel"
		n := len(d.outline)
		var items []choice
		if d.mode == ":" {
			items = d.choices()
			n = len(items)
		}
		if n == 0 {
			set(1, "No commands")
		}
		height := max(0, m.height-2)
		top := max(0, d.index-height+1)
		for i := top; i < min(n, top+height); i++ {
			prefix := "  "
			if i == d.index {
				prefix = "> "
			}
			if d.mode == "o" {
				s := d.outline[i]
				set(i-top+1, fmt.Sprintf("%s%d %s %s", prefix, i+1, strings.Repeat("#", s.Level), s.Heading))
			} else {
				set(i-top+1, prefix+items[i].shortcut+" "+items[i].label)
			}
		}
	} else {
		set(1, "Ctrl+U clear · Backspace erase")
		if d.mode == "F" {
			hint = "Enter follow · Esc cancel · Ctrl+U clear"
			if len(rows) > 3 {
				copy(rows[2:len(rows)-1], wrap(nil, Safe(d.text), m.width))
			}
		} else {
			set(2, m.findSummary())
		}
		if d.oversized {
			hint = "Over 4096 bytes · Ctrl+U clear"
		}
	}
	if m.height > 1 {
		set(m.height-1, hint)
	}
	return strings.Join(rows, "\n")
}
