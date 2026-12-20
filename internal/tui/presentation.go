package tui

import (
	"crypto/rand"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// Presentation work never enters ordinary draft recovery or reply prefills.
type privateReview struct {
	comments           []privateComment
	note, noteRevision string
	noteStale          bool
	recovery           reviewRecovery
	dialog             reviewDialog
	answer             *savedAnswerEdit
	pending            *delivery
	receipt            *review.Receipt

	preview, reselect       bool
	unavailable             bool // waiting for a snapshot of the original binding
	index, top              int
	lines                   []string
	prompt, problem, locked string
}

type privateComment struct {
	review.DraftComment
	Thread   string `json:"thread,omitempty"`
	Guard    string `json:"guard,omitempty"`
	Revision string `json:"revision"`
	Stale    bool   `json:"stale"`
}

// Never advance guards or rebuild the body for an uncertain operation.
type delivery struct {
	request review.Submission
	cursor  int
}

type deliveryMsg struct {
	attempt *delivery
	receipt review.Receipt
	err     error
	saveErr error
}

func differentPresentation(a, b session.View) bool {
	if a.Presentation == nil || b.Presentation == nil {
		return a.Presentation != b.Presentation
	}
	return a.Presentation.ReviewID != b.Presentation.ReviewID || a.Instance != b.Instance || a.DocumentID != b.DocumentID
}

func (m *model) privateEditor() bool {
	if m.draft != nil {
		switch m.draft.Op {
		case "private", "revise", "note":
			return true
		}
	}
	return false
}

func (m *model) unsent() bool {
	b := m.batch
	return b != nil && (b.pending != nil || b.answer != nil || len(b.comments) != 0 || b.note != "" || m.privateEditor() && m.draft.Body != "")
}

// After finish an immediate reply uses the ordinary terminal checkpoint,
// never the private queue's encrypted recovery record.
func (m *model) unsavedReply() bool {
	d := m.draft
	return d != nil && d.Op == "reply" && d.Body != "" && (d.store == nil || d.checkpointFailed)
}

func (m *model) leaveReview() tea.Cmd {
	if m.batch == nil || m.draftPost != nil {
		return m.leaveOrdinaryReview()
	}
	if !m.unsent() && m.batch.recovery.store == nil && !m.unsavedReply() {
		return m.quit()
	}
	m.askReview("quit")
	return nil
}

// The bound pair can disappear and return on this listener. Unlike a
// network gap, a refusal ends the pass immediately. Keep private work and
// any uncertain delivery, but hide the old view until a fresh read succeeds.
func (m *model) suspendReview(err error) bool {
	b := m.batch
	if b == nil || !errors.Is(err, session.ErrDocumentUnavailable) && !errors.Is(err, session.ErrPresentationUnavailable) {
		return false
	}
	if !b.unavailable {
		b.unavailable, m.syncing = true, true
		m.clearComparison()
		m.notice = ""
		if b.prompt != "quit" {
			m.askReview("")
		}
	}
	return true
}

// Do not install the replacement, show old work in it or interpret a queued
// receipt as authority to clear anything. Only an explicit exit remains.
func (m *model) lockReview(err error) tea.Cmd {
	if m.batch == nil || !m.unsent() && !m.unsavedReply() && m.batch.recovery.store == nil {
		return m.fail(err)
	}
	m.revokeDraftPost()
	m.closeDraftQuit()
	m.cancel()
	m.presence.end()
	m.clearComparison()
	m.batch.locked = Safe(err.Error())
	m.askReview("")
	return nil
}

func (m *model) replyTarget(id string) *session.Thread {
	i := replyIndex(m.view, id)
	if i < 0 {
		return nil
	}
	t := &m.view.Threads[i]
	l := t.Location
	if t.Hidden() || l.State != "attached" || *l.End > len(m.view.Markdown) || threadGuard(t) == "" || t.Controls[0].ID != id {
		return nil
	}
	if !t.Target.IsZero() {
		start, end, ok := artifact.Lookup(m.view.Artifacts, t.Target)
		if !ok || start != *l.Start || end != *l.End {
			return nil
		}
	}
	return t
}

func (m *model) currentItem(c *privateComment) bool {
	if c.Revision != m.view.Revision {
		return false
	}
	if c.Answer != nil {
		return m.view.QuestionInventory().ValidateAnswer(c.Start, c.Quote, c.Answer) == nil
	}
	if c.Thread != "" {
		t := m.replyTarget(c.Thread)
		return t != nil && threadGuard(t) == c.Guard
	}
	if c.Start < 0 || c.Start > len(m.view.Markdown) || !strings.HasPrefix(m.view.Markdown[c.Start:], c.Quote) {
		return false
	}
	if c.Target.IsZero() {
		return true
	}
	start, end, ok := artifact.Lookup(m.view.Artifacts, c.Target)
	return ok && start == c.Start && end == start+len(c.Quote)
}

// Staleness is sticky. Even if intervening changes are reverted, only an
// explicit choice of the selection, thread or note can renew its evidence.
func (m *model) checkReview() bool {
	b := m.batch
	changed := false
	for i := range b.comments {
		c := &b.comments[i]
		if !c.Stale && !m.currentItem(c) {
			c.Stale, changed = true, true
		}
	}
	if e := b.answer; e != nil && !e.Stale {
		i := m.matchQuestion(e.Quote)
		if e.Revision != m.view.Revision || i < 0 || m.view.Questions[i].Start != e.Start {
			e.Stale, changed = true, true
		}
	}
	if b.note != "" && !b.noteStale && b.noteRevision != m.view.Revision {
		b.noteStale, changed = true, true
	}
	if d := m.draft; m.privateEditor() && !d.stale {
		c := m.editorItem()
		if c.Revision != m.view.Revision || d.Op != "note" && (c.Stale || !m.currentItem(&c)) {
			d.stale, changed = true, true
			m.mark = nil
		}
	}
	if changed {
		b.recovery.changed()
	}
	return changed
}

func (m *model) refreshReview(old session.View, changed bool) {
	b, p := m.batch, m.view.Presentation
	if d := m.find.dialog; d != nil && d.mode == ":" && old.Presentation.Finished != p.Finished {
		d.stale = true // A queued reply command cannot turn into an immediate one.
	}
	if b.prompt == "finish" && (changed || p.Finished) {
		m.askReview("")
	}
	if b.prompt == "renewAnswer" && (changed || p.Finished || m.renewalIndex() < 0) {
		m.askReview("")
		b.problem = "Question changed · inspect again"
	}
	if b.prompt == "inspect" {
		t := m.replyTarget(b.comments[b.index].Thread)
		if changed || p.Finished || t == nil || threadGuard(t) != b.dialog.guard {
			m.askReview("")
			b.problem = "Thread changed · inspect again"
		}
	}
	if stale := m.checkReview(); b.preview && (stale || changed ||
		old.Presentation.Cursor != p.Cursor || old.Presentation.Finished != p.Finished ||
		!reflect.DeepEqual(old.Threads, m.view.Threads)) {
		m.drawReview(false)
	}
}

func (m *model) canDraftReview() bool {
	switch {
	case m.batch.pending != nil:
		m.notice = "Unconfirmed · V to inspect and retry"
	case m.view.Presentation.Finished:
		m.notice = "Review finished · no new batches"
	case !validReviewer(m.author):
		m.notice = "A to choose a reviewer (1–4096 bytes)"
	default:
		return true
	}
	return false
}

func validReviewer(name string) bool {
	return len(name) <= 4096 && strings.TrimSpace(name) != "" && utf8.ValidString(name)
}

func (m *model) changeReviewer(name string) {
	if !validReviewer(name) {
		m.notice = "Reviewer required (max 4096 bytes)"
		return
	}
	m.draft, m.notice = nil, "Reviewer set for this session"
	if m.author != name {
		m.author = name
		m.batch = &privateReview{}
		m.replies = replyAlerts{}
		m.trackReplies()
		m.rebindReviewer()
	}
}

func (m *model) privateSelection(start int, quote string) {
	m.privateTarget(start, quote, artifact.Target{})
}

func (m *model) privateTarget(start int, quote string, target artifact.Target) {
	b := m.batch
	if !m.canDraftReview() {
		return
	}
	if len(quote) >= 1<<20 {
		m.notice = "Selection exceeds 1 MiB request · shorten it"
		return
	}
	if b.reselect {
		c := &b.comments[b.index]
		// A deliberate choice replaces the entire selection, never just
		// its bytes (two regions can have identical source evidence).
		c.Start, c.Quote, c.Target = start, quote, target
		c.Revision, c.Stale = m.view.Revision, false
		b.recovery.changed()
		m.mark = nil
		m.drawReview(true)
		return
	}
	if len(b.comments) == 100 {
		m.notice = "100 items · V to review before adding more"
		return
	}
	m.draft = &draft{Action: session.Action{
		Op: "private", Revision: m.view.Revision, Start: &start, Quote: quote, Target: target,
	}}
	b.recovery.changed()
}

func (m *model) privateReply(t *session.Thread) {
	b := m.batch
	switch {
	case b.reselect:
		m.notice = "Reselect with c or Y · Esc cancel"
	case !m.canDraftReview():
		return
	case m.replyTarget(t.ID) == nil:
		m.notice = "Reply needs an open, attached thread"
	case len(b.comments) == 100:
		m.notice = "100 items · V to review before adding more"
	default:
		m.draft = &draft{Action: session.Action{Op: "private", ID: t.ID, Revision: m.view.Revision, Guard: threadGuard(t)}}
		m.threads = true
		b.recovery.changed()
	}
}

func (m *model) editorItem() privateComment {
	d := m.draft
	if d.Op == "revise" {
		c := m.batch.comments[m.batch.index]
		c.Body = d.Body
		return c
	}
	c := privateComment{Revision: d.Revision, Thread: d.ID, Guard: d.Guard, Stale: d.stale}
	c.Body, c.Quote, c.Target = d.Body, d.Quote, d.Target
	if d.Start != nil {
		c.Start = *d.Start
	}
	return c
}

func (m *model) cancelPrivate() {
	b, d := m.batch, m.draft
	var original string
	switch d.Op {
	case "revise":
		original = b.comments[b.index].Body
	case "note":
		original = b.note
	}
	if d.Body != original {
		m.askReview("discard")
		return
	}
	m.closePrivate()
}

func (m *model) closePrivate() {
	returnToPreview := m.draft.Op == "note" || m.draft.Op == "revise"
	m.mark, m.draft, m.notice = nil, nil, ""
	m.batch.recovery.changed()
	if returnToPreview {
		m.drawReview(true)
	}
}

func (m *model) queuePrivate() {
	b, d := m.batch, m.draft
	if len(d.Body) >= 1<<20 {
		m.notice = "Text exceeds 1 MiB request · shorten it"
		return
	}
	if strings.TrimSpace(d.Body) == "" && !(d.Op == "note" && d.Body == "") {
		m.notice = "Cannot queue blank text"
		return
	}
	switch d.Op {
	case "note":
		b.note, b.noteStale = d.Body, d.Body != "" && d.stale
		b.noteRevision = d.Revision
		if d.Body == "" {
			b.noteRevision = ""
		}
	case "revise":
		b.comments[b.index].Body = d.Body
	case "private":
		b.comments = append(b.comments, m.editorItem())
	}
	m.closePrivate()
	if !b.preview {
		m.notice = "Queued privately · V to review"
		if b.recovery.store == nil {
			m.notice = "Queued privately · memory only · V to review"
		}
	}
}

func (m *model) askReview(prompt string) {
	m.inspection++
	m.batch.prompt, m.batch.dialog = prompt, reviewDialog{}
}

func (m *model) confirmReview(k tea.KeyMsg) tea.Cmd {
	b := m.batch
	if b.prompt == "unlock" {
		return m.unlockKey(k)
	}
	if k.Paste || k.Alt {
		return nil
	}
	if k.Type == tea.KeyEsc {
		m.askReview("")
		return nil
	}
	if b.dialog.lines != nil && k.String() != "y" {
		page := max(0, m.height-2)
		last := max(0, len(b.dialog.lines)-page)
		if k.String() == " " || k.String() == "space" || k.String() == "pgdown" {
			b.dialog.top = min(last, m.keyFrame.prefix(m.inspection))
		} else {
			b.dialog.top = scroll(k.String(), b.dialog.top, last)
		}
		return nil
	}
	// A repeated confirmation in one read is still one decision.
	if k.Type != tea.KeyRunes || len(k.Runes) == 0 || strings.Trim(k.String(), "y") != "" || !m.decisionDisplayed() {
		return nil
	}
	prompt, dialog := b.prompt, b.dialog
	if m.keyFrame.prefix(m.inspection) < len(dialog.lines) {
		return nil
	}
	m.askReview("")
	switch prompt {
	case "quit":
		return m.quit()
	case "discard":
		if b.answer != nil {
			m.closeAnswer(false)
		} else {
			m.closePrivate()
		}
	case "renewAnswer":
		m.renewAnswer()
	case "protect":
		b.recovery.store = dialog.store
		b.recovery.changed()
		if b.preview {
			m.drawReview(false)
		}
	case "rebind":
		m.restoreReview(dialog.store, dialog.saved)
	case "discardReview":
		m.discardReview()
	case "inspect":
		if !m.streaming || m.syncing || m.refreshErr != nil {
			b.problem = "Reconnect and inspect again"
			return nil
		}
		c := &b.comments[b.index]
		c.Revision, c.Guard, c.Stale = m.view.Revision, dialog.guard, false
		b.recovery.changed()
		m.drawReview(true)
	case "remove":
		b.comments = slices.Delete(b.comments, b.index, b.index+1)
		b.recovery.changed()
		b.index = min(b.index, max(0, len(b.comments)-1))
		m.drawReview(true)
	case "finish":
		return m.sendReview(true)
	}
	return nil
}

func (m *model) reviewKey(key string) tea.Cmd {
	b := m.batch
	if key == "esc" {
		b.preview, b.lines = false, nil
		m.notice = ""
		return nil
	}
	n := len(b.comments)
	switch key {
	case "J":
		return m.jumpReply()
	case "K":
		m.protectReview()
	case "u":
		m.startUnlock()
	case "D":
		if b.pending != nil {
			b.problem = "Unconfirmed · retry unchanged with s"
		} else if m.unsent() || b.recovery.store != nil {
			m.askReview("discardReview")
		}
	case "n", "p", "right", "left":
		if n > 0 {
			delta := 1
			if key == "p" || key == "left" {
				delta = -1
			}
			b.index = (b.index + n + delta) % n
			b.recovery.changed()
			m.drawReview(true)
		}
	case "s":
		if !m.decisionDisplayed() {
			b.problem = "Inspect preview before sending"
			return nil
		}
		return m.sendReview(false)
	case "f":
		switch {
		case m.unsent():
			b.problem = "Unsent work · inspect before finishing"
		case m.canDraftReview():
			m.askReview("finish")
		default:
			b.problem = m.notice
		}
	case "N", "e", "d", "r":
		if b.pending != nil {
			b.problem = "Unconfirmed · retry unchanged with s"
			return nil
		}
		if key != "N" && n == 0 {
			b.problem = "No queued items"
			return nil
		}
		b.problem, m.notice = "", ""
		switch key {
		case "N":
			if b.note == "" && !m.canDraftReview() {
				b.problem = m.notice
				return nil
			}
			m.draft = &draft{Action: session.Action{Op: "note", Body: b.note, Revision: m.view.Revision}}
			b.recovery.changed()
		case "e":
			c := b.comments[b.index]
			if c.Answer != nil {
				m.reviseAnswer()
				return nil
			}
			m.draft = &draft{Action: session.Action{Op: "revise", Body: c.Body, Target: c.Target}, stale: c.Stale}
			b.recovery.changed()
		case "d":
			m.askReview("remove")
		case "r":
			if !m.canDraftReview() {
				b.problem = m.notice
				return nil
			}
			if b.comments[b.index].Answer != nil {
				m.inspectAnswer()
				return nil
			}
			if id := b.comments[b.index].Thread; id != "" {
				t := m.replyTarget(id)
				if t == nil {
					b.problem = "Thread unavailable, resolved or unplaced · d remove"
					return nil
				}
				m.askReview("inspect")
				b.dialog.guard = threadGuard(t)
				m.drawReviewDialog()
				return nil
			}
			b.preview, b.reselect, b.lines, m.threads = false, true, nil, false
		}
	default:
		b.top = scroll(key, b.top, max(0, len(b.lines)-m.reviewHeight()))
	}
	return nil
}

func (b *privateReview) fillRequest(req *review.Submission) {
	req.Note = b.note
	for i := range b.comments {
		c := &b.comments[i]
		if c.Thread != "" {
			req.Replies = append(req.Replies, review.DraftReply{Index: i, ThreadID: c.Thread, Guard: c.Guard, Body: c.Body})
		} else {
			req.Comments = append(req.Comments, c.DraftComment)
		}
	}
}

func (m *model) sendReview(finish bool) tea.Cmd {
	b, p := m.batch, m.view.Presentation
	if b.answer != nil || m.privateEditor() {
		b.problem = "Finish or cancel the edit first"
		return nil
	}
	if !m.streaming || m.refreshErr != nil {
		b.problem = "Waiting for fresh connection · try again"
		return nil
	}
	retry := b.pending != nil
	var op delivery
	if retry {
		op = *b.pending
	} else {
		if m.checkReview() {
			m.drawReview(false)
		}
		switch {
		case !m.canDraftReview():
			b.problem = m.notice
			return nil
		case finish && m.unsent():
			b.problem = "Unsent work · inspect before finishing"
			return nil
		case !finish && !m.unsent():
			b.problem = "Queue a comment or add a cover note"
			return nil
		case b.noteStale:
			b.problem = "STALE note · check source, N then Enter"
			return nil
		}
		for i, c := range b.comments {
			if c.Stale {
				b.problem = fmt.Sprintf("STALE #%d · r reselect or d remove", i+1)
				return nil
			}
		}
		op.cursor = p.Cursor
		op.request = review.Submission{ReviewID: p.ReviewID, DocumentID: m.view.DocumentID, Instance: m.view.Instance,
			Revision: m.view.Revision, Author: m.author, Finish: finish, SubmissionID: rand.Text()}
		b.fillRequest(&op.request)
	}
	send, err := session.PrepareReview(m.ctx, m.target, op.request, op.cursor, retry)
	if err != nil {
		b.problem = err.Error()
		return nil
	}
	// Disarm the preview as soon as its action is taken. A queued second
	// press cannot retry an operation before the error is displayed.
	m.inspection++
	b.pending, b.problem = &op, ""
	checkpoint, ok := m.saveReview()
	if !ok {
		if !retry {
			b.pending = nil
		}
		b.problem = "Not sent · " + b.recovery.problem
		return nil
	}
	m.task, m.syncing, m.obsolete = "review", true, m.loading
	store := b.recovery.store
	return func() tea.Msg {
		msg := deliveryMsg{attempt: &op}
		// The task owns the recovery handle until delivery. Reuse the exact
		// frozen checkpoint, never read mutable UI state from this command.
		var beforePost func() error
		if store != nil {
			beforePost = func() error {
				msg.saveErr = store.Save(checkpoint)
				return msg.saveErr
			}
		}
		msg.receipt, msg.err = send(beforePost)
		return msg
	}
}

func (m *model) delivered(msg deliveryMsg) tea.Cmd {
	b := m.batch
	if b == nil || b.pending != msg.attempt || m.task != "review" {
		return nil
	}
	m.task = ""
	if errors.Is(msg.err, session.ErrAccess) {
		return m.lockReview(msg.err)
	}
	m.suspendReview(msg.err)
	if msg.saveErr != nil {
		// Another terminal may already have acted on the frozen intent.
		// Do not thaw it or try to replace the competing checkpoint.
		b.recovery.saved(msg.saveErr)
		b.problem = "Not sent · " + b.recovery.problem
		m.drawReview(false)
	} else if msg.err != nil {
		b.problem = msg.err.Error()
		if !errors.Is(msg.err, session.ErrSubmissionUncertain) {
			b.pending = nil
			m.saveReview()
		}
		m.drawReview(false)
	} else {
		r := msg.receipt
		p := *m.view.Presentation
		p.Cursor, p.Finished = max(p.Cursor, r.Cursor), p.Finished || r.Finish
		m.view.Presentation = &p
		// A receipt can arrive after the stream reported binding loss.
		// Only a fresh snapshot can restore access to the presentation.
		m.batch = &privateReview{receipt: &r, unavailable: b.unavailable}
		m.noticeHint = ""
		if store := b.recovery.store; store != nil && store.Discard() != nil {
			m.noticeHint = "Confirmed · could not clear saved draft"
		}
		m.notice = fmt.Sprintf("Review sent · cursor %d · %s", r.Cursor, r.SubmissionID)
		if r.Finish {
			m.notice = fmt.Sprintf("Review finished · cursor %d · %s", r.Cursor, r.SubmissionID)
		}
	}
	return m.refresh()
}
