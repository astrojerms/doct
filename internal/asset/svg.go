package asset

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	svgNS       = "http://www.w3.org/2000/svg"
	maxSVG      = 512 << 10
	maxElements = 2048
	maxDepth    = 16

	// SVGDescriptionPrefixBytes bounds the prefix needed for fallback metadata.
	SVGDescriptionPrefixBytes = 32 << 10
	maxSVGDescriptionText     = 2 << 10
)

var xmlHeader = regexp.MustCompile(`^version\s*=\s*("1\.0"|'1\.0')(\s+encoding\s*=\s*(?i:"utf-8"|'utf-8'))?(\s+standalone\s*=\s*("yes"|'yes'|"no"|'no'))?\s*$`)

// encoding/xml accepts adjacent attributes without a separating space.
// Require the lexical form of our unprefixed tags as well as validated values.
var startTag = regexp.MustCompile(`^<[a-z]+(\s+[a-zA-Z0-9-]+\s*=\s*("[^"]*"|'[^']*'))*\s*/?>$`)

// Read raw XML names so that no prefix or namespace alias can turn into
// an allowed local name. Check nesting explicitly (RawToken does not), then
// emit a fresh document in a single namespace, never the original markup.
func (img *Image) decodeSVG(data []byte) []byte {
	if len(data) > maxSVG || !utf8.Valid(data) {
		return nil
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	enc := xml.NewEncoder(&out)
	var stack [maxDepth]string
	var label strings.Builder
	var title, desc string
	pathBudget := 8192
	depth, count, textBytes := 0, 0, 0
	for {
		start := dec.InputOffset()
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil || out.Len() > 1<<20 {
			return nil
		}
		parent := ""
		if depth > 0 {
			parent = stack[depth-1]
		}
		switch t := tok.(type) {
		case xml.ProcInst:
			if start != 0 || t.Target != "xml" || !xmlHeader.Match(t.Inst) {
				return nil
			}
			continue
		case xml.Comment:
			continue
		case xml.StartElement:
			name := t.Name.Local
			if t.Name.Space != "" || !allowedChild(parent, name) || depth == maxDepth || count == maxElements || len(t.Attr) > 32 {
				return nil
			}
			if !startTag.Match(data[start:dec.InputOffset()]) {
				return nil
			}
			var attrs svgAttrs
			for i, a := range t.Attr {
				if a.Name.Space != "" || !attrs.attribute(name, a.Name.Local, a.Value) {
					return nil
				}
				for _, prev := range t.Attr[:i] {
					if a.Name == prev.Name {
						return nil
					}
				}
			}
			if name == "path" {
				if attrs.segments == 0 || attrs.segments > pathBudget {
					return nil
				}
				pathBudget -= attrs.segments
			}
			if depth == 0 {
				if count != 0 {
					return nil
				}
				img.width, img.height = attrs.viewport()
				if !dimensions(img.width, img.height) {
					return nil
				}
				// A viewBox alone gives browsers a ratio, not a size. Make
				// the viewport match the pixel budget and reserved page space.
				for i, a := range t.Attr {
					switch a.Name.Local {
					case "width":
						t.Attr[i].Value = strconv.Itoa(img.width)
					case "height":
						t.Attr[i].Value = strconv.Itoa(img.height)
					}
				}
				if attrs.width == 0 {
					t.Attr = append(t.Attr, xml.Attr{Name: xml.Name{Local: "width"}, Value: strconv.Itoa(img.width)})
				}
				if attrs.height == 0 {
					t.Attr = append(t.Attr, xml.Attr{Name: xml.Name{Local: "height"}, Value: strconv.Itoa(img.height)})
				}
				if !attrs.namespace {
					t.Attr = append(t.Attr, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: svgNS})
				}
				tok = t
			}
			stack[depth] = name
			depth++
			count++
		case xml.EndElement:
			if depth == 0 || t.Name.Space != "" || t.Name.Local != parent {
				return nil
			}
			if depth == 2 {
				switch parent {
				case "title":
					if title == "" {
						title = strings.Join(strings.Fields(label.String()), " ")
						label.Reset()
					}
				case "desc":
					if desc == "" {
						desc = strings.Join(strings.Fields(label.String()), " ")
						label.Reset()
					}
				}
			}
			depth--
		case xml.CharData:
			switch parent {
			case "text", "tspan", "title", "desc":
				textBytes += len(t)
				if textBytes > 64<<10 {
					return nil
				}
				if depth == 2 && (parent == "title" && title == "" || parent == "desc" && desc == "") {
					label.Write(t)
				}
			default:
				if len(bytes.Trim(data[start:dec.InputOffset()], " \t\n\r")) != 0 {
					return nil
				}
				continue
			}
		default: // includes DOCTYPE and entity declarations
			return nil
		}
		if enc.EncodeToken(tok) != nil {
			return nil
		}
	}
	if count == 0 || depth != 0 || enc.Close() != nil || out.Len() > 1<<20 {
		return nil
	}
	img.svgAlt = title
	if title == "" {
		img.svgAlt = desc
	}
	return out.Bytes()
}

