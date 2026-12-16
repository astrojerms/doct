// Package termdraw lays out parsed Mermaid diagrams in plain terminal cells.
package termdraw

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"

	"github.com/astrojerms/doct/internal/diagram"
)

const (
	maxWidth = 160
	maxRows  = 128
)

// Draw returns no partial output. When a drawing cannot be laid out faithfully,
// the caller shows the complete source instead. All drawing cells are synthetic.
func Draw(d *diagram.Diagram, width int) ([]string, bool) {
	if d == nil || width <= 0 {
		return nil, false
	}
	width = min(width, maxWidth)
	switch d.Kind {
	case diagram.Flowchart, diagram.State:
		return graph(d, width)
	case diagram.Sequence:
		return sequence(d, width)
	case diagram.ER:
		return er(d, width)
	}
	return nil, false
}

func cells(s string) int { return uniseg.StringWidth(s) }

// Prefer a word boundary, but allow an overlong word to break between
// graphemes. As in the reader, one grapheme can occupy several cells.
func wrap(s string, width int) []string {
	if width <= 0 {
		return nil
	}
	var lines []string
	for {
		used, space := 0, -1
		g := graphemes.FromString(s)
		for g.Next() {
			if g.Value() == " " && g.Start() > 0 {
				space = g.Start()
			}
			used += cells(g.Value())
			if used > width {
				break
			}
		}
		if used <= width {
			return append(lines, s)
		}
		if g.Start() == 0 || len(lines)+1 >= maxRows {
			return nil
		}
		if space >= 0 {
			lines = append(lines, s[:space])
			s = s[space+1:]
		} else {
			lines = append(lines, s[:g.Start()])
			s = s[g.Start():]
		}
	}
}

type canvas struct {
	width  int
	rows   [][]string
	failed bool
}

func newCanvas(width int) *canvas {
	return &canvas{width: width, failed: width <= 0 || width > maxWidth}
}

// An empty string is unused; a continuation is reserved by the preceding
// grapheme. Controls cannot be supplied by labels or used for decoration.
const continuation = "\x00"

func (c *canvas) put(x, y int, text string) {
	if c.failed || text == "" {
		return
	}
	if y < 0 || y >= maxRows || x < 0 || x >= c.width || !utf8.ValidString(text) {
		c.failed = true
		return
	}
	for _, r := range text {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			c.failed = true
			return
		}
	}
	for len(c.rows) <= y {
		c.rows = append(c.rows, make([]string, c.width))
	}
	row := c.rows[y]
	if row[x] == continuation {
		c.failed = true
		return
	}
	for g := graphemes.FromString(text); g.Next(); {
		w := cells(g.Value())
		if w < 1 || x+w > c.width {
			c.failed = true
			return
		}
		row[x] = g.Value()
		for i := 1; i < w; i++ {
			row[x+i] = continuation
		}
		x += w
	}
	if x < c.width && row[x] == continuation {
		c.failed = true
	}
}

func (c *canvas) lines() ([]string, bool) {
	if c.failed || len(c.rows) == 0 {
		return nil, false
	}
	lines := make([]string, len(c.rows))
	for y, row := range c.rows {
		var b strings.Builder
		for _, s := range row {
			switch s {
			case "":
				b.WriteByte(' ')
			case continuation:
			default:
				b.WriteString(s)
			}
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return lines, true
}
