package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/question"
)

func questionConstraint(q *question.Question) string {
	switch q.Kind {
	case "approve":
		return "Yes or No · feedback only, not permission"
	case "multiple":
		return "Choose at least one"
	case "single":
		return "Choose one"
	case "rank":
		return "Rank all, highest priority first"
	case "checklist":
		return "Queue with none checked to record a reviewed empty list"
	case "parameter":
		if q.Type == "integer" {
			return fmt.Sprintf("Integer from %d to %d", *q.Min, *q.Max)
		}
		return "1–1024 bytes · one line · no controls or edge whitespace"
	default:
		return "1–4096 bytes · one line · no controls or edge whitespace"
	}
}

func (m *model) questionLines() ([]string, int) {
	p := m.questions
	if p.lines == nil {
		p.lines, p.focus = m.wrapQuestion()
	}
	return p.lines, p.focus
}

func (m *model) wrapQuestion() ([]string, int) {
	p := m.questions
	q := &p.q
	var rows []string
	add := func(text string) { rows = wrap(rows, text, m.width) }
	queued := -1
	if !m.editingAnswer() {
		queued = m.queuedAnswer(q.ID)
		if queued >= 0 {
			label := fmt.Sprintf("Queued privately · #%d", queued+1)
			if m.batch.pending != nil {
				label = fmt.Sprintf("Unconfirmed · #%d · may already be shared", queued+1)
			}
			if m.batch.comments[queued].Stale {
				label += " · STALE · V inspect"
			}
			add(label)
		}
	}
	add(q.Prompt)
	add(questionConstraint(q))
	if q.Recommend != nil {
		add(fmt.Sprintf("Recommendation (advice): %v", q.Recommend.Data))
	}
	focus := 0
	if m.editingAnswer() {
		e := m.batch.answer
		if !textQuestion(q) {
			add("")
			option := func(i int, id, label string) {
				prefix, check := "  ", "[ ] "
				if i == e.Cursor {
					focus = len(rows)
					if !e.Explain {
						prefix = "> "
					}
				}
				if q.Kind == "rank" {
					check = fmt.Sprintf("%d. ", i+1)
				} else if slices.Contains(e.Picks, id) {
					check = "[x] "
				}
				add(prefix + check + label)
			}
			switch q.Kind {
			case "approve":
				option(0, "yes", "Yes")
				option(1, "no", "No")
			case "rank":
				for i, id := range e.Picks {
					option(i, id, optionLabel(q, id))
				}
			default:
				for i, o := range q.Options {
					option(i, o.ID, o.ID+" · "+o.Label)
				}
			}
		} else if e.Explain {
			add("Value: " + targetExcerpt(e.Text))
		}
		if !e.Explain {
			if e.Body == "" {
				add("Explanation: optional · omit for a generated summary")
			} else {
				add("Explanation: " + targetExcerpt(e.Body))
			}
		}
		add(fmt.Sprintf("Selected bytes [%d,%d) · %s", e.Start, e.Start+len(e.Quote), e.Revision))
		return rows, focus
	}
	for _, o := range q.Options {
		add("  " + o.ID + " · " + o.Label)
	}
	add(fmt.Sprintf("Source bytes [%d,%d)", q.Start, q.End))
	if queued >= 0 {
		c := &m.batch.comments[queued]
		add(fmt.Sprintf("Your draft · #%d", queued+1))
		answerValue(c.Answer, c.Quote, add)
	}
	focus = len(rows)
	if p.current == 0 {
		add("Published: Unanswered on this revision")
	} else {
		add(fmt.Sprintf("Current answers: %d", p.current))
	}
	if p.pick >= 0 {
		t := &m.view.Threads[p.results[p.pick]]
		msg := &t.Messages[0]
		add(fmt.Sprintf("Discussion %d/%d · %s · by %q", p.pick+1, len(p.results), t.Status, msg.Author))
		m.answerDetails(t, add)
		add(fmt.Sprintf("Thread %q · message %q", t.ID, msg.ID))
		if t.AnswerSelection.Stale {
			add(fmt.Sprintf("Original question: %q", t.OriginalQuote))
		}
	} else if len(p.results) > 0 {
		add("Answer no longer visible · [ ] choose again")
	}
	return rows, focus
}

// Reserve the same space before and after a reply arrives so the alert
// never displaces a choice or moves the editor. Narrow panes split the
// host and reply rows when there is room for at least one choice below.
func (m *model) questionStart() int {
	if !m.reviewBar() {
		return 2 // banner and heading
	}
	if m.width < 56 && m.height >= 9 {
		return 4
	}
	return 3
}

