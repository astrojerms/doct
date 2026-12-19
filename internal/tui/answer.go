package tui

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
)

// Edits are deliberately not Actions. Keep invalid text and independent
// carets, not a coerced wire value. A revision leaves the queued item intact
// at batch.index until Enter, including during encrypted recovery.
type savedAnswerEdit struct {
	Revision string   `json:"revision"`
	Quote    string   `json:"quote"`
	Start    int      `json:"start"`
	Stale    bool     `json:"stale"`
	Revise   bool     `json:"revise"`
	Explain  bool     `json:"explain"`
	Cursor   int      `json:"cursor"`
	Picks    []string `json:"picks"`
	Text     string   `json:"text"`
	Body     string   `json:"body"`
	Tail     int      `json:"tail"`
	BodyTail int      `json:"body_tail"`
}

func (m *model) editingAnswer() bool { return m.batch != nil && m.batch.answer != nil }

func (m *model) answerTyping() bool {
	return m.editingAnswer() && !m.questions.source && (m.batch.answer.Explain || textQuestion(&m.questions.q))
}

func textQuestion(q *question.Question) bool { return q.Kind == "parameter" || q.Kind == "clarify" }

func (m *model) canAnswerQuestion() bool {
	return m.batch != nil && !m.view.Presentation.Finished && m.batch.pending == nil &&
		!m.readOnly() && m.view.QuestionScan == question.Complete && len(m.view.Questions) != 0
}

func (m *model) beginAnswer() {
	p, b := m.questions, m.batch
	if !m.canAnswerQuestion() {
		return
	}
	if !m.canDraftReview() {
		p.problem = m.notice
		return
	}
	if i := m.queuedAnswer(p.q.ID); i >= 0 {
		if b.comments[i].Quote != p.q.Quote {
			p.problem = "Question changed · V then d remove old answer before choosing again"
			return
		}
		b.index = i
		m.reviseAnswer()
		return
	}
	if len(b.comments) == 100 {
		p.problem = "100 items · V to review before adding more"
		return
	}
	e := &savedAnswerEdit{Revision: m.view.Revision, Quote: p.q.Quote, Start: p.q.Start, Picks: []string{}}
	if p.q.Kind == "rank" {
		e.Picks = make([]string, len(p.q.Options))
		for i, o := range p.q.Options {
			e.Picks[i] = o.ID
		}
	}
	b.answer, b.problem, p.top = e, "", 0
	b.recovery.changed()
	m.focusAnswer()
}

func (m *model) reviseAnswer() {
	b := m.batch
	if !m.canDraftReview() {
		b.problem = m.notice
		return
	}
	c := &b.comments[b.index]
	if m.matchQuestion(c.Quote) < 0 {
		b.problem = "STALE · question changed or unavailable · d remove before choosing again"
		return
	}
	e := &savedAnswerEdit{Revision: c.Revision, Quote: c.Quote, Start: c.Start, Stale: c.Stale, Revise: true, Picks: []string{}, Body: c.Body}
	switch v := c.Answer.Value.Data.(type) {
	case bool:
		e.Picks = []string{"no"}
		e.Cursor = 1
		if v {
			e.Picks[0], e.Cursor = "yes", 0
		}
	case int:
		e.Text = strconv.Itoa(v)
	case string:
		if c.Answer.Kind == "single" {
			e.Picks = []string{v}
		} else {
			e.Text = v
		}
	case []string:
		e.Picks = slices.Clone(v) // rank moves must not mutate the previous item
	}
	b.answer, b.problem = e, ""
	b.recovery.changed()
	m.resumeAnswer()
}

// The validated checkpoint can refer to a past revision. Keep working with
// its own definition, never the current definition with a matching ID.
func (m *model) resumeAnswer() {
	b := m.batch
	e := b.answer
	q, _ := question.Parse(e.Quote)
	q.Start, q.End = e.Start, e.Start+len(e.Quote)
	p := &questionPanel{q: q, preview: m.questions == nil}
	if m.questions != nil {
		p.thread = m.questions.thread
	}
	m.questions = p
	b.preview, b.lines = false, nil
	m.focusAnswer()
}

