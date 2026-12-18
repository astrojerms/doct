// Package insight provides section queries and incremental review snapshots.
package insight

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Section identifies a half-open byte range in the original Markdown.
type Section struct {
	ID      string `json:"id"`
	Heading string `json:"heading"`
	Level   int    `json:"level"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
}

var markdown = newSectionParser(true)
var markdownWithoutTables = newSectionParser(false)

func newSectionParser(tables bool) parser.Parser {
	// Heading labels come from source lines. Skip inline parsing and the
	// renderer's scan of every escaped pipe for each table code span.
	p := parser.NewParser(
		parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithParagraphTransformers(util.Prioritized(sectionReferences{}, 100)),
	)
	if tables {
		t := sectionTableTransformer{extension.NewTableParagraphTransformer()}
		p.AddOptions(parser.WithParagraphTransformers(util.Prioritized(t, 200)))
	}
	return p
}

type sectionTableTransformer struct{ parser.ParagraphTransformer }

func (t sectionTableTransformer) Transform(p *ast.Paragraph, r text.Reader, ctx parser.Context) {
	before := p.Lines().Len()
	t.ParagraphTransformer.Transform(p, r, ctx)
	// When a table consumes only the tail of a paragraph, Goldmark can
	// still pair the leading prose with an underline *after* the table.
	// Detach that prose so Goldmark retries the line as a new block, just
	// as for a table without a caption. Section text uses the source bytes.
	if parent := p.Parent(); parent != nil && p.Lines().Len() < before {
		parent.RemoveChild(parent, p)
	}
}

func parse(input []byte) ast.Node {
	// Match internal/markdown.Render: tables take precedence over setext
	// headings, but Goldmark pads short rows to the full table width.
	// Disable tables document-wide before parsing an excessively wide line.
	const maxPipesPerLine = 32
	p := markdown
	for line := range bytes.Lines(input) {
		if len(line) > maxPipesPerLine && bytes.Count(line, []byte{'|'}) > maxPipesPerLine {
			p = markdownWithoutTables
			break
		}
	}
	return p.Parse(text.NewReader(input))
}

type tabExpansion struct {
	end   int // parser offset just after the expanded tab
	extra int // cumulative inserted bytes
}

// Goldmark's block parsers mix byte offsets and indentation columns. Expand
// tabs before containers consume any of their width, so even the remaining
// columns of a partially consumed tab appear as literal spaces.
func expandTabs(data []byte) ([]byte, []tabExpansion) {
	var out []byte
	var tabs []tabExpansion
	copied := 0
	for from := 0; ; {
		i := bytes.IndexByte(data[from:], '\t')
		if i < 0 {
			break
		}
		i += from
		// Only indentation and potential quote/list prefixes affect block
		// structure. Leave tabs following ordinary content alone.
		prefix := data[from:i]
		prefix = prefix[bytes.LastIndexByte(prefix, '\n')+1:]
		if len(bytes.TrimLeft(prefix, " >-+*0123456789.)")) != 0 {
			end := bytes.IndexByte(data[i:], '\n')
			if end < 0 {
				break
			}
			from = i + end + 1
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(data)+3)
		}
		// The previous tab ended on a tab stop. All prefix bytes are ASCII.
		width := 4 - len(prefix)%4
		out = append(out, data[copied:i]...)
		out = append(out, "    "[:width]...)
		copied = i + 1
		tabs = append(tabs, tabExpansion{len(out), len(out) - copied})
		from = copied
	}
	if out == nil {
		return data, nil
	}
	return append(out, data[copied:]...), tabs
}

// walkHeadings supplies both Outline and its offsets-only projection. Positions
// and text segments refer to the original bytes, even inside containers.
func walkHeadings(source string, visit func(int, *ast.Heading, []byte)) {
	data := []byte(source)
	// Goldmark splits lines at LF. Replace only lone CR in its private
	// buffer so every parser offset still indexes the original source.
	for rest := data; ; {
		i := bytes.IndexByte(rest, '\r')
		if i < 0 {
			break
		}
		if i+1 == len(rest) || rest[i+1] != '\n' {
			rest[i] = '\n'
		}
		rest = rest[i+1:]
	}
	input, tabs := expandTabs(data)
	root := parse(input)
	// Heading boundaries and text segments arrive in source order. Map
	// both back so tabs in the heading text survive in its label and ID.
	extra := 0
	original := func(pos int) int {
		for len(tabs) > 0 && tabs[0].end <= pos {
			extra = tabs[0].extra
			tabs = tabs[1:]
		}
		return pos - extra
	}
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := node.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		// Include indentation, container markers and ATX syntax. Goldmark
		// points setext headings at the first line, not the underline.
		start := original(bytes.LastIndexByte(input[:h.Pos()], '\n') + 1)
		if extra != 0 || len(tabs) != 0 {
			lines := h.Lines()
			for i := range lines.Len() {
				line := lines.At(i)
				line.Start = original(line.Start)
				line.Stop = original(line.Stop)
				lines.Set(i, line)
			}
		}
		visit(start, h, data)
		return ast.WalkSkipChildren, nil
	})
}

// Heading locates a heading and each line of its label without copying text.
// Label spans are half-open UTF-8 byte ranges, excluding container markers.
type Heading struct {
	Start int      `json:"start"`
	Level int      `json:"level"`
	Label [][2]int `json:"label"`
}

// HeadingRanges returns the source positions behind Outline in document order.
func HeadingRanges(source string) []Heading {
	out := []Heading{}
	walkHeadings(source, func(start int, h *ast.Heading, data []byte) {
		lines := h.Lines()
		label := make([][2]int, lines.Len())
		for i := range label {
			line := lines.At(i)
			end := line.Stop
			for end > line.Start && (data[end-1] == '\n' || data[end-1] == '\r') {
				end--
			}
			label[i] = [2]int{line.Start, end}
		}
		out = append(out, Heading{Start: start, Level: h.Level, Label: label})
	})
	return out
}

// split partitions the source without overlap. A leading passage without a
// heading is a separate chunk, so edits there are visible even with no outline.
func split(source string) []Section {
	parts := []Section{}
	if source != "" {
		parts = append(parts, Section{ID: "preamble", End: len(source)})
	}
	counts := make(map[string]int)
	walkHeadings(source, func(start int, h *ast.Heading, data []byte) {
		if start == 0 {
			parts = parts[:0]
		} else {
			parts[len(parts)-1].End = start
		}
		label := strings.TrimSpace(string(h.Lines().Value(data)))
		digest := sha256.Sum256([]byte(label))
		key := hex.EncodeToString(digest[:12])
		counts[key]++
		parts = append(parts, Section{
			ID:      "s" + key + "-" + strconv.Itoa(counts[key]),
			Heading: label, Level: h.Level, Start: start, End: len(source),
		})
	})
	return parts
}

// Outline lists headings in source order. Each range includes all subheadings.
func Outline(source string) []Section {
	sections := hierarchy(source)
	if len(sections) > 0 && sections[0].Level == 0 {
		return sections[1:]
	}
	return sections
}

func hierarchy(source string) []Section {
	sections := split(source)
	var open []*Section
	for i := range sections {
		s := &sections[i]
		if s.Level == 0 {
			continue
		}
		for len(open) > 0 && open[len(open)-1].Level >= s.Level {
			open[len(open)-1].End = s.Start
			open = open[:len(open)-1]
		}
		s.End = len(source)
		open = append(open, s)
	}
	return sections
}

// ReadSection returns the exact source, including the selected heading and
// descendants. The reserved preamble ID selects any nonempty leading passage.
func ReadSection(source, id string) (string, error) {
	for _, part := range hierarchy(source) {
		if part.ID == id {
			return source[part.Start:part.End], nil
		}
	}
	return "", fmt.Errorf("section %q not found", id)
}
