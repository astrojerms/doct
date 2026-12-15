package diagram

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxSource bounds work before any statements are collected.
	MaxSource       = 32 << 10
	maxStatements   = 128
	maxNodes        = 48
	maxEdges        = 80
	maxParticipants = 16
	maxMessages     = 80
	maxAttributes   = 96
	maxLabel        = 128 // runes
)

var errUnsupported = errors.New("unsupported Mermaid diagram")

type statement struct {
	Text string
	Span Span
}

// KindOf recognizes a header even if the body cannot be drawn. It doesn't
// validate the source or build a model (for example, in a terminal review).
func KindOf(source string) Kind {
	for line := range strings.SplitSeq(source[:min(len(source), MaxSource)], "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "%%") {
			first, _, _ := strings.Cut(line, ";")
			kind, _ := header(first)
			return kind
		}
	}
	return ""
}

func header(text string) (Kind, string) {
	name, rest := splitWord(text)
	switch name {
	case "graph", "flowchart":
		return Flowchart, rest
	case "stateDiagram", "stateDiagram-v2":
		return State, rest
	case "sequenceDiagram":
		return Sequence, rest
	case "erDiagram":
		return ER, rest
	}
	return "", rest
}

func splitWord(text string) (string, string) {
	if i := strings.IndexAny(text, " \t"); i >= 0 {
		return text[:i], strings.TrimLeft(text[i:], " \t")
	}
	return text, ""
}

func direction(text string) Direction {
	switch Direction(text) {
	case LR, RL, TB, TD, BT:
		return Direction(text)
	}
	return ""
}

// Parse accepts the contents of one fence. Never return a partial diagram:
// the caller can present the original source instead.
func Parse(source string) (*Diagram, error) {
	if len(source) > MaxSource || !utf8.ValidString(source) {
		return nil, errUnsupported
	}
	lines := statements(source)
	if len(lines) < 2 {
		return nil, errUnsupported
	}
	kind, rest := header(lines[0].Text)
	if kind != Flowchart && rest != "" {
		return nil, errUnsupported
	}
	d := &Diagram{Kind: kind}
	body := lines[1:]
	var ok bool
	switch kind {
	case Flowchart:
		d.Direction = direction(rest)
		ok = d.Direction != "" && parseGraph(d, body)
	case State:
		d.Direction = TB
		if word, arg := splitWord(body[0].Text); word == "direction" {
			d.Direction = direction(arg)
			body = body[1:]
		}
		ok = d.Direction != "" && parseGraph(d, body)
	case Sequence:
		ok = parseSequence(d, body)
	case ER:
		ok = parseER(d, body)
	}
	if !ok || !withinLimits(d) {
		return nil, errUnsupported
	}
	return d, nil
}

var entityEscape = regexp.MustCompile(`[#&]\w+;`)

// Keep byte offsets in the original string, including CRLF and indentation.
// An unquoted semicolon separates statements; comments occupy a whole line.
func statements(source string) []statement {
	var lines []statement
	offset := 0
	for raw := range strings.SplitAfterSeq(source, "\n") {
		line := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		base := offset
		offset += len(raw)
		if strings.ContainsRune(line, '\r') {
			return nil
		}
		if comment, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "%%"); ok {
			if strings.HasPrefix(strings.TrimSpace(comment), "{") {
				return nil // configuration directive, not a comment
			}
			continue
		}
		// Entity syntax (#59;, #quot;, &amp;) is ambiguous even in quotes.
		// Never turn a potential entity terminator into another statement.
		if entityEscape.MatchString(line) {
			return nil
		}
		start, quoted := 0, false
		for i := range len(line) + 1 {
			if i < len(line) {
				if line[i] == '"' {
					quoted = !quoted
				}
				if line[i] != ';' || quoted {
					continue
				}
			}
			if quoted {
				return nil
			}
			part := strings.TrimLeft(line[start:i], " \t")
			pos := base + i - len(part)
			if text := strings.TrimRight(part, " \t"); text != "" {
				if len(lines) == maxStatements+1 || strings.Contains(text, "%%") {
					return nil
				}
				lines = append(lines, statement{text, Span{pos, pos + len(text)}})
			}
			start = i + 1
		}
	}
	return lines
}

func idChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func validID(s string) bool {
	if len(s) == 0 || len(s) > 64 || s[0] == '-' {
		return false
	}
	for i := range len(s) {
		if !idChar(s[i]) && s[i] != '-' {
			return false
		}
	}
	return true
}

// Don't reinterpret HTML or Markdown strings as plain labels. Even when
// text would be safe after escaping, that could misrepresent the diagram.
func validLabel(s string) bool {
	if strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > maxLabel || strings.Contains(s, "](") {
		return false
	}
	for _, r := range s {
		if r == '<' || r == '>' || r == '`' || r == '\ufffe' || r == '\uffff' || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return true
}

func withinLimits(d *Diagram) bool {
	if len(d.Nodes) > maxNodes || len(d.Edges) > maxEdges || len(d.Participants) > maxParticipants || len(d.Messages) > maxMessages {
		return false
	}
	attributes := 0
	for _, n := range d.Nodes {
		if n.Shape != Start && n.Shape != End && !validLabel(n.Label) {
			return false
		}
		attributes += len(n.Attributes)
		if attributes > maxAttributes {
			return false
		}
		for _, a := range n.Attributes {
			if !validLabel(a.Type) || !validLabel(a.Name) || a.Comment != "" && !validLabel(a.Comment) {
				return false
			}
		}
	}
	for _, p := range d.Participants {
		if !validLabel(p.Label) {
			return false
		}
	}
	for _, e := range d.Edges {
		if e.Label != "" && !validLabel(e.Label) {
			return false
		}
	}
	for _, m := range d.Messages {
		if m.Label != "" && !validLabel(m.Label) {
			return false
		}
	}
	return true
}
