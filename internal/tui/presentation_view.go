package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

func (m *model) reviewLabel(alerts, state, mode string) string {
	b, p := m.batch, m.view.Presentation
	label := fmt.Sprintf("%d unsent", len(b.comments))
	if b.note != "" {
		label += " + note"
	}
	if b.answer != nil {
		label += " · editing answer"
	}
	if b.noteStale || b.answer != nil && b.answer.Stale || slices.ContainsFunc(b.comments, func(c privateComment) bool { return c.Stale }) {
		label += " · STALE"
	}
	if p.Finished {
		label += " · Review finished"
	}
	if b.pending != nil && m.task != "review" {
		label = "Unconfirmed · " + label
	}
	unsavedReply := m.unsavedReply()
	if b.recovery.store != nil {
		alerts = b.recovery.status() + " · " + alerts
		if unsavedReply {
			alerts = "Private draft: " + alerts
		}
	} else if m.memoryOnly && !unsavedReply {
		alerts += "Memory only · "
	}
	if unsavedReply {
		alerts = "Memory only: reply · " + alerts
	}
	status := state + " · " + mode + "  " + alerts + label
	if uniseg.StringWidth(status)+uniseg.StringWidth(" · Reviewer …") > m.width {
		// Keep storage warnings and the unsent count intact before spending
		// the last few cells on the connection, even in a narrow composer.
		status = strings.ReplaceAll(alerts+label, " · ", " ")
		if b.recovery.store != nil && !unsavedReply && uniseg.StringWidth(status) > m.width {
			storage := "Saved"
			if b.recovery.dirty {
				storage = "Saving"
			} else if b.recovery.problem != "" {
				storage = "Unsaved"
			}
			status = storage + " " + strings.ReplaceAll(label, " · ", " ")
			if uniseg.StringWidth(status) > m.width {
				status = strings.Replace(status, "Review finished", "Finished", 1)
			}
		}
		room := m.width - uniseg.StringWidth(status) - 1
		if len(state) > room {
			switch state {
			case "connected":
				state = "live"
			case "reconnecting":
				state = "lost"
			case "refreshing":
				state = "sync"
			}
		}
		if len(state) <= room {
			status = state + " " + status
		}
	}
	return m.reviewHeading(status, p.Author, p.Title)
}

// Fit the action and connection first, then the name used to post. Neither
// the presenter nor the title may displace it. The scrollable preview carries
// the full quoted values even if a name cannot fit on one row.
func (m *model) reviewHeading(status, presenter, title string) string {
	var row strings.Builder
	room := m.width
	for _, field := range [...]struct{ label, value string }{
		{"", status}, {"Reviewer ", m.author}, {"Presenter ", presenter}, {"", title},
	} {
		if field.value == "" {
			continue
		}
		room -= len(field.label) // Role labels are ASCII.
		if row.Len() > 0 {
			room -= 3 // " · "
		}
		if room <= 0 {
			break
		}
		if row.Len() > 0 {
			row.WriteString(" · ")
		}
		row.WriteString(field.label)
		value := Safe(field.value)
		part, used := fit(value, room)
		if part != value {
			row.WriteString(line(part, room-1))
			row.WriteString("…")
			break
		}
		row.WriteString(part)
		room -= used
	}
	return row.String()
}