// SVGDescription reads only complete, plain-text root labels in a bounded
// prefix. It neither validates the drawing nor resolves any resources.
func SVGDescription(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data[:min(len(data), SVGDescriptionPrefixBytes)]))
	var rootNS, labelTag, desc string
	var label strings.Builder
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return desc
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch depth {
			case 0:
				if t.Name.Local != "svg" || t.Name.Space != "" && t.Name.Space != svgNS {
					return ""
				}
				rootNS = t.Name.Space
			case 1:
				if t.Name.Space == rootNS && (t.Name.Local == "title" || t.Name.Local == "desc" && desc == "") {
					labelTag = t.Name.Local
				}
			case 2:
				labelTag = "" // no nested markup in a plain-text label
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return desc
			}
			if depth == 1 {
				if labelTag != "" {
					text := strings.Join(strings.Fields(label.String()), " ")
					if labelTag == "title" && text != "" {
						return text
					}
					if labelTag == "desc" {
						desc = text
					}
				}
				labelTag = ""
				label.Reset()
			}
		case xml.CharData:
			if labelTag != "" {
				if len(t) > maxSVGDescriptionText-label.Len() {
					labelTag = ""
				} else {
					label.Write(t)
				}
			}
		case xml.Directive, xml.ProcInst:
			return desc
		}
	}
}

func allowedChild(parent, name string) bool {
	switch parent {
	case "":
		return name == "svg"
	case "svg", "g":
		switch name {
		case "g", "title", "desc", "text", "rect", "circle", "ellipse", "line", "polygon", "polyline", "path":
			return true
		}
	case "text", "tspan":
		return name == "tspan"
	case "rect", "circle", "ellipse", "line", "polygon", "polyline", "path":
		return name == "title" || name == "desc"
	}
	return false
}

type svgAttrs struct {
	segments                  int
	namespace                 bool
	width, height, boxW, boxH float64
}

func (v svgAttrs) viewport() (int, int) {
	w, h := v.width, v.height
	if v.boxW != 0 {
		switch {
		case w == 0 && h == 0:
			w, h = v.boxW, v.boxH
		case w == 0:
			w = h * v.boxW / v.boxH
		case h == 0:
			h = w * v.boxH / v.boxW
		}
	}
	if w == 0 {
		w = 300
	}
	if h == 0 {
		h = 150
	}
	return int(math.Ceil(w)), int(math.Ceil(h))
}

