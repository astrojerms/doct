package tui

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
	tea "github.com/charmbracelet/bubbletea"
)

// A queued checkpoint carries no text, generation or authority. The model
// saves the latest state on dispatch, serially with discard and send. A
// callback from an earlier round can never touch another draft.
type checkpointReviewMsg struct{ batch *privateReview }

type reviewRecovery struct {
	store            *preferences.Recovery
	dirty, scheduled bool
	problem          string
}

func (r *reviewRecovery) changed() {
	if r.store != nil {
		r.dirty = true
	}
}

func (r *reviewRecovery) status() string {
	switch {
	case r.dirty:
		return "Saving locally"
	case r.problem != "":
		return r.problem
	case r.store != nil:
		return "Saved locally"
	default:
		return "Memory only"
	}
}

// A private editor is not a session.Action on disk. In particular, no
// restored operation can select the immediate discussion submission path.
type savedEditor struct {
	Kind string         `json:"kind"`
	Item privateComment `json:"item"`
	Tail int            `json:"tail"`
}

type savedReview struct {
	Version      int                `json:"version"`
	Instance     string             `json:"instance"`
	Items        []privateComment   `json:"items,omitempty"`
	Index        int                `json:"index"`
	Note         string             `json:"note,omitempty"`
	NoteRevision string             `json:"note_revision,omitempty"`
	NoteStale    bool               `json:"note_stale"`
	Editor       *savedEditor       `json:"editor,omitempty"`
	Answer       *savedAnswerEdit   `json:"answer_edit,omitempty"`
	Pending      *review.Submission `json:"pending,omitempty"`
	Floor        int                `json:"floor"`
}

func (m *model) saveReview() ([]byte, bool) {
	b := m.batch
	r := &b.recovery
	if r.store == nil {
		return nil, true
	}
	s := savedReview{Version: 1, Instance: m.view.Instance, Items: b.comments, Index: b.index,
		Note: b.note, NoteRevision: b.noteRevision, NoteStale: b.noteStale, Answer: b.answer}
	if m.privateEditor() {
		s.Editor = &savedEditor{Kind: m.draft.Op, Item: m.editorItem(), Tail: m.draft.tail}
	}
	if b.pending != nil {
		s.Pending, s.Floor = &b.pending.request, b.pending.cursor
	}
	data, err := json.Marshal(s)
	if err == nil {
		err = r.store.Save(data)
	}
	r.saved(err)
	return data, err == nil
}

func (r *reviewRecovery) saved(err error) {
	r.dirty, r.problem = false, ""
	if err != nil {
		r.problem = "Unsaved · storage error"
		if errors.Is(err, preferences.ErrDraftChanged) {
			r.problem = "Unsaved · draft conflict"
		}
	}
}

func (m *model) protectReview() {
	b := m.batch
	b.problem, m.notice = "", ""
	if b.recovery.store != nil {
		if b.recovery.problem != "" {
			b.recovery.changed()
		}
		return
	}
	if !validReviewer(m.author) {
		b.problem = "Esc then A to set your reviewer name"
		return
	}
	store, code, err := preferences.ProtectReview(m.view.Presentation.ReviewID, m.view.DocumentID, m.author)
	if err != nil {
		b.problem = "Unsaved · recovery unavailable · check profile and reviewer"
		m.notice = b.problem
		return
	}
	m.askReview("protect")
	b.dialog.store, b.dialog.code = store, code
	m.drawReviewDialog()
}

func (m *model) startUnlock() {
	b := m.batch
	switch {
	case m.unsent() || b.recovery.store != nil:
		b.problem = "Draft active · send or discard before unlocking"
	case !validReviewer(m.author):
		b.problem = "Esc then A to set your original reviewer name"
	default:
		b.problem = ""
		m.askReview("unlock")
	}
}

func (m *model) unlockKey(k tea.KeyMsg) tea.Cmd {
	d := &m.batch.dialog
	if k.Alt || k.Paste && k.Type != tea.KeyRunes {
		return nil
	}
	switch k.Type {
	case tea.KeyEsc:
		m.askReview("")
	case tea.KeyCtrlU:
		d.code, d.problem = "", ""
	case tea.KeyBackspace, tea.KeyCtrlH:
		if len(d.code) > 0 {
			_, n := utf8.DecodeLastRuneInString(d.code)
			d.code = d.code[:len(d.code)-n]
		}
	case tea.KeyRunes, tea.KeySpace:
		// Never echo, truncate a paste to a usable key, or interpret any
		// of its bytes as shortcuts. Oversize input requires a fresh entry.
		if len(k.Runes)+len(d.code) > 128 || d.problem == "Too long · Ctrl+U clear" {
			d.problem = "Too long · Ctrl+U clear"
			d.code = ""
			return nil
		}
		d.code += string(k.Runes)
		if k.Type == tea.KeySpace {
			d.code += " "
		}
	case tea.KeyEnter:
		if !m.streaming || m.refreshErr != nil {
			d.problem = "Reconnect before unlocking"
			return nil
		}
		if len(d.code) != 43 {
			d.problem, d.code = "Cannot unlock · check code and reviewer", ""
			return nil
		}
		// A refresh started before Enter is insufficient. refresh coalesces
		// with an outstanding read and finishUnlock runs after the last one.
		m.batch.prompt = "checking"
		return m.refresh()
	}
	return nil
}