func (m *model) reviewHelp(add func(string)) {
	add("V   Review preview · unsent work is private; memory only unless protected")
	if m.canAnswerQuestion() {
		add("P   Questions · n/p choose · a answer or revise · V preview")
		add("↑/↓ focus · Space choose · + move rank up, - down · Enter queue")
		add("Tab value/explanation · Ctrl+J newline in explanation · Ctrl+U clear")
		add("PgUp/PgDn scroll · Ctrl+L inspect document or return · Ctrl+K protect")
		add("Esc cancel · Ctrl+R inspect unchanged stale question · y reselect")
		add("Changed question? Remove the old answer, then choose again.")
	}
	add("A   Change reviewer for this run (display name, not a login)")
	add("Y for a target or v then move, c for text · Enter queues a private comment, never posts")
	add("r   Queue a reply on an open, attached thread. After finish, r posts immediately.")
	add("J   Visit the next new reply to a discussion you took part in.")
	add("Highlights and other independent thread actions take effect immediately.")
	add(m.hostStatus(100))
	add("In Review preview:")
	add("n/p   Next/previous · j/k scroll · g/G top/end · Esc document")
	add("e   Edit · Ctrl+U clear · Enter save · d then y remove comment")
	add("r   Reselect · Y for a target or v then move, c for text · replaces only that selection")
	add("r   On a reply, inspect its thread · y renews just that reply")
	add("K   Protect this draft here, or Ctrl+K while composing · keep the code separately, then y")
	add("u   Unlock with the same reviewer and code · verify a changed listener before y")
	add("D   Discard this draft and its saved copy · y confirm · cannot discard an uncertain send")
	add("N   Cover note · empty Enter removes it. Sent notes are permanent shared history.")
	add("STALE   Check changed source; reselect or remove each comment; N then Enter to reaffirm the note.")
	add("s   Send review · after a lost receipt, s retries that exact send or finish")
	add("f   Finish review · y confirm or Esc cancel · ends batches for everyone, not discussions")
	add("?   Return from help · q quits; y confirms · only saved changes survive")
}

func (m *model) reviewStart() int {
	if m.height >= 10 {
		return 4
	}
	return 3
}

