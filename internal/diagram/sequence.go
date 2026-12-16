package diagram

import (
	"regexp"
	"strings"
)

type NoteSide string

const (
	noteLeft  NoteSide = "left"
	noteRight NoteSide = "right"
	noteOver  NoteSide = "over"
)

// Keep the arrow spelling: line style and endpoint are independent. Mermaid's
// single-chevron forms have no head, unlike the double-chevron forms.
var (
	seqDeclaration = regexp.MustCompile(`^(participant|actor)\s+(\w+)(?:\s+as\s+(.+))?$`)
	seqActivation  = regexp.MustCompile(`^(activate|deactivate)\s+(\w+)$`)
	seqNote        = regexp.MustCompile(`(?i)^note\s+(?:(left|right)\s+of|over)\s+(\w+)(?:\s*,\s*(\w+))?\s*:\s*(.+)$`)
	seqMessage     = regexp.MustCompile(`^(\w+)\s*(--?(?:>>?|x|\)))\s*([+-]?)\s*(\w+)\s*:\s*(.+)$`)
)

func validSequenceLabel(text string) bool {
	// Quotes don't protect sequence text from a # comment or a semicolon.
	// A wrap directive controls rendering and isn't part of the label.
	prefix := strings.TrimPrefix(strings.TrimSpace(text), ":")
	return !strings.ContainsAny(text, "#;") && !strings.HasPrefix(prefix, "wrap:") &&
		!strings.HasPrefix(prefix, "nowrap:") && validLabel(text)
}

func parseSequence(d *Diagram, lines []statement) bool {
	index := make(map[string]int)
	participant := func(id string, span Span, declaration bool) *Participant {
		i, ok := index[id]
		if !ok {
			i = len(d.Participants)
			index[id] = i
			d.Participants = append(d.Participants, Participant{ID: id, Label: id})
		}
		p := &d.Participants[i]
		p.Refs = append(p.Refs, span)
		p.member.use(span, declaration)
		return p
	}
	for _, line := range lines {
		if decl := seqDeclaration.FindStringSubmatch(line.Text); decl != nil {
			id, alias := decl[2], decl[3]
			if !validID(Sequence, id) {
				return false
			}
			p := participant(id, line.Span, true)
			if p.member.ambiguous {
				return false
			}
			p.Actor = decl[1] == "actor"
			if alias != "" {
				if !validSequenceLabel(alias) {
					return false
				}
				p.Label = alias
			}
			continue
		}
		m := Message{Span: line.Span}
		if a := seqActivation.FindStringSubmatch(line.Text); a != nil {
			m.From, m.To, m.Activation = a[2], a[2], 1
			if a[1] == "deactivate" {
				m.Activation = -1
			}
		} else if n := seqNote.FindStringSubmatch(line.Text); n != nil {
			m.From, m.To, m.Label = n[2], n[3], n[4]
			m.Note = NoteSide(strings.ToLower(n[1]))
			if m.Note == "" {
				m.Note = noteOver
			} else if m.To != "" {
				return false
			}
			if m.To == "" {
				m.To = m.From
			}
		} else if a := seqMessage.FindStringSubmatch(line.Text); a != nil {
			m.From, m.To, m.Label, m.Arrow = a[1], a[4], a[5], Arrow(a[2])
			switch a[3] {
			case "+":
				m.Activation = 1
			case "-":
				m.Activation = -1
			}
		} else {
			return false
		}
		if !validID(Sequence, m.From) || !validID(Sequence, m.To) || (m.Note != "" || m.Arrow != "") && !validSequenceLabel(m.Label) {
			return false
		}
		participant(m.From, line.Span, false)
		if m.From != m.To {
			participant(m.To, line.Span, false)
		}
		if m.Arrow != "" {
			m.member = line.connection(m.Span)
		}
		d.Messages = append(d.Messages, m)
	}
	return len(d.Participants) > 0
}

func balancedActivations(messages []Message) bool {
	depth := make(map[string]int)
	for _, m := range messages {
		// A request opens the receiver; a return closes the sender.
		switch m.Activation {
		case 1:
			depth[m.To]++
		case -1:
			if depth[m.From] == 0 {
				return false
			}
			depth[m.From]--
		}
	}
	for _, open := range depth {
		if open != 0 {
			return false
		}
	}
	return true
}

type seqLane struct {
	index, x, half, left, right, overhang int
	active                                []int // stack of indices in the activation bars, outermost first
}

type seqRow struct {
	from, to   *seqLane
	y, width   int
	start, end int // horizontal offsets to the active lifelines
}

type seqBar struct {
	lane                *seqLane
	offset, top, bottom int
}

