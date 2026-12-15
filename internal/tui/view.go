package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/review"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

const (
	reset          = "\x1b[0m"
	title          = "\x1b[1;36m"
	dim            = "\x1b[2m"
	cursorStyle    = "\x1b[7;1m"
	selectionStyle = "\x1b[30;46m"
	activeStyle    = "\x1b[30;43m"
	highlightStyle = "\x1b[4;33m"
)

var textStyle = map[string]string{
	"heading": title, "strong": "\x1b[1m", "em": "\x1b[3m", "link": "\x1b[4;36m", "code": "\x1b[35m", "marker": dim,
}

// Fit plain text before adding trusted styles. Clipping at a byte or rune
// count could overflow a pane or cut a grapheme in half.
func fit(text string, width int) (string, int) {
	used := 0
	for g := graphemes.FromString(text); g.Next(); {
		w := uniseg.StringWidth(g.Value())
		if used+w > width {
			return text[:g.Start()], used
		}
		used += w
	}
	return text, used
}

func line(text string, width int) string {
	s, _ := fit(text, width)
	return s
}

func wrap(dst []string, text string, width int) []string {
	for part := range strings.SplitSeq(text, "\n") {
		part = Safe(part)
		for {
			prefix := line(part, width)
			if prefix == "" && part != "" { // One grapheme exceeds the pane width.
				part = part[len(graphemes.FromString(part).First()):]
				prefix = "…"
			} else {
				part = part[len(prefix):]
			}
			dst = append(dst, prefix)
			if part == "" {
				break
			}
		}
	}
	return dst
}

// The tokenizer sees only locally rendered, passive HTML. The layout checks
// each grapheme for controls and wraps it before we emit trusted ANSI styles.
func formatMessage(dst []string, prefix string, msg *review.Message, width int) []string {
	if msg.Deleted {
		return wrap(dst, prefix+"[deleted]", width)
	}
	rows := layoutHTML(markdown.Comment([]byte(msg.Body)), width, Safe(prefix))
	for _, row := range rows {
		var b strings.Builder
		style := ""
		for _, cell := range row.Cells {
			if next := textStyle[cell.Style]; style != next {
				if style != "" {
					b.WriteString(reset)
				}
				b.WriteString(next)
				style = next
			}
			b.WriteString(cell.Text)
		}
		if style != "" {
			b.WriteString(reset)
		}
		dst = append(dst, b.String())
	}
	return dst
}

func (m *model) wrapDiscussion() {
	t := m.current()
	m.discussion = nil
	add := func(s string) { m.discussion = wrap(m.discussion, s, m.threadWidth) }
	focusMatch := m.draft == nil && m.find.message.id != "" && m.threadTop == m.find.messageTop
	if t == nil && len(m.view.Threads) > 0 {
		add("No matches · [ ] choose · C clear")
	} else if t == nil {
		add("No threads yet")
		if !m.readOnly() {
			if m.allowed("highlight") {
				add("Select with v, then c or H.")
			} else {
				add("Select with v, then c.")
			}
		}
	} else {
		add(t.Status + " · " + t.Location.State)
		if t.Unhighlighted {
			add("Thread highlight removed")
		} else if t.Location.State == "attached" && m.highlights.targets[m.active].row < 0 {
			add("No exact highlight in this view")
		}
		add("#" + t.ID)
		add("by " + Safe(t.Author))
		if t.Assignee != "" {
			add("Assigned to " + Safe(t.Assignee))
		}
		if len(t.Suggestions) != 0 {
			add(fmt.Sprintf("p Proposals: %d", len(t.Suggestions)))
		}
		add("“" + t.Anchor.Quote + "”")
		if t.OriginalQuote != t.Anchor.Quote {
			add("Original: “" + t.OriginalQuote + "”")
		}
		for i := range t.Messages {
			msg := &t.Messages[i]
			if d := m.draft; d != nil && d.Op == "edit" && msg.ID == d.ID {
				m.threadTop = len(m.discussion)
			}
			if msg.ID == m.find.message.id {
				m.find.messageTop = len(m.discussion)
			}
			if r := msg.Request; r != nil {
				add(fmt.Sprintf("Request to %s · %s", r.To, m.targetState(t, r.Revision, r.Start, r.Quote)))
			} else if r := msg.Response; r != nil {
				add(r.Outcome + " · request " + r.RequestID)
			}
			m.discussion = formatMessage(m.discussion, contributor(msg.Author, msg.Agent)+": ", msg, m.threadWidth)
			if msg.EditedAt != nil {
				add(editMarker(msg))
			}
		}
	}
	if focusMatch {
		m.threadTop = m.find.messageTop
	}
	m.threadTop = min(m.threadTop, m.lastThreadPage())
}

