package asset

import (
	"math"
	"strings"
)

// Parse entire argument groups, not just command letters. A single moveto
// followed by thousands of pairs also asks the browser to draw thousands
// of lines. Return zero for an empty, incomplete or unsupported path.
func pathSegments(data string) int {
	const space = " \t\r\n"
	var state pathState
	var cmd byte
	count := 0
	for {
		data = strings.TrimLeft(data, space)
		if data == "" {
			return count
		}
		if count == 1024 {
			return 0
		}
		explicit := strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", data[0]) >= 0
		if explicit {
			cmd, data = data[0], data[1:]
		}
		op := cmd | 0x20 // lowercase ASCII
		if count == 0 && op != 'm' {
			return 0
		}
		count++
		var n int
		switch op {
		case 'z':
			state.here = state.start
			state.curve = 0
			cmd = 0 // closepath cannot be repeated implicitly
			continue
		case 'h', 'v':
			n = 1
		case 'm', 'l', 't':
			n = 2
		case 's', 'q':
			n = 4
		case 'c':
			n = 6
		case 'a':
			n = 7
		default:
			return 0
		}
		var args [7]float64
		for i := range n {
			data = strings.TrimLeft(data, space)
			if i > 0 || !explicit {
				if rest, comma := strings.CutPrefix(data, ","); comma {
					data = strings.TrimLeft(rest, space)
				}
			}
			if op == 'a' && (i == 3 || i == 4) {
				// Arc flags are single digits, even when written together.
				if data == "" || data[0] != '0' && data[0] != '1' {
					return 0
				}
				data = data[1:]
				continue
			}
			var ok bool
			args[i], data, ok = readNumber(data)
			if !ok {
				return 0
			}
		}
		if !state.segment(op, cmd == op, args[:n]) {
			return 0
		}
		if op == 'm' {
			if cmd == 'm' {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		}
	}
}

// An SVG renderer scales both arc radii up until the ellipse can span
// the endpoints. Tiny radii on one axis must not amplify the other one.
func boundedArc(rx, ry, degrees, dx, dy float64) bool {
	if rx < 0 || ry < 0 {
		return false
	}
	if rx == 0 || ry == 0 {
		return true
	} // a straight line
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	scale := math.Hypot((cos*dx+sin*dy)/(2*rx), (cos*dy-sin*dx)/(2*ry))
	return scale*max(rx, ry) <= maxCoordinate
}

type point struct{ x, y float64 }

func (p point) bounded() bool {
	return math.Abs(p.x) <= maxCoordinate && math.Abs(p.y) <= maxCoordinate
}

type pathState struct {
	here, start, control point
	curve                byte
}

// Bound the actual coordinates, including accumulated relative distances and
// reflected control points for smooth curves, not only the authored numbers.
func (p *pathState) segment(op byte, relative bool, args []float64) bool {
	var base point
	if relative {
		base = p.here
	}
	previous := p.curve
	p.curve = 0
	switch op {
	case 'h':
		p.here.x = base.x + args[0]
		return p.here.bounded()
	case 'v':
		p.here.y = base.y + args[0]
		return p.here.bounded()
	case 'a':
		if !boundedArc(args[0], args[1], args[2], base.x+args[5]-p.here.x, base.y+args[6]-p.here.y) {
			return false
		}
		args = args[5:]
	case 's', 't':
		reflected := p.here
		if op == 's' && previous == 'c' || op == 't' && previous == 'q' {
			reflected = point{2*p.here.x - p.control.x, 2*p.here.y - p.control.y}
			if !reflected.bounded() {
				return false
			}
		}
		p.control = reflected
	}
	for len(args) > 0 {
		next := point{base.x + args[0], base.y + args[1]}
		if !next.bounded() {
			return false
		}
		if len(args) == 2 {
			p.here = next
		} else {
			p.control = next
		}
		args = args[2:]
	}
	switch op {
	case 'm':
		p.start = p.here
	case 'q', 't':
		p.curve = 'q'
	case 'c', 's':
		p.curve = 'c'
	}
	return true
}
