package thumbnail

import (
	"encoding/xml"
	"image/color"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
)

// Read only the canonical passive XML produced by asset.Decode. Admission has
// already checked names, nesting, number grammars and dimensions. The terminal
// supports a smaller vocabulary: never draw just the recognizable fragments.
const maxSVGElements = 128

type svgStyle struct {
	fill, stroke          color.RGBA
	fontSize, strokeWidth float64
	anchor                string
}

type svgElement struct {
	kind string
	svgStyle
	x, y, dx, dy          float64
	x1, y1, x2, y2        float64
	width, height, rx, ry float64
	viewBox               string
	text                  string
}

func parseSVG(r io.Reader, draw func(svgElement) bool) bool {
	dec := xml.NewDecoder(r)
	styles := []svgStyle{{fill: color.RGBA{A: 255}, strokeWidth: 1, fontSize: 16}}
	count := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return err == io.EOF && count > 0
		}
		switch t := tok.(type) {
		case xml.StartElement:
			count++
			if count > maxSVGElements {
				return false
			}
			e := svgElement{kind: t.Name.Local, svgStyle: styles[len(styles)-1], rx: -1, ry: -1}
			for _, attr := range t.Attr {
				if !e.attribute(attr.Name.Local, attr.Value) {
					return false
				}
			}
			switch e.kind {
			case "svg", "g":
				styles = append(styles, e.svgStyle)
				if e.kind == "g" {
					continue
				}
			case "title", "desc":
				if dec.Skip() != nil {
					return false
				}
				continue
			case "rect", "ellipse", "circle", "line":
				// An omitted radius takes its counterpart's value, unlike
				// an explicit zero.
				if e.rx < 0 {
					e.rx = max(0, e.ry)
				}
				if e.ry < 0 {
					e.ry = e.rx
				}
				// Shapes may contain nonvisual titles and descriptions.
				if dec.Skip() != nil || e.kind != "line" && e.stroke.A != 0 {
					return false
				}
			case "text":
				var ok bool
				e.text, ok = svgLabel(dec)
				if !ok || e.stroke.A != 0 || e.fontSize == 0 || e.fill.A == 0 {
					return false
				}
			default:
				return false
			}
			if !draw(e) {
				return false
			}
		case xml.EndElement:
			styles = styles[:len(styles)-1]
		default:
			return false
		}
	}
}

func (e *svgElement) attribute(name, value string) bool {
	switch name {
	case "xmlns", "font-family", "font-weight", "stroke-linejoin":
		// Text uses the terminal's own font. Lines have no joins.
	case "viewBox":
		e.viewBox = value
	case "text-anchor":
		e.anchor = value
	case "stroke-linecap":
		return value == "butt"
	case "fill", "stroke":
		c, ok := svgColor(value)
		if name == "fill" {
			e.fill = c
		} else {
			e.stroke = c
		}
		return ok
	default:
		n, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64)
		if err != nil {
			return false
		}
		switch name {
		case "fill-opacity", "stroke-opacity", "opacity":
			return n == 1
		case "font-size":
			e.fontSize = n
		case "stroke-width":
			e.strokeWidth = n
		case "x", "cx":
			e.x = n
		case "y", "cy":
			e.y = n
		case "dx":
			e.dx = n
		case "dy":
			e.dy = n
		case "x1":
			e.x1 = n
		case "y1":
			e.y1 = n
		case "x2":
			e.x2 = n
		case "y2":
			e.y2 = n
		case "width":
			e.width = n
		case "height":
			e.height = n
		case "r":
			e.rx, e.ry = n, n
		case "rx":
			e.rx = n
		case "ry":
			e.ry = n
		default:
			return false
		}
	}
	return true
}

func svgLabel(dec *xml.Decoder) (string, bool) {
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch t := tok.(type) {
		case xml.CharData:
			if text.Len()+len(t) > 512 {
				return "", false
			}
			text.Write(t)
		case xml.EndElement:
			for _, r := range text.String() {
				if r != '\r' && r != '\n' && r != '\t' && (!unicode.IsPrint(r) || uniseg.StringWidth(string(r)) != 1) {
					return "", false
				}
			}
			return strings.Join(strings.Fields(text.String()), " "), true
		default: // In particular, don't lose or misplace nested tspans.
			return "", false
		}
	}
}

func svgColor(value string) (color.RGBA, bool) {
	if value == "none" || value == "transparent" {
		return color.RGBA{}, true
	}
	if !strings.HasPrefix(value, "#") {
		for _, pair := range [...][2]string{
			{"black", "#000"}, {"white", "#fff"}, {"red", "#f00"}, {"green", "#008000"}, {"blue", "#00f"},
			{"gray", "#808080"}, {"grey", "#808080"}, {"silver", "#c0c0c0"}, {"orange", "#ffa500"}, {"yellow", "#ff0"},
			{"purple", "#800080"}, {"navy", "#000080"}, {"teal", "#008080"}, {"maroon", "#800000"}, {"lime", "#0f0"},
			{"aqua", "#0ff"}, {"olive", "#808000"}, {"fuchsia", "#f0f"},
		} {
			if pair[0] == value {
				value = pair[1]
				break
			}
		}
		if !strings.HasPrefix(value, "#") {
			return color.RGBA{}, false
		}
	}
	channels := [4]uint8{0, 0, 0, 255}
	step := 1
	if len(value) > 5 {
		step = 2
	}
	for i := 1; i < len(value); i += step {
		n, err := strconv.ParseUint(value[i:i+step], 16, 8)
		if err != nil {
			return color.RGBA{}, false
		}
		if step == 1 {
			n *= 17
		}
		channels[(i-1)/step] = uint8(n)
	}
	return color.RGBA{R: channels[0], G: channels[1], B: channels[2], A: channels[3]}, channels[3] == 255
}
