package diagram

import (
	"regexp"
	"slices"
	"strings"
)

// Normalize the mirrored Mermaid endpoint tokens into the same semantics.
type Cardinality string

const (
	one       Cardinality = "1"
	optional  Cardinality = "0..1"
	many      Cardinality = "0..*"
	oneOrMore Cardinality = "1..*"
)

var (
	leftCard  = map[string]Cardinality{"||": one, "|o": optional, "}o": many, "}|": oneOrMore}
	rightCard = map[string]Cardinality{"||": one, "o|": optional, "o{": many, "|{": oneOrMore}
)

const erEntity = `([\w-]+)(?:\s*\[([^\[\]]+)\])?`

var (
	erRelation    = regexp.MustCompile(`^` + erEntity + `\s*([|}][|o])(--|\.\.)([|o][|{])\s*` + erEntity + `\s*:\s*("[^"]+"|[^\s"{}|:]+)$`)
	erDeclaration = regexp.MustCompile(`^` + erEntity + `\s*(\{.*)?$`)
	erField       = regexp.MustCompile(`^([a-zA-Z][\w-]*(?:\(\d+(?:,\d+)?\)|\[\])?)\s+([a-zA-Z_][\w-]*)(?:\s+((?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*))?(?:\s+"([^"]+)")?$`)
)

func parseER(d *Diagram, lines []statement) bool {
	type entityState struct {
		index             int
		aliased, declared bool
	}
	entities := make(map[string]entityState)
	entity := func(id, alias string, span Span) int {
		if !validID(id) {
			return -1
		}
		switch strings.ToLower(id) {
		case "erdiagram", "style", "class", "classdef", "direction", "click", "linkstyle":
			return -1
		}
		state, ok := entities[id]
		if !ok {
			state.index = len(d.Nodes)
			d.Nodes = append(d.Nodes, Node{ID: id, Label: id, Shape: Rectangle})
		}
		n := &d.Nodes[state.index]
		n.Refs = append(n.Refs, span)
		if alias != "" {
			alias = strings.TrimSpace(alias)
			if len(alias) >= 2 && alias[0] == '"' && alias[len(alias)-1] == '"' {
				alias = alias[1 : len(alias)-1]
			}
			if !validLabel(alias) || strings.Contains(alias, `"`) || state.aliased && n.Label != alias {
				return -1
			}
			n.Label = alias
			state.aliased = true
		}
		entities[id] = state
		return state.index
	}
	body := -1
	for _, line := range lines {
		if body >= 0 {
			if line.Text == "}" {
				body = -1
			} else if !addERField(&d.Nodes[body], line) {
				return false
			}
			continue
		}
		if r := erRelation.FindStringSubmatch(line.Text); r != nil {
			label := strings.Trim(r[8], `"`)
			if !validLabel(label) || entity(r[1], r[2], line.Span) < 0 || entity(r[6], r[7], line.Span) < 0 {
				return false
			}
			d.Edges = append(d.Edges, Edge{
				From: r[1], To: r[6], Label: label, Arrow: Arrow(r[4]),
				Left: leftCard[r[3]], Right: rightCard[r[5]], Span: line.Span,
			})
			continue
		}
		decl := erDeclaration.FindStringSubmatch(line.Text)
		if decl == nil || entities[decl[1]].declared {
			return false
		}
		i := entity(decl[1], decl[2], line.Span)
		if i < 0 {
			return false
		}
		state := entities[decl[1]]
		state.declared = true
		entities[decl[1]] = state
		if decl[3] == "" {
			continue
		}
		if decl[3] == "{" {
			body = i
			continue
		}
		// A compact body may contain a single field on the same line.
		if !strings.HasSuffix(decl[3], "}") {
			return false
		}
		field := strings.TrimSpace(decl[3][1 : len(decl[3])-1])
		if field != "" && !addERField(&d.Nodes[i], statement{Text: field, Span: line.Span}) {
			return false
		}
	}
	return body == -1 && len(d.Nodes) > 0
}

