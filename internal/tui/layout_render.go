package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
)

// Consume only the local renderer's inert HTML, never markup supplied by a
// session. Its data-start spans are the sole authority for source positions.
func renderedRows(source string, width int) Rows {
	return layoutHTML(markdown.Render([]byte(source)), width, "")
}

func layoutHTML(fragment string, width int, prefix string) Rows {
	z := html.NewTokenizer(strings.NewReader(fragment))
	p := pageLayout{width: width, styles: []string{"plain"}, start: -1, author: prefix}
	for {
		switch z.Next() {
		case html.ErrorToken: // end of the in-memory fragment
			if p.author != "" {
				p.prefix() // Keep attribution even if the body rendered empty.
			}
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

type pageLayout struct {
	rows   Rows
	width  int
	line   strings.Builder
	runs   []layoutRun
	start  int
	styles []string
	quotes int
	lists  []int // next ordinal, -1 for an unordered list
	bullet string
	author string
	pre    bool
	inRow  bool
	gaps   int // separators waiting for another nonempty table cell
}

var tagStyle = map[string]string{
	"h1": "heading", "h2": "heading", "h3": "heading", "h4": "heading", "h5": "heading", "h6": "heading",
	"th": "heading", "strong": "strong", "em": "em", "code": "code", "a": "link",
}

func numericAttr(tag html.Token, key string, fallback int) int {
	for _, attr := range tag.Attr {
		if attr.Key == key {
			if n, err := strconv.Atoi(attr.Val); err == nil {
				return n
			}
		}
	}
	return fallback
}

func (p *pageLayout) open(tag html.Token) {
	if style := tagStyle[tag.Data]; style != "" {
		p.styles = append(p.styles, style)
	}
	switch tag.Data {
	case "span":
		p.start = numericAttr(tag, "data-start", -1)
	case "pre":
		p.pre = true
	case "blockquote":
		p.quotes++
	case "ul", "ol":
		n := -1
		if tag.Data == "ol" {
			n = numericAttr(tag, "start", 1)
		}
		p.lists = append(p.lists, n)
	case "li":
		i := len(p.lists) - 1
		p.bullet = "• "
		if p.lists[i] >= 0 {
			p.bullet = strconv.Itoa(p.lists[i]) + ". "
			p.lists[i]++
		}
	case "tr":
		p.inRow = true
	case "hr":
		p.write("───", -1, "marker")
	}
}

func (p *pageLayout) close(tag string) {
	if tagStyle[tag] != "" {
		p.styles = p.styles[:len(p.styles)-1]
	}
	switch tag {
	case "span":
		p.start = -1
	case "pre":
		p.pre = false
	case "blockquote":
		p.quotes--
	case "ol", "ul":
		p.lists = p.lists[:len(p.lists)-1]
	case "li":
		if p.bullet != "" {
			p.prefix()
		}
	case "th", "td":
		p.gaps++
	case "tr":
		p.inRow, p.gaps = false, 0
		p.flush()
	}
}

func (p *pageLayout) text(text string) {
	for text != "" {
		line, rest, newline := strings.Cut(text, "\n")
		if line != "" {
			// Keep interior empty columns, not trailing padding synthesized
			// by the table parser for short rows.
			if p.gaps != 0 {
				p.write(strings.Repeat(" │ ", p.gaps), -1, "marker")
				p.gaps = 0
			}
			p.write(line, p.start, p.styles[len(p.styles)-1])
		}
		// Goldmark emits newlines for hard and soft breaks and around
		// blocks. Keep empty lines in code, not between table cells.
		if newline && !p.inRow {
			p.flush()
		}
		text = rest
	}
}

func (p *pageLayout) prefix() {
	if p.author != "" {
		p.line.WriteString(p.author)
		p.author = ""
		p.runs = append(p.runs, layoutRun{source: -1, style: "plain"})
	}
	if p.quotes == 0 && len(p.lists) == 0 {
		return
	}
	// Lazy continuations can inherit arbitrarily deep nesting without any
	// source markers. Bound all generated indentation together, reserving
	// room for a wide first character. Keep the current item label first.
	budget := min(12, max(0, p.width-2))
	depth := len(p.lists)
	if p.bullet != "" {
		depth--
		if n := utf8.RuneCountInString(p.bullet); n <= budget {
			budget -= n
		} else {
			p.bullet = ""
		}
	}
	quotes := min(p.quotes, budget/2)
	indent := min(depth, budget/2-quotes)
	start := p.line.Len()
	p.line.WriteString(strings.Repeat("│ ", quotes))
	p.line.WriteString(strings.Repeat("  ", indent))
	p.line.WriteString(p.bullet)
	p.bullet = ""
	if p.line.Len() != start {
		p.runs = append(p.runs, layoutRun{at: start, source: -1, style: "marker"})
	}
}

func (p *pageLayout) write(text string, start int, style string) {
	if p.line.Len() == 0 {
		p.prefix()
	}
	p.runs = append(p.runs, layoutRun{at: p.line.Len(), source: start, style: style})
	p.line.WriteString(text)
}

func (p *pageLayout) flush() {
	if p.line.Len() == 0 && !p.pre {
		return
	}
	p.rows = p.rows.addLine(p.width, p.line.String(), p.runs, -1)
	p.runs = p.runs[:0]
	p.line.Reset()
}
