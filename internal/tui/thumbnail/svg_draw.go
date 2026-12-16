package thumbnail

import (
	"bytes"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sample at most two pixels per terminal cell, never a source-sized raster.
// Until packing, FG and BG store the upper and lower samples. A nonzero rune
// reserves the entire cell for text, including spaces inside a label.
type svgSurface struct {
	cells          [][]Cell
	sx, sy, ox, oy float64
	painted        bool
}

func drawSVG(data []byte, cols, rows int, bg color.RGBA) ([][]Cell, bool) {
	s := svgSurface{cells: newCells(cols, rows)}
	p := palette(bg)
	for _, row := range s.cells {
		for x := range row {
			row[x] = Cell{FG: p, BG: p}
		}
	}
	if !parseSVG(bytes.NewReader(data), s.draw) || !s.painted {
		return nil, false
	}
	for _, row := range s.cells {
		for x, c := range row {
			if c.Rune == 0 {
				row[x] = halfBlock(c.FG, c.BG)
			}
		}
	}
	return s.cells, true
}

func (s *svgSurface) draw(e svgElement) bool {
	switch e.kind {
	case "svg":
		// The admitted viewport is explicit. SVG's default viewBox fit is
		// xMidYMid meet, even when the two aspect ratios differ.
		s.sx = float64(len(s.cells[0])) / e.width
		s.sy = float64(2*len(s.cells)) / e.height
		if e.viewBox != "" {
			var box [4]float64
			for i, v := range strings.Fields(strings.ReplaceAll(e.viewBox, ",", " ")) {
				box[i], _ = strconv.ParseFloat(v, 64)
			}
			k := min(e.width/box[2], e.height/box[3])
			s.ox = ((e.width-k*box[2])/2 - k*box[0]) * s.sx
			s.oy = ((e.height-k*box[3])/2 - k*box[1]) * s.sy
			s.sx *= k
			s.sy *= k
		}
		return true
	case "text":
		return s.label(e)
	case "line":
		if e.stroke.A == 0 || e.strokeWidth == 0 {
			return true
		}
		x, y := s.ox+e.x1*s.sx, s.oy+e.y1*s.sy
		u, v := s.ox+e.x2*s.sx, s.oy+e.y2*s.sy
		dx, dy := u-x, v-y
		length := math.Hypot(dx, dy)
		if length == 0 {
			return true
		}
		// Preserve hairlines with at least one half-cell of coverage.
		r := max(1, e.strokeWidth*min(s.sx, s.sy)) / 2
		return s.paint(e.stroke, min(x, u)-r, min(y, v)-r, max(x, u)+r, max(y, v)+r, func(px, py float64) bool {
			along := (px-x)*dx + (py-y)*dy
			across := (px-x)*dy - (py-y)*dx
			return along >= 0 && along <= length*length && math.Abs(across) <= r*length
		})
	}
	if e.fill.A == 0 {
		return true
	}
	x, y := s.ox+e.x*s.sx, s.oy+e.y*s.sy
	rx, ry := e.rx*s.sx, e.ry*s.sy
	w, h := e.width*s.sx, e.height*s.sy
	if e.kind == "rect" {
		x += w / 2
		y += h / 2
		rx, ry = min(rx, w/2), min(ry, h/2)
	} else {
		// Circles and ellipses are rounded boxes with no straight edges.
		w, h = 2*rx, 2*ry
	}
	if w == 0 || h == 0 {
		return true
	}
	// Keep narrow bars and dots visible between sample centers.
	a, b := max(w/2, 0.5), max(h/2, 0.5)
	if e.kind != "rect" {
		a, b = max(a, 0.75), max(b, 0.75)
		rx, ry = a, b
	}
	return s.paint(e.fill, x-a, y-b, x+a, y+b, func(px, py float64) bool {
		if rx == 0 || ry == 0 {
			return true
		}
		dx := max(0, math.Abs(px-x)-a+rx) / rx
		dy := max(0, math.Abs(py-y)-b+ry) / ry
		return dx*dx+dy*dy <= 1
	})
}

func (s *svgSurface) paint(c color.RGBA, left, top, right, bottom float64, contains func(float64, float64) bool) bool {
	x0, x1 := max(0, int(math.Ceil(left-0.5))), min(len(s.cells[0]), int(math.Ceil(right-0.5)))
	y0, y1 := max(0, int(math.Ceil(top-0.5))), min(2*len(s.cells), int(math.Ceil(bottom-0.5)))
	ink := palette(c)
	hit := false
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if !contains(float64(x)+0.5, float64(y)+0.5) {
				continue
			}
			cell := &s.cells[y/2][x]
			if cell.Rune != 0 {
				return false // Don't expose a label obscured by a later layer.
			}
			if y%2 == 0 {
				cell.FG = ink
			} else {
				cell.BG = ink
			}
			hit = true
		}
	}
	// A subpixel feature can fall entirely between samples. Don't return a
	// plausible-looking background alone when the foreground disappeared.
	s.painted = s.painted || hit
	return hit
}

func (s *svgSurface) label(e svgElement) bool {
	if e.text == "" {
		return true
	}
	// SVG y is a baseline. Aim at the middle of the capital letters and
	// preserve the requested anchor with the terminal's fixed glyph width.
	x := s.ox + (e.x+e.dx)*s.sx
	y := int(math.Floor(s.oy + (e.y+e.dy-0.35*e.fontSize)*s.sy))
	n := utf8.RuneCountInString(e.text)
	switch e.anchor {
	case "middle":
		x -= float64(n) / 2
	case "end":
		x -= float64(n)
	}
	col := int(math.Round(x))
	if col < 0 || col+n > len(s.cells[0]) || y < 0 || y >= len(s.cells)*2 {
		return false
	}
	fg := palette(e.fill)
	var backing uint8
	for _, r := range e.text {
		cell := &s.cells[y/2][col]
		bg := cell.BG
		if y%2 == 0 {
			bg = cell.FG
		}
		if cell.Rune != 0 || fg == bg || backing != 0 && bg != backing {
			return false
		}
		backing = bg
		*cell = Cell{Rune: r, FG: fg, BG: bg}
		col++
	}
	s.painted = true
	return true
}