func (m *model) banner() string {
	mode, state := "rendered", "local"
	if m.raw {
		mode = "raw"
	}
	if m.remote {
		state = "connected"
	}
	switch {
	case m.refreshErr != nil || !m.streaming && m.remote:
		state = "reconnecting"
	case m.view.Revision == "":
		state = "loading"
	case m.syncing && m.task == "":
		state = "refreshing"
	}
	var label string
	if m.batch != nil {
		label = m.reviewLabel(state, mode)
	} else if m.work != nil && m.view.DocumentID != "" {
		label = Safe(m.view.Path) + " · #" + Safe(m.view.DocumentID) + " · " + state + " · " + mode
		if actor := m.view.Actor; actor != nil {
			label += " · as " + contributor(actor.Name, actor.Agent) + " (" + Safe(actor.Role) + ")"
		} else {
			label += " · as " + Safe(m.author)
		}
	} else {
		label = "doct · " + state + " · " + mode
		if actor := m.view.Actor; actor != nil {
			label += " · as " + contributor(actor.Name, actor.Agent) + " (" + Safe(actor.Role) + ") · " + Safe(m.view.Path)
		} else if !m.remote || m.view.Revision != "" {
			label += " · " + Safe(m.view.Path) + " · as " + Safe(m.author)
		}
	}
	if m.memoryOnly {
		label = "Memory only · " + label
	}
	return title + line(label, m.width) + reset
}

