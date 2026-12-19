package markdown

import (
	"bytes"
	"iter"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Fence is a top-level code block. Info borrows the source without the
// markers, spaces and tabs. End excludes the last LF or CRLF, or is -1
// when the parser's bounds table filled before closing could be established.
type Fence struct {
	Start, End int
	Info       []byte
	Closed     bool
}

func parseWithBounds(source []byte, p parser.Parser) (ast.Node, sourceEnds) {
	pc := parser.NewContext()
	ends := make(sourceEnds)
	pc.Set(endsKey, ends)
	doc := p.Parse(text.NewReader(source), parser.WithContext(pc))
	return doc, ends
}

// TopLevelFences uses the same parse and closing evidence as code artifacts.
// It doesn't interpret the language, render a preview or resolve any assets.
func TopLevelFences(source []byte) iter.Seq[Fence] {
	return func(yield func(Fence) bool) {
		doc, ends := parseWithBounds(source, review.markdown(source).Parser())
		topLevelFences(source, doc, ends)(yield)
	}
}

func topLevelFences(source []byte, doc ast.Node, ends sourceEnds) iter.Seq[Fence] {
	return func(yield func(Fence) bool) {
		for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
			n, ok := node.(*ast.FencedCodeBlock)
			if !ok {
				continue
			}
			start := n.Pos()
			// The parsed language can omit whitespace other than space and tab.
			// Use the original opening line for literal info-string matches.
			line, rest, newline := bytes.Cut(source[start:], []byte{'\n'})
			if newline {
				line = bytes.TrimSuffix(line, []byte{'\r'})
			}
			info := bytes.Trim(bytes.TrimLeft(line, string(line[0])), " \t")
			end, closed := ends[n]
			if !closed {
				end = len(source) // Top-level unclosed fences run through EOF.
				if len(ends) > maxEnds && len(rest) != 0 {
					// A final body line reaching EOF proves implicit closure,
					// even if later inline parsing exhausted the table.
					lines := n.Lines()
					if lines.Len() == 0 || lines.At(lines.Len()-1).Stop != end {
						end = -1
					}
				}
			}
			if end > 0 && source[end-1] == '\n' {
				end--
				if end > 0 && source[end-1] == '\r' {
					end--
				}
			}
			if !yield(Fence{Start: start, End: end, Info: info, Closed: closed}) {
				return
			}
		}
	}
}

const (
	QuestionInfo          = "doct-question"
	MaxQuestionSource     = 16 << 20
	MaxQuestionCandidates = 64
	MaxQuestionBytes      = 8192
)

// QuestionCandidates bounds the complete set, not just eligible questions.
// The rendered article and the source scan must include even malformed,
// future and unclosed fences that could claim another question's ID.
func QuestionCandidates(fences iter.Seq[Fence]) ([]Fence, bool) {
	var candidates []Fence
	total := 0
	for f := range fences {
		word := f.Info
		if i := bytes.IndexAny(word, " \t"); i >= 0 {
			word = word[:i]
		}
		// EqualFold alone would also match non-ASCII equivalents.
		if len(word) != len(QuestionInfo) || !bytes.EqualFold(word, []byte(QuestionInfo)) {
			continue
		}
		size := f.End - f.Start
		total += size
		if f.End < 0 || len(candidates) == MaxQuestionCandidates || size > MaxQuestionBytes || total > 128<<10 {
			return nil, false
		}
		candidates = append(candidates, f)
	}
	return candidates, true
}