func (m *model) questionHeight() int {
	n := m.height - m.questionStart() - 2 // status and actions
	if m.editingAnswer() {
		n-- // private state and inspection keys
		// Reflow the editor even while the reviewer is looking at source.
		if m.batch.answer.Explain || textQuestion(&m.questions.q) {
			n -= m.answerInputRows()
		}
	}
	return max(0, n)
}

func (m *model) answerInputRows() int {
	return min(composerRows, max(1, m.height-m.questionStart()-4))
}

func (m *model) scrollQuestion(key string) {
	p := m.questions
	rows, _ := m.questionLines()
	height := m.questionHeight()
	last := max(0, len(rows)-height)
	p.top = min(p.top, last)
	switch key {
	case "pgup":
		p.top = max(0, p.top-height)
	case "pgdown":
		p.top = min(last, p.top+height)
	default:
		p.top = scroll(key, p.top, last)
	}
}

func (m *model) focusAnswer() {
	p := m.questions
	p.lines = nil
	if textQuestion(&p.q) {
		p.top = 0
		return
	}
	rows, focus := m.questionLines()
	height := m.questionHeight()
	// Leave space for a wrapped choice below its focus marker. A single
	// label can exceed the whole pane; paging always reaches its tail.
	p.top = min(max(0, len(rows)-height), max(0, focus-height/3))
}

func (m *model) questionScreen() string {
	p := m.questions
	rows := make([]string, m.height)
	rows[0] = m.banner()
	if m.height < 6 || m.width < 19 {
		rows[m.height-1] = line("Enlarge · Esc back", m.width)
		return strings.Join(rows, "\n")
	}
	start := m.questionStart()
	switch start {
	case 3:
		rows[2] = m.reviewActivityRow()
	case 4:
		rows[2] = surface(statusStyle, line(m.hostStatus(m.width), m.width), m.width)
		rows[3] = surface(statusStyle, line(m.replyStatus(), m.width), m.width)
	}
	if !m.editingAnswer() && p.index < 0 {
		rows[1] = line("Questions changed · Esc back, P inspect again", m.width)
		rows[m.height-2] = line(p.problem, m.width)
		return strings.Join(rows, "\n")
	}
	body, _ := m.questionLines()
	height := m.questionHeight()
	top := min(p.top, max(0, len(body)-height))
	copy(rows[start:start+height], body[top:])
	name := fmt.Sprintf("Question %d/%d", p.index+1, len(m.view.Questions))
	status := "n/p question · Enter visit source · j/k scroll · Esc back"
	hint := ""
	if m.editingAnswer() {
		name = "Private answer"
		b := m.batch
		e := b.answer
		help := b.recovery.status() + " · PgUp/PgDn scroll · Ctrl+L document · Ctrl+K protect"
		rows[start+height] = line(help, m.width)
		status = "↑/↓ focus · Space choose · Tab explanation"
		if p.q.Kind == "rank" {
			status = "↑/↓ focus · + move up · - move down · Tab explanation"
		}
		if m.answerTyping() {
			label := "Value: "
			status = "Tab explanation · ←/→ caret · Ctrl+U clear"
			if e.Explain {
				label = "Explanation: "
				status = "Tab value · Ctrl+J newline · ←/→ caret · Ctrl+P/N line · Ctrl+U clear"
			}
			d := e.field()
			lines := m.inputLines(&d, label, m.width-len(label)-1, m.answerInputRows(), 0)
			copy(rows[m.height-2-len(lines):], lines)
		}
		hint = "Enter queue privately · Esc cancel"
		if e.Stale {
			hint = "STALE · Ctrl+R inspect and reselect · Esc cancel"
		}
		if m.view.Presentation.Finished {
			hint = "Review finished · cannot queue · Esc cancel"
		}
		if b.problem != "" {
			status = b.problem
		}
	} else {
		if b := m.batch; b != nil {
			if m.canAnswerQuestion() {
				hint = "a answer or revise · "
			}
			hint += "V preview · "
		}
		if len(p.results) > 0 {
			hint += "[ ] choose answer · r visit discussion"
		} else {
			hint += "g/G top/end"
		}
	}
	name += " · " + p.q.ID + " · " + p.q.Kind
	if len(body) > height {
		name += fmt.Sprintf(" · %d–%d/%d", top+1, top+height, len(body))
	}
	if p.problem != "" {
		status = p.problem
	}
	if m.console != nil && m.console.stopped {
		status = "Esc to resume · Text entry blocked · Ctrl+C quit"
	}
	rows[1] = heading(Safe(name), m.width, true, false)
	rows[m.height-2] = surface(statusStyle, line(Safe(status), m.width), m.width)
	rows[m.height-1] = surface(hintStyle, line(hint, m.width), m.width)
	return strings.Join(rows, "\n")
}