func (m *model) footer() (string, string) {
	if m.console != nil && m.console.stopped {
		return "Esc to resume · Text entry blocked · Ctrl+C quit", Safe(m.notice)
	}
	if m.picker != nil {
		if m.picker.checking {
			if m.refreshErr != nil {
				return "Refresh failed · Esc back", Safe(m.refreshErr.Error())
			}
			return "Checking drafts…", "Esc back"
		}
		return "r restore · d discard · Esc back", "n/p next/previous · j/k scroll"
	}
	if m.panel != nil {
		return m.panelFooter()
	}
	if m.help {
		return "j/k scroll · Esc close help", "? help · q quit"
	}
	status := m.notice
	hint := "? help · q quit · v select · [ ] threads · m messages · r reply · x status"
	if m.readOnly() {
		hint = "Read-only · ? help · q quit · [ ] threads · m messages · Tab focus"
	} else if !m.canResolve() {
		hint = "? help · q quit · v select · [ ] threads · m messages · r reply · Tab focus"
	}
	if m.threads {
		hint = "? help · Tab document · j/k scroll · [ ] switch · m messages"
		if !m.readOnly() {
			hint += " · r reply"
		}
		if m.canResolve() {
			hint += " · x resolve/reopen"
		}
	}
	if m.mark != nil {
		hint = "Selection · c comment · Esc cancel"
		if m.allowed("highlight") {
			hint = "Selection · c comment · H highlight · Esc cancel"
		}
	}
	if m.mark == nil && m.draft == nil {
		hint = ": commands · / search · " + hint
		if status == "" {
			status = m.findSummary()
		}
		if slices.ContainsFunc(m.saved, m.eligible) {
			hint = "B drafts · " + hint
		}
	}
	if m.noticeHint != "" {
		hint = m.noticeHint
	}
	if m.work != nil && m.draft == nil {
		hint = "W tree · L link · b bookmark · F follow · " + hint
		if m.mark != nil && m.readOnly() {
			hint = "L link · b bookmark · Esc cancel · W tree"
		}
	}
	if b := m.batch; b != nil {
		if m.privateEditor() || m.draft != nil && m.draft.Op == "reviewer" {
			return m.privateFooter()
		}
		if m.draft == nil {
			switch {
			case b.reselect:
				hint = fmt.Sprintf("Reselect #%d · v move c · Esc back", b.index+1)
			case m.mark != nil:
				hint = "Selection · c private · H immediate highlight · Esc cancel"
			default:
				hint = "V review · ? help · q quit · v select · A reviewer · : commands · r reply now"
			}
			if status == "" {
				status = "Private · memory only · Replies and other thread actions are immediate"
			}
		}
	}
	if status == "" {
		status = "h/j/k/l or arrows · g/G top/end · 0/$ row · t raw/rendered"
		if !m.remote && m.work == nil {
			status += " · e editor"
		}
	}
	if d := m.draft; d != nil {
		if m.notice == "" {
			status = "Enter send · Esc cancel · ↑↓ scroll · Tab panes · Home/End first/last"
		}
		label, body := "Comment: ", d.Body
		switch d.Op {
		case "reply":
			label = "Reply: "
		case "assign":
			label = "Assign: "
		case "request":
			label = "Request to: "
			if d.Assignee != "" {
				label = "Question: "
				if m.notice == "" {
					status = "Enter send · Esc cancel · to " + d.Assignee
				}
			}
		case "complete":
			label = "Complete: "
		case "approve":
			label = "Approve: "
		case "suggest":
			label = "Replacement: "
			if m.notice == "" {
				status = "Enter suggest · empty for deletion · Esc cancel"
			}
		case "author":
			label = "Author: "
			if m.notice == "" {
				status = "Enter save default · empty Enter clears · Esc cancel"
			}
		case "edit":
			label = "Edit: "
			if m.notice == "" {
				status = "Enter save · Esc cancel · Ctrl+U clear · old body retained · " + d.ID
			}
			if d.stale {
				body = body[d.prefix:] // Do not display a superseded or withdrawn prefill.
			}
		}
		if (d.stale || d.unconfirmed) && d.Body == "" {
			status = "Draft stale · Esc close"
			if d.unconfirmed {
				status = "Unconfirmed · Esc close · " + m.notice
			}
		} else if d.Op == "" {
			status = "Esc read-only · Draft stale · review changed"
			if d.unconfirmed {
				status = "Esc read-only · Unconfirmed · review changed"
			}
			label = "Text: "
		} else if d.confirming {
			status = "y send · Esc back"
			if d.Op == "suggest" {
				status = "y propose deletion · Esc back"
			}
		} else if d.unconfirmed {
			status = "Unconfirmed · Esc keep · " + m.notice
			if d.stale {
				label = "Draft stale: "
			}
		} else if d.stale {
			status = "Draft stale · Esc keep · R read-only"
			if d.Op == "edit" {
				status = "Draft stale · Esc to keep changes · R to read"
			}
		}
		if d.Collaboration() && m.width < len(label)+5 {
			label = label[:1] + ": "
		}
		if m.batch != nil && !d.stale && !d.unconfirmed {
			status = "Immediate · " + status
		}
		hint = label + suffix(Safe(body), m.width-len(label)-1) + "▏"
	}
	switch {
	case m.task == "editor":
		status = "Opening editor…"
	case m.task != "":
		status = "Saving " + m.task + "…"
	case m.refreshErr != nil && m.notice == "":
		status = "Refresh failed: " + m.refreshErr.Error()
	case !m.streaming && m.notice == "":
		status = "Waiting for connection · Ctrl+C quit"
	case m.syncing && m.notice == "":
		status = "Refreshing…"
	}
	return Safe(status), hint
}

func suffix(s string, width int) string {
	if width <= 0 {
		return ""
	}
	// Keep a sliding window measured one whole grapheme at a time, as in fit.
	left := graphemes.FromString(s)
	used := 0
	for right := graphemes.FromString(s); right.Next(); {
		used += uniseg.StringWidth(right.Value())
		for used > width && left.Next() {
			used -= uniseg.StringWidth(left.Value())
		}
	}
	return s[left.End():]
}

