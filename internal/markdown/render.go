// Package markdown renders untrusted Markdown for the review page.
package markdown

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var review = goldmark.New(
	goldmark.WithExtensions(extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute))),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(sourceRenderer{}, 100))),
)

var reviewWithoutTables = goldmark.New(goldmark.WithRenderer(review.Renderer()))

// Render returns inert HTML. Each span[data-start] contains a single text
// node equal to the original UTF-8 bytes starting at that offset. Syntax and
// transformed text are gaps in this mapping, never inferred from nearby text.
func Render(source []byte) string {
	// Goldmark pads every short table row to the delimiter's column count
	// during parsing. Bound that multiplier before it allocates any cells.
	// For extreme lines keep the pipes as ordinary mapped Markdown text.
	md := review
	const maxPipesPerLine = 32
	for line := range bytes.Lines(source) {
		if len(line) > maxPipesPerLine && bytes.Count(line, []byte{'|'}) > maxPipesPerLine {
			md = reviewWithoutTables
			break
		}
	}
	var out strings.Builder
	// The in-memory writer and node renderers cannot return an error.
	_ = md.Convert(source, &out)
	return out.String()
}

type sourceRenderer struct{}

func (sourceRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	// Keep Goldmark's structural markup, but never emit author-provided HTML,
	// destinations, titles or fence attributes. Images retain their alt children.
	reg.Register(ast.KindHTMLBlock, nil)
	reg.Register(ast.KindRawHTML, nil)
	reg.Register(ast.KindImage, nil)
	reg.Register(ast.KindLink, container("<a>", "</a>"))
	reg.Register(ast.KindAutoLink, autoLink)
	reg.Register(ast.KindCodeSpan, container("<code>", "</code>"))
	reg.Register(ast.KindCodeBlock, codeBlock)
	reg.Register(ast.KindFencedCodeBlock, codeBlock)
	reg.Register(ast.KindText, inlineText)
}

func container(open, close string) renderer.NodeRendererFunc {
	return func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			w.WriteString(open)
		} else {
			w.WriteString(close)
		}
		return ast.WalkContinue, nil
	}
}

func autoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		n := node.(*ast.AutoLink)
		w.WriteString("<a>")
		// CommonMark autolinks begin with '<', which isn't part of the label.
		writeRuns(w, n.Pos()+1, n.Label(source), true)
		w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func inlineText(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		n := node.(*ast.Text)
		if n.Parent().Kind() == ast.KindCodeSpan {
			codeLine(w, source, n.Segment, ' ')
		} else {
			s := n.Segment
			padding(w, s.Padding)
			writeRuns(w, s.Start, source[s.Start:s.Stop], n.IsRaw())
			if n.HardLineBreak() {
				w.WriteString("<br>\n")
			} else if n.SoftLineBreak() {
				w.WriteByte('\n')
			}
		}
	}
	return ast.WalkContinue, nil
}

func codeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		w.WriteString("<pre><code>")
		lines := node.Lines()
		for i := range lines.Len() {
			codeLine(w, source, lines.At(i), '\n')
		}
		w.WriteString("</code></pre>\n")
	}
	return ast.WalkContinue, nil
}

// Keep tab padding, normalized line endings and a synthetic newline at EOF
// outside spans. Inline code turns line endings into spaces instead.
func codeLine(w util.BufWriter, source []byte, s text.Segment, separator byte) {
	padding(w, s.Padding)
	line := source[s.Start:s.Stop]
	newline := len(line) > 0 && line[len(line)-1] == '\n'
	if newline {
		line = line[:len(line)-1]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
	}
	writeRuns(w, s.Start, line, true)
	if newline || s.ForceNewline && !s.IsEmpty() {
		w.WriteByte(separator)
	}
}

func padding(w util.BufWriter, count int) {
	for range count {
		w.WriteByte(' ')
	}
}

var reference = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[a-zA-Z][a-zA-Z0-9]*);`)

// Split at CommonMark escapes and references, and characters the HTML parser
// replaces. Goldmark handles decoding and escaping; raw means literal code or
// autolink text, not permission to emit HTML.
func writeRuns(w util.BufWriter, start int, b []byte, raw bool) {
	from := 0
	for i := 0; i < len(b); {
		n := 0
		switch {
		case b[i] == 0 || b[i] == '\r':
			n = 1
		case !raw && util.IsEscapedPunctuation(b, i):
			n = 2
		case !raw && b[i] == '&':
			n = len(reference.Find(b[i:]))
		}
		if n == 0 {
			i++
			continue
		}
		span(w, start+from, b[from:i])
		html.DefaultWriter.Write(w, b[i:i+n])
		i += n
		from = i
	}
	span(w, start+from, b[from:])
}

func span(w util.BufWriter, start int, b []byte) {
	if len(b) == 0 {
		return
	}
	w.WriteString(`<span data-start="`)
	w.WriteString(strconv.Itoa(start))
	w.WriteString(`">`)
	html.DefaultWriter.RawWrite(w, b)
	w.WriteString("</span>")
}
