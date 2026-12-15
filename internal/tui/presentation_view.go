package tui

import (
	"fmt"
	"slices"
	"strings"
)

func (m *model) reviewLabel(state, mode string) string {
	b, p := m.batch, m.view.Presentation
	label := fmt.Sprintf("%d unsent", len(b.comments))
	if b.note != "" {
		label += " + note"
	}
	if b.noteStale || slices.ContainsFunc(b.comments, func(c privateComment) bool { return c.stale }) {
		label += " · STALE"
	}
	if p.Finished {
		label += " · Review finished"
	}
	if b.pending != nil && m.task != "review" {
		label = "Unconfirmed · " + label
	}
	label += " · " + p.Title + " · Presenter " + p.Author + " · Reviewer " + m.author + " · " + state + " · " + mode
	return Safe(label)
}

func (m *model) reviewHelp(add func(string)) {
	add("V   Review preview · unsent work is private, memory only; exit loses it")
	add("A   Change reviewer for this run (display name, not a login)")
	add("v then move, c   Private comment · Enter queues it, never posts")
	add("Replies, highlights and all other thread actions are immediate; not a submission.")
	add("In Review preview:")
	add("n/p   Next/previous · j/k scroll · g/G top/end · Esc document")
	add("e   Edit · Ctrl+U clear · Enter save · d then y remove comment")
	add("r   Reselect · v then move, c to replace only that target")
	add("N   Cover note · empty Enter removes it. Sent notes are permanent shared history.")
	add("STALE   Check changed source; reselect or remove each comment; N then Enter to reaffirm the note.")
	add("s   Send review · after a lost receipt, s retries that exact send or finish")
	add("f   Finish review · y confirm or Esc cancel · ends batches for everyone, not discussions")
	add("?   Return from help · q quits; confirm losing private work with y")
}

func (m *model) reviewHeight() int { return max(0, m.height-5-m.composerExtra()) }

// Build the complete ordered preview on changes, not on each cursor step or
// keystroke. Quoting before wrapping keeps CRLF, whitespace and controls visible.
func (m *model) drawReview(focus bool) {
	b, p := m.batch, m.view.Presentation
	// A background cursor advance doesn't change an immutable retry.
	if b.pending == nil || focus {
		m.inspection++
	}
	b.preview, b.reselect = true, false
	var rows []string
	add := func(text string) { rows = wrap(rows, text, m.width) }
	if b.pending != nil {
		r := b.pending.request
		kind := "Send review"
		if r.Finish {
			kind = "Finish review"
		}
		add(kind + " · " + r.SubmissionID)
		add("Original revision " + r.Revision)
	}
	if b.note != "" {
		label := "Cover note"
		if b.noteStale {
			label += " · STALE"
		}
		add(fmt.Sprintf("%s: %q", label, b.note))
	}
	selected := 0
	for i, c := range b.comments {
		marker := "  "
		if i == b.index {
			marker, selected = "> ", len(rows)
		}
		if c.stale {
			marker += "STALE "
		}
		add(fmt.Sprintf("%s#%d · bytes [%d,%d) · %q", marker, i+1, c.Start, c.Start+len(c.Quote), c.Quote))
		add(fmt.Sprintf("  Body: %q", c.Body))
	}
	if !m.unsent() {
		add("No unsent work")
	}
	add(fmt.Sprintf("Reviewer %q · Presenter %q · %q", m.author, p.Author, p.Title))
	add("Private, memory only · lost on exit · names are not logins")
	add("N cover note · n/p choose · e edit · d remove · r reselect")
	add("s Send review · f Finish review · j/k scroll · ? help · Esc back")
	add(fmt.Sprintf("Review %s · cursor %d", p.ReviewID, p.Cursor))
	add("Document " + m.view.DocumentID)
	add("Instance " + m.view.Instance)
	add("Current revision " + m.view.Revision)
	if r := b.receipt; r != nil {
		add(fmt.Sprintf("Last receipt · cursor %d · %s", r.Cursor, r.SubmissionID))
		add("Reviewed revision " + r.Revision)
		for _, id := range r.ThreadIDs {
			add("Thread #" + id)
		}
	}
	b.lines = rows
	if focus {
		b.top = 0
		if b.index > 0 {
			b.top = selected
		}
	}
	b.top = min(b.top, max(0, len(rows)-m.reviewHeight()))
}