func (m *model) helpLines() []string {
	var lines []string
	add := func(text string) { lines = wrap(lines, text, m.width) }
	if m.work != nil {
		add("W / Ctrl+W          workspace tree / even during a draft or save")
		add("L / b / F           copy link / bookmark / follow pasted link")
		add("Choose target       document · Tab thread · v passage · m message")
		add("In messages         F offers first standalone fragment · Enter follows")
		add("Current document    " + Safe(m.view.Path) + " · #" + Safe(m.view.DocumentID))
	}
	if m.batch != nil {
		m.reviewHelp(add)
	}
	add("h j k l / arrows    move left, down, up, right")
	add("g G / 0 $           top, bottom / start, end of row")
	add("t                   toggle raw and rendered Markdown")
	if !m.readOnly() {
		add("v then move         select through the cursor (either direction)")
		if m.allowed("highlight") {
			add("c / H               comment / highlight selection")
		} else {
			add("c                   comment on selection")
		}
	}
	add("[ ]                 previous / next thread and passage")
	add("Tab                 switch panes; j/k or g/G scroll the discussion")
	add("m                   messages: n/p next/previous · L copy link")
	m.findHelp(add)
	m.collaborationHelp(add)
	if m.view.Actor == nil && m.work == nil && m.batch == nil {
		add("A                   save display author · empty Enter clears")
	}
	if m.canResolve() {
		add("U / D               Remove highlight / Delete thread")
		add("u / T               undo thread action / Trash for deleted threads")
	}
	if !m.remote && m.work == nil {
		add("P in m or T         preview irreversible purge of retained history")
	}
	if !m.readOnly() {
		if m.canResolve() {
			add("r / x               reply / resolve or reopen thread")
		} else {
			add("r                   reply to an open thread")
		}
		if m.allowed("edit") {
			add("In messages         E edit · d delete · u undo where permitted")
		}
		add("Ctrl+U              clear draft · Esc keeps stale edits in memory")
		add("R                   read kept drafts · j/k scroll · n/p switch drafts")
		add("Enter / Backspace   send / delete last character")
		add("While composing     ↑/↓ or Home/End scroll discussion; Tab switches panes")
		add("Esc                 cancel; keep stale or unconfirmed text in this review")
		add("If review replaced  Esc reads typed text; copy before Esc dismisses it")
		if m.view.Actor == nil {
			add("B                   saved drafts: r restore · d discard · Esc back")
			if m.batch == nil {
				add("Ctrl+C              quit and keep unfinished comments and replies")
			} else {
				add("Only ordinary replies can be recovered from saved drafts.")
			}
		}
	}
	if !m.remote && m.work == nil {
		add("e                   open local $EDITOR at passage")
	}
	add("? / q / Ctrl+C      help / quit / quit from any mode")
	return lines
}

func (m *model) View() string {
	if m.fatal != nil || m.next != nil {
		return "" // Do not render cached content after access loss or handoff.
	}
	view := m.screen()
	switch m.reader.Theme {
	case "light":
		return lightBase + lightTheme.Replace(view) + reset
	case "dark":
		return darkBase + darkTheme.Replace(view) + reset
	}
	return view
}

// System uses the terminal's own palette. Explicit themes restore their
// background after every styled span, including on modal screens.
func theme(base string) *strings.Replacer {
	return strings.NewReplacer(reset, reset+base, "\n", reset+"\n"+base)
}

const lightBase, darkBase = "\x1b[30;107m", "\x1b[97;40m"

var lightTheme, darkTheme = theme(lightBase), theme(darkBase)

