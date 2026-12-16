package markdown

import (
	"bytes"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/yuin/goldmark/text"
)

const (
	maxHighlightBytes  = 64 << 10
	maxHighlightTokens = 2048
)

// Only colored runs are returned. Each is a half-open interval of original
// source bytes within one code line. The renderer maps the gaps as usual.
type syntaxToken struct {
	start, end int
	class      string
}

func highlight(language string, source []byte, lines *text.Segments) []syntaxToken {
	if lines.Len() == 0 || lines.At(lines.Len()-1).Stop-lines.At(0).Start > maxHighlightBytes {
		return nil
	}
	lexer := syntaxLexer{language: syntaxLanguage(language)}
	if lexer.language == "" {
		return nil
	}
	var tokens []syntaxToken
	for i := range lines.Len() {
		s := lines.At(i)
		line, _ := codeText(source, s)
		if lexer.language == "sh" {
			lexer.command = len(line) - len(bytes.TrimLeft(line, " \t"))
		}
		// Check only proposed cuts, in order. E.g. a numeric prefix of a
		// keycap emoji must not become its own selectable text node.
		g := graphemes.FromBytes(line)
		boundary := func(at int) bool {
			for g.End() < at && g.Next() {
			}
			return g.End() == at
		}
		for start := 0; start < len(line); {
			end, class := lexer.next(line, start)
			if class != "" && boundary(start) && boundary(end) {
				if len(tokens) == maxHighlightTokens {
					return nil // Whole block falls back, never a colored prefix.
				}
				tokens = append(tokens, syntaxToken{s.Start + start, s.Start + end, class})
			}
			start = end
		}
	}
	return tokens
}