func (m *model) closeAnswer(queued bool) {
	b, p := m.batch, m.questions
	e := b.answer
	b.answer, b.problem, m.questions = nil, "", nil
	b.recovery.changed()
	if i := m.matchQuestion(e.Quote); !p.preview && i >= 0 {
		m.chooseQuestion(i, p.thread)
		return
	}
	if queued && !e.Revise {
		b.index = len(b.comments) - 1
	}
	m.drawReview(true)
}

func (e *savedAnswerEdit) value(q *question.Question) (question.Value, string) {
	var value question.Value
	switch q.Kind {
	case "single", "approve":
		if len(e.Picks) == 0 {
			return value, "Choose one option with Space"
		}
		value.Data = e.Picks[0]
		if q.Kind == "approve" {
			value.Data = e.Picks[0] == "yes"
		}
	case "multiple", "rank", "checklist":
		value.Data = e.Picks
	case "clarify", "parameter":
		value.Data = e.Text
		if q.Type == "integer" {
			n, err := question.ParseInteger(e.Text)
			if err != nil || n < *q.Min || n > *q.Max {
				return value, fmt.Sprintf("Invalid integer · %d to %d · no leading zeros, + or -0", *q.Min, *q.Max)
			}
			value.Data = n
		}
	}
	if err := q.ValidateValue(value); err != nil {
		switch q.Kind {
		case "multiple":
			return value, "Choose at least one option with Space"
		case "rank":
			return value, "Rank every option exactly once"
		default:
			return value, "Invalid text · " + questionConstraint(q)
		}
	}
	return value, ""
}

func (m *model) queueAnswer() {
	b, p := m.batch, m.questions
	q, e := &p.q, b.answer
	m.checkReview()
	if e.Stale || m.view.Presentation.Finished {
		return
	}
	value, problem := e.value(q)
	switch {
	case problem != "":
		e.Explain, p.problem = false, problem
	case e.Body != "" && strings.TrimSpace(e.Body) == "":
		e.Explain, p.problem = true, "Explanation cannot be blank · Ctrl+U to omit it"
	case len(e.Body) >= 1<<20:
		e.Explain, p.problem = true, "Explanation exceeds 1 MiB request · shorten it"
	default:
		a := &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: value}
		c := privateComment{Revision: e.Revision, DraftComment: review.DraftComment{Start: e.Start, Quote: e.Quote, Body: e.Body, Answer: a}}
		if e.Revise {
			b.comments[b.index] = c
		} else {
			b.comments = append(b.comments, c)
		}
		m.closeAnswer(true)
		return
	}
	b.recovery.changed()
	m.focusAnswer()
}

func (m *model) cancelAnswer() {
	b, q := m.batch, &m.questions.q
	e := b.answer
	changed := e.Body != "" || e.Text != "" || len(e.Picks) > 0
	if e.Revise {
		old := &b.comments[b.index]
		v, problem := e.value(q)
		changed = problem != "" || e.Body != old.Body || !reflect.DeepEqual(v, old.Answer.Value) ||
			e.Stale != old.Stale || e.Revision != old.Revision || e.Start != old.Start
	} else if q.Kind == "rank" && e.Body == "" {
		changed = false
		for i, o := range q.Options {
			if e.Picks[i] != o.ID {
				changed = true
				break
			}
		}
	}
	if changed {
		m.askReview("discard")
		return
	}
	m.closeAnswer(false)
}

func (e *savedAnswerEdit) field() draft {
	var d draft
	d.Body, d.tail = e.Text, e.Tail
	if e.Explain {
		d.Body, d.tail = e.Body, e.BodyTail
	}
	return d
}

func (m *model) editAnswerText(text string) {
	e := m.batch.answer
	d := e.field()
	d.replace(d.caret(), d.caret(), text)
	m.setAnswerField(&d)
}

func (m *model) setAnswerField(d *draft) {
	e := m.batch.answer
	if e.Explain {
		e.Body, e.BodyTail = d.Body, d.tail
	} else {
		e.Text, e.Tail = d.Body, d.tail
	}
	m.questions.problem = ""
	m.batch.recovery.changed()
}

