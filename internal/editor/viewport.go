package editor

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

// Logical coordinates are one-based. x,y are zero-based screen cells;
// offset and size select the complete caret glyph in rows[y] by byte.
type viewport struct {
	rows                       []string
	first, line, column, total int
	x, y, offset, size         int
}

func cellWidth(g []byte, cells int) int {
	if len(g) == 1 && g[0] >= ' ' && g[0] < 127 {
		return 1
	}
	return uniseg.StringWidth(cellText(g, cells))
}

// Never pass through terminal controls or bidi overrides. Keep joins inside
// a cluster, but don't let an orphan mark modify the gutter or a prior cell.
func cellText(g []byte, cells int) string {
	if g[0] == '\t' {
		return "→   "[:len("→")+3-cells%4]
	}
	// Even a single cluster can contain megabytes of combining marks.
	if len(g) > 256 {
		return "…"
	}
	s := string(g)
	if len(g) == 1 && g[0] >= ' ' && g[0] < 127 {
		return s
	}
	for i, r := range s {
		if r == '\u200d' && i > 0 && i+utf8.RuneLen(r) < len(s) {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			q := strconv.Quote(s)
			return q[1 : len(q)-1]
		}
	}
	if uniseg.StringWidth(s) == 0 {
		return "◌" + s
	}
	return s
}

func (b *buffer) view(width, height int) viewport {
	total := b.row + 1 + len(b.following)
	v := viewport{line: b.row + 1, column: b.col + 1, total: total}
	if width <= 0 || height <= 0 {
		return v
	}
	height = min(height, total)
	b.top = min(max(b.top, b.row-height+1), b.row, total-height)
	v.first, v.y = b.top+1, b.row-b.top
	v.rows = make([]string, height)
	for y := range v.rows {
		switch {
		case y < v.y:
			v.rows[y], _ = b.leftPart(b.top+y, 0, width)
		case y == v.y:
			b.caretRow(&v, width)
		default:
			distance := b.following[len(b.following)-(y-v.y)]
			v.rows[y] = rightPart(b.data[len(b.data)-int(distance):], 0, width)
		}
	}
	return v
}

// Find a whole cluster at or after the horizontal cut. Only the focused
// line scrolls sideways; neighboring lines keep their beginnings visible.
func (b *buffer) leftPart(row, cut, width int) (string, int) {
	p := b.before(func(p position) bool {
		return p.row > row || p.row == row && p.cells >= cut
	})
	var out strings.Builder
	used := 0
	for g := graphemes.FromBytes(b.data[p.at:b.at]); used < width && g.Next(); {
		if p.row == row && isBreak(g.Value()) {
			break
		}
		next := p.next(g.Value())
		if p.row == row && p.cells >= cut {
			n := next.cells - p.cells
			if used+n > width {
				break
			}
			out.WriteString(cellText(g.Value(), p.cells))
			used += n
		}
		p = next
	}
	return out.String(), used
}

func rightPart(text []byte, cells, room int) string {
	var out strings.Builder
	for g := graphemes.FromBytes(text); room > 0 && g.Next() && !isBreak(g.Value()); {
		s := cellText(g.Value(), cells)
		n := uniseg.StringWidth(s)
		if n > room {
			break
		}
		out.WriteString(s)
		cells += n
		room -= n
	}
	return out.String()
}

func (b *buffer) caretRow(v *viewport, width int) {
	g := graphemes.FromBytes(b.rest()).First()
	cursor := " "
	if len(g) != 0 && !isBreak(g) {
		cursor = cellText(g, b.cells)
	}
	n := uniseg.StringWidth(cursor)
	clipped := n > width
	if clipped {
		cursor, n = "…", 1
	}
	cut := max(0, b.cells+n-width)
	left, x := b.leftPart(b.row, cut, width-n)
	v.x, v.offset, v.size = x, len(left), len(cursor)
	right := ""
	if len(g) != 0 && !isBreak(g) && !clipped {
		right = rightPart(b.rest()[len(g):], b.cells+n, width-x-n)
	}
	v.rows[v.y] = left + cursor + right
}
