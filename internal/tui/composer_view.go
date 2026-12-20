package tui

import (
	"fmt"
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

const composerRows = 5

// Measure and draw the same prompt in both the reading panes and the review
// preview. Keep each key with its effect, wrapping controls before giving
// spare space to optional shortcuts. A nil destination only counts rows.
func (m *model) composerPrompt(dst []string) int {
	n, used := 0, 0
	key := func(text string) {
		// Control labels are ASCII. Give up the divider before taking
		// another row away from the conversation.
		if used == 0 || used+1+len(text) > m.width {
			if dst != nil {
				dst[n] = line(text, m.width)
			}
			n++
			used = len(text)
			return
		}
		sep, cells := " · ", 3
		if used+cells+len(text) > m.width {
			sep, cells = " ", 1
		}
		if dst != nil {
			dst[n-1] += sep + text
		}
		used += cells + len(text)
	}
	notice := func(text string) {
		if dst != nil {
			dst[n] = line(Safe(text), m.width)
		}
		n++
	}
	d := m.draft
	if !d.Target.IsZero() && (d.Op == "comment" || d.Op == "private") {
		if dst == nil {
			n++
		} else {
			notice(artifactTargetLabel(d.Target) + " · " + d.Target.Artifact.Kind + " " + d.Target.Artifact.Key)
		}
	}
	private := m.privateEditor()
	immediate := m.batch != nil && !private && d.Op != "reviewer"
	if !private && (d.stale || d.unconfirmed) {
		state := "Draft stale"
		if d.unconfirmed {
			state = "Unconfirmed"
		}
		if d.Op == "" && d.Body != "" {
			key("Esc read-only")
			key(state)
			key("review changed")
			return n
		}
		key(state)
		if d.Body == "" {
			key("Esc close")
		} else {
			key("Esc keep")
		}
		if d.unconfirmed && m.notice != "" {
			notice(m.notice)
		} else if d.Body != "" {
			key("R read-only")
		}
		return n
	}
	if !private && d.Op != "reviewer" {
		if busy := m.busyStatus(); busy != "" || !m.streaming {
			if busy == "" {
				notice("Offline · " + m.notice)
			} else {
				notice(busy)
			}
			if d.confirming {
				key("Esc back")
			} else if !m.inputBusy() {
				key("Esc cancel")
			}
			return n
		}
	}
	if immediate {
		key("Immediate")
	}
	if d.confirming {
		switch {
		case d.Op != "suggest":
			key("y send")
		case m.width >= len("y propose deletion"):
			key("y propose deletion")
		default:
			key("y propose del.")
		}
		key("Esc back")
		return n
	}

	if d.stale {
		key("STALE")
	}
	action, detail := m.composerAction()
	longRecipient := d.recipientOverflow(m.width)
	if d.Op == "request" && d.Assignee != "" && !longRecipient {
		// Keep the complete recipient with Enter if they fit together.
		recipient := recipientPrefix + d.Assignee
		if len(action)+1+len(recipient) <= m.width {
			key(action + " " + recipient)
		} else {
			key(action)
			key(recipient)
		}
	} else {
		key(action)
	}
	key("Esc cancel")
	multiline := m.multiline()
	if multiline {
		if m.width < len("Ctrl+J newline") {
			key("Ctrl+J NL")
		} else {
			key("Ctrl+J newline")
		}
	}
	if longRecipient {
		// Show an explicit abbreviation and its inspection cue before
		// optional movement controls. Slice only the visible ASCII prefix.
		const hint, sep = "Ctrl+T recipient", " · "
		room := m.width - len(hint) - 3
		withHint := room >= len(recipientPrefix)+2
		if !withHint {
			room = m.width
		}
		if dst != nil {
			preview := "…"
			if room > len(recipientPrefix) {
				preview = recipientPrefix + d.Assignee[:room-len(recipientPrefix)-1] + "…"
			}
			if withHint {
				preview += sep + hint
			}
			dst[n] = preview
		}
		n++
		used = m.width
		if !withHint {
			key(hint)
		}
	}
	if private {
		r := &m.batch.recovery
		if r.store == nil {
			key("memory only")
			key("Ctrl+K protect")
		} else {
			state, problem, _ := strings.Cut(r.status(), " · ")
			key(state)
			if problem != "" {
				key(problem)
			}
		}
		if detail != "" {
			key(detail)
			detail = ""
		}
	}
	if multiline && m.width >= 40 {
		for _, hint := range [...]string{"PgUp/PgDn draft", "Tab panes", "Ctrl+L view"} {
			// A recovery or receipt notice takes precedence over optional
			// shortcuts when those shortcuts would cost another row.
			if used+1+len(hint) <= m.width || m.notice == "" && (!private || hint == "PgUp/PgDn draft") {
				key(hint)
			}
		}
	}
	if dst != nil && detail != "" && used+3 < m.width {
		if d.Op == "edit" {
			detail += " · " + Safe(d.ID)
		}
		dst[n-1] = shortcuts(dst[n-1]+" · "+detail, m.width)
	}
	if m.notice != "" {
		notice(m.notice)
	}
	return n
}

func (m *model) recipientScreen(d *draft) string {
	// The validated handle is ASCII; byte offsets are terminal columns.
	start := d.recipientView - 1
	end := min(start+m.width, len(d.Assignee))
	value := d.Assignee[start:end]
	if m.height == 1 {
		return value
	}

	// Reserve a row each for the value and controls before adding context.
	rows := make([]string, m.height)
	last := m.height - 1
	valueRow := 0
	title := "Request recipient"
	if m.width < len(title) {
		title = "Recipient"
	}
	if last > 1 && m.width >= len(title) {
		rows[0] = heading(title, m.width, true, false)
		valueRow++
	}
	rows[valueRow] = value
	if valueRow+1 < last {
		progress := fmt.Sprintf("%d-%d of %d", start+1, end, len(d.Assignee))
		if len(progress) <= m.width {
			rows[valueRow+1] = progress
		}
	}

	controls := "Esc close · Left/Right · Home/End · PgUp/PgDn"
	switch {
	case m.width >= 22: // Both Esc close and Left/Right fit.
	case m.width >= 20:
		controls = "Esc close · ←/→ move"
	case m.width >= 6:
		controls = "Esc ←→"
	case m.width >= 4:
		controls = line("Esc→←", m.width)
	case m.width == 3:
		controls = "Esc"
		if last > 1 {
			rows[last-1] = keyRow("←/→", m.width)
		}
	default:
		controls = line("→←", m.width)
	}
	rows[last] = keyRow(controls, m.width)
	return strings.Join(rows, "\n")
}

// Keep the effect of Enter separate from optional context for wider screens.
func (m *model) composerAction() (string, string) {
	d := m.draft
	if d.stale {
		return "Enter keep", "" // Only private editors can keep a stale target.
	}
	switch d.Op {
	case "assign":
		return "Enter assign", ""
	case "request":
		if d.Assignee == "" {
			return "Enter continue", ""
		}
		return "Enter send", ""
	case "suggest":
		if d.Body != "" {
			return "Enter suggest", "empty for deletion"
		}
		if m.width < len("Enter propose deletion?") {
			return "Enter propose?", ""
		}
		return "Enter propose deletion?", ""
	case "author":
		return "Enter save", "empty Enter clears"
	case "edit":
		return "Enter save", "old body retained"
	case "comment", "reply":
		if m.reader.Confirm {
			if m.width < len("Enter send (asks first)") {
				return "Enter send?", ""
			}
			return "Enter send (asks first)", ""
		}
	case "private":
		return "Enter queue", ""
	case "note":
		if d.Body == "" && m.batch.note != "" {
			return "Enter remove", ""
		}
		return "Enter save", "empty removes"
	case "revise":
		return "Enter save", "Ctrl+U clear"
	case "reviewer":
		return "Enter set", "for this run"
	}
	return "Enter send", "↑↓ discussion"
}

const draftBadge = " Draft "

func (m *model) composerSize(prompt int) (string, int, int) {
	label := m.composerLabel()
	if m.width >= 40 && m.multiline() && !m.draft.stale && !m.draft.unconfirmed {
		label = draftBadge + " " + label
	}
	if m.width < uniseg.StringWidth(label)+4 {
		label = line(label, 1) + ": "
		if m.width < 6 {
			label = ""
		}
	}
	// Leave a cell for the caret and at least one row for reading.
	return label, max(0, m.width-uniseg.StringWidth(label)-1), min(composerRows, max(1, m.height-3-prompt))
}

// Walk display rows as byte ranges in the draft. Soft breaks belong to the
// following row for caret placement, real line endings to the previous one.
func (d *draft) walkRows(offset, width int, visit func(start, end int, caret, soft bool) bool) {
	start, used := offset, 0
	at := d.caret()
	for g := graphemes.FromString(d.Body[offset:]); g.Next(); {
		s := g.Value()
		pos := offset + g.Start()
		if s[0] == '\r' || s[0] == '\n' {
			if !visit(start, pos, start <= at && at <= pos, false) {
				return
			}
			start, used = pos+len(s), 0
			continue
		}
		cells := uniseg.StringWidth(Safe(s))
		if used+cells > width && pos > start {
			if !visit(start, pos, start <= at && at < pos, true) {
				return
			}
			start, used = pos, 0
		}
		used += cells
	}
	visit(start, len(d.Body), start <= at, false)
}

func (m *model) composerExtra() int {
	if m.draft == nil {
		return 0
	}
	prompt := m.composerPrompt(nil)
	_, width, limit := m.composerSize(prompt)
	if limit == 1 {
		return prompt - 1
	}
	n := 0
	m.draft.walkRows(0, width, func(_, _ int, _, _ bool) bool {
		n++
		return n < limit
	})
	return prompt + n - 2 // geometry already reserves one prompt and one input row
}

func (m *model) composerLines() []string {
	var controls [8]string // target, stale, action, cancel, newline, two recovery labels and notice
	prompt := m.composerPrompt(controls[:])
	label, width, limit := m.composerSize(prompt)
	lines := m.inputLines(m.draft, label, width, limit, prompt)
	for i, control := range controls[:prompt] {
		lines[i] = surface(statusStyle, control, m.width)
	}
	return lines
}

func (m *model) inputLines(d *draft, label string, width, limit, prompt int) []string {
	// A long paste need not allocate a screenful of strings per page.
	type row struct {
		start, end int
		caret      bool
	}
	var window [composerRows]row
	n, focus := 0, -1
	d.walkRows(d.previousLineStart(limit-1), width, func(start, end int, caret, _ bool) bool {
		window[n%limit] = row{start, end, caret}
		if caret {
			focus = n
		}
		n++
		return focus < 0 || n < limit || n <= focus+limit/2
	})
	count := min(n, limit)
	lines := make([]string, prompt+count)
	indent := strings.Repeat(" ", uniseg.StringWidth(label))
	if rest, ok := strings.CutPrefix(label, draftBadge); ok {
		label = focusStyle + draftBadge + reset + rest
	}
	const caret = cursorStyle + "▏" + reset
	for i := range count {
		r := window[(n-count+i)%limit]
		prefix := indent
		if i == 0 {
			prefix = label
		}
		text := Safe(d.Body[r.start:r.end])
		if uniseg.StringWidth(text) > width {
			// A single cluster may exceed a very narrow input area.
			text = line("…", width)
		}
		if r.caret {
			switch d.caret() {
			case r.start:
				text = caret + text
			case r.end:
				text += caret
			default:
				text = Safe(d.Body[r.start:d.caret()]) + caret + Safe(d.Body[d.caret():r.end])
			}
		}
		lines[prompt+i] = surface(draftStyle, prefix+text, m.width)
	}
	return lines
}
