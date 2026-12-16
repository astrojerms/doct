package termdraw

import (
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

// Work along the declared direction (u) and across each rank (v). Only
// positions change on reversal or transposition; never mirror the text.
type chart struct {
	horizontal, reverse bool
	length, breadth     int
	ranks               [][]*box
	edges               []link
}

type box struct {
	shape             diagram.Shape
	label             string
	lines             []string
	in, out           []*link
	rank              int
	u, v, depth, span int
	side              int // number of ports reserved for long links, returns and loops
}

type link struct {
	from, to      *box
	arrow         diagram.Arrow
	label         string
	start, finish int // port offsets relative to face centers
	lane          int // bend distance for local links, outside track otherwise
}

func (e *link) local() bool { return e.to.rank == e.from.rank+1 }

func graph(d *diagram.Diagram, width int) ([]string, bool) {
	g := chart{horizontal: d.Direction == diagram.LR || d.Direction == diagram.RL,
		reverse: d.Direction == diagram.RL || d.Direction == diagram.BT}
	g.layers(d)
	if !g.arrange(width) {
		return nil, false
	}
	c := newCanvas(width)
	displayed := make(map[string]bool, len(d.Nodes))
	for _, rank := range g.ranks {
		for _, b := range rank {
			// Both synthesized IDs and wrapping can collapse distinct labels.
			key := b.displayKey()
			if displayed[key] {
				return nil, false
			}
			displayed[key] = true
			g.drawBox(c, b)
		}
	}
	for i := range g.edges {
		g.connect(c, &g.edges[i])
	}
	return c.lines()
}

func (b *box) displayKey() string {
	if len(b.lines) <= 1 { // Includes entry and exit symbols.
		return strings.TrimSpace(b.label)
	}
	// Spaces at a line's edges are indistinguishable from box padding.
	var key strings.Builder
	key.Grow(len(b.label) + len(b.lines))
	for _, line := range b.lines {
		key.WriteString(strings.TrimSpace(line))
		key.WriteByte('\n')
	}
	return strings.TrimSpace(key.String())
}

func (g *chart) layers(d *diagram.Diagram) {
	boxes := make([]box, len(d.Nodes))
	byID := make(map[string]*box, len(boxes))
	counts := make(map[string]int, len(boxes))
	for _, node := range d.Nodes {
		counts[strings.TrimSpace(node.Label)]++
	}
	for i, node := range d.Nodes {
		b := &boxes[i]
		b.shape, b.label = node.Shape, node.Label
		switch node.Shape {
		case diagram.Start:
			b.label = "●"
		case diagram.End:
			b.label = "◉"
		default:
			if counts[strings.TrimSpace(node.Label)] > 1 {
				b.label += " " + node.ID
			}
		}
		byID[node.ID] = b
	}
	g.edges = make([]link, len(d.Edges))
	for i, edge := range d.Edges {
		e := &g.edges[i]
		e.from, e.to = byID[edge.From], byID[edge.To]
		e.arrow, e.label = edge.Arrow, edge.Label
		e.from.out = append(e.from.out, e)
		e.to.in = append(e.to.in, e)
	}

	// Longest path after excluding DFS back edges, as in the SVG layout.
	// Visit sources first: declarations often precede the entry transition.
	seen := make(map[*box]bool, len(boxes))
	var order []*box
	var visit func(*box)
	visit = func(b *box) {
		if seen[b] {
			return
		}
		seen[b] = true
		for _, e := range b.out {
			visit(e.to)
		}
		order = append(order, b)
	}
	for i := range boxes {
		if len(boxes[i].in) == 0 {
			visit(&boxes[i])
		}
	}
	for i := range boxes {
		visit(&boxes[i])
	}
	for _, b := range slices.Backward(order) {
		delete(seen, b)
		for _, e := range b.out {
			if seen[e.to] {
				e.to.rank = max(e.to.rank, b.rank+1)
			}
		}
		for len(g.ranks) <= b.rank {
			g.ranks = append(g.ranks, nil)
		}
	}
	for i := range boxes {
		b := &boxes[i]
		g.ranks[b.rank] = append(g.ranks[b.rank], b)
	}
}

// Separate ports keep parallel edges and labeled branches independent. Use
// the opposite face's order, not statement order, to avoid crossed branches.
func (g *chart) ports() {
	for _, rank := range g.ranks {
		for i, b := range rank {
			b.v = i
		}
	}
	lane := 2
	for i := range g.edges {
		e := &g.edges[i]
		if e.local() {
			continue
		}
		e.start = e.from.side
		e.from.side++
		e.finish = e.to.side
		e.to.side++
		e.lane = lane
		lane += 2
		if !g.horizontal && e.label != "" {
			lane += cells(e.label) + 1
		}
	}
	nonlocal := func(e *link) bool { return !e.local() }
	for _, rank := range g.ranks {
		for _, b := range rank {
			b.in = slices.DeleteFunc(b.in, nonlocal)
			b.out = slices.DeleteFunc(b.out, nonlocal)
			slices.SortStableFunc(b.in, func(a, b *link) int { return a.from.v - b.from.v })
			slices.SortStableFunc(b.out, func(a, b *link) int { return a.to.v - b.to.v })
			for i, e := range b.in {
				e.finish = 2*i - len(b.in) + 1
			}
			for i, e := range b.out {
				e.start = 2*i - len(b.out) + 1
			}
		}
	}
}

func (b *box) measure(horizontal bool, limit int) bool {
	if b.shape == diagram.Start || b.shape == diagram.End {
		// A point has only one port on each face.
		b.span, b.depth = 1, 1
		return len(b.in) <= 1 && len(b.out) <= 1 && b.side <= 1
	}
	b.lines = wrap(b.label, limit)
	if b.lines == nil {
		return false
	}
	w, h := 0, len(b.lines)+2
	for _, line := range b.lines {
		w = max(w, cells(line)+4)
	}
	if !horizontal {
		w, h = h, w
	}
	b.depth = max(w, 2*b.side+1)
	b.span = max(h, 2*max(len(b.in), len(b.out))+1)
	return true
}

func (e *link) ports() (int, int) {
	return e.from.v + e.from.span/2 + e.start, e.to.v + e.to.span/2 + e.finish
}

// Bend outer wires first, sharing a track only for disjoint runs. A pair
// of parallel edges can then shift together without merging at a corner.
func (g *chart) gap(rank []*box, compact bool) int {
	gap := 1
	var bends []*link
	for _, b := range rank {
		for _, e := range b.out {
			if a, b := e.ports(); a != b {
				bends = append(bends, e)
			}
		}
	}
	priority := func(e *link) int {
		a, b := e.ports()
		if a < b {
			return -a
		}
		return a
	}
	slices.SortStableFunc(bends, func(a, b *link) int { return priority(a) - priority(b) })
	for i, e := range bends {
		a, b := e.ports()
		e.lane = 2
		for _, prior := range bends[:i] {
			x, y := prior.ports()
			if max(x, y) >= min(a, b) && max(a, b) >= min(x, y) {
				e.lane = max(e.lane, prior.lane+1)
			}
		}
	}
	for _, b := range rank {
		for _, e := range b.out {
			space := 2
			if g.horizontal {
				space = 3 + cells(e.label)
				if compact && e.label == "" && e.arrow == diagram.Directed {
					space = 1
				}
			}
			if a, b := e.ports(); a != b {
				space = max(2, space) + e.lane
			}
			gap = max(gap, space)
		}
	}
	return gap
}

func (g *chart) arrange(width int) bool {
	g.ports()
	// Try full labels first, compact plain arrows before wrapping words.
	// Only node text reflows; a connector label must fit on its own track.
	for pass, limit := range [...]int{maxWidth, maxWidth, 12, 8, 5} {
		if pass == 1 && !g.horizontal {
			continue
		}
		g.length, g.breadth = 0, 0
		for i, rank := range g.ranks {
			depth, span := 0, 0
			for _, b := range rank {
				if !b.measure(g.horizontal, limit) {
					return false
				}
				depth = max(depth, b.depth)
				b.v = span
				span += b.span + 1
			}
			g.breadth = max(g.breadth, span-1)
			for _, b := range rank {
				b.v -= (span - 1) / 2
			}
			if i > 0 {
				g.length += g.gap(g.ranks[i-1], pass != 0)
			}
			for _, b := range rank {
				b.u = g.length + (depth-b.depth)/2
			}
			g.length += depth
		}
		w, h := g.length, g.breadth
		if !g.horizontal {
			w, h = h, w
		}
		if w <= width && h <= maxRows {
			return true
		}
	}
	return false
}
