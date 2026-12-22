package diagram

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxD2Source = 64 << 10

// ErrD2Limit means the source or model exceeds the D2 preview bounds.
var ErrD2Limit = errors.New("D2 diagram limit exceeded")

var errD2Unsupported = errors.New("unsupported or malformed D2 diagram")

// ParseD2 reads flat D2 directly into the flow renderer. The model's byte
// spans belong to the authored D2, not a synthesized Mermaid diagram.
func ParseD2(source string) (*Diagram, error) {
	if len(source) > maxD2Source {
		return nil, ErrD2Limit
	}
	if !utf8.ValidString(source) || strings.IndexByte(source, 0) >= 0 {
		return nil, errD2Unsupported
	}
	d := &Diagram{Kind: Flowchart, Direction: TB}
	byID := make(map[string]int)
	add := func(id d2ID, span Span, declaration bool) *Node {
		i, ok := byID[id.key]
		if !ok {
			i = len(d.Nodes)
			byID[id.key] = i
			d.Nodes = append(d.Nodes, Node{ID: id.key, Label: id.spelling, Shape: Rectangle})
		}
		n := &d.Nodes[i]
		n.member.use(span, declaration)
		return n
	}
	offset, count := 0, 0
	hasDirection := false
	for raw := range strings.SplitAfterSeq(source, "\n") {
		base := offset
		offset += len(raw)
		line, newline := strings.CutSuffix(raw, "\n")
		if newline {
			line = strings.TrimSuffix(line, "\r")
		}
		if strings.IndexByte(line, '\r') >= 0 {
			return nil, errD2Unsupported
		}
		for text := strings.TrimLeft(line, " \t;"); text != "" && text[0] != '#'; {
			record, end, err := readD2Statement(text)
			if err != nil {
				return nil, err
			}
			start := base + len(line) - len(text)
			text = strings.TrimLeft(text[end:], " \t;")
			if record.direction != "" {
				if hasDirection {
					return nil, errD2Unsupported
				}
				d.Direction, hasDirection = record.direction, true
				continue
			}
			if count == maxStatements {
				return nil, ErrD2Limit
			}
			count++
			span := Span{start, start + end}
			if record.to.key == "" {
				n := add(record.from, span, true)
				if record.hasLabel {
					n.Label = record.label
				}
			} else {
				add(record.from, span, false)
				add(record.to, span, false)
				d.Edges = append(d.Edges, Edge{From: record.from.key, To: record.to.key, Label: record.label, Arrow: Directed,
					Span: span, member: member{span: span}})
			}
			if len(d.Nodes)+len(d.Edges) > maxStatements {
				return nil, ErrD2Limit
			}
		}
	}
	if len(d.Nodes) == 0 {
		return nil, errD2Unsupported
	}
	d.indexMembers()
	return d, nil
}

// MatchesD2Statement validates a whole authored member statement. An edge
// also supplies evidence for each of its possibly implicit endpoints.
func MatchesD2Statement(kind, key, quote string) bool {
	if len(quote) > maxD2Source || !utf8.ValidString(quote) || strings.ContainsAny(quote, "\r\n") {
		return false
	}
	r, end, err := readD2Statement(quote)
	if err != nil || end != len(quote) || r.direction != "" {
		return false
	}
	switch kind {
	case "node":
		return key != "" && (key == r.from.key || key == r.to.key)
	case "edge":
		return r.to.key != "" && key == edgeKey(Flowchart, r.from.key, r.to.key, string(Directed), "", "", r.label)
	}
	return false
}

type d2ID struct {
	key      string // D2 identifiers are ASCII case-insensitive.
	spelling string // The authored identifier is also the default label.
}

type d2Record struct {
	from, to  d2ID
	label     string
	hasLabel  bool
	direction Direction
}

// Read one statement from a non-indented line suffix, including its label
// but excluding any separator, trailing spaces, or inline comment.
func readD2Statement(text string) (d2Record, int, error) {
	from, tail := takeD2ID(text)
	record := d2Record{from: from}
	directive := from.spelling == "direction"
	if !directive && !d2NodeID(from.key) {
		return d2Record{}, 0, errD2Unsupported
	}
	if arrow, ok := strings.CutPrefix(strings.TrimLeft(tail, " \t"), "->"); ok && !directive {
		record.to, tail = takeD2ID(strings.TrimLeft(arrow, " \t"))
		if !d2NodeID(record.to.key) {
			return d2Record{}, 0, errD2Unsupported
		}
	}
	end := len(text) - len(tail)
	if value, ok := strings.CutPrefix(strings.TrimLeft(tail, " \t"), ":"); ok {
		value = strings.TrimLeft(value, " \t")
		label, size, err := readD2Label(value)
		if err != nil {
			return d2Record{}, 0, err
		}
		end = len(text) - len(value) + size
		if directive {
			if label == value[:size] { // Direction takes an unquoted literal.
				switch label {
				case "right":
					record.direction = LR
				case "left":
					record.direction = RL
				case "down":
					record.direction = TB
				case "up":
					record.direction = BT
				}
			}
		} else {
			record.label, record.hasLabel = label, true
		}
	}
	if directive && record.direction == "" {
		return d2Record{}, 0, errD2Unsupported
	}
	if rest := strings.TrimLeft(text[end:], " \t"); rest != "" && rest[0] != ';' && rest[0] != '#' {
		return d2Record{}, 0, errD2Unsupported
	}
	return record, end, nil
}

