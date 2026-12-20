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
	fixed := ""
	if prefix == "" {
		fixed = selectionStyle
	} else {
		prefix = ruleStyle + prefix + reset
	}
	rows := layoutHTML(markdown.Comment([]byte(msg.Body)), room, "")
	return formatContent(dst, rows, prefix, fixed, record)
}

func formatQuote(dst []string, text string, width int, record func(int)) []string {
	prefix, room := discussionInset("»", width)
	style := markStyle
	if prefix == "" {
		style = selectionStyle
	}
	return formatProse(dst, text, room, prefix, style, record)
}

// Wrap plain discussion text like a paragraph, preserving hard breaks and
// literal Markdown punctuation in a quote. Never interpret it as markup.
func formatProse(dst []string, text string, width int, prefix, style string, record func(int)) []string {
	p := pageLayout{width: width}
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\r\n"), "\n")
		p.caption(line, "plain", lineFormat{})
	}
	return formatContent(dst, p.rows, prefix, style, record)
}

// A message has no document offsets. Count its graphemes, not columns,
// expanded tabs, or table labels and padding whose styles can match text.
func discussionStops(row Row) int {
	if len(row.Cells) == 0 {
		return 1 // Preserve empty lines in code and quotes.
	}
	if row.tableDecor != 0 {
		return len(row.Cells) - int(row.tableDecor)
	}
	cells := row.Cells
	for len(cells) > 0 && cells[0].Style == "marker" {
		cells = cells[1:] // List, heading and quote prefixes or a thematic rule.
	}
	return len(cells)
}

