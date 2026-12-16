package termdraw

import (
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

type position struct{ x, y int }

func (g *chart) project(u, v int) position {
	if g.reverse {
		u = g.length - 1 - u
	}
	v += g.breadth / 2
	if g.horizontal {
		return position{u, v}
	}
	return position{v, u}
}

func (g *chart) drawBox(c *canvas, b *box) {
	u := b.u
	if g.reverse {
		u += b.depth - 1
	}
	p := g.project(u, b.v)
	w, h := b.depth, b.span
	if !g.horizontal {
		w, h = h, w
	}
	corners := "┌┐└┘"
	left, right := "│", "│"
	switch b.shape {
	case diagram.Start, diagram.End:
		c.put(p.x+w/2, p.y+h/2, b.label)
		return
	case diagram.Diamond:
		corners = "╱╲╲╱"
	case diagram.Rounded:
		corners = "╭╮╰╯"
	case diagram.Stadium:
		corners, left, right = "╭╮╰╯", "║", "║"
	case diagram.Circle:
		corners, left, right = "╭╮╰╯", "(", ")"
	}
	r := []rune(corners)
	bar := strings.Repeat("─", w-2)
	c.put(p.x, p.y, string(r[0])+bar+string(r[1]))
	c.put(p.x, p.y+h-1, string(r[2])+bar+string(r[3]))
	for i := 1; i < h-1; i++ {
		c.put(p.x, p.y+i, left)
		c.put(p.x+w-1, p.y+i, right)
	}
	for i, line := range b.lines {
		c.put(p.x+(w-cells(line))/2, p.y+(h-len(b.lines))/2+i, line)
	}
}

// A connector can never silently overprint another wire, box or caption.
// Reject ambiguous crossings instead of turning them into false junctions.
func (c *canvas) mark(p position, s string) {
	if c.failed {
		return
	}
	end := p.x + cells(s)
	if p.y >= 0 && p.y < len(c.rows) && p.x >= 0 && end <= c.width {
		for _, ch := range c.rows[p.y][p.x:end] {
			if ch != "" {
				c.failed = true
				return
			}
		}
	}
	c.put(p.x, p.y, s)
}

// Adjacent ranks connect on their facing edges. A return, skip or self
// transition instead takes its own outside lane between two side ports.
func (g *chart) connect(c *canvas, e *link) {
	a, b := e.from, e.to
	var path [4]position
	caption := 2
	if e.local() {
		u := a.u + a.depth - 1
		start, end := e.ports()
		path[0], path[3] = g.project(u, start), g.project(b.u, end)
		if len(a.out) > 1 {
			// Join each branch to its own port on the outgoing face.
			junction := "├"
			switch {
			case g.horizontal && g.reverse:
				junction = "┤"
			case !g.horizontal && g.reverse:
				junction = "┴"
			case !g.horizontal:
				junction = "┬"
			}
			c.put(path[0].x, path[0].y, junction)
		}
		if start != end {
			path[1], path[2] = g.project(u+e.lane, start), g.project(u+e.lane, end)
		} else {
			path[1], path[2] = path[0], path[0]
		}
	} else {
		start, end := a.u+a.depth/2+2*e.start-a.side+1, b.u+b.depth/2+2*e.finish-b.side+1
		lane := g.breadth - g.breadth/2 + e.lane
		path[0], path[1] = g.project(start, a.v+a.span-1), g.project(start, lane)
		path[2], path[3] = g.project(end, lane), g.project(end, b.v+b.span-1)
		caption = 1
	}
	for i := range 3 {
		from, to := path[i], path[i+1]
		if from == to {
			continue
		}
		if i < 2 {
			c.mark(to, bend(from, to, path[i+2]))
		}
		label := ""
		if i == caption {
			label = e.label
		}
		c.stroke(from, to, e.arrow, label, i == 2)
	}
}

func bend(a, b, c position) string {
	if a.x < b.x || c.x < b.x {
		if a.y < b.y || c.y < b.y {
			return "╯"
		}
		return "╮"
	}
	if a.y < b.y || c.y < b.y {
		return "╰"
	}
	return "╭"
}

// Endpoints belong to a box or bend. Put the head in the last intervening
// cell and write horizontal labels in reading order even for RL and BT.
func (c *canvas) stroke(a, b position, arrow diagram.Arrow, label string, last bool) {
	dx, dy := b.x-a.x, b.y-a.y
	n := max(dx, -dx, dy, -dy)
	dx, dy = dx/n, dy/n
	bar, tip := "─", "→"
	if dx < 0 {
		tip = "←"
	}
	if dy != 0 {
		bar, tip = "│", "↓"
		if dy < 0 {
			tip = "↑"
		}
	}
	if arrow == diagram.Dotted {
		if dy == 0 {
			bar = "┄"
		} else {
			bar = "┆"
		}
	} else if arrow == diagram.Thick {
		if dy == 0 {
			bar = "━"
		} else {
			bar = "┃"
		}
	}
	if last && n < 2 {
		c.failed = true
		return
	}
	lo, hi := 0, 0
	if label != "" {
		if dy != 0 {
			c.mark(position{a.x + 2, a.y + dy*(n/2)}, label)
		} else if !last {
			c.mark(position{max(0, (a.x+b.x-cells(label)+1)/2), a.y + 1}, label)
		} else {
			lo = 1 + (n-2-cells(label))/2
			hi = lo + cells(label)
			if lo < 2 || hi >= n-1 {
				c.failed = true
				return
			}
			x := a.x + lo
			if dx < 0 {
				x = a.x - hi + 1
			}
			c.mark(position{x, a.y}, label)
		}
	}
	for i := 1; i < n; i++ {
		if i >= lo && i < hi {
			continue
		}
		if last && i == n-1 && arrow != diagram.Open {
			bar = tip
		}
		c.mark(position{a.x + i*dx, a.y + i*dy}, bar)
	}
}
