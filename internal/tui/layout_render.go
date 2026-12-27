package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/markup"
	"golang.org/x/net/html"
)

// Consume only the local renderer's inert HTML, never markup supplied by a
// session. Its data-start spans are the sole authority for source positions.
func renderedRows(path, source string, width int, compact bool, previews *pagePreviews) Rows {
	if !markdown.IsDocument(path) {
		p := pageLayout{width: width, compact: compact, passiveHTML: true}
		return p.renderFragment(markup.Render(path, []byte(source)))
	}
	doc := markdown.Terminal([]byte(source), previews.assets())
	p := pageLayout{width: width, compact: compact, doc: &doc, previews: previews}
	return p.renderFragment(doc.HTML)
}

func layoutHTML(fragment string, width int, prefix string) Rows {
	p := pageLayout{width: max(1, width), author: prefix, compact: true}
	return p.renderFragment(fragment)
}

func (p *pageLayout) renderFragment(fragment string) Rows {
	z := html.NewTokenizer(strings.NewReader(fragment))
	p.styles, p.start = []string{"plain"}, -1
	for {
		token := z.Next()
		if p.drawing && token != html.ErrorToken {
			// Consume the corresponding source without emitting a duplicate.
			if token == html.EndTagToken && z.Token().Data == "pre" {
				p.drawing = false
			}
			continue
		}
		switch token {
		case html.ErrorToken: // end of the in-memory fragment
			p.attribution() // Keep attribution even if the body rendered empty.
			p.flush()
			return p.rows
		case html.StartTagToken, html.SelfClosingTagToken:
			p.open(z.Token())
		case html.EndTagToken:
			p.close(z.Token().Data)
		case html.TextToken:
			p.text(string(z.Text()))
		}
	}
}

type listLevel struct {
	next   int // next ordinal, -1 for an unordered list
	indent int
}

type pageLayout struct {
	rows              Rows
	width             int
	line              strings.Builder
	runs              []layoutRun
	start             int
	transformEnd      int
	styles            []string
	quotes            int
	lists             []listLevel
	bullet            string
	heading           string
	author            string
	pre, compact, gap bool
	table             *pageTable
	passiveHTML       bool
	doc               *markdown.TerminalDocument // nil for passive HTML and discussion markup
	previews          *pagePreviews
	pictures          []picture
	imageOpen         bool
	imageLimitShown   bool
	diagramLimitShown bool
	token             string
	media             span
	drawing           bool
	drawn             int
}

var tagStyle = map[string]string{
	"h1": "h1", "h2": "h2", "h3": "h3", "h4": "h4", "h5": "h5", "h6": "h6",
	"th": "th", "strong": "strong", "em": "em", "code": "code", "a": "link",
}

func attribute(tag html.Token, key string) string {
	for _, attr := range tag.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func numericAttr(tag html.Token, key string, fallback int) int {
	if value := attribute(tag, key); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}
	return fallback
}

func (p *pageLayout) open(tag html.Token) {
	if p.passiveHTML {
		switch tag.Data {
		case "br", "p", "div", "blockquote", "pre", "ul", "ol", "dl", "dt", "dd",
			"h1", "h2", "h3", "h4", "h5", "h6", "hr":
			p.flush()
		case "table", "tr", "caption", "td", "th":
			// Show each cell in source order. Unlike Markdown tables,
			// passive HTML may nest tables or put blocks inside cells.
			p.flush()
			return
		}
	}
	if style := tagStyle[tag.Data]; style != "" {
		p.styles = append(p.styles, style)
	}
	switch tag.Data {
	case "span":
		p.start = numericAttr(tag, "data-start", -1)
		if p.start < 0 {
			if from := numericAttr(tag, "data-transform", -1); from >= 0 {
				p.start, p.transformEnd = from, numericAttr(tag, "data-end", 0)
				break
			}
			class := attribute(tag, "class")
			if class == "document-image" {
				p.image(tag)
			} else if style, ok := strings.CutPrefix(class, "tok-"); ok {
				p.token = style
			}
		}
	case "p":
		p.gap = true
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.gap = true
		p.heading = [...]string{"", "▌ ", "◆ ", "  ▸ ", "    ▸ ", "      ▸ "}[tag.Data[1]-'1']
	case "pre":
		p.gap = true
		if p.doc != nil {
			p.panel(tag)
		}
		p.pre = !p.drawing
	case "blockquote":
		p.gap = true
		p.quotes++
	case "ul", "ol":
		if len(p.lists) == 0 {
			p.gap = true
		}
		n := -1
		if tag.Data == "ol" {
			n = numericAttr(tag, "start", 1)
		}
		p.lists = append(p.lists, listLevel{next: n})
	case "li":
		item := &p.lists[len(p.lists)-1]
		p.bullet = "• "
		if item.next >= 0 {
			p.bullet = strconv.Itoa(item.next) + ". "
			item.next++
		}
		item.indent = utf8.RuneCountInString(p.bullet)
	case "table":
		p.attribution()
		p.flush()
		p.gap = true
		p.table = &pageTable{}
	case "tr":
		p.table.newRow()
	case "hr":
		p.gap = true
		p.write(strings.Repeat("─", min(12, p.width)), -1, "marker")
	}
}

