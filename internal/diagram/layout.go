package diagram

import (
	"math"
	"slices"
)

// Work in (u,v): u follows the declared direction; v runs across a rank.
// This keeps routing identical in all four orientations. Only the final
// coordinates, not the text or the shape aspect ratios, are transformed.
type graphNode struct {
	node    *Node
	in, out []*route
	rank    int
	u, v    int
	du, dv  int // half extents
}

type route struct {
	from, to      *graphNode
	lane, caption int
	du, dv        int // half extents of label
	start, finish point
	leave, enter  int // u coordinates of the two bends
}

type layer struct {
	nodes              []*graphNode
	incoming, outgoing []*route
	local              []*route // to the next rank
	depth, gap         int
}

// Remove only DFS back edges for ranking, not drawing. In the remaining DAG,
// every predecessor contributes to the longest path, including at joins.
func ranks(nodes []graphNode) []layer {
	seen := make(map[*graphNode]bool, len(nodes))
	var order []*graphNode
	var visit func(*graphNode)
	visit = func(n *graphNode) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, e := range n.out {
			visit(e.to)
		}
		order = append(order, n)
	}
	// Start from sources even when a state is named before its entry edge.
	for i := range nodes {
		if len(nodes[i].in) == 0 {
			visit(&nodes[i])
		}
	}
	for i := range nodes {
		visit(&nodes[i])
	}
	count := 0
	for _, n := range slices.Backward(order) {
		delete(seen, n)
		for _, e := range n.out {
			if seen[e.to] {
				e.to.rank = max(e.to.rank, n.rank+1)
			}
		}
		count = max(count, n.rank+1)
	}
	layers := make([]layer, count)
	for i := range nodes {
		n := &nodes[i]
		l := &layers[n.rank]
		l.nodes = append(l.nodes, n)
		l.depth = max(l.depth, n.du)
		l.incoming = append(l.incoming, n.in...)
		l.outgoing = append(l.outgoing, n.out...)
		for _, e := range n.out {
			if e.to.rank == n.rank+1 {
				l.local = append(l.local, e)
			}
		}
	}
	return layers
}

func (n *graphNode) size(horizontal bool) {
	w, h := max(40, (textWidth(n.node.Label)+33)/2), 24
	switch n.node.Shape {
	case Start, End:
		w, h = 12, 12
	case Circle:
		h = w
	case Stadium:
		w += 8
	case Diamond:
		w, h = w*3/2, 42
	}
	if !horizontal {
		w, h = h, w
	}
	// Reserve a separate port for every incident edge on either face.
	n.du, n.dv = w, max(h, 8*max(len(n.in), len(n.out)))
	switch n.node.Shape {
	case Start, End, Circle:
		n.du = n.dv
	}
}

func (l *layer) arrange() int {
	span := 0
	for _, n := range l.nodes {
		n.v = span + n.dv
		span += 2*n.dv + 32
	}
	span -= 32
	for _, n := range l.nodes {
		n.v -= span / 2
	}
	return span / 2
}

// In each gap reserve one lane per edge, with labels centered along the
// lane. Sort by preferred position so ordinary branches don't cross.
func (l *layer) lanes() int {
	for _, e := range l.local {
		e.lane = (e.from.v + e.to.v) / 2
	}
	slices.SortStableFunc(l.local, byLane)
	limit := 0
	for i, e := range l.local {
		if i > 0 {
			prev := l.local[i-1]
			e.lane = max(e.lane, prev.lane+prev.dv+e.dv+16)
		}
		l.gap = max(l.gap, e.du)
	}
	if len(l.local) > 0 {
		first, last := l.local[0], l.local[len(l.local)-1]
		shift := (first.lane - first.dv + last.lane + last.dv) / 2
		for _, e := range l.local {
			e.lane -= shift
			limit = max(limit, e.dv+max(-e.lane, e.lane))
		}
	}
	return limit
}

func byLane(a, b *route) int { return a.lane - b.lane }

// Attach to the actual shape boundary, not its bounding rectangle.
func (n *graphNode) ports(edges []*route, sign int) {
	slices.SortStableFunc(edges, byLane)
	for i, e := range edges {
		offset := 8 * (2*i + 1 - len(edges))
		v := max(offset, -offset)
		depth := n.du
		switch n.node.Shape {
		case Diamond:
			depth = n.du * (n.dv - v) / n.dv
		case Circle, Start, End, Stadium:
			r := min(n.du, n.dv)
			if delta := v - (n.dv - r); delta > 0 {
				depth += int(math.Round(math.Sqrt(float64(r*r-delta*delta)))) - r
			}
		}
		p := point{n.u + sign*depth, n.v + offset}
		if sign > 0 {
			e.start = p
		} else {
			e.finish = p
		}
	}
}

