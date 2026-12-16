package termdraw

import (
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

type entity struct {
	title              string
	fields             []string
	width, ports, next int
}

func entityCard(n diagram.Node) *entity {
	c := &entity{title: identity(n.Label, n.ID)}
	c.width = cells(c.title) + 4
	types, names := 0, 0
	for _, a := range n.Attributes {
		types = max(types, cells(a.Type))
		names = max(names, cells(a.Name))
	}
	for _, a := range n.Attributes {
		field := a.Type + strings.Repeat(" ", types-cells(a.Type)+1) + a.Name
		if len(a.Keys) > 0 {
			field += strings.Repeat(" ", names-cells(a.Name)+1) + strings.Join(a.Keys, ", ")
		}
		c.fields = append(c.fields, field)
		c.width = max(c.width, cells(field)+4)
		if a.Comment != "" {
			comment := `  "` + a.Comment + `"`
			c.fields = append(c.fields, comment)
			c.width = max(c.width, cells(comment)+4)
		}
	}
	return c
}

// Reserve separate ports in the title band, not beside individual fields:
// a relationship names an entity, not a particular key.
func (e *entity) draw(c *canvas, x, y int) int {
	rule := strings.Repeat("─", e.width-2)
	c.put(x, y, "┌"+rule+"┐")
	e.next = y + 1
	for i := range max(1, e.ports*2-1) {
		y++
		c.put(x, y, "│")
		if i == max(0, e.ports-1) {
			c.put(x+(e.width-cells(e.title))/2, y, e.title)
		}
		c.put(x+e.width-1, y, "│")
	}
	if len(e.fields) > 0 {
		y++
		c.put(x, y, "├"+rule+"┤")
		for _, field := range e.fields {
			y++
			c.put(x, y, "│ "+field)
			c.put(x+e.width-1, y, "│")
		}
	}
	c.put(x, y+1, "└"+rule+"┘")
	return y + 2
}

func (e *entity) port() int {
	y := e.next
	e.next += 2
	return y
}

func erStroke(e diagram.Edge) string {
	if e.Arrow == ".." {
		return "┄"
	}
	return "─"
}

func er(d *diagram.Diagram, width int) ([]string, bool) {
	cards := make(map[string]*entity, len(d.Nodes))
	widest := 0
	for _, n := range d.Nodes {
		card := entityCard(n)
		cards[n.ID] = card
		widest = max(widest, card.width)
	}
	if widest > width {
		return nil, false
	}
	c := newCanvas(width)
	// A single relationship reads straight across when both tables fit.
	if len(d.Nodes) == 2 && len(d.Edges) == 1 {
		e := d.Edges[0]
		a, b := cards[e.From], cards[e.To]
		gap := max(cells(e.Label)+4, len(e.Left)+len(e.Right)+12)
		if a != b && a.width+gap+b.width <= width {
			a.draw(c, 0, 0)
			b.draw(c, a.width+gap, 0)
			c.put(a.width+(gap-cells(e.Label))/2, 0, e.Label)
			line := erStroke(e)
			c.put(a.width-1, 1, "├"+line+" "+string(e.Left)+" "+strings.Repeat(line, gap-len(e.Left)-len(e.Right)-7)+"→ "+string(e.Right)+" "+line+"┤")
			return c.lines()
		}
	}
	// General layout: each edge has a dedicated return track, including
	// parallel and reflexive relationships. Reserve a clear row between
	// ports so crossings never hide a bend or another edge's label.
	track := widest
	for _, e := range d.Edges {
		cards[e.From].ports++
		cards[e.To].ports++
		track = max(track, widest+max(len(e.Left)+cells(e.Label)+7, len(e.Right)+6))
	}
	if track+len(d.Edges)*2-1 > width {
		return nil, false
	}
	y := 0
	for _, n := range d.Nodes {
		card := cards[n.ID]
		card.width = widest
		y = card.draw(c, 0, y) + 1
		if y-1 > maxRows {
			return nil, false
		}
	}
	for _, e := range d.Edges {
		from, to := cards[e.From].port(), cards[e.To].port()
		h, v := erStroke(e), "│"
		if e.Arrow == ".." {
			v = "┆"
		}
		for i := min(from, to) + 1; i < max(from, to); i++ {
			c.put(track, i, v)
		}
		top, bottom := "╮", "╯"
		if from > to {
			top, bottom = bottom, top
		}
		start := h + " " + string(e.Left) + " " + h + " " + e.Label + " "
		end := h + " " + string(e.Right) + " ←"
		c.put(widest-1, from, "├"+start+strings.Repeat(h, track-widest-cells(start))+top)
		c.put(widest-1, to, "├"+end+strings.Repeat(h, track-widest-cells(end))+bottom)
		track += 2
	}
	return c.lines()
}
