// Package markdown renders untrusted Markdown for the review page.
package markdown

import (
	"bufio"
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/technical"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type pipeline struct {
	withTables, withoutTables goldmark.Markdown
}

func newPipeline(nodes renderer.NodeRenderer) pipeline {
	md := goldmark.New(
		goldmark.WithExtensions(extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute))),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(nodes, 100))),
	)
	plain := goldmark.New(goldmark.WithRenderer(md.Renderer()))
	if _, ok := nodes.(sourceRenderer); ok {
		md.Parser().AddOptions(sourceBounds{})
		plain.Parser().AddOptions(sourceBounds{})
	}
	return pipeline{md, plain}
}

var review = newPipeline(sourceRenderer{})
var discussion = newPipeline(commentRenderer{})

// Render returns inert HTML. Each span[data-start] contains a single text
// node equal to the original UTF-8 bytes starting at that offset. Syntax and
// transformed text are gaps in this mapping, never inferred from nearby text.
func Render(source []byte) string {
	return review.render(source, nil)
}

// Comment returns passive discussion HTML. Unlike document text, supplied
// HTML stays visible and no part of the message is a selection endpoint.
func Comment(source []byte) string {
	return discussion.render(source, nil)
}

// Goldmark passes a util.BufWriter through to each node renderer. Keep the
// grants and running budgets on that writer, never on the shared parser.
type documentWriter struct {
	*bufio.Writer
	preview  *preview
	terminal *terminalProjection
	image    ast.Node // an image nested in a description contributes only text
	hooks    int

	candidates []Fence
	nextFence  int
}

func (p pipeline) markdown(source []byte) goldmark.Markdown {
	// Goldmark pads every short table row to the delimiter's column count
	// during parsing. Bound that multiplier before it allocates any cells.
	// For extreme lines keep the pipes as ordinary mapped Markdown text.
	md := p.withTables
	const maxPipesPerLine = 32
	for line := range bytes.Lines(source) {
		if len(line) > maxPipesPerLine && bytes.Count(line, []byte{'|'}) > maxPipesPerLine {
			md = p.withoutTables
			break
		}
	}
	return md
}

func (p pipeline) render(source []byte, rich *preview) string {
	var out strings.Builder
	if rich != nil && rich.runs != nil {
		rich.output = &out
	}
	// The in-memory writer and node renderers cannot return an error.
	w := &documentWriter{Writer: bufio.NewWriter(&out), preview: rich}
	md := p.markdown(source)
	if rich == nil || len(source) > MaxQuestionSource {
		_ = md.Convert(source, w)
	} else {
		doc, ends := parseWithBounds(source, md.Parser())
		w.candidates, _ = QuestionCandidates(topLevelFences(source, doc, ends))
		_ = md.Renderer().Render(w, source, doc)
	}
	return out.String()
}

type commentRenderer struct{}

func (commentRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	// Keep link labels and alt text, not destinations or user-supplied
	// attributes (including the language on a fenced code block).
	reg.Register(ast.KindImage, nil)
	reg.Register(ast.KindLink, nil)
	reg.Register(ast.KindAutoLink, commentLiteral)
	reg.Register(ast.KindRawHTML, commentLiteral)
	reg.Register(ast.KindHTMLBlock, commentLiteral)
	reg.Register(ast.KindFencedCodeBlock, commentLiteral)
}

func commentLiteral(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	// RawWrite escapes HTML without interpreting Markdown backslashes or
	// character references. Multiline HTML may have a separate closing line.
	writeLines := func(lines *text.Segments) {
		for i := range lines.Len() {
			line := lines.At(i)
			html.DefaultWriter.RawWrite(w, line.Value(source))
		}
	}
	switch n := node.(type) {
	case *ast.AutoLink:
		html.DefaultWriter.RawWrite(w, n.Label(source))
	case *ast.RawHTML:
		writeLines(n.Segments)
	case *ast.HTMLBlock:
		w.WriteString("<pre>")
		writeLines(n.Lines())
		if n.HasClosure() {
			html.DefaultWriter.RawWrite(w, n.ClosureLine.Value(source))
		}
		w.WriteString("</pre>\n")
	case *ast.FencedCodeBlock:
		w.WriteString("<pre><code>")
		writeLines(n.Lines())
		w.WriteString("</code></pre>\n")
	}
	return ast.WalkContinue, nil
}

type sourceRenderer struct{}

func (sourceRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	// Keep Goldmark's structural markup, but never emit author-provided HTML,
	// destinations, titles or fence attributes. Images retain their alt children.
	reg.Register(ast.KindHTMLBlock, nil)
	reg.Register(ast.KindRawHTML, nil)
	reg.Register(ast.KindImage, renderImage)
	reg.Register(extast.KindTable, table)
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
			codeLine(w, source, n.Segment, ' ', nil)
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

func fenceLanguage(source []byte, fence *ast.FencedCodeBlock) string {
	if fence != nil {
		word, _, _ := bytes.Cut(fence.Language(source), []byte{'\t'})
		if len(word) <= 32 {
			return string(word)
		}
	}
	return ""
}

func codeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	fence, _ := node.(*ast.FencedCodeBlock)
	language := fenceLanguage(source, fence)
	out := w.(*documentWriter)
	lines := node.Lines()
	if out.terminal != nil {
		out.terminalCode(source, lines, fence, language)
	} else if strings.EqualFold(language, "mermaid") {
		out.mermaid(source, fence)
	} else if out.preview != nil && language != "" {
		if format := technical.Format(language); format != "" {
			out.richTechnical(source, fence, format)
		} else {
			out.pre(source, lines, out.preview.syntax(language, source, lines), "", fence)
		}
	} else {
		out.pre(source, lines, nil, "", fence)
	}
	return ast.WalkContinue, nil
}

