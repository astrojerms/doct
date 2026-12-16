package termdraw

import (
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

// A lane owns the space for its header, activation stack and any notes
// or self calls beside it. Messages between lanes share the gap.
type lane struct {
	title          string
	x, left, right int
	depth, extra   int
}

func (l *lane) end() int { return l.x + max(0, l.depth-1) }

func sequence(d *diagram.Diagram, width int) ([]string, bool) {
	lanes := make([]lane, len(d.Participants))
	index := make(map[string]int, len(lanes))
	for i, p := range d.Participants {
		title := identity(p.Label, p.ID)
		if p.Actor {
			title = "actor: " + title
		}
		lanes[i].title = title
		index[p.ID] = i
	}
	for _, m := range d.Messages {
		if m.Activation > 0 {
			l := &lanes[index[m.To]]
			l.extra = max(l.extra, l.depth)
			l.depth++
		} else if m.Activation < 0 {
			lanes[index[m.From]].depth--
		}
	}
	// Try natural spacing before folding long captions on smaller screens.
	for _, limit := range [...]int{36, 24, 16, 12, 8, 5} {
		for i := range lanes {
			l := &lanes[i]
			l.left = (cells(l.title) + 4) / 2
			l.right = cells(l.title) + 3 - l.left
		}
		for _, m := range d.Messages {
			a, b := index[m.From], index[m.To]
			w := min(limit, cells(m.Label))
			switch {
			case m.Note == "left":
				lanes[a].left = max(lanes[a].left, w+6)
			case m.Note == "right":
				lanes[a].right = max(lanes[a].right, w+6)
			case m.Note == "over":
				lanes[min(a, b)].left = max(lanes[min(a, b)].left, (w+5)/2)
				lanes[max(a, b)].right = max(lanes[max(a, b)].right, (w+5)/2)
			case m.Arrow != "" && a == b:
				lanes[a].right = max(lanes[a].right, w+3)
			case m.Arrow != "" && max(a, b)-min(a, b) == 1:
				left, right := &lanes[min(a, b)], &lanes[max(a, b)]
				left.right = max(left.right, w/2+2)
				right.left = max(right.left, w-w/2+2)
			}
		}
		x := 0
		for i := range lanes {
			l := &lanes[i]
			l.x = x + l.left
			x = l.x + l.right + l.extra + 3
		}
		if x-2 <= width {
			return timeline(d, lanes, index, width, limit)
		}
	}
	return nil, false
}

func identity(label, id string) string {
	if label == id {
		return id
	}
	return label + " [" + id + "]"
}

func timeline(d *diagram.Diagram, lanes []lane, index map[string]int, width, limit int) ([]string, bool) {
	c := newCanvas(width)
	for _, l := range lanes {
		w := cells(l.title) + 4
		x := l.x - w/2
		c.put(x, 0, "┌"+strings.Repeat("─", w-2)+"┐")
		c.put(x, 1, "│ "+l.title+" │")
		c.put(x, 2, "└"+strings.Repeat("─", w/2-1)+"┬"+strings.Repeat("─", w-w/2-2)+"┘")
	}
	y := 3
	// Draw lifelines first: a spanning note or a crossing message obscures
	// intermediate lanes, never branches into them.
	row := func() {
		for _, l := range lanes {
			if l.depth == 0 {
				c.put(l.x, y, "│")
			} else {
				c.put(l.x, y, strings.Repeat("┃", l.depth))
			}
		}
		y++
	}
	for _, m := range d.Messages {
		if y >= maxRows {
			return nil, false
		}
		a, b := &lanes[index[m.From]], &lanes[index[m.To]]
		if m.Note != "" {
			lines := wrap(m.Label, limit)
			if len(lines) == 0 {
				return nil, false
			}
			w := 0
			for _, line := range lines {
				w = max(w, cells(line)+4)
			}
			x := a.end() + 3
			switch m.Note {
			case "left":
				x = a.x - w - 2
			case "over":
				lo, hi := min(a.x, b.x), max(a.end(), b.end())
				w = max(w, hi-lo+5)
				x = lo - (w-(hi-lo+1))/2
			}
			row()
			c.put(x, y-1, "╭"+strings.Repeat("─", w-2)+"╮")
			for i, line := range lines {
				row()
				c.put(x, y-1, "│ "+line+strings.Repeat(" ", w-cells(line)-3)+"│")
				if i == 0 && m.Note == "left" {
					c.put(x+w, y-1, "┄┄")
				}
				if i == 0 && m.Note == "right" {
					c.put(x-2, y-1, "┄┄")
				}
			}
			row()
			c.put(x, y-1, "╰"+strings.Repeat("─", w-2)+"╯")
			continue
		}
		if m.Arrow == "" {
			if m.Activation > 0 {
				b.depth++
			}
			row()
			if m.Activation < 0 {
				c.put(a.end(), y-1, "╹")
				a.depth--
			}
			continue
		}
		left, right := a, b
		if a.x > b.x {
			left, right = b, a
		}
		x1, x2 := left.end(), right.x
		if a == b {
			x2 = x1 + min(limit, cells(m.Label)) + 3
		} else if m.Activation > 0 && b == left && b.depth > 0 {
			x1++
		}
		lines := wrap(m.Label, x2-x1-3)
		if len(lines) == 0 {
			return nil, false
		}
		for _, line := range lines {
			row()
			c.put(x1+(x2-x1+1-cells(line))/2-1, y-1, " "+line+" ")
		}
		stroke := "─"
		if strings.HasPrefix(string(m.Arrow), "--") {
			stroke = "┄"
		}
		if a == b {
			row()
			c.put(x1+1, y-1, strings.Repeat(stroke, x2-x1-1)+"╮")
			if m.Arrow == "->" || m.Arrow == "-->" {
				c.put(x1+1, y-1, "●")
			}
		}
		if m.Activation > 0 {
			b.depth++
		}
		row()
		if a == b {
			x1 = b.end()
			c.put(x2, y-1, "╯")
		}
		c.put(x1+1, y-1, strings.Repeat(stroke, x2-x1-1))
		src, dst, head, open := x1+1, x2-1, "→", "›"
		if a.x >= b.x {
			src, dst, head, open = x2-1, x1+1, "←", "‹"
		}
		switch m.Arrow {
		case "->>", "-->>":
			c.put(dst, y-1, head)
		case "-)", "--)":
			c.put(dst, y-1, open)
		case "-x", "--x":
			c.put(dst, y-1, "×")
		case "->", "-->":
			if a != b {
				c.put(src, y-1, "●")
			}
		}
		if m.Activation < 0 {
			a.depth--
		}
	}
	for _, l := range lanes {
		c.put(l.x-1, y, "─┴─")
	}
	return c.lines()
}