func (m *model) screen() string {
	if b := m.batch; b != nil && (b.prompt != "" || b.locked != "" || b.preview && !m.help) {
		return m.reviewScreen()
	}
	if m.find.dialog != nil {
		return m.findView()
	}
	if m.nav != nil {
		return m.navView()
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, m.banner())
	if m.picker != nil {
		lines = append(lines, m.pickerView()...)
	} else if p := m.panel; p != nil && !p.stale {
		lines = append(lines, title+line(p.title, m.width)+reset)
		end := min(len(p.lines), p.top+max(0, m.height-4))
		lines = append(lines, p.lines[p.top:end]...)
		if p.activity == "Proposal" {
			lines[0] = m.markProposal(lines[0], end)
		}
	} else if m.savedOp != "" {
		lines = append(lines, line("Refreshing…", m.width))
	} else if m.help {
		lines = append(lines, title+line("Keyboard help", m.width)+reset)
		help := m.helpLines()
		lines = append(lines, help[m.helpTop:min(len(help), m.helpTop+max(0, m.height-4))]...)
	} else if len(m.rows) > 0 {
		if m.split {
			for i := -1; i < m.docHeight; i++ {
				lines = append(lines, m.documentLine(i)+dim+" │ "+reset+m.threadLine(i))
			}
		} else {
			if !m.single || !m.threads {
				for i := -1; i < m.docHeight; i++ {
					lines = append(lines, m.documentLine(i))
				}
			}
			if !m.single || m.threads {
				for i := -1; i < m.threadHeight; i++ {
					lines = append(lines, m.threadLine(i))
				}
			}
		}
	}
	for len(lines) < m.height-2 {
		lines = append(lines, "")
	}
	status, hint := m.footer()
	lines = append(lines, line(status, m.width), line(hint, m.width))
	return strings.Join(lines[:m.height], "\n")
}

func heading(text string, width int, focus, pad bool) string {
	style := dim
	if focus {
		style = title
	}
	label, used := fit(text, width)
	if pad {
		label += strings.Repeat(" ", width-used)
	}
	return style + label + reset
}

func (m *model) threadLine(i int) string {
	if i < 0 {
		if d := m.draft; d != nil && d.Op == "edit" && !d.stale {
			return heading("Edit #"+Safe(d.ID), m.threadWidth, m.threads, false)
		}
		label := "Threads"
		if m.threads {
			label += " focus"
		}
		if t := m.current(); t != nil {
			label += fmt.Sprintf(" %d/%d", m.active+1, len(m.view.Threads))
			if m.unread(t) {
				label += " · unread"
			}
		}
		if m.lastThreadPage() > 0 {
			label += fmt.Sprintf(" · %d/%d", m.threadTop+1, m.lastThreadPage()+1)
		}
		return heading(label, m.threadWidth, m.threads, false)
	}
	if row := i + m.threadTop; row < len(m.discussion) {
		return m.discussion[row]
	}
	return ""
}

func (m *model) documentLine(i int) string {
	if i < 0 {
		label := "Document"
		if !m.threads {
			label += " focus"
		}
		label += fmt.Sprintf(" %d/%d", m.cursor.row+1, len(m.rows))
		return heading(label, m.docWidth, !m.threads, m.split)
	}
	row := m.top + i
	var b strings.Builder
	used := 0
	style := ""
	if row < len(m.rows) {
		for c, ch := range m.rows[row].Cells {
			next := m.style(point{row, c}, ch)
			if next != style {
				if style != "" {
					b.WriteString(reset)
				}
				b.WriteString(next)
				style = next
			}
			b.WriteString(ch.Text)
			used += ch.Width
		}
	}
	if style != "" {
		b.WriteString(reset)
	}
	if used == 0 && row == m.cursor.row && !m.threads {
		b.WriteString(cursorStyle + " " + reset)
		used++
	}
	if m.split {
		b.WriteString(strings.Repeat(" ", m.docWidth-used))
	}
	return b.String()
}

func (m *model) style(p point, ch Cell) string {
	if !m.threads && p == m.cursor {
		if m.mark != nil {
			return "\x1b[1;4;7;36m"
		}
		return cursorStyle
	}
	if m.mark != nil {
		first, last := *m.mark, m.cursor
		if last.before(first) {
			first, last = last, first
		}
		if !p.before(first) && !last.before(p) {
			return selectionStyle
		}
	}
	spans := m.highlights.merged
	if ch.Start >= 0 && len(spans) > 0 {
		t := m.current()
		if t != nil && !t.Unhighlighted && m.highlights.targets[m.active].row >= 0 && ch.Start >= *t.Location.Start && ch.End <= *t.Location.End {
			return activeStyle
		}
		i := sort.Search(len(spans), func(i int) bool { return spans[i].end > ch.Start })
		if i < len(spans) && spans[i].start <= ch.Start && spans[i].end >= ch.End {
			return highlightStyle
		}
	}
	return textStyle[ch.Style]
}
