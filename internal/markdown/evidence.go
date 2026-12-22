package markdown

import (
	"bytes"
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
	"github.com/astrojerms/doct/internal/technical"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The selection starts inside its container, but later lines include the
// original Markdown indentation and blockquote prefixes. Only member
// validation sees these logical lines; stored evidence stays untouched.
func logicalQuote(quote string) string {
	first, rest, multi := strings.Cut(quote, "\n")
	if !multi {
		return quote
	}
	var b strings.Builder
	b.Grow(len(quote))
	b.WriteString(first)
	for line := range strings.SplitSeq(rest, "\n") {
		b.WriteByte('\n')
		b.WriteString(strings.TrimLeft(line, " \t>"))
	}
	return b.String()
}

// A definition may be anywhere outside the quote. Let Goldmark recognize
// reference syntax without assigning it a path from today's document.
type quotedReferences struct{ parser.Context }

func (quotedReferences) Reference(label string) (parser.Reference, bool) {
	return parser.NewReference(nil, nil, nil), label != ""
}

// The image was already inside a paragraph. Let Goldmark parse its inlines
// without reinterpreting a continuation as a new list, heading or other block.
var imageEvidence = parser.NewParser(
	parser.WithBlockParsers(util.Prioritized(imageParagraph{parser.NewParagraphParser()}, 1000)),
	parser.WithInlineParsers(parser.DefaultInlineParsers()...),
	sourceBounds{},
)

type imageParagraph struct{ parser.BlockParser }

func (p imageParagraph) Continue(node ast.Node, r text.Reader, pc parser.Context) parser.State {
	// Skip container prefixes in the reader, keeping offsets in the original
	// quote. A line of just '>' can itself be indented description text.
	line, _ := r.PeekLine()
	content := bytes.TrimLeft(line, " \t>")
	if len(content) < len(line) && !util.IsBlank(content) {
		r.Advance(len(line) - len(content))
	}
	return p.BlockParser.Continue(node, r, pc)
}

// QuotedImage requires exactly one outer image covering the quote. Only a
// reference-style image can have a valid but unknown (empty) destination.
func QuotedImage(quote string) (path string, ok bool) {
	if !strings.HasPrefix(quote, "![") {
		return "", false
	}
	source := []byte(quote)
	pc := quotedReferences{parser.NewContext()}
	ends := make(sourceEnds)
	pc.Set(endsKey, ends)
	doc := imageEvidence.Parse(text.NewReader(source), parser.WithContext(pc))
	block := doc.FirstChild()
	if block == nil {
		return "", false
	}
	img, ok := block.FirstChild().(*ast.Image)
	if !ok || img.Pos() != 0 || ends[img] != len(source) {
		return "", false
	}
	if img.Reference != nil {
		return "", true
	}
	return string(img.Destination), localImage(img.Destination)
}

// QuotedMember checks the statement, including multiline ER declarations,
// independently of the surrounding drawing and any later source changes.
func QuotedMember(family, kind, key, quote string) bool {
	return diagram.MatchesStatement(family, kind, key, logicalQuote(quote))
}

// QuotedTechnicalMember checks the member evidence recoverable from the
// original Markdown quote, without needing the complete fence.
func QuotedTechnicalMember(kind, key, quote string) bool {
	return technical.MatchesMember(kind, key, logicalQuote(quote))
}

// QuotedFence recovers the language and, for Mermaid, the complete identity
// without rendering the diagram or relying on the surrounding document.
func QuotedFence(quote string, code bool) (Artifact, bool) {
	if !strings.HasPrefix(quote, "```") && !strings.HasPrefix(quote, "~~~") {
		return Artifact{}, false
	}
	if !code {
		quote = logicalQuote(quote)
	}
	source := []byte(quote)
	pc := parser.NewContext()
	ends := make(sourceEnds)
	pc.Set(endsKey, ends)
	doc := review.withoutTables.Parser().Parse(text.NewReader(source), parser.WithContext(pc))
	fence, ok := doc.FirstChild().(*ast.FencedCodeBlock)
	if !ok || ends[fence] != 0 && ends[fence] != len(source) {
		return Artifact{}, false
	}
	if !strings.EqualFold(fenceLanguage(source, fence), "mermaid") {
		return Artifact{Kind: "code"}, true
	}
	if code {
		return Artifact{}, false
	}
	body, complete := diagramBody(source, fence.Lines())
	if !complete {
		return Artifact{}, false
	}
	d, err := diagram.Parse(body)
	if err != nil {
		return Artifact{}, false
	}
	b := Artifact{Kind: diagramFamily(d.Kind)}
	names := diagram.Names(body)
	switch {
	case len(names) == 0:
		b.Signature, _ = diagram.Identity(d)
	case len(names) == 1 && names[0] != "":
		b.Name = names[0]
	default:
		return Artifact{}, false
	}
	return b, true
}

// QuotedTable checks the header and delimiter as paragraph lines. Re-parsing
// the header as a new top-level block can change its meaning outside a list.
func QuotedTable(quote string) bool {
	header, rest, ok := strings.Cut(quote, "\n")
	if !ok {
		return false
	}
	delimiter, _, _ := strings.Cut(rest, "\n")
	source := []byte(quote[:len(header)+1+len(delimiter)])
	if review.markdown(source) != review.withTables {
		return false
	}
	doc, paragraph := ast.NewDocument(), ast.NewParagraph()
	doc.AppendChild(doc, paragraph)
	paragraph.Lines().Append(text.NewSegment(0, len(header)+1))
	paragraph.Lines().Append(text.NewSegment(len(source)-len(strings.TrimLeft(delimiter, " \t>")), len(source)))
	extension.NewTableParagraphTransformer().Transform(paragraph, text.NewReader(source), parser.NewContext())
	_, ok = doc.FirstChild().(*extast.Table)
	return ok
}