func drawSequence(s *scene, d *Diagram) (int, int) {
	lanes := make([]seqLane, len(d.Participants))
	byID := make(map[string]*seqLane, len(lanes))
	for i, p := range d.Participants {
		half := max(52, (textWidth(p.Label)+36)/2)
		if p.Actor {
			half += 16
		}
		lanes[i] = seqLane{index: i, half: half, left: half + 14, right: half + 14}
		byID[p.ID] = &lanes[i]
	}
	// Each row reserves its own time interval and expands only the columns
	// that need room. Draw bars in opening order so nested ones stay on top.
	rows := make([]seqRow, len(d.Messages))
	var bars []seqBar
	y := 76
	for i, m := range d.Messages {
		a, b := byID[m.From], byID[m.To]
		if a == nil || b == nil {
			return 0, 0
		}
		row := &rows[i]
		row.from, row.to = a, b
		row.width = textWidth(m.Label) + 24
		switch {
		case m.Note != "":
			row.y = y + 26
			y += 52
			switch m.Note {
			case noteLeft:
				a.left = max(a.left, row.width+26)
			case noteRight:
				a.right = max(a.right, row.width+26)
			case noteOver:
				for _, lane := range []*seqLane{a, b} {
					lane.left = max(lane.left, row.width/2+12)
					lane.right = max(lane.right, row.width/2+12)
				}
			}
		case m.Arrow == "":
			row.y = y + 12
			y += 24
		default:
			row.y = y + 36
			y += 54
			if a == b {
				y += 24
				a.right = max(a.right, row.width+32)
			} else {
				left, right := a, b
				if a.index > b.index {
					left, right = b, a
				}
				left.right = max(left.right, row.width/2+20)
				right.left = max(right.left, row.width/2+20)
			}
		}
		if len(a.active) > 0 {
			row.start = bars[a.active[len(a.active)-1]].offset
		}
		if m.Activation == 1 {
			top := row.y
			if a == b && m.Arrow != "" {
				top += 24
			}
			bars = append(bars, seqBar{lane: b, offset: len(b.active)*7 + 6, top: top})
			b.active = append(b.active, len(bars)-1)
			b.overhang = max(b.overhang, bars[len(bars)-1].offset)
		}
		if len(b.active) > 0 {
			row.end = bars[b.active[len(b.active)-1]].offset
		}
		if m.Activation == -1 {
			if len(a.active) == 0 {
				return 0, 0
			}
			last := a.active[len(a.active)-1]
			bars[last].bottom = row.y
			if a == b && m.Arrow != "" {
				bars[last].bottom += 24
			}
			a.active = a.active[:len(a.active)-1]
		}
	}
	width := 10
	for i, p := range d.Participants {
		lane := &lanes[i]
		lane.x = width + lane.left
		width = lane.x + lane.right + lane.overhang
		x := lane.x
		s.group("participant", i, p.member)
		s.line("dashed", x, 66, x, y+8)
		s.line("line", x-9, y+8, x+9, y+8)
		s.rect("box", x-lane.half, 20, 2*lane.half, 46, 9)
		if p.Actor {
			cx := x - lane.half + 22
			s.circle("accent", cx, 34, 5)
			s.line("line", cx, 39, cx, 48)
			s.line("line", cx-8, 42, cx+8, 42)
			s.path("line", point{cx - 6, 55}, point{cx, 48}, point{cx + 6, 55})
			x += 14
		}
		s.text("bold", x, 43, p.Label)
		s.end()
	}
	for _, bar := range bars {
		s.rect("accent", bar.lane.x+bar.offset-12, bar.top, 12, bar.bottom-bar.top, 2)
	}
	for i, m := range d.Messages {
		if m.Note == "" && m.Arrow == "" {
			continue
		}
		s.group("event", i, m.member)
		rows[i].draw(s, m)
		s.end()
	}
	return width + 10, y + 28
}

func (r seqRow) draw(s *scene, m Message) {
	x1, x2, y := r.from.x, r.to.x, r.y
	if m.Note != "" {
		w := r.width
		x := (x1 + x2) / 2
		switch m.Note {
		case noteLeft:
			x = x1 - w/2 - 22
		case noteRight:
			x = x1 + w/2 + 22 + r.start
		case noteOver:
			w = max(w, max(x1, x2)-min(x1, x2)+40)
		}
		s.rect("note", x-w/2, y-18, w, 36, 6)
		s.text("label", x, y, m.Label)
		return
	}
	class := "line"
	if strings.HasPrefix(string(m.Arrow), "--") {
		class = "dashed"
	}
	dir := 1
	var center int
	if x1 == x2 {
		x1 += r.start
		x2 += r.end
		right := max(x1, x2) + r.width
		center = right - r.width/2
		s.path(class, point{x1, y}, point{right, y}, point{right, y + 24}, point{x2, y + 24})
		y += 24
		dir = -1
	} else {
		if x1 > x2 {
			dir = -1
		}
		x1 += seqPort(r.start, dir)
		x2 += seqPort(r.end, -dir)
		center = (x1 + x2) / 2
		s.line(class, x1, y, x2, y)
	}
	s.rect("paper", center-r.width/2, r.y-29, r.width, 24, 4)
	s.text("label", center, r.y-17, m.Label)
	switch m.Arrow {
	case "->>", "-->>":
		s.arrow(point{x2, y}, dir, 0)
	case "-)", "--)":
		s.path("line", point{x2 - 10*dir, y - 6}, point{x2, y}, point{x2 - 10*dir, y + 6})
	case "-x", "--x":
		s.line("line", x2-5, y-5, x2+5, y+5)
		s.line("line", x2-5, y+5, x2+5, y-5)
	case "->", "-->":
		s.circle("dot", x1, r.y, 3)
	}
}

func seqPort(offset, direction int) int {
	if offset > 0 && direction < 0 {
		return -6
	}
	return offset
}
