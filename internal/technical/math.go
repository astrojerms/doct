package technical

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/diagram"
)

func parseMath(body string) (Preview, error) {
	var preview Preview
	var markup strings.Builder
	out := mathOutput{markup: &markup}
	var parser mathParser
	first := make(map[string]int)
	offset := 0
	for body != "" {
		line, rest, newline := strings.Cut(body, "\n")
		start := offset
		offset += len(body) - len(rest)
		body = rest
		if newline {
			line = strings.TrimSuffix(line, "\r")
		}
		if !validMathLine(line) {
			return Preview{}, ErrUnsupported
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		ordinal := len(preview.Elements)
		if ordinal == MaxElements {
			return Preview{}, ErrLimit
		}
		root, err := parser.parse(line)
		if err != nil {
			return Preview{}, err
		}
		description := "Equation: " + line
		parser.render(&out, root, ordinal, description)
		if out.size > MaxOutput {
			return Preview{}, ErrLimit
		}
		key := mathKey(line)
		member := diagram.Element{
			Kind: Equation, Key: key, Description: description, Start: start, End: start + len(line),
		}
		if index, duplicate := first[key]; duplicate {
			preview.Elements[index].Reason = "ambiguous"
			member.Reason = "ambiguous"
		} else {
			first[key] = ordinal
		}
		preview.Elements = append(preview.Elements, member)
	}
	if len(preview.Elements) == 0 {
		return Preview{}, ErrUnsupported
	}
	preview.Markup = markup.String()
	return preview, nil
}

func mathKey(line string) string {
	sum := sha256.Sum256([]byte(line))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func mathMember(key, quote string) bool {
	if len(quote) > MaxSource || !utf8.ValidString(quote) || !validMathLine(quote) || mathKey(quote) != key {
		return false
	}
	var parser mathParser
	root, err := parser.parse(quote)
	if err != nil {
		return false
	}
	var out mathOutput
	parser.render(&out, root, 0, "Equation: "+quote)
	return out.size <= MaxOutput
}

func validMathLine(line string) bool {
	// Keep comparisons, but leave tag-like constructs in the source-only view.
	// Find the final closer once so repeated angle brackets cannot cause rescans.
	lastClose := strings.LastIndexByte(line, '>')
	for i, r := range line {
		if unicode.IsControl(r) && r != '\t' {
			return false
		}
		if r == '<' && i < lastClose {
			c := line[i+1]
			if asciiMathLetter(c) || c == '/' || c == '!' || c == '?' {
				return false
			}
		}
	}
	return true
}

type mathNode struct {
	tag, text   string
	child, next int
}

// Nodes are indexed (zero is absent) so parsing can link or reorder script
// children without copying markup or keeping pointers into a growing slice.
type mathParser struct {
	line  string
	pos   int
	nodes []mathNode
	err   error
}

func (p *mathParser) parse(line string) (int, error) {
	p.line, p.pos, p.err = line, 0, nil
	p.nodes = append(p.nodes[:0], mathNode{})
	root := p.row(0, 0)
	return root, p.err
}

func (p *mathParser) node(tag, text string, child int) int {
	// Even an empty node consumes at least nine output bytes (<mi></mi>).
	if len(p.nodes)-1 == MaxOutput/9 {
		p.err = ErrLimit
		return 0
	}
	p.nodes = append(p.nodes, mathNode{tag: tag, text: text, child: child})
	return len(p.nodes) - 1
}

func (p *mathParser) peek() byte {
	if p.pos == len(p.line) {
		return 0
	}
	return p.line[p.pos]
}

func (p *mathParser) space() {
	for p.pos < len(p.line) {
		r, n := utf8.DecodeRuneInString(p.line[p.pos:])
		if !unicode.IsSpace(r) {
			return
		}
		p.pos += n
	}
}

func (p *mathParser) row(close byte, depth int) int {
	if depth > MaxDepth {
		p.err = ErrLimit
		return 0
	}
	var first, last int
	p.space()
	for p.err == nil && p.peek() != 0 && p.peek() != close {
		item := p.scripted(close, depth)
		if p.err != nil {
			return 0
		}
		if first == 0 {
			first = item
		} else {
			p.nodes[last].next = item
		}
		last = item
	}
	if first == 0 || p.peek() != close {
		p.err = ErrUnsupported
		return 0
	}
	if close != 0 {
		p.pos++
	}
	return p.node("mrow", "", first)
}

func (p *mathParser) scripted(close byte, depth int) int {
	base := p.atom(depth)
	var sub, sup int
	for p.err == nil {
		p.space()
		var script *int
		switch p.peek() {
		case '_':
			script = &sub
		case '^':
			script = &sup
		}
		if script == nil {
			switch {
			case sub != 0 && sup != 0:
				p.nodes[base].next, p.nodes[sub].next = sub, sup
				return p.node("msubsup", "", base)
			case sub != 0:
				p.nodes[base].next = sub
				return p.node("msub", "", base)
			case sup != 0:
				p.nodes[base].next = sup
				return p.node("msup", "", base)
			default:
				return base
			}
		}
		p.pos++
		p.space()
		if *script != 0 || p.peek() == close {
			p.err = ErrUnsupported
			return 0
		}
		*script = p.atom(depth)
	}
	return 0
}

func (p *mathParser) atom(depth int) int {
	p.space()
	switch p.peek() {
	case '{':
		p.pos++
		return p.row('}', depth+1)
	case '\\':
		return p.command(depth)
	}
	start := p.pos
	r, n := utf8.DecodeRuneInString(p.line[start:])
	switch {
	case unicode.IsLetter(r):
		p.pos += n
		for p.pos < len(p.line) {
			r, n = utf8.DecodeRuneInString(p.line[p.pos:])
			if !unicode.IsLetter(r) && !unicode.IsMark(r) {
				break
			}
			p.pos += n
		}
		return p.node("mi", p.line[start:p.pos], 0)
	case unicode.IsDigit(r) || (r == '.' && p.digitAfterPoint()):
		point := r == '.'
		p.pos += n
		for p.pos < len(p.line) {
			r, n = utf8.DecodeRuneInString(p.line[p.pos:])
			if r == '.' && !point && p.digitAfterPoint() {
				point = true
			} else if !unicode.IsDigit(r) {
				break
			}
			p.pos += n
		}
		return p.node("mn", p.line[start:p.pos], 0)
	case unicode.Is(unicode.Sm, r) || strings.ContainsRune("-*/(),.[]|!:;&'", r):
		p.pos += n
		return p.node("mo", p.line[start:p.pos], 0)
	}
	p.err = ErrUnsupported
	return 0
}

func (p *mathParser) digitAfterPoint() bool {
	r, _ := utf8.DecodeRuneInString(p.line[p.pos+1:])
	return unicode.IsDigit(r)
}

func asciiMathLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (p *mathParser) group(depth int) int {
	p.space()
	if p.peek() != '{' {
		p.err = ErrUnsupported
		return 0
	}
	p.pos++
	return p.row('}', depth+1)
}

func (p *mathParser) command(depth int) int {
	p.pos++
	start := p.pos
	for asciiMathLetter(p.peek()) {
		p.pos++
	}
	name := p.line[start:p.pos]
	switch name {
	case "frac":
		numerator := p.group(depth)
		if p.err != nil {
			return 0
		}
		denominator := p.group(depth)
		if p.err != nil {
			return 0
		}
		p.nodes[numerator].next = denominator
		return p.node("mfrac", "", numerator)
	case "sqrt":
		p.space()
		var index int
		if p.peek() == '[' {
			p.pos++
			index = p.row(']', depth+1)
			if p.err != nil {
				return 0
			}
		}
		rad := p.group(depth)
		if p.err != nil {
			return 0
		}
		if index == 0 {
			return p.node("msqrt", "", rad)
		}
		p.nodes[rad].next = index
		return p.node("mroot", "", rad)
	default:
		if letter, ok := mathGreek[name]; ok {
			return p.node("mi", letter, 0)
		}
		p.err = ErrUnsupported
		return 0
	}
}

var mathGreek = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ϵ", "zeta": "ζ",
	"eta": "η", "theta": "θ", "iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ",
	"nu": "ν", "xi": "ξ", "omicron": "ο", "pi": "π", "rho": "ρ", "sigma": "σ",
	"tau": "τ", "upsilon": "υ", "phi": "ϕ", "chi": "χ", "psi": "ψ", "omega": "ω",
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ", "Pi": "Π",
	"Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	"varepsilon": "ε", "vartheta": "ϑ", "varkappa": "ϰ", "varpi": "ϖ", "varrho": "ϱ",
	"varsigma": "ς", "varphi": "φ",
}

type mathOutput struct {
	markup *strings.Builder
	size   int
}

func (o *mathOutput) write(parts ...string) {
	for _, part := range parts {
		o.size += len(part)
		if o.size > MaxOutput {
			return
		}
		if o.markup != nil {
			o.markup.WriteString(part)
		}
	}
}

func (p *mathParser) render(out *mathOutput, root, ordinal int, description string) {
	out.write(`<math xmlns="http://www.w3.org/1998/Math/MathML" display="block" data-element="`, strconv.Itoa(ordinal), `" aria-label="`, html.EscapeString(description), `">`)
	p.renderNodes(out, root)
	out.write(`</math>`)
}

func (p *mathParser) renderNodes(out *mathOutput, index int) {
	for index != 0 && out.size <= MaxOutput {
		n := p.nodes[index]
		out.write("<", n.tag, ">", html.EscapeString(n.text))
		p.renderNodes(out, n.child)
		out.write("</", n.tag, ">")
		index = n.next
	}
}
