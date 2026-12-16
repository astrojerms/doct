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
	title          = "\x1b[1m"
	dim            = "\x1b[3m"
	cursorStyle    = "\x1b[7;1m"
	selectionStyle = "\x1b[7m"
	activeStyle    = "\x1b[7;4m" // Reverse the underline; bold underline already denotes H1.
	highlightStyle = "\x1b[4m"
	inlineCode     = "\x1b[1;3m"
	blockCode      = "\x1b[1;23m"
)

var textStyle = map[string]string{
	"h1": "\x1b[4;1m", "h2": title, "h3": title, "h4": title, "h5": title, "h6": title,
	"th": title, "strong": title, "em": dim, "link": "\x1b[3;4m",
	"code": inlineCode, "pre": blockCode, "marker": dim,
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

// Reserve the first column before wrapping, including on continuation rows.
// At one column there is room only for the text: use reverse video, which
// discussion Markdown can't generate, instead of dropping the content.
func discussionInset(marker string, width int) (string, int) {
	switch {
	case width <= 1:
		return "", 1
	case width <= 3:
		return marker, width - 1
	default:
		return marker + " ", width - 2
	}
}

// The tokenizer sees only locally rendered, passive HTML. The layout checks
// each grapheme for controls and wraps it before we emit trusted ANSI styles.
func formatMessage(dst []string, msg *review.Message, width int, record func(int)) []string {
	if msg.Deleted {
		start := len(dst)
		dst = wrap(dst, "[deleted]", width)
		if record != nil {
			for _, row := range dst[start:] {
				record(len(row))
			}
		}
		return dst
	}
	prefix, room := discussionInset("│", width)
	rows := layoutHTML(markdown.Comment([]byte(msg.Body)), room, "")
	return formatContent(dst, rows, prefix, "", record)
}

func formatQuote(dst []string, text string, width int, record func(int)) []string {
	prefix, room := discussionInset("»", width)
	return formatContent(dst, layoutPage(text, room, true, true), prefix, dim, record)
}

func formatContent(dst []string, rows Rows, prefix, fixed string, record func(int)) []string {
	if prefix == "" {
		fixed = selectionStyle
	}
	for _, row := range rows {
		var b strings.Builder
		b.WriteString(prefix)
		style, stops := "", 0
		for _, cell := range row.Cells {
			// Count graphemes, not terminal columns, expanded tabs, list
			// indents or the padding and labels of a reflowed table.
			if cell.Style != "marker" {
				stops++
			}
			next := fixed
			if next == "" {
				next = textStyle[cell.Style]
			}
			if style != next {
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
		if record != nil {
			if len(row.Cells) == 0 { // Preserve empty lines in code and quotes.
				stops = 1
			}
			record(stops)
		}
	}
	return dst
}

func (m *model) discussionWidth() int {
	return min(m.threadWidth, 76)
}

func (m *model) wrapDiscussion() {
	t := m.current()
	m.discussion = nil
	m.places, m.threadRow = nil, 0
	var place discussionPlace
	record := func(stops int) {
		m.record(place)
		place.offset += stops
	}
	width := m.discussionWidth()
	messageTime := "02 Jan 15:04:05 UTC"
	if width < 26 {
		messageTime = "02 Jan 15:04 UTC"
	}
	styled := func(style, prefix, text string, room int) {
		first := len(m.discussion)
		m.discussion = wrap(m.discussion, text, room)
		for i := first; i < len(m.discussion); i++ {
			row := m.discussion[i]
			record(len(row))
			if style != "" {
				m.discussion[i] = prefix + style + row + reset
			}
		}
	}
	add := func(text string) { styled("", "", text, width) }
	byline := func(style, name, stamp string) {
		prefix, room := discussionInset("•", width)
		// Keep the time together when a long display name needs its own row.
		size := uniseg.StringWidth(name) + len(stamp)
		switch {
		case size+3 <= room:
			styled(style, prefix, name+" · "+stamp, room)
		case size+1 <= room:
			styled(style, prefix, name+" "+stamp, room)
		default:
			styled(style, prefix, name, room)
			styled(style, prefix, stamp, room)
		}
	}
	if t == nil && len(m.view.Threads) > 0 {
		add("No matches · [ ] choose · C clear")
	} else if t == nil {
		styled(title, "", "No threads yet", width)
		if !m.readOnly() {
			if m.allowed("highlight") {
				add("Select with v, then c or H.")
			} else {
				add("Select with v, then c.")
			}
		}
	} else {
		styled(title, "", t.Status+" · "+t.Location.State, width)
		if !t.Target.IsZero() {
			add(artifactTargetLabel(t.Target))
			add(artifactLabel(t.Target))
			if t.Location.Reason != "" {
				add("Unplaced: " + t.Location.Reason)
			}
		}
		if t.Unhighlighted {
			add("Thread highlight removed")
		} else if t.Location.State == "attached" && m.highlights.targets[m.active].row < 0 {
			add("No exact highlight in this view")
		}
		if !t.HasOpener() {
			prefix, room := discussionInset("•", width)
			styled(title, prefix, "Highlight by "+Safe(t.Author), room)
		}
		if t.Assignee != "" {
			add("Assigned to " + Safe(t.Assignee))
		}
		if len(t.Suggestions) != 0 {
			add(fmt.Sprintf("p Proposals: %d", len(t.Suggestions)))
		}
		place = discussionPlace{part: discussionQuote}
		if !t.Target.IsZero() {
			if t.Location.State == "attached" {
				add("Current: " + targetExcerpt(m.view.Markdown[*t.Location.Start:*t.Location.End]))
			}
			place = discussionPlace{part: discussionOriginal}
			add("Original: " + targetExcerpt(t.Anchor.Quote))
			add("m · revisions and source")
		} else {
			m.discussion = formatQuote(m.discussion, "“"+t.Anchor.Quote+"”", width, record)
			if t.OriginalQuote != t.Anchor.Quote {
				place = discussionPlace{part: discussionOriginal}
				m.discussion = formatQuote(m.discussion, "Original: “"+t.OriginalQuote+"”", width, record)
			}
		}
		for i := range t.Messages {
			msg := &t.Messages[i]
			if !m.compact() {
				m.record(discussionPlace{message: msg.ID, part: discussionGap})
				m.discussion = append(m.discussion, "")
			}
			place = discussionPlace{message: msg.ID}
			byline(title, contributor(msg.Author, msg.Agent), msg.CreatedAt.UTC().Format(messageTime))
			place = discussionPlace{message: msg.ID, part: discussionDetails}
			if r := msg.Request; r != nil {
				add(fmt.Sprintf("Request to %s · %s", r.To, m.targetState(t, r.Revision, r.Start, r.Quote)))
			} else if r := msg.Response; r != nil {
				add("Review outcome · " + r.Outcome)
			}
			place = discussionPlace{message: msg.ID, part: discussionBody}
			m.discussion = formatMessage(m.discussion, msg, width, record)
			if msg.EditedAt != nil {
				place = discussionPlace{message: msg.ID, part: discussionEdit}
				byline(dim, "edited by "+Safe(msg.EditedBy), msg.EditedAt.UTC().Format(messageTime))
			}
		}
	}
	if m.threadPlace.message != "" && m.places[m.threadRow].message != m.threadPlace.message {
		m.threadPlace = discussionPlace{} // The message was removed.
	}
	m.clampDiscussion()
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
		label = Safe(m.view.Path) + " · " + state + " · " + mode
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
	if p := &m.presence; p.done != nil {
		if p.stop != nil && m.inputBusy() {
			label = "F8 leave · " + label
		}
		label = "Presence: " + p.status + " · " + label
	}
	return title + line(label, m.width) + reset
}

// Drop optional shortcuts as a unit rather than advertising half a command.
// Warnings, input and confirmation text are not shortcut lists.
func shortcuts(text string, width int) string {
	visible := line(text, width)
	if len(visible) < len(text) {
		const sep = " · "
		if i := strings.LastIndex(text[:min(len(text), len(visible)+len(sep))], sep); i >= 0 {
			return visible[:i]
		}
	}
	return visible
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
	hint := "? help · q quit · : commands"
	if m.readOnly() {
		hint += " · Read-only"
	} else if !m.threads {
		hint += " · v select"
	}
	if m.current() != nil {
		hint += " · [ ] threads · m details"
		if !m.readOnly() {
			hint += " · r reply"
		}
		if m.canResolve() {
			hint += " · x status"
		}
	}
	if m.mark != nil {
		hint = "Selection · c comment · Esc cancel"
		if m.allowed("highlight") {
			hint = "Selection · c comment · H highlight · Esc cancel"
		}
	}
	if m.mark == nil {
		if len(m.view.Artifacts) != 0 {
			hint += " · Y Targets"
		}
		hint += " · / search"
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
	if m.work != nil {
		hint = "W tree · L link · b bookmark · F follow · " + hint
		if m.mark != nil && m.readOnly() {
			hint = "L link · b bookmark · Esc cancel · W tree"
		}
	}
	if b := m.batch; b != nil {
		switch {
		case b.reselect:
			hint = fmt.Sprintf("Reselect #%d · v move c · Y Targets · Esc back", b.index+1)
		case m.mark != nil:
			hint = "Selection · c private · H immediate highlight · Esc cancel"
		default:
			hint = "V review"
			if len(m.view.Artifacts) != 0 {
				hint += " · Y Targets"
			}
			hint += " · ? help · q quit · v select · A reviewer · : commands · r reply now"
		}
		if status == "" {
			status = "Private · memory only · Replies and other thread actions are immediate"
		}
	}
	if status == "" {
		status = "Tab panes · Ctrl+L view · arrows move · g/G top/end · t raw/rendered"
		if m.threads {
			status = "Tab document · Ctrl+L view · j/k scroll · g/G top/end"
		}
		status = shortcuts(status, m.width)
	}
	if m.noticeHint == "" {
		hint = shortcuts(hint, m.width)
	}
	if busy := m.busyStatus(); busy != "" {
		status = busy
	}
	if m.savedOp != "" {
		hint = "q quit"
		if m.presence.stop != nil {
			hint = shortcuts("F8 leave · :Leave presence · q quit", m.width)
		}
	}
	return Safe(status), hint
}

func (m *model) busyStatus() string {
	switch {
	case m.task == "editor":
		return "Opening editor…"
	case m.task != "":
		return "Saving " + m.task + "…"
	case m.refreshErr != nil && m.notice == "":
		return "Refresh failed: " + m.refreshErr.Error()
	case !m.streaming && m.notice == "":
		return "Waiting for connection · Ctrl+C quit"
	case m.syncing && m.notice == "":
		return "Refreshing…"
	}
	return ""
}

func (m *model) composerLabel() string {
	d := m.draft
	if d.Op == "" {
		return "Text: "
	}
	if d.stale && d.unconfirmed {
		return "Draft stale: "
	}
	label := "Comment: "
	switch d.Op {
	case "private", "revise":
		label = "Private: "
	case "note":
		label = "Cover note: "
	case "reviewer":
		label = "Reviewer: "
	case "reply":
		label = "Reply: "
	case "assign":
		label = "Assign: "
	case "request":
		label = "Request to: "
		if d.Assignee != "" {
			label = "Question: "
		}
	case "complete":
		label = "Complete: "
	case "approve":
		label = "Approve: "
	case "suggest":
		label = "Replacement: "
	case "author":
		label = "Author: "
	case "edit":
		label = "Edit: "
	}
	return label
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
	if m.canParticipate() {
		add(": Join presence · Enter to check your name and audience · y to join")
		add("Joining shares your name with other participants in this document")
		add(": Live participants · j/k scroll · Esc back · : Leave presence")
		add("F8                  leave presence even during a save or refresh")
	}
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
	add("Ctrl+L              Review → Focus (threads) → Reader (document) → Review")
	add("Tab                 switch panes, even when collapsed or drafting")
	add(":                   command palette · type to narrow · ↑/↓ then Enter")
	add("In the palette      choose view, density or theme for this session")
	add("h j k l / arrows    move left, down, up, right")
	add("g G / 0 $           top, bottom / start, end of row")
	add("t                   toggle raw and rendered Markdown")
	add("Y                   Targets · whole artifacts, diagram elements and images")
	add("In Targets          n/p next/previous · [ ] artifact · j/k scroll · Esc back")
	if !m.readOnly() {
		add("Enter               comment on target · R on verified image for a region")
		add("Region              x,y,width,height · basis points from top left (0–10000)")
		add("v then move         select through the cursor (either direction)")
		if m.allowed("highlight") {
			add("c / H               comment / highlight selection")
		} else {
			add("c                   comment on selection")
		}
	}
	add("[ ]                 previous / next thread and passage · › active · │ marked")
	add("j/k or g/G          scroll discussion when focused")
	add("m                   details and IDs · n/p messages · L copy link")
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
		add("Enter / Ctrl+J      indicated action / insert newline in a message")
		add("←/→ · Ctrl+P/N      move caret by character / line · Backspace deletes")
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
		return paint(view, m.width, lightBase, lightTheme)
	case "dark":
		return paint(view, m.width, darkBase, darkTheme)
	}
	return view
}

// System uses attributes on the terminal's own colors. Explicit themes
// use the fixed xterm cube and grayscale, not configurable ANSI 0–15.
const (
	lightBase = "\x1b[38;5;234;48;5;255m"
	darkBase  = "\x1b[38;5;255;48;5;234m"
)

var (
	lightTheme = theme(lightBase, "\x1b[38;5;24m", "\x1b[38;5;54m", "\x1b[38;5;94m")
	darkTheme  = theme(darkBase, "\x1b[38;5;117m", "\x1b[38;5;183m", "\x1b[38;5;222m")
)

func theme(base, accent, code, mark string) *strings.Replacer {
	return strings.NewReplacer(
		reset, reset+base, title, title+accent, textStyle["h1"], textStyle["h1"]+accent,
		inlineCode, inlineCode+code, blockCode, blockCode+code,
		activeStyle, activeStyle+mark, highlightStyle, highlightStyle+mark,
	)
}

// Paint through the last column, including empty rows. The only non-text
// runs are our SGR attributes and zero-width display receipts (CSI … z).
func paint(view string, width int, base string, palette *strings.Replacer) string {
	var b strings.Builder
	spaces := strings.Repeat(" ", width)
	for row := range strings.SplitSeq(view, "\n") {
		if b.Len() != 0 {
			b.WriteByte('\n')
		}
		b.WriteString(base)
		palette.WriteString(&b, row)
		remaining := width
		for {
			text, control, ok := strings.Cut(row, "\x1b[")
			remaining -= uniseg.StringWidth(text)
			if !ok {
				break
			}
			row = control[strings.IndexAny(control, "mz")+1:]
		}
		if remaining > 0 {
			b.WriteString(spaces[:remaining])
		}
		b.WriteString(reset)
	}
	return b.String()
}

func (m *model) screen() string {
	if b := m.batch; b != nil && (b.prompt != "" || b.locked != "" || b.preview && !m.help) {
		return m.reviewScreen()
	}
	if m.presence.open {
		return m.presenceScreen()
	}
	if m.targets != nil {
		return m.targetScreen()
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
		switch {
		case m.split:
			for i := -1; i < m.docHeight; i++ {
				lines = append(lines, m.documentLine(i)+" │ "+m.threadLine(i))
			}
		case m.threads:
			for i := -1; i < m.threadHeight; i++ {
				lines = append(lines, m.threadLine(i))
			}
		default:
			for i := -1; i < m.docHeight; i++ {
				lines = append(lines, m.documentLine(i))
			}
		}
	}
	var footer []string
	if m.draft != nil && m.picker == nil && m.panel == nil && !m.help && (m.console == nil || !m.console.stopped) {
		footer = m.composerLines()
	} else {
		status, hint := m.footer()
		footer = []string{line(status, m.width), line(hint, m.width)}
	}
	available := max(0, m.height-len(footer))
	for len(lines) < available {
		lines = append(lines, "")
	}
	lines = append(lines[:available], footer...)
	return strings.Join(lines[len(lines)-m.height:], "\n")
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
	pad := strings.Repeat(" ", (m.threadWidth-m.discussionWidth())/2)
	if i < 0 {
		width := m.threadWidth - len(pad)
		if d := m.draft; d != nil && d.Op == "edit" && !d.stale {
			label := "Edit #" + Safe(d.ID)
			if m.threads {
				label = m.modeName() + " · " + label
			}
			return pad + heading(label, width, m.threads, false)
		}
		label := "Threads"
		if m.threads {
			label = m.modeName() + " · Threads focus"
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
		return pad + heading(label, width, m.threads, false)
	}
	if row := i + m.threadTop; row < len(m.discussion) {
		return pad + m.discussion[row]
	}
	return ""
}

func (m *model) documentLine(i int) string {
	if i < 0 {
		label := "Document"
		pad := m.gutter(-1)
		if !m.threads {
			label = m.modeName() + " · Document focus"
			if m.docWidth-m.leftPad() < 23 {
				label, pad = m.modeName()+" Document focus", ""
			}
		}
		label += fmt.Sprintf(" %d/%d", m.cursor.row+1, len(m.rows))
		return pad + heading(label, m.docWidth-len(pad), !m.threads, m.split)
	}
	row := m.top + i
	var b strings.Builder
	used := m.leftPad()
	style := ""
	if row < len(m.rows) {
		b.WriteString(m.gutter(row))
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
	} else if m.split {
		return strings.Repeat(" ", m.docWidth)
	}
	if style != "" {
		b.WriteString(reset)
	}
	if used == m.leftPad() && row == m.cursor.row && !m.threads {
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
			return "\x1b[7;1;4m"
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
		if m.activeMark(ch.Start) {
			return activeStyle
		}
		i := sort.Search(len(spans), func(i int) bool { return spans[i].end > ch.Start })
		if i < len(spans) && spans[i].start <= ch.Start && spans[i].end >= ch.End {
			return highlightStyle
		}
	}
	return textStyle[ch.Style]
}
