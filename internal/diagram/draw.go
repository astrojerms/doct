package diagram

func drawGraph(s *scene, d *Diagram) (int, int) {
	horizontal := d.Direction == LR || d.Direction == RL
	reverse := d.Direction == RL || d.Direction == BT
	nodes := make([]graphNode, len(d.Nodes))
	byID := make(map[string]*graphNode, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		n.node = &d.Nodes[i]
		byID[n.node.ID] = n
	}
	edges := make([]route, len(d.Edges))
	for i := range edges {
		e, model := &edges[i], &d.Edges[i]
		e.from, e.to = byID[model.From], byID[model.To]
		e.from.out = append(e.from.out, e)
		e.to.in = append(e.to.in, e)
		if model.Label != "" {
			e.du, e.dv = (textWidth(model.Label)+13)/2, 12
			if !horizontal {
				e.du, e.dv = e.dv, e.du
			}
		}
	}
	for i := range nodes {
		nodes[i].size(horizontal)
	}
	length, low, high := layout(nodes, edges)
	// layout includes the outer tracks at either end of the progression.
	const margin = 20
	project := func(u, v int) point {
		if reverse {
			u = length - u
		}
		v += margin - low
		if horizontal {
			return point{u, v}
		}
		return point{v, u}
	}
	origin, unit := project(0, 0), project(1, 0)
	for i := range edges {
		e, model := &edges[i], &d.Edges[i]
		s.group("edge", i, model.member)
		style := "line"
		switch model.Arrow {
		case Thick:
			style = "heavy"
		case Dotted:
			style = "dashed"
		}
		tip := project(e.finish.x, e.finish.y)
		s.path(style, project(e.start.x, e.start.y), project(e.leave, e.start.y), project(e.leave, e.lane), project(e.enter, e.lane), project(e.enter, e.finish.y), tip)
		if model.Arrow != Open {
			s.arrow(tip, unit.x-origin.x, unit.y-origin.y)
		}
		if model.Label != "" {
			p := project(e.caption, e.lane)
			w, h := e.du, e.dv
			if !horizontal {
				w, h = h, w
			}
			s.rect("paper", p.x-w, p.y-h, 2*w, 2*h, 4)
			s.text("muted", p.x, p.y, model.Label)
		}
		s.end()
	}
	for i := range nodes {
		n := &nodes[i]
		p := project(n.u, n.v)
		w, h := n.du, n.dv
		if !horizontal {
			w, h = h, w
		}
		s.group("node", i, n.node.member)
		drawNode(s, n.node, p.x, p.y, w, h)
		s.end()
	}
	breadth := high - low + 2*margin
	if horizontal {
		return length, breadth
	}
	return breadth, length
}

func drawNode(s *scene, n *Node, x, y, w, h int) {
	switch n.Shape {
	case Start, End:
		if n.Shape == End {
			s.circle("line", x, y, w)
			w -= 4
		}
		s.circle("dot", x, y, w)
		return
	case Diamond:
		s.polygon("note", point{x, y - h}, point{x + w, y}, point{x, y + h}, point{x - w, y})
	case Circle:
		s.circle("accent", x, y, w)
	case Stadium:
		s.rect("accent", x-w, y-h, 2*w, 2*h, min(w, h))
	case Rounded:
		s.rect("box", x-w, y-h, 2*w, 2*h, 12)
	default:
		s.rect("box", x-w, y-h, 2*w, 2*h, 3)
	}
	s.text("bold", x, y, n.Label)
}