func formatContent(dst []string, rows Rows, prefix, fixed string, record func(int)) []string {
	for _, row := range rows {
		var b strings.Builder
		b.WriteString(prefix)
		style := ""
		for _, cell := range row.Cells {
			next := fixed
			if cell.Style == "pre" {
				// Cards have neither the document's code rail nor its caption.
				next = discussionCode
				if fixed == selectionStyle {
					next = selectionStyle + title
				}
			} else if next == "" {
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
			record(discussionStops(row))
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
	width := m.discussionWidth() - 2*len(m.marginInset())
	messageTime := "02 Jan 15:04:05 UTC"
	if width < 26 {
		messageTime = "02 Jan 15:04 UTC"
	}
	styled := func(style, prefix, text string, room int) {
		m.discussion = formatProse(m.discussion, text, room, prefix, style, record)
	}
	add := func(text string) { styled("", "", text, width) }
	byline := func(marker, style, name, stamp string) {
		prefix, room := discussionInset(marker, width)
		// Keep the time together when a long display name needs its own row.
		size := uniseg.StringWidth(name) + len(stamp)
		if size+1 > room {
			styled(style, prefix, name, room)
			styled(mutedStyle, prefix, stamp, room)
			return
		}
		sep := " · "
		if size+3 > room {
			sep = " "
		}
		record(len(name) + len(sep) + len(stamp))
		m.discussion = append(m.discussion, style+prefix+name+reset+mutedStyle+sep+stamp+reset)
	}
	if t == nil && len(m.view.Threads) > 0 {
		styled(title, "", "No matches", width)
		add("[ ] choose · C clear")
	} else if t == nil {
		styled(title, "", "No threads yet", width)
		styled(mutedStyle, "", "Tab  Document / threads", width)
		if !m.readOnly() {
			add("v    Select text")
			add("c    Comment")
			if m.allowed("highlight") {
				add("H    Highlight")
			}
		}
	} else {
		styled(accentStyle, "", t.Status+" · "+t.Location.State, width)
		if !t.Target.IsZero() {
			styled(markStyle, "", artifactTargetLabel(t.Target), width)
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
		hasOpener := t.HasOpener()
		if !hasOpener {
			prefix, room := discussionInset("•", width)
			styled(title, prefix, "Highlight by "+Safe(t.Author), room)
		}
		if t.Assignee != "" {
			add("Assigned to " + Safe(t.Assignee))
		}
		if len(t.Suggestions) != 0 {
			add(fmt.Sprintf("p Proposals: %d · > evidence", len(t.Suggestions)))
			// Keep the thread readable: pending proposals are behind p, and
			// only decisions stay here as context for the passage.
			for i := range t.Suggestions {
				if s := &t.Suggestions[i]; s.Status != "pending" {
					add(fmt.Sprintf("Proposal %q · %s", s.ID, outcomeLabel(s.Status, s.AppliedRevision)))
				}
			}
		}
		place = discussionPlace{part: discussionQuote}
		if !t.Target.IsZero() {
			if t.Location.State == "attached" {
				styled(markStyle, "", "Current: "+targetExcerpt(m.view.Markdown[*t.Location.Start:*t.Location.End]), width)
			}
			place = discussionPlace{part: discussionOriginal}
			styled(mutedStyle, "", "Original: "+targetExcerpt(t.Anchor.Quote), width)
			styled(mutedStyle, "", "m · revisions and source", width)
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
			marker := "↳"
			if i == 0 && hasOpener {
				marker = "•"
			}
			byline(marker, title, contributor(msg.Author, msg.Agent), msg.CreatedAt.UTC().Format(messageTime))
			place = discussionPlace{message: msg.ID, part: discussionDetails}
			if msg.Answer != nil {
				m.answerDetails(t, add)
				add("Message:")
			} else if r := msg.Request; r != nil {
				add(fmt.Sprintf("Request to %s · %s", r.To, m.targetState(t, r.Revision, r.Start, r.Quote)))
			} else if r := msg.Response; r != nil {
				add("Review outcome · " + r.Outcome)
			} else if a := msg.Address; a != nil {
				add(fmt.Sprintf("%s · message %q", addressLabel(t, msg), a.MessageID))
			}
			place = discussionPlace{message: msg.ID, part: discussionBody}
			m.discussion = formatMessage(m.discussion, msg, width, record)
			if msg.EditedAt != nil {
				place = discussionPlace{message: msg.ID, part: discussionEdit}
				byline("·", mutedStyle, "edited by "+Safe(msg.EditedBy), msg.EditedAt.UTC().Format(messageTime))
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
	// Put operational state ahead of any variable-length names, including
	// a workspace path. Never display a launch alias before a remote login.
	var alerts string
	if p := &m.presence; p.done != nil {
		alerts = "Presence: " + p.status + " · "
		if p.stop != nil && m.inputBusy() {
			alerts = "F8 leave · " + alerts
		}
	}
	if m.batch != nil {
		return surface(bannerStyle, m.reviewLabel(alerts, state, mode), m.width)
	}
	if m.memoryOnly {
		alerts += "Memory only · "
	}

	label, used := fit(alerts+state+" · "+mode, m.width)
	room := m.width - used
	var name, role, identity string
	if room >= 2 && (!m.remote || m.view.Revision != "") {
		if actor := m.view.Actor; actor != nil {
			name, role = contributor(actor.Name, actor.Agent), " ("+Safe(actor.Role)+")"
		} else {
			name = Safe(m.author)
		}
		identity = "as " + name + role
	}

	// Branding must leave room for the authenticated identity and its separator.
	identityWidth := uniseg.StringWidth(identity)
	const brandWidth = 7 // "doct · "
	if m.width >= 40 && room >= 11 && (role == "" || room > brandWidth+identityWidth) {
		label = bindingTitle + "doct · " + reset + label
		room -= brandWidth
	}
	if identity == "" {
		return surface(bannerStyle, label, m.width)
	}

	path := Safe(m.view.Path)
	// Spend spare columns on breathing room, not the other way round.
	// Always leave a visible gap between adjacent fields.
	pathWidth := uniseg.StringWidth(path)
	spare := room - identityWidth - pathWidth
	edge, gap, right := 0, 1, 1
	if spare >= 9 {
		edge, gap, right = 2, 3, 2
	} else if spare >= 4 {
		edge = 1
	}
	header := strings.Repeat(" ", edge) + label
	room -= 2 * edge
	// Reserve the role even when the name itself is wider than the screen.
	if n := room - right - len("as ") - uniseg.StringWidth(role); n > 0 {
		if path != "" && n >= 24 {
			withPath := n - gap - min(11, pathWidth)
			if role == "" {
				n = withPath
			} else if identityWidth > room-right {
				// Share space only when the account already needs clipping.
				n = max(24, withPath)
			}
		}
		if s := line(name, n); s != name {
			identity = "as " + line(s, n-1) + "…" + role
		}
	} else {
		identity = line(strings.TrimSpace(role), room-right)
	}
	room -= uniseg.StringWidth(identity)
	if n := room - gap - right; path != "" && n > 0 {
		if pathWidth > n {
			path = "…" + suffix(path, n-1)
			pathWidth = uniseg.StringWidth(path)
		}
		header += strings.Repeat(" ", gap) + bindingTitle + path + reset
		room -= gap + pathWidth
	}
	return surface(bannerStyle, header+strings.Repeat(" ", room)+identity, m.width)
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

const keyRowInset = "  "

// Only the app's fixed shortcut lists are styled as keys. User text,
// diagnostics and guarded confirmations always get the full available row.
func keyRow(text string, width int) string {
	return renderKeyRow(text, width, false)
}

func renderKeyRow(text string, width int, compact bool) string {
	var b strings.Builder
	separator, gap := " · ", 3
	if compact {
		separator, gap = "  ", 2
	} else if width >= 40 {
		b.WriteString(keyRowInset)
		width -= len(keyRowInset)
	}
	first := true
	for item := range strings.SplitSeq(text, " · ") {
		key, action, _ := strings.Cut(item, " ")
		if strings.HasPrefix(item, "[ ] ") {
			key, action = "[ ]", item[len("[ ] "):]
		}
		cells := uniseg.StringWidth(item)
		if cells > width {
			if first {
				b.WriteString(line(key, width))
			}
			break
		}
		if !first {
			b.WriteString(separator)
		}
		first = false
		b.WriteString(keyStyle)
		b.WriteString(key)
		b.WriteString(reset)
		if action != "" {
			b.WriteByte(' ')
			b.WriteString(action)
		}
		width -= cells + gap
	}
	return b.String()
}

func (m *model) footer() (string, string) {
	plain := func(status, hint string) (string, string) {
		return line(status, m.width), line(hint, m.width)
	}
	if m.console != nil && m.console.stopped {
		return plain("Esc to resume · Text entry blocked · Ctrl+C quit", Safe(m.notice))
	}
	if m.questions != nil {
		return plain("Private answer paused · Ctrl+L return", "Tab panes · t raw/rendered · arrows scroll")
	}
	if m.picker != nil {
		if m.picker.checking {
			if m.refreshErr != nil {
				return plain("Refresh failed · Esc back", Safe(m.refreshErr.Error()))
			}
			return plain("Checking drafts…", "Esc back")
		}
		return plain("r restore · d discard · Esc back", "n/p next/previous · j/k scroll")
	}
	if m.panel != nil {
		return plain(m.panelFooter())
	}
	if m.help {
		return plain("Esc close help · j/k scroll", "? help · q quit")
	}
	status := m.notice
	if status == "" && m.mark == nil {
		status = m.findSummary()
	}
	if busy := m.busyStatus(); busy != "" {
		status = busy
	}
	if m.savedOp != "" {
		hint := "q quit"
		if m.presence.stop != nil {
			hint = "F8 leave · :Leave presence · q quit"
		}
		return line(Safe(status), m.width), shortcuts(hint, m.width)
	}
	if m.noticeHint != "" {
		return plain(Safe(status), Safe(m.noticeHint))
	}

	tab := "Tab threads"
	if m.threads {
		tab = "Tab document"
	}
	const paging = "PgUp/PgDn page"
	var hint string
	switch {
	case m.batch != nil:
		b := m.batch
		switch {
		case b.reselect:
			hint = fmt.Sprintf("Reselect #%d · v move c · Y Targets · Esc back", b.index+1)
		case m.mark != nil:
			hint = "Selection · c private · H immediate highlight · Esc cancel"
		default:
			hint = "V review · v select"
			if len(m.view.Questions) != 0 {
				hint += " · P Questions"
			}
			if len(m.view.Artifacts) != 0 {
				hint += " · Y Targets"
			}
			if m.view.Presentation.Finished {
				hint += " · r reply now"
			} else {
				hint += " · r queue reply"
			}
			hint += " · ? help · q quit · A reviewer · : commands"
		}
		if status == "" {
			if m.view.Presentation.Finished {
				status = "Review finished · new replies are immediate"
			} else {
				status = "Private · " + b.recovery.status() + " · V for recovery · other thread actions are immediate"
			}
		}
	case m.mark != nil:
		hint = "Selection · Esc cancel · c comment"
		if m.allowed("highlight") {
			hint += " · H highlight"
		}
		if m.work != nil {
			if m.readOnly() {
				hint = "Selection · Esc cancel"
			}
			hint += " · L link · b bookmark · W tree"
		}
	default:
		focus, motion := "Focus: Document", "t raw"
		if m.threads {
			focus, motion = "Focus: Threads", "j/k scroll"
		} else if m.raw {
			motion = "t rendered"
		}
		t := m.current()
		compactHints := m.width < 60
		hint = tab
		if compactHints {
			hint = "Tab pane"
			if status == "" {
				hint += " · q quit"
			}
		}
		switch {
		case slices.ContainsFunc(m.saved, m.eligible):
			hint += " · B drafts"
		case m.readOnly():
			hint += " · Read-only"
		case t != nil && t.Status == "open":
			hint += " · r reply"
		case !m.threads:
			hint += " · v select"
		}
		hint += " · ? help"
		denseHints := false
		if status != "" {
			// When status takes the other row, fit quit and reading controls
			// alongside the context's action and help before optional keys.
			hint = "q quit · " + paging + " · " + hint
			denseHints = uniseg.StringWidth(hint)+len(keyRowInset) > m.width
		}
		hint += " · : commands"
		const viewHint = " · Ctrl+L view"
		if status == "" && !compactHints {
			const quitHint = " · q quit"
			// Keep the usual order when both fit; otherwise give the exit the space.
			withView := hint + viewHint + quitHint
			if uniseg.StringWidth(withView)+len(keyRowInset) <= m.width {
				hint = withView
			} else {
				hint += quitHint
			}
		} else {
			hint += viewHint
		}
		if m.work != nil {
			hint += " · W tree · L link · b bookmark · F follow"
		}
		if t != nil {
			hint += " · [ ] threads · m details"
			if m.canResolve() {
				hint += " · x status"
			}
		}
		if len(m.view.Artifacts) != 0 && !m.threads {
			hint += " · Y Targets"
		}
		if len(m.view.Questions) != 0 {
			hint += " · P Questions"
		}
		if status == "" {
			if t != nil {
				focus += " · " + m.threadMarker()
				state := " " + t.Status + "/" + t.Location.State
				// Keep the thread identity but give paging priority over its state.
				room := m.width - uniseg.StringWidth(focus+" · "+paging)
				if room < 0 || uniseg.StringWidth(state) <= room {
					focus += state
				}
			}
			return shortcuts(focus+" · "+paging+" · "+motion, m.width), keyRow(hint, m.width)
		}
		return line(Safe(status), m.width), renderKeyRow(hint, m.width, denseHints)
	}
	if status != "" {
		return line(Safe(status), m.width), keyRow(hint, m.width)
	}
	navigation := tab + " · Ctrl+L view"
	if m.mark != nil && m.width < len("Selection   Esc cancel") {
		navigation = "Esc cancel · " + tab
	}
	navigation += " · " + paging
	if m.threads {
		navigation += " · j/k scroll · g/G top/end"
	} else {
		if m.raw {
			navigation += " · t rendered"
		} else {
			navigation += " · t raw"
		}
		navigation += " · arrows move"
	}
	if m.mark == nil {
		navigation += " · / search · o outline"
	}
	return keyRow(navigation, m.width), keyRow(hint, m.width)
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
		if d.Op == "private" && d.ID != "" {
			label = "Reply: "
		}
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
	if m.view.Actor != nil {
		add("Signed-in account and role control access.")
	} else {
		add("Your display name is not a sign-in.")
	}
	add("Theme and density changes last for this session.")
	add("User settings.json supplies saved defaults.")
	if !m.readOnly() && (m.batch == nil || m.view.Presentation.Finished) {
		actions := "comments and replies"
		if m.batch != nil {
			actions = "replies"
		}
		setting := "off."
		if m.reader.Confirm {
			setting = "on."
		}
		add("Confirm before sending " + actions + ": " + setting)
		add("Required destructive prompts still apply.")
	}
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
	add("P                   Questions · n/p next/previous · Enter visit source · P return")
	add("In Questions        [ ] choose answer · r visit discussion · j/k scroll · Esc back")
	if m.batch != nil {
		m.reviewHelp(add)
	}
	add("Ctrl+L              Review → Focus (threads) → Reader (document) → Review")
	add("Tab                 switch panes, even when collapsed or drafting")
	add(":                   command palette · type to narrow · ↑/↓ then Enter")
	add("In the palette      search settings for view, density and theme")
	add("Page Up / Page Down page through the focused document or discussion")
	if !m.remote && len(m.images) != 0 {
		add(": image previews    show or hide thumbnails from local --asset grants")
	}
	add("h j k l / arrows    move left, down, up, right")
	add("g G / 0 $           top, bottom / start, end of row")
	add("t                   toggle raw and rendered Markdown · see diagram source")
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
	add("[ ]                 previous / next thread and passage")
	add("                    [number] or › active passage · │ other marks")
	add("j/k or g/G          scroll discussion when focused")
	add("m                   details and IDs · n/p messages · L copy link")
	m.findHelp(add)
	m.collaborationHelp(add)
	add("O / F6              compare since your pass · F6 also over a draft")
	add("In comparison       n/p change · t raw · F full · Enter go to · w work · u recompute")
	if m.localPath() {
		add("M                   mark reviewed · shows what is recorded · y confirm · Esc cancel")
	} else if m.canSavePass() {
		add("In comparison       K keep pass for this session · S save encrypted · R restore · X discard")
	} else {
		add("In comparison       K keep pass for this session only · X discard")
	}
	add("> / <               evidence for this thread / back to the original quote")
	if m.view.Actor == nil && m.work == nil && m.batch == nil {
		add("A                   save CLI / terminal display name · empty Enter clears")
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
		add("While composing     PgUp/PgDn move through the draft; Tab switches panes")
		add("                    ↑/↓ or Home/End scroll discussion")
		add("Esc                 cancel; keep stale or unconfirmed text in this review")
		add("If review replaced  Esc reads typed text; copy before Esc dismisses it")
		if m.view.Actor == nil {
			add("B                   saved drafts: r restore · d discard · Esc back")
			if m.batch != nil {
				add("B is only for immediate drafts. Use V then u for protected review drafts.")
			}
		}
	}
	if !m.remote && m.work == nil {
		add("e                   open local $EDITOR at passage")
	}
	add("? / q               help / quit")
	if m.batch == nil {
		add("Ctrl+C              quit; asks before draft loss")
	} else {
		add("Ctrl+C              quit (may ask first)")
	}
	return lines
}

func (m *model) View() string {
	if m.fatal != nil || m.next != nil {
		return "" // Do not render cached content after access loss or handoff.
	}
	return paint(m.screen(), m.width, appearance(m.reader.Theme))
}

func (m *model) screen() string {
	if m.quitPending {
		return m.draftQuitScreen()
	}
	b := m.batch
	if b != nil && (b.prompt != "" || b.locked != "" || b.unavailable) {
		return m.reviewScreen()
	}
	if d := m.draft; d != nil && d.recipientView > 0 {
		return m.recipientScreen(d)
	}
	if b != nil && b.preview && !m.help {
		return m.reviewScreen()
	}
	if c := m.compare; c != nil && c.shown {
		return m.compareScreen()
	}
	if m.presence.open {
		return m.presenceScreen()
	}
	if p := m.questions; p != nil && !p.source {
		return m.questionScreen()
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
		lines = append(lines, heading(p.title, m.width, true, false))
		end := min(len(p.lines), p.top+max(0, m.height-4))
		lines = append(lines, p.lines[p.top:end]...)
		if p.activity == "Proposal" {
			lines[0] = m.markProposal(lines[0], end)
		}
	} else if m.savedOp != "" {
		lines = append(lines, line("Refreshing…", m.width))
	} else if m.help {
		lines = append(lines, heading("Keyboard help", m.width, true, false))
		help := m.helpLines()
		top := min(m.helpTop, max(0, len(help)-max(0, m.height-4)))
		lines = append(lines, help[top:min(len(help), top+max(0, m.height-4))]...)
	} else if len(m.rows) > 0 {
		if m.reviewBar() {
			lines = append(lines, m.reviewActivityRow())
		}
		const divider = ruleStyle + " │" + reset + paneStyle + " " + reset
		for i := -1; i < m.docHeight; i++ {
			switch {
			case m.split:
				lines = append(lines, m.documentLine(i)+divider+m.threadLine(i))
			case m.threads:
				lines = append(lines, m.threadLine(i))
			default:
				lines = append(lines, m.documentLine(i))
			}
			if i < 0 && m.paneGap() != 0 {
				gap := ""
				if m.split || m.threads {
					gap = surface(paneStyle, "", m.threadWidth)
				}
				if m.split {
					gap = strings.Repeat(" ", m.docWidth) + divider + gap
				}
				lines = append(lines, gap)
			}
		}
	}
	var footer []string
	if m.draft != nil && m.picker == nil && m.panel == nil && !m.help && (m.console == nil || !m.console.stopped) {
		footer = m.composerLines()
	} else {
		status, hint := m.footer()
		footer = []string{surface(statusStyle, status, m.width), surface(hintStyle, hint, m.width)}
	}
	available := max(0, m.height-len(footer))
	for len(lines) < available {
		lines = append(lines, "")
	}
	lines = append(lines[:available], footer...)
	return strings.Join(lines[len(lines)-m.height:], "\n")
}

const (
	draftQuitWarning          = "Unsaved draft text will be lost."
	offscreenDraftQuitWarning = "Drafts elsewhere may be lost."
)

func (m *model) draftQuitFits() bool {
	return m.height >= 4 && m.width >= len(draftQuitWarning)
}

func (m *model) draftQuitScreen() string {
	rows := make([]string, m.height)
	switch {
	case m.draftPost != nil || m.quitChecking != nil:
		if m.draftPost != nil {
			rows[0] = line("Waiting for receipt…", m.width)
		} else {
			rows[0] = line("Checking saved draft…", m.width)
		}
		if m.height > 1 {
			rows[1] = keyRow("Esc Cancel", m.width)
		}
	case !m.draftQuitFits():
		rows[0] = line("Esc Cancel · Enlarge to discard", m.width)
	default:
		rows[0] = heading("Quit with an unsaved draft?", m.width, true, false)
		warning := draftQuitWarning
		if m.quitOffscreenWarning {
			warning = offscreenDraftQuitWarning
		}
		rows[1] = line(warning, m.width)
		rows[2] = keyRow("Esc Cancel", m.width)
		if code := m.quitDraftCode.code; code != "" {
			rows[3] = keyRow("Type "+code+" to discard", m.width)
		} else {
			rows[3] = line("Cancel and reopen to discard.", m.width)
		}
	}
	return strings.Join(rows, "\n")
}

func heading(text string, width int, focus, pad bool) string {
	style := paneStyle
	if focus {
		style = focusStyle
	}
	if pad && width >= 28 && uniseg.StringWidth(text)+2 <= width {
		text = "  " + text
	}
	return surface(style, line(text, width), width)
}

func paneHeading(base, label string, width int, focused bool) string {
	style := title
	if focused {
		style = focusStyle
	}
	return surface(base, style+line(label, width)+reset, width)
}

func (m *model) focusedPane(pane string, width int) string {
	const prefix = "> "
	mode := m.modeName()
	for _, label := range [...]string{
		mode + " · " + pane + " focus",
		mode + " " + pane + " focus",
		pane + " focus",
	} {
		if uniseg.StringWidth(label)+len(prefix) <= width {
			return prefix + label
		}
	}
	return prefix + pane
}

func (m *model) threadLine(i int) string {
	pad := strings.Repeat(" ", (m.threadWidth-m.discussionWidth())/2)
	if i < 0 {
		if d := m.draft; d != nil && d.Op == "edit" && !d.stale {
			label := "Edit #" + Safe(d.ID)
			if m.threads {
				label = m.modeName() + " · " + label
			}
			return heading(pad+label, m.threadWidth, m.threads, false)
		}
		label, tag := "Threads", ""
		t := m.current()
		if t != nil {
			if m.threads {
				tag = " " + m.threadMarker()
			} else {
				label = m.threadMarker() + " " + label
			}
		}
		room := m.threadWidth - len(pad)
		if m.threads {
			label = m.focusedPane("Threads", room-len(tag))
		}
		appendLabel := func(detail string) {
			if uniseg.StringWidth(label+detail) <= room {
				label += detail
			}
		}
		if t != nil {
			if ordinal := fmt.Sprintf(" %d/%d", m.active+1, len(m.view.Threads)); uniseg.StringWidth(label+ordinal+tag) <= room {
				label += ordinal
			}
			appendLabel(tag)
			if m.unread(t) {
				appendLabel(" · unread")
			}
		}
		if last := m.lastThreadPage(); last > 0 {
			appendLabel(fmt.Sprintf(" · %d/%d", m.threadTop+1, last+1))
		}
		return paneHeading(paneStyle, pad+label, m.threadWidth, m.threads)
	}
	text := ""
	if row := i + m.threadTop; row < len(m.discussion) && m.discussion[row] != "" {
		text = pad + m.marginInset() + m.discussion[row]
	}
	return surface(paneStyle, text, m.threadWidth)
}

func (m *model) documentLine(i int) string {
	if i < 0 {
		label := "Document"
		position := fmt.Sprintf(" %d/%d", m.cursor.row+1, len(m.rows))
		if !m.threads {
			label = m.focusedPane("Document", m.docWidth-len(position))
		}
		if uniseg.StringWidth(label)+len(position) <= m.docWidth {
			label += position
		}
		return paneHeading("", label, m.docWidth, !m.threads)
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
	} else if m.split {
		return strings.Repeat(" ", m.docWidth)
	} else {
		return ""
	}
	if style != "" {
		b.WriteString(reset)
	}
	if used == 0 && row == m.cursor.row && !m.threads {
		b.WriteString(cursorStyle + " " + reset)
		used++
	}
	body := b.String()
	if m.rows[row].panel {
		body = surface(blockCode, body, m.pageWidth)
		used = m.pageWidth
	}
	if m.split {
		return m.gutter(row) + body + strings.Repeat(" ", m.docWidth-m.leftPad()-used)
	}
	return m.gutter(row) + body
}

func (m *model) style(p point, ch Cell) string {
	if hit := m.find.jump; hit != nil {
		// Never paint an adjacent byte as a deletion or insertion point.
		if ch.Start >= hit.start && ch.End <= hit.end {
			return matchStyle
		}
	} else if !m.threads && p == m.cursor {
		if m.mark != nil {
			return selectCursor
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
	if f := &m.find; ch.Start >= 0 && f.showMatch && f.atSource > 0 {
		hit := f.source[f.atSource-1]
		if ch.Start < hit.End && ch.End > hit.Start {
			return matchStyle
		}
	}
	if len(ch.Style) == 3 && ch.Style[0] == 0 {
		return fmt.Sprintf("\x1b[38;5;%d;48;5;%dm", ch.Style[1], ch.Style[2])
	}
	return textStyle[ch.Style]
}