func (m *model) finishUnlock() {
	b := m.batch
	store, data, err := preferences.UnlockReview(m.view.Presentation.ReviewID, m.view.DocumentID, m.author, b.dialog.code)
	m.askReview("")
	var saved savedReview
	if err != nil || !m.decodeSavedReview(data, &saved) {
		m.askReview("unlock")
		b.dialog.problem = "Cannot unlock · check code, reviewer, review and local profile"
		return
	}
	if saved.Instance != m.view.Instance {
		m.askReview("rebind")
		b.dialog.store, b.dialog.saved = store, &saved
		m.drawReviewDialog()
		return
	}
	m.restoreReview(store, &saved)
}

func (m *model) decodeSavedReview(data []byte, s *savedReview) bool {
	// Include nested answer arrays in the budget before growing typed slices.
	if review.CheckRecordLimit(data, review.MaxSharedRecords) != nil {
		return false
	}
	err := strictjson.Decode(data, s, func(field string, value any) error {
		// Decode checks fields after populating s. The frozen request has
		// wire semantics (including absent vs empty explanations); raw
		// editor text can be empty, including in pre-question checkpoints.
		if s.Pending != nil {
			if err := review.CheckSubmissionField(field, value); err != nil {
				return err
			}
		}
		return requiredReviewFields(field, value)
	})
	return err == nil && m.validSavedReview(s)
}

func requiredReviewFields(field string, value any) error {
	keys, ok := value.(map[string]bool)
	if !ok {
		return nil
	}
	var required []string
	switch field {
	case "":
		required = []string{"index", "note_stale", "floor"}
	case "items", "item":
		if keys["answer"] && (field == "item" || keys["target"] || keys["thread"] || keys["guard"]) {
			return preferences.ErrUnlock
		}
		required = []string{"start", "quote", "stale"}
	case "editor":
		required = []string{"tail", "item"}
	case "answer_edit":
		required = []string{"revision", "start", "quote", "stale", "revise", "explain", "cursor", "picks", "text", "body", "tail", "body_tail"}
	}
	for _, key := range required {
		if !keys[key] {
			return preferences.ErrUnlock
		}
	}
	return nil
}

func validPrivateItem(c *privateComment) bool {
	if strings.TrimSpace(c.Revision) == "" {
		return false
	}
	if c.Thread != "" {
		return strings.TrimSpace(c.Thread) != "" && strings.TrimSpace(c.Guard) != "" && c.Start == 0 && c.Quote == "" && c.Target.IsZero() && c.Answer == nil
	}
	if c.Guard != "" || c.Quote == "" || c.Start < 0 || c.Start > review.MaxSharedBytes-len(c.Quote) {
		return false
	}
	if c.Answer != nil {
		return c.Target.IsZero() && question.ValidateOriginal(c.Quote, c.Answer) == nil
	}
	return c.Target.IsZero() || c.Target.Validate() == nil
}

func validTail(text string, tail int) bool {
	return tail >= 0 && tail <= len(text) && (tail == 0 || utf8.RuneStart(text[len(text)-tail]))
}

// An unfinished edit is not a submission. Preserve invalid free-form input
// verbatim, but require a possible state of the controls on the original fence.
func (s *savedReview) validAnswerEdit(queued map[string]bool) bool {
	e := s.Answer
	if s.Editor != nil || strings.TrimSpace(e.Revision) == "" || e.Start < 0 || e.Start > review.MaxSharedBytes-len(e.Quote) ||
		e.Picks == nil || e.Cursor < 0 || !validTail(e.Text, e.Tail) || !validTail(e.Body, e.BodyTail) {
		return false
	}
	q, err := question.Parse(e.Quote)
	if err != nil {
		return false
	}
	if e.Revise {
		if len(s.Items) == 0 || s.Items[s.Index].Answer == nil || s.Items[s.Index].Quote != e.Quote {
			return false
		}
	} else if len(s.Items) == 100 || queued[q.ID] {
		return false
	}
	if q.Kind == "parameter" || q.Kind == "clarify" {
		return e.Cursor == 0 && len(e.Picks) == 0
	}
	if e.Text != "" {
		return false
	}
	p := e.Picks
	if q.Kind == "approve" {
		return e.Cursor < 2 && (len(p) == 0 || len(p) == 1 && (p[0] == "yes" || p[0] == "no"))
	}
	if e.Cursor >= len(q.Options) {
		return false
	}
	if q.Kind == "single" {
		return len(p) == 0 || len(p) == 1 && q.ValidateValue(question.Value{Data: p[0]}) == nil
	}
	return q.Kind == "multiple" && len(p) == 0 || q.ValidateValue(question.Value{Data: p}) == nil
}

