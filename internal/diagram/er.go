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

const erLabel = `("[^"]+"|` + dashedID + `)`

var (
	erRelation    = regexp.MustCompile(`^(` + dashedID + `)\s*([|}][|o])(--|\.\.)([|o][|{])\s*(` + dashedID + `)\s*:\s*` + erLabel + `$`)
	erDeclaration = regexp.MustCompile(`^(` + dashedID + `)(?:\s*\[\s*` + erLabel + `\s*\])?\s*(\{.*)?$`)
	erField       = regexp.MustCompile(`^([a-zA-Z]\w*(?:-\w+)*(?:\(\d+(?:,\d+)?\)|\[\])?)\s+(` + dashedID + `)(?:\s+((?:PK|FK|UK)(?:\s*,\s*(?:PK|FK|UK))*))?(?:\s+"([^"]+)")?$`)
	erKey         = regexp.MustCompile(`(?i)^(PK|FK|UK)\b`)
)

// Unquoted aliases and roles must be single words, not lexer keywords.
func erText(s string) string {
	if strings.HasPrefix(s, `"`) {
		return s[1 : len(s)-1]
	}
	if !validID(ER, s) {
		return ""
	}
	return s
}

func parseER(d *Diagram, lines []statement) bool {
	entities := make(map[string]int)
	entity := func(id string, span Span, declaration bool) int {
		if !validID(ER, id) {
			return -1
		}
		i, ok := entities[id]
		if !ok {
			i = len(d.Nodes)
			entities[id] = i
			d.Nodes = append(d.Nodes, Node{ID: id, Label: id, Shape: Rectangle})
		}
		n := &d.Nodes[i]
		n.Refs = append(n.Refs, span)
		n.member.use(span, declaration)
		if n.member.ambiguous {
			return -1
		}
		return i
	}
	body := -1
	for _, line := range lines {
		if body >= 0 {
			if line.Text == "}" {
				d.Nodes[body].member.span.End = line.Span.End
				body = -1
			} else if !addERField(&d.Nodes[body], line) {
				return false
			}
			continue
		}
		// Without a boundary these are cardinality tokens, not an entity
		// followed by a block or relationship (o{, o| and u before |).
		if len(line.Text) >= 2 {
			switch line.Text[:2] {
			case "o{", "O{", "o|", "O|", "u|", "U|":
				return false
			}
		}
		if r := erRelation.FindStringSubmatch(line.Text); r != nil {
			label := erText(r[6])
			if label == "" || entity(r[1], line.Span, false) < 0 || entity(r[5], line.Span, false) < 0 {
				return false
			}
			d.Edges = append(d.Edges, Edge{
				From: r[1], To: r[5], Label: label, Arrow: Arrow(r[3]),
				Left: leftCard[r[2]], Right: rightCard[r[4]], Span: line.Span,
				member: line.connection(line.Span),
			})
			continue
		}
		decl := erDeclaration.FindStringSubmatch(line.Text)
		if decl == nil {
			return false
		}
		i := entity(decl[1], line.Span, true)
		if i < 0 {
			return false
		}
		if decl[2] != "" {
			// Unlike a quoted relationship role, a quoted entity name
			// doesn't admit percent signs or backslashes.
			if strings.ContainsAny(decl[2], `%\`) {
				return false
			}
			d.Nodes[i].Label = erText(decl[2])
		}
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
	if f == nil || len(f[2]) > 64 || erKey.MatchString(f[1]) || erKey.MatchString(f[2]) {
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
		s.group("node", i, n.member)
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
		s.group("edge", i, e.member)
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
