package diagram

import (
	"fmt"
	"html"
	"strings"
)

const (
	maxSide = 16384
	maxArea = 32 << 20
	maxSVG  = 256 << 10
)

// SVG draws a complete result of Parse. An empty result means to show the
// source instead. Never put diagram IDs in the page's shared ID namespace.
func SVG(d *Diagram) string {
	if d == nil {
		return ""
	}
	var s scene
	var w, h int
	var description string
	switch d.Kind {
	case Flowchart, State:
		w, h = drawGraph(&s, d)
		description = fmt.Sprintf("%d nodes and %d connections.", len(d.Nodes), len(d.Edges))
	case Sequence:
		w, h = drawSequence(&s, d)
		description = fmt.Sprintf("%d participants and %d events in time order from top to bottom.", len(d.Participants), len(d.Messages))
	case ER:
		w, h = drawER(&s, d)
		description = fmt.Sprintf("%d entities and %d relationships.", len(d.Nodes), len(d.Edges))
	default:
		return ""
	}
	if w <= 0 || h <= 0 || w > maxSide || h > maxSide || w*h > maxArea || s.body.Len() > maxSVG {
		return ""
	}
	var out strings.Builder
	out.Grow(s.body.Len() + 512)
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" class="diagram" role="img" aria-label="%s" width="%d" height="%d" viewBox="0 0 %d %d" font-family="system-ui, sans-serif" font-size="15" stroke-linejoin="round" stroke-linecap="round">`, d.Kind, w, h, w, h)
	fmt.Fprintf(&out, `<title>%s</title><desc>%s Open the source for the full diagram text.</desc><rect width="%d" height="%d" fill="#fff"/>`, d.Kind, description, w, h)
	out.WriteString(s.body.String())
	out.WriteString(`</svg>`)
	if out.Len() > maxSVG {
		return ""
	}
	return out.String()
}

type point struct{ x, y int }

// The drawing vocabulary is closed. Only text content comes from the author.
type scene struct{ body strings.Builder }

func (s *scene) group(kind string, index int, m member) {
	switch kind {
	case "node", "edge", "participant", "event":
		fmt.Fprintf(&s.body, `<g data-%s="%d"`, kind, index)
	default:
		panic("unknown diagram group")
	}
	// Use only a local ordinal. Neither authored IDs nor discussion keys
	// become SVG attributes, and sequence notes aren't message targets.
	if m.span.End != 0 {
		fmt.Fprintf(&s.body, ` data-element="%d"`, m.index)
	}
	s.body.WriteByte('>')
}

func (s *scene) end() { s.body.WriteString(`</g>`) }

func paint(class string) string {
	switch class {
	case "box":
		return `fill="#f0f6ff" stroke="#466391" stroke-width="1.6"`
	case "accent":
		return `fill="#e0f6f1" stroke="#137565" stroke-width="1.8"`
	case "note":
		return `fill="#fff6db" stroke="#96721a" stroke-width="1.4"`
	case "paper":
		return `fill="#fff"`
	case "dot":
		return `fill="#334c6b"`
	case "line":
		return `fill="none" stroke="#405a78" stroke-width="1.8"`
	case "dashed":
		return `fill="none" stroke="#405a78" stroke-width="1.8" stroke-dasharray="5 5"`
	case "heavy":
		return `fill="none" stroke="#334c6b" stroke-width="3.5"`
	case "faint":
		return `fill="none" stroke="#7a8ca3" stroke-width="1.2"`
	case "label":
		return `fill="#182d48"`
	case "bold":
		return `fill="#142d49" font-weight="600"`
	case "muted":
		return `fill="#405a78"`
	default:
		panic("unknown diagram paint")
	}
}

func (s *scene) rect(class string, x, y, w, h, r int) {
	fmt.Fprintf(&s.body, `<rect x="%d" y="%d" width="%d" height="%d" rx="%d" %s/>`, x, y, w, h, r, paint(class))
}

func (s *scene) circle(class string, x, y, r int) {
	fmt.Fprintf(&s.body, `<circle cx="%d" cy="%d" r="%d" %s/>`, x, y, r, paint(class))
}

func (s *scene) line(class string, x1, y1, x2, y2 int) {
	fmt.Fprintf(&s.body, `<line x1="%d" y1="%d" x2="%d" y2="%d" %s/>`, x1, y1, x2, y2, paint(class))
}

func (s *scene) path(class string, points ...point)    { s.vertices("polyline", class, points) }
func (s *scene) polygon(class string, points ...point) { s.vertices("polygon", class, points) }

func (s *scene) vertices(tag, class string, points []point) {
	fmt.Fprintf(&s.body, `<%s %s points="`, tag, paint(class))
	for i, p := range points {
		if i != 0 {
			s.body.WriteByte(' ')
		}
		fmt.Fprintf(&s.body, `%d,%d`, p.x, p.y)
	}
	s.body.WriteString(`"/>`)
}

// dx,dy is a unit vector along one axis, pointing towards the tip.
func (s *scene) arrow(tip point, dx, dy int) {
	base := point{tip.x - 10*dx, tip.y - 10*dy}
	s.polygon("dot", tip, point{base.x - 5*dy, base.y + 5*dx}, point{base.x + 5*dy, base.y - 5*dx})
}

func (s *scene) text(class string, x, y int, label string) { s.writeText(class, "middle", x, y, label) }
func (s *scene) left(class string, x, y int, label string) { s.writeText(class, "start", x, y, label) }

func (s *scene) writeText(class, anchor string, x, y int, label string) {
	fmt.Fprintf(&s.body, `<text x="%d" y="%d" text-anchor="%s" xml:space="preserve" %s>%s</text>`, x, y+5, anchor, paint(class), html.EscapeString(label))
}

// Reserve space for a 15px system font without relying on an installed font
// or measuring in a browser. Leave room for bold headings and wide glyphs.
func textWidth(label string) int {
	width := 0
	for _, r := range label {
		switch {
		case strings.ContainsRune(" ilI.,'!:;|", r):
			width += 6
		case strings.ContainsRune("mwMW@%&", r):
			width += 17
		case r >= 'A' && r <= 'Z':
			width += 13
		case r < 128:
			width += 11
		default:
			width += 18
		}
	}
	return width
}