func (m *model) validSavedReview(s *savedReview) bool {
	if s.Version != 1 || strings.TrimSpace(s.Instance) == "" || len(s.Items) > 100 || s.Index < 0 || s.Index >= max(1, len(s.Items)) ||
		(s.Note == "") != (s.NoteRevision == "") || s.NoteStale && s.Note == "" || s.Note != "" && strings.TrimSpace(s.Note) == "" {
		return false
	}
	queued := make(map[string]bool)
	for i := range s.Items {
		c := &s.Items[i]
		if !validPrivateItem(c) || strings.TrimSpace(c.Body) == "" && (c.Answer == nil || c.Body != "") {
			return false
		}
		if a := c.Answer; a != nil {
			if queued[a.QuestionID] {
				return false
			}
			queued[a.QuestionID] = true
		}
	}
	if p := s.Pending; p != nil {
		if s.Editor != nil || s.Answer != nil || p.Author != m.author ||
			p.Instance != s.Instance || p.DocumentID != m.view.DocumentID || p.ReviewID != m.view.Presentation.ReviewID ||
			s.Note != "" && s.NoteRevision != p.Revision {
			return false
		}
		// Validate the original intent, encoded size and floor locally,
		// without calling the transport or requiring today's inventory.
		if _, err := session.PrepareReview(m.ctx, m.target, *p, s.Floor, true); err != nil {
			return false
		}
		for i := range s.Items {
			if s.Items[i].Revision != p.Revision {
				return false
			}
		}
		// The editable preview is retained for checked rejection. It must
		// describe exactly the frozen operation, never a different order.
		var expected review.Submission
		(&privateReview{comments: s.Items, note: s.Note}).fillRequest(&expected)
		return p.Note == expected.Note && reflect.DeepEqual(p.Comments, expected.Comments) && reflect.DeepEqual(p.Replies, expected.Replies)
	}
	if s.Floor != 0 {
		return false
	}
	if s.Answer != nil {
		return s.validAnswerEdit(queued)
	}
	e := s.Editor
	if e == nil {
		return true
	}
	c := e.Item
	if c.Answer != nil || !validTail(c.Body, e.Tail) {
		return false
	}
	switch e.Kind {
	case "private":
		return len(s.Items) < 100 && validPrivateItem(&c)
	case "note":
		return c.Revision != "" && c.Thread == "" && c.Guard == "" && c.Target.IsZero() && c.Start == 0 && c.Quote == ""
	case "revise":
		if len(s.Items) == 0 {
			return false
		}
		c.Body = s.Items[s.Index].Body
		return c == s.Items[s.Index]
	}
	return false
}

func (m *model) restoreReview(store *preferences.Recovery, s *savedReview) {
	if !m.streaming || m.syncing || m.refreshErr != nil {
		m.batch.problem = "Reconnect and unlock again"
		return
	}
	b := &privateReview{comments: s.Items, index: s.Index, note: s.Note, noteRevision: s.NoteRevision, noteStale: s.NoteStale, receipt: m.batch.receipt, answer: s.Answer}
	b.recovery.store = store
	m.batch, m.notice, m.noticeHint = b, "", ""
	if s.Pending != nil {
		b.pending = &delivery{request: *s.Pending, cursor: s.Floor}
		b.pending.request.Instance = m.view.Instance
	}
	if s.Instance != m.view.Instance {
		b.recovery.changed()
	}
	if e := s.Editor; e != nil {
		c := e.Item
		m.draft = &draft{Action: session.Action{Op: e.Kind, Body: c.Body, Revision: c.Revision, Target: c.Target, ID: c.Thread, Guard: c.Guard}, stale: c.Stale, tail: e.Tail}
		if e.Kind == "private" && c.Thread == "" {
			m.draft.Start, m.draft.Quote = &c.Start, c.Quote
		}
	}
	m.checkReview()
	if b.answer != nil {
		m.resumeAnswer()
		return
	}
	if d := m.draft; d != nil && d.Op == "private" {
		switch {
		case d.stale:
			m.notice = "STALE · Enter keeps text for repair in V"
		case d.ID != "":
			m.showDraftThread(replyIndex(m.view, d.ID))
		case !d.Target.IsZero():
			m.seekTarget(*d.Start, *d.Start+len(d.Quote))
		default:
			m.selectBytes(*d.Start, *d.Start+len(d.Quote))
		}
		return
	}
	m.drawReview(true)
}

func (m *model) discardReview() {
	b := m.batch
	if store := b.recovery.store; store != nil {
		if err := store.Discard(); err != nil {
			b.problem = "Could not discard · storage error"
			if errors.Is(err, preferences.ErrDraftChanged) {
				b.problem = "Could not discard · draft conflict"
				b.recovery.problem = "Unsaved · draft conflict"
			}
			return
		}
	}
	m.batch = &privateReview{receipt: b.receipt, problem: "Draft discarded"}
	m.drawReview(true)
}
