package diagram

import (
	"regexp"
	"strings"
)

// A reference can precede a declaration. Until the last statement is read,
// an empty shape means there hasn't yet been an explicit declaration.
type graph struct {
	*Diagram
	index map[string]int
}

func parseGraph(d *Diagram, lines []statement) bool {
	g := graph{d, make(map[string]int)}
	for _, line := range lines {
		if d.Kind == State {
			if !g.stateLine(line) {
				return false
			}
		} else if !g.flowLine(line) {
			return false
		}
	}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if n.Shape == "" {
			n.Label, n.Shape = n.ID, Rectangle
			if d.Kind == State {
				n.Shape = Rounded
			}
		}
	}
	return len(d.Nodes) != 0
}

func (g *graph) add(n Node, ref, line Span) bool {
	i, exists := g.index[n.ID]
	if !exists {
		if len(g.Nodes) == maxNodes {
			return false
		}
		i = len(g.Nodes)
		g.index[n.ID] = i
		g.Nodes = append(g.Nodes, n)
	} else if n.Shape != "" {
		prev := &g.Nodes[i]
		if prev.Shape != "" && (prev.Shape != n.Shape || prev.Label != n.Label) {
			return false
		}
		prev.Shape, prev.Label = n.Shape, n.Label
	}
	g.Nodes[i].Refs = append(g.Nodes[i].Refs, ref)
	// A bare endpoint is a reference. A standalone node or a shape
	// declares the ID, even if another declaration draws the same box.
	g.Nodes[i].member.use(line, ref == line || n.Shape != "" && n.Shape != Start && n.Shape != End)
	return true
}

var (
	flowName = regexp.MustCompile(`^` + dashedID)
	flowIcon = regexp.MustCompile(`(?i)\bfa[brsld]?:`)
)

// In A --> B --> C the two edge spans overlap at B. Record that reference
// once, and keep both complete edges, even if they repeat an earlier pair.
func (g *graph) flowLine(line statement) bool {
	text := line.Text
	var link Edge
	for {
		start := line.Span.End - len(text)
		n, rest := flowNode(text)
		end := line.Span.End - len(rest)
		if n.ID == "" || !g.add(n, Span{start, end}, line.Span) {
			return false
		}
		if link.From != "" {
			link.To, link.Span.End = n.ID, end
			link.member = line.connection(link.Span)
			g.Edges = append(g.Edges, link)
		}
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			return true
		}
		if len(g.Edges) == maxEdges {
			return false
		}
		link = Edge{From: n.ID, Span: Span{Start: start}}
		link.Arrow, link.Label, text = flowLink(rest)
		if link.Arrow == "" {
			return false
		}
	}
}

func flowNode(text string) (Node, string) {
	id := flowName.FindString(text)
	if !validID(Flowchart, id) {
		return Node{}, ""
	}
	n := Node{ID: id}
	tail := text[len(id):]
	// Adjacent o and x can be the start head of a connector, not a node.
	if (id == "o" || id == "x") && (strings.HasPrefix(tail, "-") || strings.HasPrefix(tail, "=")) {
		return Node{}, ""
	}
	// A shape must touch its ID. Leave connector whitespace to flowLine.
	for _, form := range [...]struct {
		open, close string
		shape       Shape
	}{
		{"([", "])", Stadium}, {"((", "))", Circle}, {"(", ")", Rounded},
		{"[", "]", Rectangle}, {"{", "}", Diamond},
	} {
		if body, ok := strings.CutPrefix(tail, form.open); ok {
			label, rest := flowLabel(body, form.close)
			if label == "" {
				return Node{}, ""
			}
			n.Label, n.Shape = label, form.shape
			return n, rest
		}
	}
	return n, tail
}

func flowLink(text string) (Arrow, string, string) {
	// Without whitespace these are circle and cross heads, not open links
	// to an ID beginning in o or x.
	if strings.HasPrefix(text, "---o") || strings.HasPrefix(text, "---x") {
		return "", "", ""
	}
	for _, arrow := range [...]Arrow{Directed, Open, Dotted, Thick} {
		if tail, ok := strings.CutPrefix(text, string(arrow)); ok {
			tail = strings.TrimLeft(tail, " \t")
			if body, ok := strings.CutPrefix(tail, "|"); ok {
				label, rest := flowLabel(body, "|")
				if label == "" {
					return "", "", ""
				}
				return arrow, label, strings.TrimLeft(rest, " \t")
			}
			return arrow, "", tail
		}
	}
	if body, ok := strings.CutPrefix(text, "--"); ok && len(body) > 0 && (body[0] == ' ' || body[0] == '\t') {
		// Stop at the first connector, not a --> suffix of a longer link.
		label, tail := flowLabel(strings.TrimLeft(body, " \t"), "--")
		if rest, ok := strings.CutPrefix(tail, ">"); ok && label != "" && !strings.Contains(label, "--") {
			return Directed, label, strings.TrimLeft(rest, " \t")
		}
	}
	return "", "", ""
}

func flowLabel(body, close string) (string, string) {
	// Inside shapes and pipes, leading whitespace starts a plain label.
	// Only the -- text --> connector consumes it before a quoted string.
	if quoted, ok := strings.CutPrefix(body, `"`); ok {
		label, tail, found := strings.Cut(quoted, `"`)
		rest, closed := strings.CutPrefix(strings.TrimLeft(tail, " \t"), close)
		if found && closed && !flowIcon.MatchString(label) {
			return label, rest
		}
	} else if label, rest, ok := strings.Cut(body, close); ok {
		// Require a boundary in -- text --> so x/o heads cannot become text.
		if close == "--" && !strings.HasSuffix(label, " ") && !strings.HasSuffix(label, "\t") {
			return "", ""
		}
		label = strings.Trim(label, " \t")
		if plainText.MatchString(label) && !flowIcon.MatchString(label) {
			return label, rest
		}
	}
	return "", ""
}