func (m *model) reviewFooter() (string, string) {
	b := m.batch
	status := "n/p choose · e edit · d remove · r reselect · j/k scroll"
	hint := "s Send review · f Finish review · N cover note · ? help · Esc back"
	if m.width < 65 {
		status = "n/p e d r · N note · j/k"
		hint = "s send · f finish · ? Esc"
	}
	if m.view.Presentation.Finished {
		hint = "Review finished · ? help · Esc back"
	}
	if b.problem != "" {
		status = Safe(b.problem)
	}
	switch {
	case m.task == "review":
		return "Waiting for receipt…", "Ctrl+C quit"
	case b.pending != nil:
		hint = "Unconfirmed · s retry exactly · Esc inspect document"
	case m.syncing && b.problem == "":
		status = "Waiting for fresh connection"
	}
	return status, hint
}

func (m *model) privateFooter() (string, string) {
	d := m.draft
	status, label := "Enter queue · Ctrl+J newline · Esc cancel · memory only", "Private: "
	switch d.Op {
	case "note":
		status, label = "Enter save · empty removes · Ctrl+J newline · Esc cancel", "Cover note: "
	case "revise":
		status = "Enter save · Ctrl+J newline · Esc cancel · Ctrl+U clear"
	case "reviewer":
		status, label = "Enter set for this run · Esc cancel", "Reviewer: "
	}
	if d.stale {
		status = "STALE · Enter keep · Esc cancel"
	}
	if m.notice != "" {
		status = Safe(m.notice)
	}
	return status, label
}

func (m *model) reviewScreen() string {
	b := m.batch
	rows := make([]string, m.height)
	set := func(i int, s string) {
		if i >= 0 && i < len(rows) {
			rows[i] = line(Safe(s), m.width)
		}
	}
	confirm := false
	switch {
	case b.prompt == "quit":
		set(0, "Discard unsent work and quit?")
		set(1, "Private work is memory only and cannot be recovered.")
		if b.pending != nil {
			set(2, "Unconfirmed · it may already have been shared.")
		}
		confirm = true
	case b.locked != "":
		set(0, "Review changed · access lost")
		set(1, b.locked)
		set(2, "Private work locked · no retries under another identity")
		set(m.height-1, "q quit")
	case b.prompt == "discard":
		set(0, "Discard unsent changes?")
		set(1, "Only the current edit will be lost.")
		confirm = true
	case b.prompt == "finish":
		set(0, "Finish review?")
		set(1, "Ends new batches for everyone. Threads are unchanged.")
		set(2, "Does not approve, resolve or delete anything.")
		if m.width < 54 {
			set(1, "Ends all batches.")
			set(2, "No approval.")
			set(3, "Threads unchanged.")
		}
		set(4, "Reviewer "+m.author+" · "+m.view.Presentation.Title)
		confirm = true
	case b.prompt == "remove":
		c := b.comments[b.index]
		set(0, fmt.Sprintf("Remove comment? #%d", b.index+1))
		set(1, fmt.Sprintf("bytes [%d,%d) · %q", c.Start, c.Start+len(c.Quote), c.Quote))
		set(2, fmt.Sprintf("Body: %q", c.Body))
		confirm = true
	default:
		rows[0] = m.banner()
		header := "Review preview"
		if n := len(b.comments); n > 0 {
			header += fmt.Sprintf(" · %d/%d", b.index+1, n)
		}
		set(1, header+" · Reviewer "+m.author)
		disclosure := "Cover note becomes permanent shared history"
		if m.width < len(disclosure) {
			disclosure = "Note shared forever"
		}
		set(2, disclosure)
		if n := m.reviewHeight(); n > 0 {
			copy(rows[3:3+n], b.lines[b.top:])
		}
		status, hint := m.reviewFooter()
		if m.privateEditor() {
			status, hint = m.privateFooter()
			input := m.composerLines(hint)
			set(m.height-len(input)-1, status)
			for i, text := range input {
				set(m.height-len(input)+i, text)
			}
		} else if m.console != nil && m.console.stopped {
			status, hint = "Esc to resume", "Text entry blocked · Ctrl+C quit"
		} else {
			confirm = m.task == ""
		}
		if !m.privateEditor() {
			set(m.height-2, status)
			set(m.height-1, hint)
		}
	}
	if b.prompt != "" {
		set(m.height-1, "y confirm · Esc cancel")
	}
	// Use the same display receipt as proposal decisions. A queued s or y
	// cannot publish or discard work before its actual preview/prompt paints.
	if confirm {
		if b.prompt == "quit" || m.height >= 6 && m.width >= 19 {
			rows[0] = fmt.Sprintf(frameFormat, m.inspection, m.width, m.height, 0, 0, 1) + rows[0]
		} else {
			set(m.height-1, "Need 19×6 · Esc")
		}
	}
	return strings.Join(rows, "\n")
}
