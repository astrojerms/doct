package tui

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// Private work belongs to one live binding and reviewer. It never enters
// continuity (including its on-disk checkpoints and reply prefills).
type privateReview struct {
	comments  []privateComment
	note      string
	noteStale bool
	pending   *delivery
	receipt   *review.Receipt

	preview, reselect       bool
	index, top              int
	lines                   []string
	prompt, problem, locked string
}

type privateComment struct {
	review.DraftComment
	stale bool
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
	return b != nil && (b.pending != nil || len(b.comments) != 0 || b.note != "" || m.privateEditor() && m.draft.Body != "")
}

func (m *model) leaveReview() tea.Cmd {
	if !m.unsent() {
		return m.quit()
	}
	m.askReview("quit")
	return nil
}

// Do not install the replacement, show old work in it or interpret a queued
// receipt as authority to clear anything. Only an explicit exit remains.
func (m *model) lockReview(err error) tea.Cmd {
	if !m.unsent() {
		return m.fail(err)
	}
	m.cancel()
	m.batch.locked = Safe(err.Error())
	m.askReview("")
	return nil
}

func (m *model) refreshReview() {
	b := m.batch
	if b.prompt == "finish" {
		b.prompt = ""
	}
	for i := range b.comments {
		b.comments[i].stale = true
	}
	b.noteStale = b.note != ""
	if b.preview {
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
		m.bindProfile()
		m.find = findState{}
		m.refreshFind("", false, false)
		m.project()
		m.wrapDiscussion()
	}
}

func (m *model) privateSelection(start int, quote string) {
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
		c.Start, c.Quote, c.stale = start, quote, false
		m.mark = nil
		m.drawReview(true)
		return
	}
	if len(b.comments) == 100 {
		m.notice = "100 comments · V to review before adding more"
		return
	}
	m.draft = &draft{Action: session.Action{Op: "private", Start: &start, Quote: quote}}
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
	m.mark, m.draft, m.notice = nil, nil, ""
	if m.batch.preview {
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
	case "revise":
		b.comments[b.index].Body = d.Body
	case "private":
		b.comments = append(b.comments, privateComment{review.DraftComment{Start: *d.Start, Quote: d.Quote, Body: d.Body}, d.stale})
	}
	m.closePrivate()
	if !b.preview {
		m.notice = "Queued privately · memory only · V to review"
	}
}

func (m *model) askReview(prompt string) {
	m.inspection++
	m.batch.prompt = prompt
}

func (m *model) confirmReview(k tea.KeyMsg) tea.Cmd {
	b := m.batch
	if k.Paste || k.Alt {
		return nil
	}
	if k.Type == tea.KeyEsc {
		m.askReview("")
		return nil
	}
	// A repeated confirmation in one read is still one decision.
	if k.Type != tea.KeyRunes || len(k.Runes) == 0 || strings.Trim(k.String(), "y") != "" || !m.decisionDisplayed() {
		return nil
	}
	prompt := b.prompt
	m.askReview("")
	switch prompt {
	case "quit":
		return m.quit()
	case "discard":
		m.closePrivate()
	case "remove":
		b.comments = slices.Delete(b.comments, b.index, b.index+1)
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
	case "n", "p", "right", "left":
		if n > 0 {
			delta := 1
			if key == "p" || key == "left" {
				delta = -1
			}
			b.index = (b.index + n + delta) % n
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
			b.problem = "No queued comments"
			return nil
		}
		b.problem, m.notice = "", ""
		switch key {
		case "N":
			if b.note == "" && !m.canDraftReview() {
				b.problem = m.notice
				return nil
			}
			m.draft = &draft{Action: session.Action{Op: "note", Body: b.note}}
		case "e":
			m.draft = &draft{Action: session.Action{Op: "revise", Body: b.comments[b.index].Body}}
		case "d":
			m.askReview("remove")
		case "r":
			if !m.canDraftReview() {
				b.problem = m.notice
				return nil
			}
			b.preview, b.reselect, b.lines, m.threads = false, true, nil, false
		}
	default:
		b.top = scroll(key, b.top, max(0, len(b.lines)-m.reviewHeight()))
	}
	return nil
}

func (m *model) sendReview(finish bool) tea.Cmd {
	b, p := m.batch, m.view.Presentation
	if !m.streaming || m.refreshErr != nil {
		b.problem = "Waiting for fresh connection · try again"
		return nil
	}
	retry := b.pending != nil
	var op delivery
	if retry {
		op = *b.pending
	} else {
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
			if c.stale {
				b.problem = fmt.Sprintf("STALE #%d · r reselect or d remove", i+1)
				return nil
			}
		}
		op.cursor = p.Cursor
		op.request = review.Submission{ReviewID: p.ReviewID, DocumentID: m.view.DocumentID, Instance: m.view.Instance,
			Revision: m.view.Revision, Author: m.author, Finish: finish, Note: b.note, SubmissionID: rand.Text()}
		if len(b.comments) > 0 {
			op.request.Comments = make([]review.DraftComment, len(b.comments))
			for i := range b.comments {
				op.request.Comments[i] = b.comments[i].DraftComment
			}
		}
	}
	// Disarm the preview as soon as its action is taken. A queued second
	// press cannot retry an operation before the error is displayed.
	m.inspection++
	b.pending, b.problem = &op, ""
	m.task, m.syncing, m.obsolete = "review", true, m.loading
	ctx, target := m.ctx, m.target
	return func() tea.Msg {
		msg := deliveryMsg{attempt: &op}
		// Check the recipient without sending the private payload. The
		// server checks the same binding again under the publication lock.
		v, err := session.Read(ctx, target)
		if err != nil {
			msg.err = err
			if retry {
				// A failed preflight says nothing about the first attempt.
				msg.err = errors.Join(err, session.ErrSubmissionUncertain)
			}
			return msg
		}
		r := op.request
		if v.Presentation == nil || v.Actor != nil || v.Presentation.ReviewID != r.ReviewID || v.DocumentID != r.DocumentID || v.Instance != r.Instance {
			msg.err = session.ErrAccess
			return msg
		}
		if !retry && (v.Revision != r.Revision || v.Presentation.Finished) {
			msg.err = fmt.Errorf("Review changed: %w", session.ErrStale)
			return msg
		}
		msg.receipt, msg.err = session.SubmitReview(ctx, target, r)
		if msg.err == nil && msg.receipt.Cursor <= op.cursor {
			msg.err = session.ErrSubmissionUncertain
		}
		if retry && msg.err != nil && !errors.Is(msg.err, session.ErrStale) {
			msg.err = errors.Join(msg.err, session.ErrSubmissionUncertain)
		}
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
	if msg.err != nil {
		b.problem = msg.err.Error()
		if !errors.Is(msg.err, session.ErrSubmissionUncertain) {
			b.pending = nil
		}
		m.drawReview(false)
	} else {
		r := msg.receipt
		p := *m.view.Presentation
		p.Cursor, p.Finished = max(p.Cursor, r.Cursor), p.Finished || r.Finish
		m.view.Presentation = &p
		m.batch = &privateReview{receipt: &r}
		m.notice = fmt.Sprintf("Review sent · cursor %d · %s", r.Cursor, r.SubmissionID)
		if r.Finish {
			m.notice = fmt.Sprintf("Review finished · cursor %d · %s", r.Cursor, r.SubmissionID)
		}
	}
	return m.refresh()
}
