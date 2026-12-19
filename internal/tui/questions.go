package tui

import (
	"fmt"
	"slices"

	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// This inspector is separate from document rows. Only a jump to the actual
// source can supply selection endpoints; simply browsing never visits a thread.
type questionPanel struct {
	q               question.Question
	index, top      int
	results         []int // visible thread indices for this snapshot only
	lines           []string
	focus           int
	current, pick   int
	thread          string
	preview, source bool
	problem         string
}

func (m *model) openQuestions() {
	switch {
	case m.mark != nil:
		m.notice = "Esc to cancel selection first"
	case m.batch != nil && m.batch.reselect:
		m.notice = "Reselect with c or Y · Esc cancel"
	case m.view.QuestionScan == "":
		m.notice = "Questions unavailable · listener did not supply an inventory"
	case m.view.QuestionScan != question.Complete:
		m.notice = "Question scan " + m.view.QuestionScan + " · source only"
	case len(m.view.Questions) == 0:
		m.notice = "No eligible questions"
	default:
		index, thread := 0, ""
		offset := m.readingOffset()
		t := m.current()
		for i := range m.view.Questions {
			q := &m.view.Questions[i]
			if m.threads && t != nil && t.AnswerSelection != nil && t.Messages[0].Answer.QuestionID == q.ID {
				index, thread = i, t.ID
				break
			}
			if q.Start <= offset && offset < q.End {
				index = i
			}
		}
		m.chooseQuestion(index, thread)
	}
}

func (m *model) chooseQuestion(index int, thread string) {
	m.questions = &questionPanel{index: index, q: m.view.Questions[index], thread: thread}
	m.questionResults()
}

// Match by the entire original fence in the verified, unique inventory, not
// by the author's ID. A changed offset still needs explicit reselection.
func (m *model) matchQuestion(quote string) int {
	if m.view.QuestionScan == question.Complete {
		for i := range m.view.Questions {
			if m.view.Questions[i].Quote == quote {
				return i
			}
		}
	}
	return -1
}

func (m *model) refreshQuestions(changed bool) {
	p := m.questions
	if m.editingAnswer() {
		return // checkReview checks the edit independently of the prior item.
	}
	if changed || p.index < 0 || m.matchQuestion(p.q.Quote) != p.index {
		// Don't let an outstanding keystroke open a replacement definition.
		*p = questionPanel{index: -1}
		return
	}
	m.questionResults()
}

func (m *model) questionResults() {
	p := m.questions
	p.results, p.current, p.pick = p.results[:0], 0, -1
	p.lines = nil
	for i := range m.view.Threads {
		t := &m.view.Threads[i]
		if t.AnswerSelection == nil || t.Messages[0].Answer.QuestionID != p.q.ID {
			continue
		}
		if !t.AnswerSelection.Stale {
			p.current++
		}
		// A withdrawn choice must not arm a neighboring discussion for r.
		if p.thread == "" || p.thread == t.ID {
			p.pick, p.thread = len(p.results), t.ID
		}
		p.results = append(p.results, i)
	}
}

func (m *model) queuedAnswer(id string) int {
	if b := m.batch; b != nil {
		return slices.IndexFunc(b.comments, func(c privateComment) bool {
			return c.Answer != nil && c.Answer.QuestionID == id
		})
	}
	return -1
}

func (m *model) questionKey(key string) tea.Cmd {
	p := m.questions
	if m.editingAnswer() {
		m.answerKey(key)
		return nil
	}
	switch key {
	case "esc", "P":
		m.questions = nil
		return nil
	case "q":
		return m.leaveReview()
	case "V":
		if m.batch != nil {
			m.questions = nil
			return m.command("V")
		}
	case "J":
		if m.batch != nil {
			p.problem = ""
			return m.jumpReply()
		}
	}
	if p.index < 0 {
		return nil
	}
	p.problem = ""
	switch key {
	case "n", "right", "p", "left":
		n, delta := len(m.view.Questions), 1
		if key == "p" || key == "left" {
			delta = -1
		}
		m.chooseQuestion((p.index+n+delta)%n, "")
	case "enter":
		m.questions = nil
		m.gotoQuestion(&p.q)
		m.notice = fmt.Sprintf("Question %s · bytes [%d,%d) · P return", p.q.ID, p.q.Start, p.q.End)
	case "[", "]":
		if n := len(p.results); n > 0 {
			if key == "[" {
				p.pick = (max(0, p.pick) + n - 1) % n
			} else {
				p.pick = (p.pick + 1) % n
			}
			p.thread = m.view.Threads[p.results[p.pick]].ID
			p.lines = nil
			_, p.top = m.questionLines()
		}
	case "r":
		if p.pick >= 0 {
			m.questions = nil
			i := p.results[p.pick]
			m.visitMessage(i, m.view.Threads[i].Messages[0].ID)
			m.noticeHint = "P return to question · G latest reply · m details"
		}
	case "a":
		m.beginAnswer()
	default:
		m.scrollQuestion(key)
	}
	return nil
}

func (m *model) gotoQuestion(q *question.Question) {
	m.find.jump, m.find.showMatch = nil, false
	m.seekSource(q.Start, q.End, true)
	m.top = max(0, m.cursor.row-2)
	m.follow()
}

func (m *model) visitMessage(index int, message string) {
	m.find = findState{message: messageFocus{id: message}, anyStatus: true}
	m.findThreads()
	m.active, m.threads = index, true
	m.find.location = m.current().Location.State
	m.project()
	m.cycle(0)
	m.visitCurrent()
}

func answerLabel(a *question.Answer) string {
	return "Answer · " + a.QuestionID + " · " + a.Kind
}

func optionLabel(q *question.Question, id string) string {
	for _, option := range q.Options {
		if option.ID == id {
			return id + " · " + option.Label
		}
	}
	return id
}

// Values and original option labels come solely from the submitted evidence.
// Never interpret the editable explanation as a choice or use today's labels.
func answerValue(a *question.Answer, quote string, add func(string)) {
	switch value := a.Value.Data.(type) {
	case bool:
		if value {
			add("Yes (true) · feedback only, not permission")
		} else {
			add("No (false)")
		}
	case int:
		add(fmt.Sprintf("Integer: %d", value))
	case string:
		if a.Kind == "single" {
			q, _ := question.Parse(quote)
			add("Choice: " + optionLabel(&q, value))
		} else {
			add(fmt.Sprintf("Text: %q", value))
		}
	case []string:
		if len(value) == 0 {
			add("Reviewed · none checked []")
			return
		}
		q, _ := question.Parse(quote)
		for i, id := range value {
			label := "Choice: "
			if a.Kind == "rank" {
				label = fmt.Sprintf("%d. ", i+1)
			}
			add(label + optionLabel(&q, id))
		}
	}
}

func previewAnswer(c *privateComment, add func(string)) {
	answerValue(c.Answer, c.Quote, add)
	if c.Body == "" {
		add("  Summary: " + c.Answer.Summary())
	} else {
		add(fmt.Sprintf("  Explanation: %q", c.Body))
	}
}

func answerEvidence(t *session.Thread, add func(string)) {
	a, s := t.Messages[0].Answer, t.AnswerSelection
	state := "current"
	if s.Stale {
		state = "STALE"
	}
	add(answerLabel(a) + " · " + state)
	answerValue(a, t.OriginalQuote, add)
	add(fmt.Sprintf("Reviewed bytes [%d,%d) · %s", s.Start, s.End, s.Revision))
}

func (m *model) answerDetails(t *session.Thread, add func(string)) {
	answerEvidence(t, add)
	l := t.Location
	if l.State == "attached" {
		add(fmt.Sprintf("Discussion now: bytes [%d,%d)", *l.Start, *l.End))
	} else {
		add("Discussion now: " + l.State)
	}
	if t.AnswerSelection.Stale {
		add("Current revision " + m.view.Revision)
	}
}