func (w *documentWriter) hook(start int) {
	if w.hooks < MaxArtifacts {
		w.hooks++
		w.artifactStart(start)
	}
}

func (w *documentWriter) artifactStart(start int) {
	w.WriteString(` data-artifact-start="`)
	w.WriteString(strconv.Itoa(start))
	w.WriteByte('"')
}

// Independent of the artifact limit. Repeat the count so that a missing
// block cannot turn a partial set into a complete one.
func (w *documentWriter) questionBounds(start int) {
	if w.nextFence == len(w.candidates) || w.candidates[w.nextFence].Start != start {
		return
	}
	f := w.candidates[w.nextFence]
	w.nextFence++
	w.WriteString(` data-question-start="`)
	w.WriteString(strconv.Itoa(f.Start))
	w.WriteString(`" data-question-end="`)
	w.WriteString(strconv.Itoa(f.End))
	w.WriteString(`" data-question-closed="`)
	w.WriteString(strconv.FormatBool(f.Closed))
	w.WriteString(`" data-question-count="`)
	w.WriteString(strconv.Itoa(len(w.candidates)))
	w.WriteByte('"')
}

func (w *documentWriter) pre(source []byte, lines *text.Segments, tokens []syntaxToken, kind string, fence *ast.FencedCodeBlock) {
	switch {
	case w.preview != nil:
		w.WriteString(`<pre tabindex="0"`)
		if fence != nil {
			w.hook(fence.Pos())
			w.questionBounds(fence.Pos())
		}
		w.WriteString(`><code>`)
	case kind != "":
		w.WriteString(`<pre data-diagram="`)
		w.WriteString(kind)
		w.WriteString(`"><code>`)
	default:
		w.WriteString("<pre><code>")
	}
	w.codeLines(source, lines, tokens)
}

func (w *documentWriter) codeLines(source []byte, lines *text.Segments, tokens []syntaxToken) {
	for i := range lines.Len() {
		tokens = codeLine(w, source, lines.At(i), '\n', tokens)
	}
	w.WriteString("</code></pre>\n")
}

// Keep tab padding, normalized line endings and a synthetic newline at EOF
// outside spans. Inline code turns line endings into spaces instead.
func codeLine(w util.BufWriter, source []byte, s text.Segment, separator byte, tokens []syntaxToken) []syntaxToken {
	padding(w, s.Padding)
	line, newline := codeText(source, s)
	start, end := s.Start, s.Start+len(line)
	for len(tokens) > 0 && tokens[0].start < end {
		token := tokens[0]
		writeRuns(w, start, source[start:token.start], true)
		w.WriteString(`<span class="`)
		w.WriteString(token.class)
		w.WriteString(`">`)
		writeRuns(w, token.start, source[token.start:token.end], true)
		w.WriteString("</span>")
		start, tokens = token.end, tokens[1:]
	}
	writeRuns(w, start, source[start:end], true)
	if newline {
		w.WriteByte(separator)
	}
	return tokens
}

func codeText(source []byte, s text.Segment) ([]byte, bool) {
	line := source[s.Start:s.Stop]
	newline := len(line) > 0 && line[len(line)-1] == '\n'
	if newline {
		line = line[:len(line)-1]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
	}
	return line, newline || s.ForceNewline && !s.IsEmpty()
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
func writeRuns(writer util.BufWriter, start int, b []byte, raw bool) {
	w := writer.(*documentWriter)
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
		at := w.offset()
		annotate := w.terminal != nil && w.terminal.transform != nil && w.terminal.transform(start+i, start+i+n)
		if annotate {
			w.WriteString(`<span data-transform="`)
			w.Write(strconv.AppendInt(w.AvailableBuffer(), int64(start+i), 10))
			w.WriteString(`" data-end="`)
			w.Write(strconv.AppendInt(w.AvailableBuffer(), int64(start+i+n), 10))
			w.WriteString(`">`)
		}
		html.DefaultWriter.Write(w, b[i:i+n])
		if annotate {
			w.WriteString("</span>")
		}
		if at >= 0 {
			w.preview.runs(RichRun{start + i, start + i + n, at, w.offset(), w.preview.figure, true})
		}
		i += n
		from = i
	}
	span(w, start+from, b[from:])
}

func span(w *documentWriter, start int, b []byte) {
	if len(b) == 0 {
		return
	}
	at := w.offset()
	w.WriteString(`<span data-start="`)
	w.WriteString(strconv.Itoa(start))
	w.WriteString(`">`)
	html.DefaultWriter.RawWrite(w, b)
	w.WriteString("</span>")
	if at >= 0 {
		w.preview.runs(RichRun{start, start + len(b), at, w.offset(), w.preview.figure, false})
	}
}