func (p *pageLayout) close(tag string) {
	if p.passiveHTML {
		switch tag {
		case "p", "div", "blockquote", "ul", "ol", "dl", "dt", "dd":
			p.flush()
		case "table", "tr", "caption", "td", "th":
			p.flush()
			return
		}
	}
	if tagStyle[tag] != "" {
		p.styles = p.styles[:len(p.styles)-1]
	}
	switch tag {
	case "span":
		// Mapped text spans close inside the enclosing token or image.
		if p.start < 0 {
			p.token = ""
			if p.imageOpen {
				p.imageOpen = false
				if p.line.Len() == 0 {
					// A trailing break already emitted the last description line.
					p.showPictures()
				}
			}
		}
		p.start, p.transformEnd = -1, 0
	case "h1", "h2", "h3", "h4", "h5", "h6":
		if tag == "h1" && p.doc != nil && p.line.Len() > 0 {
			p.title()
		} else {
			p.flush()
		}
		p.heading = ""
	case "pre":
		if p.line.Len() != 0 {
			p.emitLine()
		}
		p.pre = false
		p.media = span{}
	case "blockquote":
		p.quotes--
	case "ol", "ul":
		p.lists = p.lists[:len(p.lists)-1]
	case "li":
		if p.bullet != "" || p.line.Len() > 0 {
			p.emitLine()
		}
	case "th", "td":
		p.table.value(p.line.String(), p.runs)
		p.resetLine()
	case "table":
		p.separate()
		p.rows = p.table.layout(p.rows, p.width, p.format())
		p.table = nil
		p.showPictures()
	}
}

func (p *pageLayout) text(text string) {
	style := p.styles[len(p.styles)-1]
	if p.pre {
		style = "pre"
		if p.token != "" {
			style = p.token
		}
	} else if style == "plain" && p.quotes > 0 {
		style = "quote"
	}
	start := p.start
	for text != "" {
		line, rest, newline := strings.Cut(text, "\n")
		if line != "" {
			p.attribution()
			p.write(line, start, style)
		}
		// Goldmark emits newlines for hard and soft breaks and around
		// blocks. Keep empty lines in code, not between table cells.
		if newline && p.table == nil {
			p.flush()
		}
		if start >= 0 {
			start += len(line) + 1
		}
		text = rest
	}
}

// Lazy continuations can inherit arbitrarily deep nesting without any
// source markers. Bound the entire prefix and reserve space for wide text.
func (p *pageLayout) format() lineFormat {
	budget := min(12, max(0, p.width-2))
	rail := ""
	if p.pre && p.doc != nil && budget >= 2 {
		rail = "│ "
		budget -= 2
	}
	label := p.heading
	if utf8.RuneCountInString(label) > budget {
		label = ""
	}
	budget -= utf8.RuneCountInString(label)
	indent := 0
	for i := len(p.lists) - 1; i >= 0 && budget > 0; i-- {
		n := p.lists[i].indent
		if n > budget {
			break
		}
		budget -= n
		if i == len(p.lists)-1 && p.bullet != "" {
			label = p.bullet + label
		} else {
			indent += n
		}
	}
	p.bullet, p.heading = "", ""
	prefix := strings.Repeat("│ ", min(p.quotes, budget/2)) + strings.Repeat(" ", indent)
	next := strings.Repeat(" ", utf8.RuneCountInString(label))
	return lineFormat{first: prefix + label + rail, next: prefix + next + rail, literal: p.pre}
}

func (p *pageLayout) attribution() {
	if p.author != "" {
		p.write(p.author, -1, "plain")
		p.author = ""
	}
}

func (p *pageLayout) write(text string, start int, style string) {
	p.runs = append(p.runs, layoutRun{at: p.line.Len(), source: start, style: style, transformEnd: p.transformEnd})
	p.line.WriteString(text)
}

func (p *pageLayout) resetLine() {
	p.runs = p.runs[:0]
	p.line.Reset()
}

func (p *pageLayout) separate() {
	if p.gap && !p.compact && len(p.rows) > 0 && len(p.rows[len(p.rows)-1].Cells) > 0 {
		p.rows = p.rows.add(nil, -1)
	}
	p.gap = false
}

func (p *pageLayout) flush() {
	if p.line.Len() > 0 || p.pre {
		p.emitLine()
	}
}

func (p *pageLayout) emitLine() {
	p.separate()
	first := len(p.rows)
	p.rows = p.rows.wrap(p.width, -1, p.line.Len(), p.format(), lineCells(p.line.String(), p.runs))
	p.resetLine()
	if p.pre && p.doc != nil {
		for i := first; i < len(p.rows); i++ {
			row := &p.rows[i]
			row.panel, row.media = true, p.media
			for c := range row.Cells {
				if row.Cells[c].Style != "marker" {
					break
				}
				row.Cells[c].Style = "edge"
			}
		}
	}
	if !p.imageOpen {
		p.showPictures()
	}
}