func (m *model) reviewHeight() int { return max(0, m.height-m.reviewStart()-2-m.composerExtra()) }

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
		if c.Stale {
			marker += "STALE "
		}
		prefix := fmt.Sprintf("%s#%d · ", marker, i+1)
		if c.Answer != nil {
			add(prefix + answerLabel(c.Answer))
			previewAnswer(&c, add)
			add(fmt.Sprintf("  bytes [%d,%d) · %q", c.Start, c.Start+len(c.Quote), c.Quote))
			add("  Selected revision " + c.Revision)
			continue
		}
		if c.Thread != "" {
			add(prefix + "Reply to #" + c.Thread)
			m.replyContext(m.replyTarget(c.Thread), add)
		} else {
			if !c.Target.IsZero() {
				for _, detail := range targetDetails(c.Target) {
					add(prefix + detail)
					prefix = "  "
				}
			}
			add(fmt.Sprintf("%sbytes [%d,%d) · %q", prefix, c.Start, c.Start+len(c.Quote), c.Quote))
		}
		if c.Stale {
			add("  Selected revision " + c.Revision)
		}
		add(fmt.Sprintf("  Body: %q", c.Body))
	}
	if !m.unsent() {
		add("No unsent work")
	}
	add(fmt.Sprintf("Reviewer %q · Presenter %q · %q", m.author, p.Author, p.Title))
	if b.recovery.store == nil {
		add("Private, memory only · lost on exit · K protect · u unlock")
	} else {
		add("Encrypted recovery here only · keep the code separately")
	}
	add("D discard draft · names are not logins")
	add("N cover note · n/p choose · e edit · d remove · r reselect or inspect")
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
		for _, id := range r.ReplyIDs {
			add("Reply #" + id)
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
	status := "n/p choose · e edit · d remove · r inspect/reselect · K protect · u unlock · D discard"
	hint := "s Send review · f Finish review · N cover note · ? help · Esc back"
	if m.width < 65 {
		status = "K protect · u unlock · D discard · n/p e d r"
		hint = "s send · f finish · ? Esc"
	}
	if b.recovery.store != nil {
		status = "D discard draft · n/p choose · e edit · d remove · r inspect/reselect"
		if b.recovery.problem != "" {
			status = "K retry save · " + b.recovery.problem
		}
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

func (m *model) reviewScreen() string {
	b := m.batch
	if b.dialog.lines != nil || b.prompt == "unlock" || b.prompt == "checking" {
		return m.reviewDialogScreen()
	}
	rows := make([]string, m.height)
	set := func(i int, s string) {
		if i >= 0 && i < len(rows) {
			rows[i] = line(Safe(s), m.width)
		}
	}
	confirm := false
	switch {
	case b.prompt == "quit":
		next := 2
		switch {
		case m.unsavedReply():
			set(0, "Quit with unsaved changes?")
			set(1, "Reply will be lost.")
			if m.unsent() || b.recovery.store != nil {
				set(2, "Private draft: "+b.recovery.status())
				next++
			}
		case b.recovery.store == nil:
			set(0, "Discard unsent work and quit?")
			set(1, "Private work is memory only and cannot be recovered.")
		case b.recovery.problem != "" || b.recovery.dirty:
			set(0, "Quit with unsaved changes?")
			set(1, "Unsaved work may be lost.")
		default:
			set(0, "Quit and keep saved draft?")
			set(1, "Keep your code to unlock here later.")
		}
		if b.pending != nil {
			set(next, "Unconfirmed · it may already have been shared.")
		}
		confirm = true
	case b.locked != "":
		set(0, "Review changed · access lost")
		set(1, b.locked)
		set(2, "Private work locked · no retries under another identity")
		set(m.height-1, "q quit")
	case b.unavailable:
		set(0, "Presentation unavailable · reconnecting")
		set(1, "Baseline: missing · comparison cleared")
		set(m.height-1, "q quit")
	case b.prompt == "discardReview":
		set(0, "Discard private draft?")
		set(1, "Deletes this draft and its saved copy only.")
		set(2, "Shared discussion is unchanged.")
		confirm = true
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
		set(4, m.reviewHeading("", "", m.view.Presentation.Title))
		confirm = true
	case b.prompt == "remove":
		c := b.comments[b.index]
		row := 1
		if c.Answer != nil {
			set(0, fmt.Sprintf("Remove answer? #%d", b.index+1))
			set(row, answerLabel(c.Answer))
			row++
			set(row, c.Answer.Summary())
		} else if c.Thread != "" {
			set(0, fmt.Sprintf("Remove reply? #%d", b.index+1))
			set(row, "Reply to #"+c.Thread)
		} else {
			set(0, fmt.Sprintf("Remove comment? #%d", b.index+1))
			if !c.Target.IsZero() {
				set(row, artifactTargetLabel(c.Target))
				row++
			}
			set(row, fmt.Sprintf("bytes [%d,%d) · %q", c.Start, c.Start+len(c.Quote), c.Quote))
		}
		set(row+1, fmt.Sprintf("Body: %q", c.Body))
		confirm = true
	default:
		rows[0] = m.banner()
		header := "Review preview"
		if n := len(b.comments); n > 0 {
			header += fmt.Sprintf(" · %d/%d", b.index+1, n)
		}
		set(1, m.reviewHeading(header, "", ""))
		disclosure := "Cover note becomes permanent shared history"
		if m.width < len(disclosure) {
			disclosure = "Note shared forever"
		}
		set(2, disclosure)
		if m.reviewStart() == 4 {
			rows[3] = m.reviewActivityRow()
		}
		if n := m.reviewHeight(); n > 0 {
			copy(rows[m.reviewStart():m.reviewStart()+n], b.lines[b.top:])
		}
		if m.console != nil && m.console.stopped {
			set(m.height-2, "Esc to resume")
			set(m.height-1, "Text entry blocked · Ctrl+C quit")
		} else if m.privateEditor() {
			footer := m.composerLines()
			n := min(len(rows), len(footer))
			copy(rows[len(rows)-n:], footer[len(footer)-n:])
		} else {
			confirm = m.task == ""
			status, hint := m.reviewFooter()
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
