package markdown

import (
	"errors"
	"html"
	"strings"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
	"github.com/astrojerms/doct/internal/technical"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Bound both the number of layout attempts (including rejected diagrams)
// and the extra output. These limits never apply to mapped source text.
const (
	maxDiagrams       = 64
	maxSVGBytes       = 4 << 20
	maxColoredTokens  = 32768
	maxTechnicalBytes = 1 << 20

	// MaxTechnicalPreviews bounds attempts, including rejected fences.
	MaxTechnicalPreviews = 32
)

type preview struct {
	images                                     asset.Set
	references, placements, imageBytes, pixels int
	diagrams, svgBytes, coloredTokens          int
	technicalAttempts, technicalBytes          int
	runs                                       func(RichRun)
	output                                     *strings.Builder
	figure                                     int
}

// Rich renders the same mapped source as Render with offline visuals. Images
// must be a snapshot of validated grants for this document only.
func Rich(source []byte, images asset.Set) string {
	return review.render(source, &preview{images: images})
}

// RichRun identifies one piece of document text in a rich preview. Start
// and End index source bytes; At and Stop index the corresponding HTML.
// A transformed run (an escape, entity or replacement character) is only
// meaningful as a whole and never a selectable source span.
type RichRun struct {
	Start, End  int
	At, Stop    int
	Figure      int // enclosing preview figure's HTML start, or -1
	Transformed bool
}

// RichWithRuns emits the same HTML as Rich and visits its text runs in
// source order. Generated labels and artwork aren't document text.
func RichWithRuns(source []byte, images asset.Set, visit func(RichRun)) string {
	return review.render(source, &preview{images: images, runs: visit, figure: -1})
}

func (w *documentWriter) offset() int {
	if w.preview == nil || w.preview.runs == nil {
		return -1
	}
	return w.preview.output.Len() + w.Buffered()
}

func (p *preview) syntax(language string, source []byte, lines *text.Segments) []syntaxToken {
	if p.coloredTokens == maxColoredTokens {
		return nil
	}
	tokens := highlight(language, source, lines)
	if len(tokens) > maxColoredTokens-p.coloredTokens {
		return nil // never color only a prefix of an example
	}
	p.coloredTokens += len(tokens)
	return tokens
}

func table(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	out := w.(*documentWriter)
	rich := out.preview != nil
	if entering {
		if rich {
			w.WriteString(`<div class="table-view" tabindex="0" role="region" aria-label="Table"`)
			out.hook(node.FirstChild().Pos())
			w.WriteByte('>')
		}
		w.WriteString("<table>\n")
	} else {
		w.WriteString("</table>\n")
		if rich {
			w.WriteString("</div>\n")
		}
	}
	return ast.WalkContinue, nil
}

// Follow Goldmark's line segments, not the raw bytes between the fences:
// list indentation and blockquote markers are not diagram statements.
func diagramBody(source []byte, lines *text.Segments) (string, bool) {
	return logicalFenceBody(source, lines, diagram.MaxSource)
}

func logicalFenceBody(source []byte, lines *text.Segments, limit int) (string, bool) {
	var body strings.Builder
	for i := range lines.Len() {
		s := lines.At(i)
		if s.Len() > limit-body.Len() {
			return body.String(), false
		}
		for range s.Padding {
			body.WriteByte(' ')
		}
		body.Write(source[s.Start:s.Stop])
	}
	return body.String(), true
}

const technicalLimit = "Preview limit reached"

func technicalLabel(format string) string {
	switch format {
	case technical.D2:
		return "D2 diagram"
	case technical.Math:
		return "Math"
	case technical.ChartCSV:
		return "CSV chart"
	case technical.ChartJSON:
		return "JSON chart"
	case technical.OpenAPI:
		return "OpenAPI"
	}
	return ""
}

// technicalPreview is the admission path for every projection. Its element
// indices are render-local; their spans address the original Markdown.
func (p *preview) technicalPreview(source []byte, lines *text.Segments, format string) (technical.Preview, string) {
	if p.technicalAttempts == MaxTechnicalPreviews || p.technicalBytes == maxTechnicalBytes {
		return technical.Preview{}, technicalLimit
	}
	p.technicalAttempts++
	body, complete := logicalFenceBody(source, lines, technical.MaxSource)
	if !complete {
		return technical.Preview{}, technicalLimit
	}
	model, err := technical.Parse(format, body)
	if errors.Is(err, technical.ErrLimit) || len(model.Markup) > maxTechnicalBytes-p.technicalBytes {
		return technical.Preview{}, technicalLimit
	}
	if err != nil || !mapElements(lines, model.Elements, true) {
		return technical.Preview{}, "Unsupported or malformed content"
	}
	p.technicalBytes += len(model.Markup)
	return model, ""
}

func (w *documentWriter) richTechnical(source []byte, fence *ast.FencedCodeBlock, format string) {
	lines := fence.Lines()
	model, reason := w.preview.technicalPreview(source, lines, format)
	label := html.EscapeString(technicalLabel(format))
	if reason != "" {
		w.WriteString(`<figure class="document-diagram document-technical unavailable"`)
		w.hook(fence.Pos())
		w.WriteString(`><figcaption>`)
		w.WriteString(label)
		w.WriteString(` · Source only: `)
		w.WriteString(html.EscapeString(reason))
		w.WriteString(`</figcaption>`)
		w.pre(source, lines, nil, "", nil)
	} else {
		w.preview.figure = w.offset()
		w.WriteString(`<figure class="document-diagram document-technical"`)
		w.hook(fence.Pos())
		w.WriteString(`><figcaption>`)
		w.WriteString(label)
		if format == technical.D2 {
			w.WriteString(`</figcaption><div class="diagram-view" tabindex="0" role="region" aria-label="`)
		} else {
			w.WriteString(`</figcaption><div class="technical-view" tabindex="0" role="region" aria-label="`)
		}
		w.WriteString(label)
		w.WriteString(`">`)
		// The parser emits passive markup and escapes all authored strings.
		w.WriteString(model.Markup)
		w.WriteString(`</div><details><summary>Show source</summary>`)
		w.pre(source, lines, nil, "", nil)
		w.WriteString(`</details>`)
		w.preview.figure = -1
	}
	w.WriteString("</figure>\n")
}

// Count rejected attempts too. Terminal layout needs the whole model, not
// a second, browser-specific rendering of it.
func (p *preview) parseDiagram(body string, complete bool) (*diagram.Diagram, bool) {
	if p.diagrams == maxDiagrams {
		return nil, true
	}
	p.diagrams++
	if !complete {
		return nil, false
	}
	d, _ := diagram.Parse(body)
	return d, false
}

// Both discovery and browser rendering must admit the same whole drawings.
func (p *preview) drawing(body string, complete bool) (*diagram.Diagram, string, bool) {
	d, overflow := p.parseDiagram(body, complete)
	if d == nil {
		return nil, "", overflow
	}
	if p.svgBytes == maxSVGBytes {
		return d, "", false
	}
	svg := diagram.SVG(d)
	if svg == "" || len(svg) > maxSVGBytes-p.svgBytes {
		return d, "", false
	}
	p.svgBytes += len(svg)
	return d, svg, false
}

func (w *documentWriter) mermaid(source []byte, fence *ast.FencedCodeBlock) {
	lines := fence.Lines()
	p := w.preview
	if p != nil && p.diagrams == maxDiagrams {
		w.pre(source, lines, nil, "", fence)
		return
	}
	body, complete := diagramBody(source, lines)
	if p == nil {
		kind := diagram.KindOf(body)
		if kind == "" {
			kind = "Mermaid"
		}
		w.pre(source, lines, nil, string(kind), nil)
		return
	}

	d, svg, _ := p.drawing(body, complete)
	p.figure = w.offset()
	if svg == "" {
		w.WriteString(`<figure class="document-diagram unavailable"`)
		w.hook(fence.Pos())
		w.WriteString(`><figcaption>Mermaid · Preview unavailable</figcaption>`)
		w.pre(source, lines, nil, "", nil)
	} else {
		w.WriteString(`<figure class="document-diagram"`)
		w.hook(fence.Pos())
		w.WriteString(`><figcaption>`)
		w.WriteString(string(d.Kind))
		w.WriteString(`</figcaption><div class="diagram-view" tabindex="0" role="region" aria-label="`)
		w.WriteString(string(d.Kind))
		w.WriteString(`">`)
		w.WriteString(svg)
		w.WriteString(`</div><details><summary>Mermaid source</summary>`)
		w.pre(source, lines, nil, "", nil)
		w.WriteString("</details>")
	}
	w.WriteString("</figure>\n")
	p.figure = -1
}