func (m *model) answerKey(key string) {
	b, p := m.batch, m.questions
	e := b.answer
	if p.source {
		switch key {
		case "ctrl+l", "esc":
			p.source = false
		case "tab":
			m.threads = !m.threads // Inspect without acknowledging the discussion.
		case "t":
			m.toggleRaw()
		default:
			if m.threads {
				m.scrollDiscussion(key)
			} else {
				m.move(key)
			}
		}
		return
	}
	switch key {
	case "esc":
		m.cancelAnswer()
	case "ctrl+l":
		p.source = true
		if !e.Stale {
			m.gotoQuestion(&p.q)
		}
	case "ctrl+k":
		m.protectReview()
	case "ctrl+r":
		if e.Stale {
			m.inspectAnswer()
		}
	case "tab":
		e.Explain, p.problem = !e.Explain, ""
		b.recovery.changed()
		m.focusAnswer()
	case "enter":
		m.queueAnswer()
	case "pgup", "pgdown", "home", "end":
		m.scrollQuestion(key)
	default:
		if !m.answerTyping() {
			if e.optionKey(&p.q, key) {
				p.problem = ""
				b.recovery.changed()
				m.focusAnswer()
			}
			return
		}
		d := e.field()
		if !editField(&d, key, e.Explain) {
			return
		}
		m.setAnswerField(&d)
	}
}

func (e *savedAnswerEdit) optionKey(q *question.Question, key string) bool {
	n := len(q.Options)
	if q.Kind == "approve" {
		n = 2
	}
	i := e.Cursor
	switch key {
	case "up", "down":
		e.Cursor = scroll(key, i, n-1)
		return i != e.Cursor
	case "+", "-":
		if q.Kind != "rank" {
			return false
		}
		j := i - 1
		if key == "-" {
			j = i + 1
		}
		if j < 0 || j >= n {
			return false
		}
		e.Picks[i], e.Picks[j], e.Cursor = e.Picks[j], e.Picks[i], j
	case " ", "space":
		switch q.Kind {
		case "rank":
			return false
		case "approve":
			e.Picks = append(e.Picks[:0], []string{"yes", "no"}[i])
		case "single":
			e.Picks = append(e.Picks[:0], q.Options[i].ID)
		default:
			// Insert at the declaration-order position even if the reviewer
			// selected the last checkbox first.
			j := 0
			for _, o := range q.Options[:i] {
				if j < len(e.Picks) && e.Picks[j] == o.ID {
					j++
				}
			}
			id := q.Options[i].ID
			if j < len(e.Picks) && e.Picks[j] == id {
				e.Picks = slices.Delete(e.Picks, j, j+1)
			} else {
				e.Picks = slices.Insert(e.Picks, j, id)
			}
		}
	default:
		return false
	}
	return true
}

func (m *model) renewalIndex() int {
	b := m.batch
	if b.answer != nil {
		return m.matchQuestion(b.answer.Quote)
	}
	return m.matchQuestion(b.comments[b.index].Quote)
}

func (m *model) inspectAnswer() {
	b := m.batch
	switch {
	case !m.canDraftReview():
		b.problem = m.notice
	case m.renewalIndex() < 0:
		b.problem = "STALE · changed or missing question · remove old answer and choose afresh"
	default:
		b.problem = ""
		m.askReview("renewAnswer")
		m.drawReviewDialog()
	}
}

func (m *model) renewAnswer() {
	b := m.batch
	if !m.streaming || m.syncing || m.refreshErr != nil {
		b.problem = "Reconnect and inspect again"
		return
	}
	i := m.renewalIndex()
	q := &m.view.Questions[i]
	if e := b.answer; e != nil {
		e.Start, e.Revision, e.Stale = q.Start, m.view.Revision, false
		m.questions.q = *q
		m.questions.lines = nil
	} else {
		c := &b.comments[b.index]
		c.Start, c.Revision, c.Stale = q.Start, m.view.Revision, false
		m.drawReview(true)
	}
	b.recovery.changed()
}