// No general CSS, IRI, font source or event attributes. Even presentation
// attributes have small value grammars: fill and stroke can otherwise load URLs.
func (v *svgAttrs) attribute(tag, key, value string) bool {
	if tag == "title" || tag == "desc" {
		return false
	}
	switch key {
	case "d":
		if tag != "path" {
			return false
		}
		v.segments = pathSegments(value)
		return v.segments != 0
	case "xmlns":
		v.namespace = true
		return tag == "svg" && value == svgNS
	case "viewBox":
		var box [4]float64
		if tag != "svg" || numbers(value, box[:]) != 4 {
			return false
		}
		v.boxW, v.boxH = box[2], box[3]
		return v.boxW >= 1 && v.boxH >= 1 && dimensions(int(math.Ceil(v.boxW)), int(math.Ceil(v.boxH)))
	case "width", "height":
		n, ok := number(strings.TrimSuffix(value, "px"))
		if !ok || n < 0 {
			return false
		}
		if tag == "rect" {
			return true
		}
		if key == "width" {
			v.width = n
		} else {
			v.height = n
		}
		return tag == "svg" && n >= 1 && n <= maxSide
	case "points":
		if tag != "polygon" && tag != "polyline" {
			return false
		}
		n := numbers(value, nil)
		return n >= 4 && n%2 == 0 && (tag != "polygon" || n >= 6)
	case "fill", "stroke":
		switch value {
		case "none", "transparent", "black", "white", "gray", "grey", "silver", "red", "orange", "yellow", "green", "blue", "purple", "navy", "teal", "maroon", "lime", "aqua", "olive", "fuchsia":
			return true
		}
		return hexColor.MatchString(value)
	case "stroke-linecap":
		return value == "butt" || value == "round" || value == "square"
	case "stroke-linejoin":
		return value == "round" || value == "bevel" || value == "miter"
	case "text-anchor":
		return value == "start" || value == "middle" || value == "end"
	case "font-family":
		return value == "serif" || value == "sans-serif" || value == "monospace"
	case "font-weight":
		return value == "normal" || value == "bold" || len(value) == 3 && value[0] >= '1' && value[0] <= '9' && value[1:] == "00"
	case "font-size", "stroke-width":
		n, ok := number(strings.TrimSuffix(value, "px"))
		return ok && n >= 0 && n <= 512
	case "fill-opacity", "stroke-opacity", "opacity":
		n, ok := number(value)
		return ok && n >= 0 && n <= 1
	}
	n, ok := number(value)
	if !ok {
		return false
	}
	switch key {
	case "x", "y":
		return tag == "rect" || tag == "text" || tag == "tspan"
	case "dx", "dy":
		return tag == "text" || tag == "tspan"
	case "x1", "x2", "y1", "y2":
		return tag == "line"
	case "cx", "cy":
		return tag == "circle" || tag == "ellipse"
	case "r":
		return tag == "circle" && n >= 0
	case "rx", "ry":
		return (tag == "ellipse" || tag == "rect") && n >= 0
	}
	return false
}

var hexColor = regexp.MustCompile(`^#([a-fA-F0-9]{3,4}|[a-fA-F0-9]{6}|[a-fA-F0-9]{8})$`)
var decimal = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]+)?|\.[0-9]+)`)

const maxCoordinate = 32768

func number(s string) (float64, bool) {
	n, rest, ok := readNumber(s)
	return n, ok && rest == ""
}

func readNumber(s string) (float64, string, bool) {
	token := decimal.FindString(s)
	if token == "" || len(token) > 24 {
		return 0, "", false
	}
	n, err := strconv.ParseFloat(token, 64)
	return n, s[len(token):], err == nil && math.Abs(n) <= maxCoordinate
}

// SVG lists use commas, whitespace, or both. Validate all coordinates but
// only retain the four used for sizing a viewBox.
func numbers(s string, dst []float64) int {
	const space = " \n\r\t"
	s = strings.Trim(s, space)
	count := 0
	for s != "" {
		i := strings.IndexAny(s, space+",")
		if i < 0 {
			i = len(s)
		}
		n, ok := number(s[:i])
		if !ok || count == 2048 {
			return 0
		}
		if count < len(dst) {
			dst[count] = n
		}
		count++
		s = strings.TrimLeft(s[i:], space)
		if strings.HasPrefix(s, ",") {
			s = strings.TrimLeft(s[1:], space)
			if s == "" {
				return 0
			}
		}
	}
	return count
}
