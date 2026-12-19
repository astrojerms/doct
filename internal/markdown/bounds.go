package markdown

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Goldmark keeps starts, but discards image delimiters and closing fences.
// Record the reader position when its own parsers accept those constructs.
// In particular an image may have no children, use a reference definition,
// contain other links, or have a multiline title containing parentheses.
type sourceBounds struct{}

func (sourceBounds) SetParserOption(c *parser.Config) {
	for i, p := range c.InlineParsers {
		if p.Value == parser.NewLinkParser() {
			c.InlineParsers[i].Value = boundedLinks{parser.NewLinkParser()}
		}
	}
	for i, p := range c.BlockParsers {
		if p.Value == parser.NewFencedCodeBlockParser() {
			c.BlockParsers[i].Value = boundedFences{parser.NewFencedCodeBlockParser()}
		}
	}
}

var endsKey = parser.NewContextKey()

type sourceEnds map[ast.Node]int

// Artifact discovery, question scanning and terminal projection request bounds.
// Block parsing precedes inline parsing; nested images count here too.
const maxEnds = MaxArtifacts + maxImageCaptions

func recordEnd(pc parser.Context, node ast.Node, end int) {
	if ends, ok := pc.Get(endsKey).(sourceEnds); ok && len(ends) <= maxEnds {
		ends[node] = end
	}
}

type boundedLinks struct{ parser.InlineParser }

func (p boundedLinks) Parse(parent ast.Node, r text.Reader, pc parser.Context) ast.Node {
	n := p.InlineParser.Parse(parent, r, pc)
	if _, ok := n.(*ast.Image); ok {
		_, pos := r.Position()
		recordEnd(pc, n, pos.Start)
	}
	return n
}

func (p boundedLinks) CloseBlock(parent ast.Node, r text.Reader, pc parser.Context) {
	p.InlineParser.(parser.CloseBlocker).CloseBlock(parent, r, pc)
}

type boundedFences struct{ parser.BlockParser }

func (p boundedFences) Open(parent ast.Node, r text.Reader, pc parser.Context) (ast.Node, parser.State) {
	n, state := p.BlockParser.Open(parent, r, pc)
	if n != nil {
		// BlockOffset includes synthetic spaces left by a container's tab.
		// Goldmark adds it to the byte offset to set Pos just after Open.
		_, pos := r.Position()
		pc.SetBlockOffset(pc.BlockOffset() - pos.Padding)
	}
	return n, state
}

func (p boundedFences) Continue(n ast.Node, r text.Reader, pc parser.Context) parser.State {
	state := p.BlockParser.Continue(n, r, pc)
	if state == parser.Close {
		_, pos := r.Position()
		recordEnd(pc, n, pos.Stop)
	}
	return state
}

// Exclude only the final line separator; all interior bytes, container
// markers and whitespace are evidence, not reconstructed display text.
func lineEnd(source []byte, start int) int {
	line, _, _ := bytes.Cut(source[start:], []byte{'\n'})
	return start + len(bytes.TrimSuffix(line, []byte{'\r'}))
}

func fenceEnd(source []byte, n *ast.FencedCodeBlock, end int) int {
	if end == 0 { // CommonMark closes at the containing block's end or EOF.
		lines := n.Lines()
		if lines.Len() == 0 {
			return lineEnd(source, n.Pos())
		}
		end = lines.At(lines.Len() - 1).Stop
	}
	return len(bytes.TrimSuffix(bytes.TrimSuffix(source[:end], []byte{'\n'}), []byte{'\r'}))
}

func tableEnd(source []byte, n ast.Node) int {
	last := n.LastChild().Pos()
	if n.FirstChild() == n.LastChild() {
		// A header-only table still includes the delimiter line.
		last += bytes.IndexByte(source[last:], '\n') + 1
	}
	return lineEnd(source, last)
}
