// Package insight provides section queries and incremental review snapshots.
package insight

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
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

// Inside a container Goldmark's ATX position can include virtual spaces
// from a tab, even past the newline for a bare '#'. Capture the physical
// offset before opening the block since an empty heading has no text lines.
type atxParser struct{ parser.BlockParser }

func (p atxParser) Open(parent ast.Node, r text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	_, pos := r.Position()
	n, state := p.BlockParser.Open(parent, r, ctx)
	if n != nil && pos.Padding != 0 {
		n.SetAttributeString("source-offset", pos.Start)
	}
	return n, state
}

var markdown = goldmark.New(goldmark.WithParserOptions(parser.WithBlockParsers(
	util.Prioritized(atxParser{parser.NewATXHeadingParser()}, 550),
))).Parser()

// split partitions the source without overlap. A leading passage without a
// heading is a separate chunk, so edits there are visible even with no outline.
func split(source string) []Section {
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
	root := markdown.Parse(text.NewReader(data))
	parts := []Section{}
	if source != "" {
		parts = append(parts, Section{ID: "preamble", End: len(source)})
	}
	counts := make(map[string]int)
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := node.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		// Include indentation, container markers and ATX syntax. Goldmark
		// points setext headings at the first line, not the underline.
		pos := h.Pos()
		if offset, ok := h.AttributeString("source-offset"); ok {
			pos = offset.(int)
		}
		start := bytes.LastIndexByte(data[:pos], '\n') + 1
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
		return ast.WalkSkipChildren, nil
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
