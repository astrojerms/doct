package markdown

import (
	"bytes"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// IsDocument reports whether the review uses the Markdown pipeline.
func IsDocument(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext != ".htm" && ext != ".html"
}

const (
	MaxArtifacts = 1024
	maxHints     = 4096
)

// Artifact describes one construct, before document-wide identity checks.
// Names includes every valid hint, even duplicates on unavailable constructs.
// Overflow means the drawing budget precluded a uniqueness check by structure.
type Artifact struct {
	Kind, Name, Description, Reason string
	Start, End                      int
	Names                           []string
	Signature                       string
	Elements                        []diagram.Element
	Overflow                        bool
	Path, SHA256                    string
}

// Artifacts walks the same tree and spends the same preview budgets as Rich,
// without emitting markup or reading any files. A false result means that the
// inventory is incomplete and cannot establish uniqueness, even in its prefix.
func Artifacts(source []byte, images asset.Set) ([]Artifact, bool) {
	pc := parser.NewContext()
	ends := make(sourceEnds)
	pc.Set(endsKey, ends)
	doc := review.markdown(source).Parser().Parse(text.NewReader(source), parser.WithContext(pc))
	if len(ends) > maxEnds {
		return nil, false
	}
	p := preview{images: images}
	var result []Artifact
	var heading string
	complete, hints := true, 0
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var a Artifact
		var names []string
		var sharedHint bool
		status := ast.WalkContinue
		switch n := node.(type) {
		case *ast.Heading:
			heading = caption(source, n)
			return status, nil
		case *ast.Image:
			// Nested alt children are text, not additional placements.
			status = ast.WalkSkipChildren
			img := p.imageSource(n.Destination)
			if !localImage(n.Destination) {
				return status, nil
			}
			a = Artifact{Kind: "image", Start: n.Pos(), End: ends[n], Path: string(n.Destination), SHA256: img.SHA256()}
			a.Description = "Image " + caption(source, n)
			if p.references > maxImageCaptions {
				a.Reason = "image preview limit"
			}
			if block := leadingImageBlock(n); block != nil {
				names = adjacentNames(source, block, a.Start)
				sharedHint = len(names) > 0 && otherImage(source, block, n)
			}
		case *extast.Table:
			a = Artifact{Kind: "table", Start: n.FirstChild().Pos(), End: tableEnd(source, n)}
			a.Description = "Table " + caption(source, n.FirstChild())
			names = adjacentNames(source, n, a.Start)
		case *ast.FencedCodeBlock:
			a = Artifact{Kind: "code", Start: n.Pos(), End: fenceEnd(source, n, ends[n])}
			lang := fenceLanguage(source, n)
			if strings.EqualFold(lang, "mermaid") {
				names = p.diagramArtifact(source, n.Lines(), &a)
			} else {
				names = adjacentNames(source, n, a.Start)
				a.Description = "Code " + syntaxLanguage(lang)
				if lines := n.Lines(); lines.Len() != 0 {
					line, _ := codeText(source, lines.At(0))
					a.Description += " " + excerpt(line, 128)
				}
			}
		default:
			return status, nil
		}
		hints += len(names)
		if len(result) == MaxArtifacts || hints > maxHints {
			complete = false
			return ast.WalkStop, nil
		}
		if len(names) == 1 && names[0] != "" && !sharedHint {
			a.Name = names[0]
		} else if len(names) != 0 {
			a.Reason = "ambiguous or invalid artifact name"
		}
		a.Names = slices.DeleteFunc(names, func(name string) bool { return name == "" })
		a.Description = strings.TrimSpace(a.Description)
		if heading != "" {
			a.Description += " · " + heading
		}
		a.Description = excerpt([]byte(a.Description), 240)
		result = append(result, a)
		return status, nil
	})
	return result, complete
}

func diagramFamily(kind diagram.Kind) string {
	switch kind {
	case diagram.Flowchart:
		return "flowchart"
	case diagram.Sequence:
		return "sequence"
	case diagram.State:
		return "state"
	case diagram.ER:
		return "er"
	}
	return "mermaid"
}

func (p *preview) diagramArtifact(source []byte, lines *text.Segments, a *Artifact) []string {
	body, complete := diagramBody(source, lines)
	d, svg, overflow := p.drawing(body, complete)
	kind := diagram.KindOf(body)
	a.Kind = diagramFamily(kind)
	if a.Kind == "mermaid" {
		kind = "Mermaid"
	}
	a.Description = string(kind)
	if d != nil {
		// Even a complete model too large to draw can defeat uniqueness.
		a.Signature, a.Elements = diagram.Identity(d)
	}
	if svg == "" {
		a.Elements = nil
		a.Reason, a.Overflow = "unsupported diagram", overflow
		if overflow || d != nil {
			a.Reason = "diagram preview limit"
		}
	} else {
		mapElements(lines, a.Elements)
	}
	if complete {
		return diagram.Names(body)
	}
	// Even hints beyond the preview limit compete with earlier drawings.
	var names []string
	for i := range lines.Len() {
		line, _ := codeText(source, lines.At(i))
		if bytes.HasPrefix(bytes.TrimLeft(line, " \t"), []byte("%%")) {
			names = append(names, diagram.Names(string(line))...)
			if len(names) > maxHints {
				break
			}
		}
	}
	return names
}

