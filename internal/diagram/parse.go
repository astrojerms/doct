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
	hint edgeHint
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
	lines := statements(source, "")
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
			if d.Direction == TD { // Only flowcharts accept TD as a synonym for TB.
				return nil, errUnsupported
			}
			body = body[1:]
		}
		ok = d.Direction != "" && parseGraph(d, body)
	case Sequence:
		ok = parseSequence(d, body) && balancedActivations(d.Messages)
	case ER:
		ok = parseER(d, body)
	}
	if !ok || !withinLimits(d) {
		return nil, errUnsupported
	}
	d.indexMembers()
	return d, nil
}

var (
	entityEscape = regexp.MustCompile(`[#&]\w+;`)
	// Mermaid can lex a direction directive across an entire line, even
	// when the apparent directive is inside a node or transition label.
	directionDirective = regexp.MustCompile(`(?i)direction[ \t]+(?:TB|BT|RL|LR|TD)`)
)

// Keep byte offsets in the original string, including CRLF and indentation.
// Only flows and sequences use semicolon separators. Comments occupy a whole line.
func statements(source string, kind Kind) []statement {
	var lines []statement
	var pending edgeHint
	var names map[string]int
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
			if name, ok := hintName(comment, "edge:"); ok {
				// Orphaned names still compete with names on usable edges.
				if name != "" {
					if names == nil {
						names = make(map[string]int)
					}
					names[name]++
				}
				pending = edgeHint{name: name, ambiguous: name == "" || pending != (edgeHint{})}
			} else {
				pending = edgeHint{}
			}
			continue
		}
		// Entity syntax (#59;, #quot;, &amp;) is ambiguous even in quotes.
		// Never turn a potential entity terminator into another statement.
		if entityEscape.MatchString(line) {
			return nil
		}
		first := len(lines)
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
				if len(lines) == 0 && kind == "" {
					kind, _ = header(text)
				} else if kind != Sequence && directionDirective.MatchString(text) {
					word, _ := splitWord(text)
					if kind != State || len(lines) != 1 || word != "direction" {
						return nil
					}
				}
				lines = append(lines, statement{Text: text, Span: Span{pos, pos + len(text)}, hint: pending})
			}
			if i < len(line) && kind != Flowchart && kind != Sequence {
				return nil
			}
			start = i + 1
		}
		if pending != (edgeHint{}) && len(lines)-first > 1 {
			for i := first; i < len(lines); i++ {
				lines[i].hint.ambiguous = true
			}
		}
		pending = edgeHint{}
	}
	if names != nil {
		for i := range lines {
			if names[lines[i].hint.name] > 1 {
				lines[i].hint.ambiguous = true
			}
		}
	}
	return lines
}

const (
	wordID   = `[A-Za-z_]\w*`
	dashedID = wordID + `(?:-\w+)*`
)

// Only flow and ER names can contain internal hyphens. Check the first
// token too: a keyword followed by '-' can start a different production.
var (
	simpleName = regexp.MustCompile(`^` + wordID + `$`)
	joinedName = regexp.MustCompile(`^` + dashedID + `$`)
	// A bare label starts with text, not part of a shape or link token.
	// Quoted strings have their own delimiters and may contain punctuation.
	plainText = regexp.MustCompile(`^[\pL\pN_][\pL\pM\pN _.,:?!'’+#%&/=-]*$`)
)

func validID(kind Kind, id string) bool {
	name := simpleName
	if kind == Flowchart || kind == ER {
		name = joinedName
	}
	if len(id) > 64 || !name.MatchString(id) {
		return false
	}
	token, _, _ := strings.Cut(id, "-")
	lower := strings.ToLower(token)
	switch lower {
	case "acctitle", "accdescr", "title", "graph", "flowchart", "statediagram", "sequencediagram", "erdiagram":
		return false
	}
	switch kind {
	case Flowchart:
		switch token {
		case "subgraph", "end", "direction", "classDef", "class", "style", "linkStyle", "interpolate",
			"click", "href", "call", "_self", "_blank", "_parent", "_top", "state", "note", "swimlane":
			return false
		}
	case State:
		switch lower {
		case "direction", "state", "note", "scale", "classdef", "class", "style", "click", "href", "default", "end", "subgraph", "linkstyle":
			return false
		}
	case Sequence:
		switch lower {
		case "participant", "actor", "activate", "deactivate", "create", "destroy", "box", "note", "over",
			"loop", "rect", "opt", "alt", "else", "par", "par_over", "and", "critical", "option", "break", "end",
			"links", "link", "properties", "details", "autonumber", "off":
			return false
		}
	case ER:
		switch lower {
		case "u":
			return len(id) == 1 // u- starts a cardinality followed by a connector.
		case "subgraph", "end", "direction", "classdef", "class", "style", "click", "linkstyle", "one", "many", "to":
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
