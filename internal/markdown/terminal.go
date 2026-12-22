package markdown

import (
	"bufio"
	"bytes"
	"html"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
	"github.com/astrojerms/doct/internal/technical"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// TerminalDocument pairs mapped, passive markup with bounded preview inputs.
// data-artifact-start indexes these maps by the construct's first source byte.
// The ranges are for navigation only; only data-start spans map visible text.
type TerminalDocument struct {
	HTML     string
	Diagrams map[int]TerminalDiagram
	Images   map[int]TerminalImage
}

type TerminalDiagram struct {
	Start, End int
	Diagram    *diagram.Diagram // nil for unsupported or oversized source
}

type TerminalImage struct {
	Start, End int
	Local      bool // valid local reference, not necessarily granted
	HasAlt     bool
	Limited    bool
	Image      asset.Image // zero unless the exact snapshot was admitted here
}

type terminalProjection struct {
	TerminalDocument
	preview
	ends         sourceEnds
	limitCaption bool
	transform    func(start, end int) bool
}

// Terminal renders the same source runs as Render, with syntax spans and
// language labels. Supply only the current document's admitted snapshots.
// Neither image data nor generated drawings are serialized into the fragment.
func Terminal(source []byte, images asset.Set) TerminalDocument {
	return terminal(source, images, nil)
}

// TerminalComparison annotates requested whole transformations (escapes,
// entities and replacements) for inert comparison rows only. These are not
// data-start spans: their rendered text differs from the source bytes.
func TerminalComparison(source []byte, transform func(start, end int) bool) TerminalDocument {
	return terminal(source, nil, transform)
}

func terminal(source []byte, images asset.Set, transform func(start, end int) bool) TerminalDocument {
	t := terminalProjection{preview: preview{images: images}, ends: make(sourceEnds), transform: transform}
	pc := parser.NewContext()
	pc.Set(endsKey, t.ends)
	var out strings.Builder
	w := &documentWriter{Writer: bufio.NewWriter(&out), terminal: &t}
	_ = review.markdown(source).Convert(source, w, parser.WithContext(pc))
	t.HTML = out.String()
	return t.TerminalDocument
}

// fenceLanguage already bounds the first word. Keep common spellings such
// as C++, C# and .NET, never attributes, entities or control characters.
func languageLabel(word string) bool {
	for _, r := range word {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+.#_-", r)) {
			return false
		}
	}
	return word != ""
}

// An ordinary code caption needs a position even when the block isn't an
// artifact or the inventory is full. Never put that position on a text span.
func (w *documentWriter) codeOrigin(start int) {
	w.WriteString(` data-code-start="`)
	w.Write(strconv.AppendInt(w.AvailableBuffer(), int64(start), 10))
	w.WriteByte('"')
}

func (w *documentWriter) terminalCode(source []byte, lines *text.Segments, fence *ast.FencedCodeBlock, language string) {
	w.WriteString(`<pre`)
	var tokens []syntaxToken
	label := language
	if format := technical.Format(language); format != "" {
		_, reason := w.terminal.technicalPreview(source, lines, format)
		label = technicalLabel(format)
		if reason == "" {
			label += " · Source (preview supported)"
		} else {
			label += " · Source only: " + reason
		}
	} else if !languageLabel(language) {
		label = ""
	}
	if label != "" {
		w.WriteString(` data-language="`)
		w.WriteString(html.EscapeString(label))
		w.WriteByte('"')
	}
	if strings.EqualFold(language, "mermaid") {
		kind := w.terminalDiagram(source, fence)
		w.WriteString(` data-diagram="`)
		w.WriteString(string(kind))
		w.WriteByte('"')
	} else if fence != nil {
		w.codeOrigin(fence.Pos())
		if language != "" {
			tokens = w.terminal.syntax(language, source, lines)
		}
	} else {
		// Goldmark's first indented segment starts after the indentation.
		// Anchor its caption to the raw line, not the first selectable byte.
		w.codeOrigin(bytes.LastIndexByte(source[:lines.At(0).Start], '\n') + 1)
	}
	w.WriteString(`><code>`)
	w.codeLines(source, lines, tokens)
}

func (w *documentWriter) terminalDiagram(source []byte, fence *ast.FencedCodeBlock) diagram.Kind {
	t := w.terminal
	end := t.ends[fence]
	// A missing close is normally an implicit fence end, but not when
	// boundary tracking overflowed. Never hide source on a guessed range.
	if t.diagrams == maxDiagrams || end == 0 && len(t.ends) > maxEnds {
		// Only the first excess drawing has a generated limit caption.
		if !t.limitCaption {
			w.codeOrigin(fence.Pos())
			t.limitCaption = true
		}
		return "Mermaid"
	}
	body, complete := diagramBody(source, fence.Lines())
	d, _ := t.parseDiagram(body, complete)
	start := fence.Pos()
	if t.Diagrams == nil {
		t.Diagrams = make(map[int]TerminalDiagram)
	}
	t.Diagrams[start] = TerminalDiagram{Start: start, End: fenceEnd(source, fence, end), Diagram: d}
	w.artifactStart(start)
	if d != nil {
		return d.Kind
	}
	if kind := diagram.KindOf(body); kind != "" {
		return kind
	}
	return "Mermaid"
}

func (w *documentWriter) terminalImage(source []byte, node *ast.Image) {
	t := w.terminal
	if t.references == maxImageCaptions || t.ends[node] == 0 {
		return
	}
	img := TerminalImage{Start: node.Pos(), End: t.ends[node], Local: localImage(node.Destination), HasAlt: imageAlt(nil, source, node)}
	if img.Local {
		img.Image, img.Limited = t.imageSource(node.Destination)
	} else {
		t.references++ // nonlocal images also spend the caption budget
	}
	if t.Images == nil {
		t.Images = make(map[int]TerminalImage)
	}
	t.Images[img.Start] = img
	w.artifactStart(img.Start)
}
