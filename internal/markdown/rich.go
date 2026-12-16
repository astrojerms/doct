package markdown

import (
	"strings"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Bound both the number of layout attempts (including rejected diagrams)
// and the extra output. These limits never apply to mapped source text.
const (
	maxDiagrams      = 64
	maxSVGBytes      = 4 << 20
	maxColoredTokens = 32768
)

type preview struct {
	images                                     asset.Set
	references, placements, imageBytes, pixels int
	diagrams, svgBytes, coloredTokens          int
}

// Rich renders the same mapped source as Render with offline visuals. Images
// must be a snapshot of validated grants for this document only.
func Rich(source []byte, images asset.Set) string {
	return review.render(source, &preview{images: images})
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

func table(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
	rich := w.(*documentWriter).preview != nil
	if entering {
		if rich {
			w.WriteString(`<div class="table-view" tabindex="0" role="region" aria-label="Table">`)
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
	var body strings.Builder
	for i := range lines.Len() {
		s := lines.At(i)
		if s.Len() > diagram.MaxSource-body.Len() {
			return body.String(), false
		}
		for range s.Padding {
			body.WriteByte(' ')
		}
		body.Write(source[s.Start:s.Stop])
	}
	return body.String(), true
}

func (w *documentWriter) mermaid(source []byte, lines *text.Segments) {
	p := w.preview
	if p != nil && p.diagrams == maxDiagrams {
		w.pre(source, lines, nil, "")
		return
	}
	body, complete := diagramBody(source, lines)
	if p == nil {
		kind := diagram.KindOf(body)
		if kind == "" {
			kind = "Mermaid"
		}
		w.pre(source, lines, nil, string(kind))
		return
	}

	p.diagrams++
	if complete && p.svgBytes < maxSVGBytes {
		if d, err := diagram.Parse(body); err == nil {
			svg := diagram.SVG(d)
			if svg != "" && len(svg) <= maxSVGBytes-p.svgBytes {
				p.svgBytes += len(svg)
				w.WriteString(`<figure class="document-diagram"><figcaption>`)
				w.WriteString(string(d.Kind))
				w.WriteString(`</figcaption><div class="diagram-view" tabindex="0" role="region" aria-label="`)
				w.WriteString(string(d.Kind))
				w.WriteString(`">`)
				w.WriteString(svg)
				w.WriteString(`</div><details><summary>Mermaid source</summary>`)
				w.pre(source, lines, nil, "")
				w.WriteString("</details></figure>\n")
				return
			}
		}
	}
	w.WriteString(`<figure class="document-diagram unavailable"><figcaption>Mermaid · Preview unavailable</figcaption>`)
	w.pre(source, lines, nil, "")
	w.WriteString("</figure>\n")
}