func takeD2ID(text string) (d2ID, string) {
	end := 0
	for end < len(text) {
		c := text[end]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' ||
			c == '-' && (end+1 == len(text) || text[end+1] != '>')) {
			break
		}
		end++
	}
	if end > 64 || !joinedName.MatchString(text[:end]) {
		return d2ID{}, text
	}
	spelling := text[:end]
	return d2ID{key: strings.ToLower(spelling), spelling: spelling}, text[end:]
}

func d2NodeID(key string) bool {
	// D2 v0.7.1 d2ast.ReservedKeywords includes property, style, and board keys.
	// "_" is the parent reference; direction is handled as a directive above.
	switch key {
	case "", "_",
		"label", "shape", "icon", "constraint", "tooltip", "link", "near", "width", "height", "direction", "top", "left",
		"grid-rows", "grid-columns", "grid-gap", "vertical-gap", "horizontal-gap", "class", "vars",
		"style", "source-arrowhead", "target-arrowhead", "classes", "layers", "scenarios", "steps",
		"opacity", "stroke", "fill", "fill-pattern", "stroke-width", "stroke-dash", "border-radius",
		"font", "font-size", "font-color", "bold", "italic", "underline", "text-transform",
		"shadow", "multiple", "double-border", "3d", "animated", "filled":
		return false
	}
	return true
}

func readD2Label(text string) (label string, end int, err error) {
	if text == "" {
		return "", 0, errD2Unsupported
	}
	switch text[0] {
	case '"', '\'':
		label, end = readD2QuotedLabel(text)
		if end == 0 || strings.Contains(label, "${") || text[0] == '"' && strings.ContainsRune(label, '$') {
			return "", 0, errD2Unsupported
		}
	case '|', '@':
		return "", 0, errD2Unsupported // Block string or import.
	default:
		end = strings.IndexAny(text, "#;")
		if end < 0 {
			end = len(text)
		}
		label = strings.TrimRight(text[:end], " \t")
		end = len(label)
		// D2 ignores surrounding Unicode whitespace. Don't let it disguise
		// unsupported syntax in this subset, which only skips spaces and tabs.
		if label == "" || strings.TrimSpace(label) != label ||
			strings.ContainsAny(label, "{}[]$\"`\\") || strings.HasPrefix(label, "...@") {
			return "", 0, errD2Unsupported
		}
		switch {
		case strings.EqualFold(label, "null"), strings.EqualFold(label, "suspend"), strings.EqualFold(label, "unsuspend"):
			return "", 0, errD2Unsupported // These scalars change the graph.
		case strings.EqualFold(label, "true"):
			label = "true"
		case strings.EqualFold(label, "false"):
			label = "false"
		}
	}
	if utf8.RuneCountInString(label) > maxLabel {
		return "", 0, ErrD2Limit
	}
	for _, r := range label {
		if r == '\ufffe' || r == '\uffff' || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return "", 0, errD2Unsupported
		}
	}
	return label, end, nil
}

// Double quotes escape a quote or a backslash; single quotes double a quote.
// Without escapes, the label can point straight into the original source.
func readD2QuotedLabel(text string) (string, int) {
	q := text[0]
	var decoded strings.Builder
	start := 1
	for i := 1; i < len(text); i++ {
		c := text[i]
		escaped := q == '"' && c == '\\' || q == '\'' && c == q && i+1 < len(text) && text[i+1] == q
		if escaped {
			if i+1 == len(text) || text[i+1] != q && text[i+1] != '\\' {
				return "", 0
			}
			decoded.WriteString(text[start:i])
			decoded.WriteByte(text[i+1])
			i++
			start = i + 1
		} else if c == q {
			if start == 1 {
				return text[1:i], i + 1
			}
			decoded.WriteString(text[start:i])
			return decoded.String(), i + 1
		}
	}
	return "", 0
}
