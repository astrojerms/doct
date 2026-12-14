package insight

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type sectionReferences struct{}

// Only the end of a definition prefix matters for tables and setext headings.
// Don't resolve labels (which searches backwards through the paragraph) or
// shift the remaining lines for each definition, as the renderer does.
func (sectionReferences) Transform(p *ast.Paragraph, r text.Reader, _ parser.Context) {
	lines := p.Lines()
	first := lines.At(0)
	line := first.Value(r.Source())
	if i := util.TrimLeftSpaceLength(line); i == len(line) || line[i] != '[' {
		return
	}
	block := text.NewBlockReader(r.Source(), lines)
	n := definitionPrefix(block)
	lines.SetSliced(n, lines.Len())
	if lines.Len() == 0 {
		// Retry the apparent underline as a new block (e.g. a thematic break).
		p.Parent().RemoveChild(p.Parent(), p)
	}
}

func definitionPrefix(block text.Reader) int {
	end := 0
	block.SkipSpaces()
	for block.Peek() == '[' {
		block.Advance(1)
		block.SkipSpaces()
		if block.Peek() == ']' || !skipReferenceText(block, '[', ']') || block.Peek() != ':' {
			break
		}
		block.Advance(1)
		block.SkipSpaces()
		line, _ := block.PeekLine()
		n := destinationLength(line)
		if n == 0 {
			break
		}
		block.Advance(n)
		// A title on the next line is optional: if it fails, the destination
		// still completes the definition and that line remains heading text.
		line, _ = block.PeekLine()
		complete := util.IsBlank(line)
		if complete {
			i, _ := block.Position()
			end = i + 1
		}
		_, spaces, _ := block.SkipSpaces()
		open := block.Peek()
		if complete && open == '[' {
			continue
		}
		if spaces == 0 || (open != '"' && open != '\'' && open != '(') {
			break
		}
		close := open
		if open == '(' {
			close = ')'
		}
		block.Advance(1)
		if !skipReferenceText(block, open, close) {
			break
		}
		line, _ = block.PeekLine()
		if !util.IsBlank(line) {
			break
		}
		i, _ := block.Position()
		end = i + 1
		block.SkipSpaces()
	}
	return end
}

// Labels and titles can span lines but cannot nest. Unlike FindClosure,
// don't collect segments for their contents: no inline links need them.
func skipReferenceText(block text.Reader, open, close byte) bool {
	for c := block.Peek(); c != text.EOF; c = block.Peek() {
		block.Advance(1)
		switch c {
		case close:
			return true
		case open:
			return false
		case '\\':
			if util.IsPunct(block.Peek()) {
				block.Advance(1)
			}
		}
	}
	return false
}

// Goldmark destinations occupy one line. Angle brackets allow spaces;
// bare destinations can contain parenthesized text and escaped punctuation.
func destinationLength(line []byte) int {
	depth := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '\\' && i+1 < len(line) && util.IsPunct(line[i+1]) {
			i++
		} else if line[0] == '<' {
			if c == '>' {
				return i + 1
			}
		} else if util.IsSpace(c) || c == ')' && depth == 0 {
			return i
		} else if c == '(' {
			depth++
		} else if c == ')' {
			depth--
		}
	}
	if len(line) != 0 && line[0] == '<' {
		return 0
	}
	return len(line)
}