func addERField(n *Node, line statement) bool {
	f := erField.FindStringSubmatch(line.Text)
	if f == nil || !validLabel(f[1]) || !validID(f[2]) || f[4] != "" && !validLabel(f[4]) {
		return false
	}
	for _, other := range n.Attributes {
		if other.Name == f[2] {
			return false
		}
	}
	a := Attribute{Type: f[1], Name: f[2], Comment: f[4], Span: line.Span}
	if f[3] != "" {
		for key := range strings.SplitSeq(f[3], ",") {
			key = strings.TrimSpace(key)
			if slices.Contains(a.Keys, key) {
				return false
			}
			a.Keys = append(a.Keys, key)
		}
	}
	n.Attributes = append(n.Attributes, a)
	return true
}

// Give each entity a row, each relationship its own two ports and each
// return a separate vertical track. Even a self-reference has two visible
// cardinalities. Tracks start beyond the widest label, never through a card.
type erCard struct {
	y, height, ports, next int
}

func (c *erCard) port() int {
	y := c.y + (c.height-c.ports*46)/2 + 32 + c.next*46
	c.next++
	return y
}

func drawER(s *scene, d *Diagram) (int, int) {
	const margin = 22
	cards := make(map[string]*erCard, len(d.Nodes))
	types, names, keys := 0, 0, 0
	width := 160
	for _, n := range d.Nodes {
		c := &erCard{height: 44}
		cards[n.ID] = c
		width = max(width, textWidth(n.Label)+44)
		for _, a := range n.Attributes {
			types = max(types, textWidth(a.Type))
			names = max(names, textWidth(a.Name))
			if len(a.Keys) > 0 {
				keys = max(keys, textWidth(strings.Join(a.Keys, ", "))+18)
			}
			c.height += 36
			if a.Comment != "" {
				width = max(width, textWidth(a.Comment)+40)
				c.height += 22
			}
		}
	}
	width = max(width, types+names+keys+72)
	labelWidth := 0
	for _, e := range d.Edges {
		if cards[e.From] == nil || cards[e.To] == nil {
			return 0, 0
		}
		cards[e.From].ports++
		cards[e.To].ports++
		labelWidth = max(labelWidth, textWidth(e.Label))
	}
	y := margin
	for i, n := range d.Nodes {
		c := cards[n.ID]
		c.y = y
		c.height = max(c.height, c.ports*46+10)
		s.group("node", i)
		s.rect("box", margin, y, width, c.height, 8)
		s.rect("accent", margin, y, width, 44, 8)
		s.text("bold", margin+width/2, y+22, n.Label)
		row := y + 44
		for j, a := range n.Attributes {
			if j > 0 {
				s.line("faint", margin+1, row, margin+width-1, row)
			}
			s.left("muted", margin+16, row+18, a.Type)
			s.left("label", margin+types+36, row+18, a.Name)
			if len(a.Keys) > 0 {
				s.text("bold", margin+width-16-keys/2, row+18, strings.Join(a.Keys, ", "))
			}
			row += 36
			if a.Comment != "" {
				s.left("muted", margin+16, row+6, a.Comment)
				row += 22
			}
		}
		s.end()
		y += c.height + 30
	}
	x := margin + width
	right := x
	for i, e := range d.Edges {
		a, b := cards[e.From].port(), cards[e.To].port()
		right = x + labelWidth + 142 + 20*i
		class := "line"
		if e.Arrow == ".." {
			class = "dashed"
		}
		s.group("edge", i)
		s.path(class, point{x + 24, a}, point{right, a}, point{right, b}, point{x + 24, b})
		erEndpoint(s, x, a, e.Left)
		erEndpoint(s, x, b, e.Right)
		// The verb reads from the first entity towards the second, even
		// when the second appears earlier in the document.
		s.left("label", x+98, a-16, e.Label)
		s.arrow(point{x + labelWidth + 112, a}, 1, 0)
		s.end()
	}
	return right + margin, y - 30 + margin
}

func erEndpoint(s *scene, x, y int, c Cardinality) {
	s.line("line", x, y, x+24, y)
	if c == many || c == oneOrMore {
		s.path("line", point{x, y - 8}, point{x + 14, y}, point{x, y + 8})
	} else {
		s.line("line", x+9, y-8, x+9, y+8)
	}
	if c == optional || c == many {
		s.circle("box", x+20, y, 5)
	} else {
		s.line("line", x+20, y-8, x+20, y+8)
	}
	s.text("bold", x+52, y-16, string(c))
}
