package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/tui/termdraw"
	"github.com/rivo/uniseg"
	"golang.org/x/net/html"
)

// A title's underline is a single decoration, not a second line of text
// to navigate one column at a time. Keep it short even at large widths.
func (p *pageLayout) title() {
	p.separate()
	first := len(p.rows)
	p.emitLine()
	width := 0
	for _, cell := range p.rows[first].Cells {
		width += cell.Width
		if width >= 36 {
			break
		}
	}
	mark := marker(strings.Repeat("━", min(36, width)))
	mark.Style = "rule"
	p.rows = p.rows.add([]Cell{mark}, -1)
}

func (p *pageLayout) caption(text, style string, format lineFormat) {
	runs := []layoutRun{{source: -1, style: style}}
	p.rows = p.rows.wrap(p.width, -1, len(text), format, lineCells(text, runs))
}

// Markdown already bounds parsing and the number of attempts. Also bound
// retained drawing cells across the page independently of the pane width.
const (
	maxDrawingCells = 128 << 10
	diagramLimit    = "preview limit"
)

func (p *pageLayout) draw(d markdown.TerminalDiagram, width int) ([]string, string) {
	if d.Diagram == nil {
		return nil, "unsupported or too large"
	}
	lines, ok := termdraw.Draw(d.Diagram, width)
	if !ok {
		return nil, "cannot fit"
	}
	used := p.drawn
	for _, line := range lines {
		used += uniseg.StringWidth(line)
		if used > maxDrawingCells {
			return nil, diagramLimit
		}
	}
	p.drawn = used
	return lines, ""
}

// Every pre starts a panel. Only a successful, complete drawing suppresses
// the mapped source between the opening and closing tags.
func (p *pageLayout) panel(tag html.Token) {
	bullet := p.bullet
	format := p.format()
	indent := utf8.RuneCountInString(format.next)
	var lines []string
	label := attribute(tag, "data-language")
	start := numericAttr(tag, "data-artifact-start", -1)
	if kind := attribute(tag, "data-diagram"); kind != "" {
		reason := diagramLimit
		if d, ok := p.doc.Diagrams[start]; ok {
			p.media = span{d.Start, d.End}
			lines, reason = p.draw(d, p.width-indent)
		}
		switch reason {
		case "":
			label = kind + " · t source"
			p.drawing = true
		case diagramLimit:
			// There can be arbitrarily many more fences, even empty ones.
			// Leave their list markers and mapped lines to the source renderer.
			if p.diagramLimitShown {
				p.bullet = bullet
				return
			}
			p.diagramLimitShown = true
			label = "Mermaid " + diagramLimit + " · excess diagrams shown as source"
		default:
			label = kind + " · source (" + reason + ")"
		}
	} else {
		if label == "" {
			label = "Code"
		}
		if p.width-indent >= 7 {
			label = "╭─ " + label
		}
	}
	// Keep the source position on the caption rows only. The code itself
	// has its own text spans, and the label cells have none.
	origin := numericAttr(tag, "data-code-start", -1)
	p.separate()
	first := len(p.rows)
	p.caption(label, "label", format)
	for _, line := range lines {
		cells := appendMarkers(make([]Cell, 0, indent+utf8.RuneCountInString(line)), format.next)
		for _, ch := range lineCells(line, []layoutRun{{source: -1, style: "art"}}) {
			r, _ := utf8.DecodeRuneInString(ch.Text)
			if r >= '─' && r <= '╿' || strings.ContainsRune("→←↑↓●◉", r) {
				ch.Style = "edge"
			}
			cells = append(cells, ch)
		}
		p.rows = p.rows.add(cells, -1)
	}
	for i := first; i < len(p.rows); i++ {
		row := &p.rows[i]
		row.panel, row.drawing, row.media = true, p.drawing, p.media
		row.origin = origin
	}
	if p.drawing {
		p.media = span{}
	}
}

type picture struct {
	media  span
	status string
	art    [][]Cell
}

// Keep descriptions in their original paragraph or table cell. Queue the
// associated status and picture just beneath it, in the same order, so
// inline images never break a value or interrupt segmentation of a line.
func (p *pageLayout) image(tag html.Token) {
	p.imageOpen = true
	p.write("[Image] ", generatedPrefix, "marker")
	image, ok := p.doc.Images[numericAttr(tag, "data-artifact-start", -1)]
	if !ok {
		// Keep the inline cues and mapped descriptions, but bound the
		// explanation even for a page full of empty image references.
		if !p.imageLimitShown {
			p.pictures = append(p.pictures, picture{status: "Preview limit reached for remaining images"})
			p.imageLimitShown = true
		}
		return
	}
	if !image.HasAlt {
		p.write("No description", generatedPrefix, "marker")
	}
	status, art := p.previews.preview(image, p.width)
	p.pictures = append(p.pictures, picture{span{image.Start, image.End}, status, art})
}

func (p *pageLayout) showPictures() {
	for index, pic := range p.pictures {
		first := len(p.rows)
		status := pic.status
		if len(p.pictures) > 1 {
			status = "Image " + strconv.Itoa(index+1) + " · " + status
		}
		p.caption(status, "marker", lineFormat{})
		for _, cells := range pic.art {
			p.rows = p.rows.add(cells, -1)
		}
		for i := first; i < len(p.rows); i++ {
			p.rows[i].media = pic.media
		}
	}
	p.pictures = p.pictures[:0]
}
