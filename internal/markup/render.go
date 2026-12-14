// Package markup renders untrusted documents for the review page and export.
package markup

import (
	"bytes"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Render returns an inert fragment. Only exact UTF-8 text runs have a
// span[data-start], giving their byte offset in the unmodified source.
func Render(path string, source []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".htm", ".html":
		return renderHTML(source)
	default:
		return markdown.Render(source)
	}
}

func renderHTML(source []byte) string {
	var f fragment
	body := bytes.TrimPrefix(source, []byte("\ufeff"))
	pos := len(source) - len(body)
	z := html.NewTokenizer(bytes.NewReader(body))
	var skip string
	depth := 0
	for {
		kind := z.Next()
		// Raw tokens partition the original bytes. Text() would normalize
		// newlines and decode references, losing their source lengths.
		raw := z.Raw()
		start := pos
		pos += len(raw)
		switch kind {
		case html.ErrorToken: // EOF, including a truncated tag
			f.closeTo(0)
			return f.out.String()
		case html.TextToken:
			if depth == 0 && !f.tableFrame() {
				f.text(start, raw)
			}
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, _ := z.TagName()
			tag := atom.Lookup(name).String()
			// In HTML a slash does not close a non-void element, notably
			// <script/>. SVG and MathML do honor self-closing tags.
			if kind == html.SelfClosingTagToken {
				if depth != 0 && (skip == "svg" || skip == "math") {
					// A foreign <script/> or <title/> has no raw-text body.
					// Don't consume the document following the foreign tree.
					z.NextIsNotRawText()
					continue
				}
				if tag == "svg" || tag == "math" {
					continue
				}
			}
			if depth != 0 {
				if tag == skip {
					if kind == html.EndTagToken {
						depth--
					} else {
						depth++
					}
				}
				continue
			}
			// Even blocks we unwrap can end a paragraph, both before the
			// block and at the end of its contents.
			switch tag {
			case "address", "article", "aside", "details", "dialog", "fieldset",
				"figcaption", "figure", "footer", "form", "header", "hgroup", "main",
				"menu", "nav", "search", "section":
				f.end("p")
				continue
			}
			if kind == html.EndTagToken {
				f.end(tag)
				continue
			}
			switch tag {
			case "script", "style", "title", "iframe", "noembed", "noframes", "noscript",
				"textarea", "plaintext", "xmp", "template", "svg", "math", "object", "applet",
				"audio", "video", "canvas", "button", "select":
				skip, depth = tag, 1
			default:
				f.start(tag)
			}
		}
	}
}

// Rebuild just the supported structure, never copying an author attribute or
// letting an unmatched tag close a container belonging to the host page.
type fragment struct {
	out  strings.Builder
	open []string
}

func (f *fragment) closeTo(n int) {
	for len(f.open) > n {
		i := len(f.open) - 1
		f.out.WriteString("</")
		f.out.WriteString(f.open[i])
		f.out.WriteByte('>')
		f.open = f.open[:i]
	}
}

func (f *fragment) end(tag string) {
	for i := len(f.open) - 1; i >= 0; i-- {
		if f.open[i] == tag {
			f.closeTo(i)
			return
		}
	}
}

// Starting a new row, cell or list item can imply omitted end tags. Only
// emit it inside a matching container, without crossing a nested table.
func (f *fragment) parent(tags ...string) bool {
	for i := len(f.open) - 1; i >= 0; i-- {
		if slices.Contains(tags, f.open[i]) {
			f.closeTo(i + 1)
			return true
		}
		if f.open[i] == "table" {
			break
		}
	}
	return false
}

// Browsers move spans directly inside a table, row group or row before the
// table. That would break source ordering, even for indentation whitespace.
func (f *fragment) tableFrame() bool {
	if n := len(f.open); n != 0 {
		switch f.open[n-1] {
		case "table", "thead", "tbody", "tfoot", "tr":
			return true
		}
	}
	return false
}

func (f *fragment) start(tag string) {
	switch tag {
	case "caption", "thead", "tbody", "tfoot":
		if !f.parent("table") {
			return
		}
	case "tr":
		if !f.parent("thead", "tbody", "tfoot", "table") {
			return
		}
	case "td", "th":
		if !f.parent("tr") {
			return
		}
	case "li":
		if !f.parent("ol", "ul") {
			return
		}
	case "dt", "dd":
		if !f.parent("dl") {
			return
		}
	case "h1", "h2", "h3", "h4", "h5", "h6", "p", "div", "blockquote", "pre",
		"ul", "ol", "dl", "table", "hr":
		// A new block ends the preceding paragraph. Count only actual
		// ancestors against the depth limit, not siblings missing </p>.
		f.end("p")
		fallthrough
	case "br", "a", "em", "i", "strong", "b", "u",
		"s", "small", "sub", "sup", "del", "ins", "code", "kbd", "samp", "var", "mark":
		if f.tableFrame() {
			return
		}
	default:
		return // unwrap unknown elements, including author-supplied spans
	}
	// Limit nesting (and searches for matching tags) on malformed input.
	if len(f.open) >= 128 {
		return
	}
	f.out.WriteByte('<')
	f.out.WriteString(tag)
	f.out.WriteByte('>')
	if tag != "br" && tag != "hr" {
		f.open = append(f.open, tag)
	}
}

// HTML also recognizes some references without a semicolon. If the decoder
// consumes only a prefix of a candidate, leave the whole candidate unmapped.
var reference = regexp.MustCompile(`^&(?:#[xX][0-9a-fA-F]+|#[0-9]+|[a-zA-Z][a-zA-Z0-9]*);?`)

func (f *fragment) text(start int, raw []byte) {
	from := 0
	for i := 0; i < len(raw); {
		r, n := utf8.DecodeRune(raw[i:])
		var replacement string
		switch {
		case r == '&':
			if candidate := reference.Find(raw[i:]); candidate != nil {
				n = len(candidate)
				if decoded := html.UnescapeString(string(candidate)); decoded != string(candidate) {
					replacement = html.EscapeString(decoded)
				}
			}
		case r == '\r':
			if i+1 < len(raw) && raw[i+1] == '\n' {
				n++
			}
			replacement = "\n"
		case r == 0 || r == utf8.RuneError && n == 1:
			replacement = "\ufffd"
		}
		if replacement != "" {
			f.span(start+from, raw[from:i])
			f.out.WriteString(replacement)
			from = i + n
		}
		i += n
	}
	f.span(start+from, raw[from:])
}

func (f *fragment) span(start int, text []byte) {
	if len(text) == 0 {
		return
	}
	f.out.WriteString(`<span data-start="`)
	f.out.WriteString(strconv.Itoa(start))
	f.out.WriteString(`">`)
	f.out.WriteString(html.EscapeString(string(text)))
	f.out.WriteString("</span>")
}