// Goldmark removes container prefixes and may add padding to a logical
// line. Map the first and last actual byte independently, including all
// intervening source bytes for statements spanning more than one line.
func mapElements(lines *text.Segments, elements []diagram.Element) {
	ends := make([]int, lines.Len())
	offset := 0
	for i := range ends {
		line := lines.At(i)
		offset += line.Len()
		ends[i] = offset
	}
	position := func(pos int) int {
		i := sort.Search(len(ends), func(i int) bool { return ends[i] > pos })
		return lines.At(i).Stop - (ends[i] - pos)
	}
	for i := range elements {
		e := &elements[i]
		e.Start, e.End = position(e.Start), position(e.End-1)+1
	}
}

// Only a standalone comment in the same container, immediately above the
// construct, is an author hint. Walk the whole adjacent run to detect rivals.
func adjacentNames(source []byte, node ast.Node, start int) []string {
	var names []string
	for prev := node.PreviousSibling(); prev != nil; prev = prev.PreviousSibling() {
		comment, ok := prev.(*ast.HTMLBlock)
		if !ok || comment.HTMLBlockType != ast.HTMLBlockType2 || comment.HasClosure() || comment.Lines().Len() != 1 {
			break
		}
		line := comment.Lines().At(0)
		if line.Stop > start || bytes.IndexByte(source[line.Stop:start], '\n') >= 0 {
			break
		}
		raw := bytes.TrimSpace(source[line.Start:line.Stop])
		if !bytes.HasPrefix(raw, []byte("<!--")) || !bytes.HasSuffix(raw, []byte("-->")) || len(raw) < 7 {
			break
		}
		value, ok := bytes.CutPrefix(bytes.TrimSpace(raw[4:len(raw)-3]), []byte("id:"))
		if !ok {
			break
		}
		name := string(bytes.TrimSpace(value))
		if !diagram.ValidName(name) {
			name = ""
		}
		names = append(names, name)
		if len(names) > maxHints {
			break
		}
		start = line.Start
	}
	slices.Reverse(names)
	return names
}

// A wrapper can lead the paragraph on behalf of an image, but text before
// the image at any level separates it from the hint.
func leadingImageBlock(n ast.Node) ast.Node {
	for {
		parent := n.Parent()
		if parent.FirstChild() != n {
			return nil
		}
		switch parent.Kind() {
		case ast.KindLink, ast.KindEmphasis:
			n = parent
		case ast.KindParagraph, ast.KindTextBlock:
			return parent
		default:
			return nil
		}
	}
}

// Check the entire leading wrapper and the rest of the hint's target line.
// A separate image on a later line of the paragraph doesn't share the hint.
func otherImage(source []byte, block ast.Node, n *ast.Image) bool {
	end := lineEnd(source, n.Pos())
	inLeading := true
	found := false
	_ = ast.Walk(block, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering && child == block.FirstChild() {
			inLeading = false
		}
		if entering && child.Kind() == ast.KindImage {
			if child != n {
				found = inLeading || child.Pos() < end
				return ast.WalkStop, nil
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}

// Take visible labels only, not reference destinations, titles or raw HTML.
func caption(source []byte, node ast.Node) string {
	var out strings.Builder
	_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if out.Len() >= 128 {
			return ast.WalkStop, nil
		}
		switch n := child.(type) {
		case *ast.Text:
			b := source[n.Segment.Start:n.Segment.Stop]
			b = b[:min(len(b), 160)]
			if !n.IsRaw() && n.Parent().Kind() != ast.KindCodeSpan {
				b = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(b)))
			}
			out.Write(b)
			if n.SoftLineBreak() || n.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.AutoLink:
			b := n.Label(source)
			out.Write(b[:min(len(b), 160)])
		case *extast.TableCell:
			out.WriteByte(' ')
		}
		return ast.WalkContinue, nil
	})
	return excerpt([]byte(out.String()), 128)
}

func excerpt(b []byte, limit int) string {
	if len(b) > limit {
		end := limit - len("…")
		for end > 0 && !utf8.RuneStart(b[end]) {
			end--
		}
		b = append(b[:end:end], "…"...)
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, string(b)))
}