// A lane shared with another edge's port can merge the two paths between
// their bends. Sweep both faces of the gap in order, moving lanes past
// conflicting ports without changing their order or crowding their labels.
func (l *layer) clearPorts(next *layer) int {
	if len(l.local) == 0 || len(l.outgoing) == 1 && len(next.incoming) == 1 {
		return 0
	}
	type port struct {
		v    int
		edge *route
	}
	ports := make([]port, 0, len(l.outgoing)+len(next.incoming))
	for _, e := range l.outgoing {
		ports = append(ports, port{e.start.y, e})
	}
	for _, e := range next.incoming {
		ports = append(ports, port{e.finish.y, e})
	}
	slices.SortFunc(ports, func(a, b port) int { return a.v - b.v })
	for i, e := range l.local {
		if i > 0 {
			prev := l.local[i-1]
			e.lane = max(e.lane, prev.lane+prev.dv+e.dv+16)
		}
		for len(ports) > 0 && ports[0].v < e.lane+8 {
			p := ports[0]
			ports = ports[1:]
			if p.edge != e {
				e.lane = max(e.lane, p.v+8)
			}
		}
	}
	last := l.local[len(l.local)-1]
	return last.lane + last.dv
}

// Orthogonal runs get separate tracks. Turn the outermost port first to
// avoid cutting through its neighbour on a fan-out or fan-in.
func bends(edges []*route, base, sign int) int {
	port := func(e *route) int {
		if sign > 0 {
			return e.start.y
		}
		return e.finish.y
	}
	priority := func(e *route) int {
		if port(e) > e.lane {
			return port(e)
		}
		return -port(e)
	}
	slices.SortStableFunc(edges, func(a, b *route) int { return priority(a) - priority(b) })
	distance := 20
	for _, e := range edges {
		if sign > 0 {
			e.leave = base + sign*distance
		} else {
			e.enter = base + sign*distance
		}
		if port(e) != e.lane {
			distance += 10
		}
	}
	return distance
}

func layout(nodes []graphNode, edges []route) (length, low, high int) {
	layers := ranks(nodes)
	for i := range layers {
		high = max(high, layers[i].arrange())
	}
	for i := range layers {
		high = max(high, layers[i].lanes())
	}
	low = -high
	localHigh := high
	// Returns, loops and connections spanning intervening ranks run outside
	// the node bands. They must have lanes before assigning the ports.
	for i := range edges {
		e := &edges[i]
		if e.to.rank == e.from.rank+1 {
			continue
		}
		// Keep the label over a node band, away from every bend.
		middle := &layers[(e.from.rank+e.to.rank)/2]
		middle.depth = max(middle.depth, e.du)
		if e.from.v+e.to.v < 0 {
			e.lane = low - 24 - e.dv
			low = e.lane - e.dv
		} else {
			e.lane = high + 24 + e.dv
			high = e.lane + e.dv
		}
	}
	for i := range nodes {
		n := &nodes[i]
		n.ports(n.in, -1)
		n.ports(n.out, 1)
	}
	// Clearing ports can expand the positive side of the local band.
	// Move the outer tracks on that side together to preserve clearance.
	band := 0
	for i := 0; i+1 < len(layers); i++ {
		band = max(band, layers[i].clearPorts(&layers[i+1]))
	}
	if extra := band - localHigh; extra > 0 {
		for i := range edges {
			e := &edges[i]
			if e.to.rank != e.from.rank+1 && e.lane > 0 {
				e.lane += extra
			}
		}
		high += extra
	}
	for i := range layers {
		l := &layers[i]
		// Bends are relative to the face of this layer until its u is known.
		length += bends(l.incoming, 0, -1) + l.depth
		for _, n := range l.nodes {
			n.u = length
			for _, e := range n.in {
				e.finish.x += n.u
				e.enter += n.u - l.depth
			}
			for _, e := range n.out {
				e.start.x += n.u
			}
		}
		length += l.depth
		length += bends(l.outgoing, length, 1)
		if i+1 < len(layers) {
			for _, e := range l.local {
				e.caption = length + 8 + l.gap
			}
			length += 2*l.gap + 16
		}
	}
	for i := range edges {
		e := &edges[i]
		if e.to.rank != e.from.rank+1 {
			e.caption = layers[(e.from.rank+e.to.rank)/2].nodes[0].u
		}
	}
	return length, low, high
}
