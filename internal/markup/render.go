// Package markup renders untrusted documents for the review page and export.
package markup

import (
	"bytes"
	"iter"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Render returns an inert fragment. Only exact UTF-8 text runs have a
// span[data-start], giving their byte offset in the unmodified source.
func Render(path string, source []byte) string {
	if !markdown.IsDocument(path) {
		var f fragment
		return f.render(source, readOutline(source))
	}
	return markdown.Render(source)
}

// Rich adds offline previews for the browser and reading copies.
func Rich(path string, source []byte, images asset.Set) string {
	if !markdown.IsDocument(path) {
		outline := readOutline(source)
		f := fragment{previews: &htmlPreviews{images: images}, artifactStarts: htmlArtifactStarts(source, outline)}
		return f.render(source, outline)
	}
	return markdown.Rich(source, images)
}

func (f *fragment) render(source []byte, outline htmlOutline) string {
	f.walk(source, &outline)
	f.closeTo(0)
	outline.write(&f.out)
	return f.out.String()
}

func (f *fragment) walk(source []byte, outline *htmlOutline) {
	menus := outline.menus
	for t := range htmlTokens(source, nil, f.previews != nil, f.scan) {
		if f.scan != nil && !f.scan.complete {
			break
		}
		if len(menus) > 0 && t.start >= menus[0].start {
			if t.start == menus[0].end {
				menus = menus[1:]
				f.end("p")
			}
			continue
		}
		if t.text != nil {
			if f.scan == nil && !f.tableFrame() && !f.columnIndent(t.text) {
				f.text(t.start, t.text)
			}
			continue
		}
		if f.scan != nil {
			f.scan.token(t)
		}
		// Even blocks we unwrap can end a paragraph, both before the
		// block and at the end of its contents.
		switch t.tag {
		case "address", "article", "dialog", "fieldset", "footer", "form",
			"header", "hgroup", "main", "menu", "nav", "search":
			f.end("p")
			continue
		}
		if t.end {
			f.end(t.tag)
		} else if f.previews != nil && (t.tag == "img" || t.svgEnd != 0) {
			if !f.tableFrame() {
				f.previews.write(&f.out, t, source)
			}
		} else {
			f.start(t, outline)
		}
	}
}

type htmlToken struct {
	start int
	text  []byte // raw, valid only until the next token
	tag   string
	end   bool
	open  bool
	menu  bool
	href  string

	svgEnd       int // exclusive end of a complete, unskipped SVG candidate
	src          string
	alt          string
	layout       string // fixed doct-owned class, never an author-supplied value
	artifactName string
	artifactEnd  int // zero unless this is a complete literal artifact end tag
}

// Use the same token boundaries and exclusions for navigation and rendering.
// When collecting IDs, even unsupported elements can make a claim ambiguous.
func htmlTokens(source []byte, ids map[string]int, visuals bool, scan *htmlArtifactScan) iter.Seq[htmlToken] {
	return func(yield func(htmlToken) bool) {
		body := bytes.TrimPrefix(source, []byte("\ufeff"))
		pos := len(source) - len(body)
		z := html.NewTokenizer(bytes.NewReader(body))
		skipped := htmlSkip{stack: make([]atom.Atom, 0, 8)}
		svgStart := -1
		for {
			kind := z.Next()
			// Raw tokens partition the original bytes. Text() would normalize
			// newlines and decode references, losing their source lengths.
			raw := z.Raw()
			t := htmlToken{start: pos}
			pos += len(raw)
			switch kind {
			case html.ErrorToken: // EOF, including a truncated tag
				return
			case html.TextToken:
				if len(skipped.stack) != 0 {
					continue
				}
				t.text = raw
			case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
				name, attr := z.TagName()
				a := atom.Lookup(name)
				t.tag = a.String()
				t.end = kind == html.EndTagToken
				if scan != nil {
					scan.tag(&t, kind, raw, pos)
					if !scan.complete {
						return
					}
				}
				var annotationHTML bool
				inSkip := len(skipped.stack) != 0
				visualAttrs := visuals && !inSkip && (a == atom.Img || a == atom.Aside || a == atom.Section || a == atom.Figure)
				if attr && !t.end && (ids != nil || a == atom.Details || a == atom.AnnotationXml || visualAttrs) {
					claims := ids
					// Template contents live in a separate document fragment.
					if skipped.templateDepth != 0 {
						claims = nil
					}
					annotationHTML = t.attributes(z, claims, visualAttrs)
				}
				if inSkip || a == atom.Svg || a == atom.Math || (a == atom.Template && !t.end) {
					// The same skipping state excludes SVG inside hidden HTML
					// or foreign content and keeps all SVG glyphs unmapped.
					if visuals && !inSkip && a == atom.Svg && !t.end {
						svgStart = t.start
					}
					skipped.skipTag(z, kind, a, annotationHTML)
					z.AllowCDATA(skipped.allowCDATA())
					if svgStart >= 0 && skipped.top() == 0 {
						if !yield(htmlToken{tag: "svg", start: svgStart, svgEnd: pos}) {
							return
						}
						svgStart = -1
					}
					continue
				}
				if !t.end {
					switch t.tag {
					case "script", "style", "title", "iframe", "noembed", "noframes", "noscript",
						"textarea", "plaintext", "xmp", "object", "applet",
						"audio", "video", "canvas", "button", "select":
						skipped.stack = append(skipped.stack, a)
						continue
					}
				}
			default:
				continue
			}
			if !yield(t) {
				return
			}
		}
	}
}

// Read only the authored facts we need. For visuals, use the first attribute
// of each name, as browsers do. No authored markup is copied to the output.
func (t *htmlToken) attributes(z *html.Tokenizer, ids map[string]int, visuals bool) (annotationHTML bool) {
	var srcSeen, altSeen, layoutSeen bool
	for more := true; more; {
		var key, value []byte
		key, value, more = z.TagAttr()
		switch string(key) {
		case "encoding":
			if t.tag == "annotation-xml" {
				annotationHTML = bytes.EqualFold(value, []byte("text/html")) || bytes.EqualFold(value, []byte("application/xhtml+xml"))
			}
		case "src":
			if visuals && t.tag == "img" && !srcSeen {
				srcSeen = true
				if len(value) <= 1024 { // longest portable grant name
					t.src = string(value)
				}
			}
		case "alt":
			if visuals && t.tag == "img" && !altSeen {
				altSeen = true
				t.alt = string(value)
			}
		case "data-doct-layout":
			if visuals && !layoutSeen {
				layoutSeen = true
				switch {
				case t.tag == "aside" && string(value) == "callout":
					t.layout = "doct-html-callout"
				case t.tag == "section" && string(value) == "columns":
					t.layout = "doct-html-columns"
				case t.tag == "figure" && string(value) == "wide":
					t.layout = "doct-html-wide"
				}
			}
		case "open":
			t.open = true
		case "data-doct-outline":
			t.menu = t.tag == "nav"
		case "href":
			if ids != nil && t.tag == "a" {
				t.href = string(value)
			}
		case "id":
			if ids == nil {
				continue
			}
			id := string(value)
			if _, exists := ids[id]; exists {
				ids[id] = -1
			} else {
				ids[id] = t.start
			}
		}
	}
	return annotationHTML
}

// Track only the boundaries that affect skipping or ID collection: repeated
// enclosing tags, foreign trees, HTML integration points, and HTML templates.
type htmlSkip struct {
	stack         []atom.Atom
	templateDepth int // depth of the outermost HTML template, or zero
}

func (s *htmlSkip) top() atom.Atom {
	if len(s.stack) != 0 {
		return s.stack[len(s.stack)-1]
	}
	return 0
}

func (s *htmlSkip) allowCDATA() bool {
	// An integration point itself is still in a foreign namespace. In
	// particular, a CDATA section in an SVG title can contain apparent tags.
	n := len(s.stack)
	return foreign(s.top()) || n >= 2 && foreign(s.stack[n-2])
}

func (s *htmlSkip) skipTag(z *html.Tokenizer, kind html.TokenType, tag atom.Atom, annotationHTML bool) {
	top := s.top()
	if kind == html.EndTagToken {
		if tag == top {
			if s.templateDepth == len(s.stack) {
				s.templateDepth = 0
			}
			s.stack = s.stack[:len(s.stack)-1]
		}
		return
	}

	// Only foreign tags honor the slash on non-void elements. An HTML
	// <script/> must still hide everything through its actual end tag.
	inForeign := foreign(top)
	if inForeign {
		z.NextIsNotRawText()
		if kind == html.SelfClosingTagToken {
			return
		}
		if htmlIntegrationPoint(top, tag, annotationHTML) {
			s.stack = append(s.stack, tag)
			return
		}
	}
	if tag == atom.Svg || tag == atom.Math ||
		((tag == atom.Mglyph || tag == atom.Malignmark) && mathText(top)) {
		if kind != html.SelfClosingTagToken {
			s.stack = append(s.stack, tag)
		}
	} else if tag == atom.Template && !inForeign {
		s.stack = append(s.stack, tag)
		if s.templateDepth == 0 {
			s.templateDepth = len(s.stack)
		}
	} else if tag == top {
		s.stack = append(s.stack, tag)
	}
}

func foreign(tag atom.Atom) bool {
	return tag == atom.Svg || tag == atom.Math || tag == atom.Mglyph || tag == atom.Malignmark
}

func mathText(tag atom.Atom) bool {
	switch tag {
	case atom.Mi, atom.Mo, atom.Mn, atom.Ms, atom.Mtext:
		return true
	}
	return false
}

// Children of these SVG and MathML elements use HTML tokenization again.
func htmlIntegrationPoint(parent, tag atom.Atom, annotationHTML bool) bool {
	if parent == atom.Svg {
		return tag == atom.Foreignobject || tag == atom.Desc || tag == atom.Title
	}
	return annotationHTML || mathText(tag)
}

// Rebuild just the supported structure, never copying an author attribute or
// letting an unmatched tag close a container belonging to the host page.
type fragment struct {
	out            strings.Builder
	open           []htmlFrame
	previews       *htmlPreviews
	scan           *htmlArtifactScan
	artifactStarts map[int]struct{}
}

type htmlFrame struct {
	tag     string
	columns bool
}

func (f *fragment) closeTo(n int) {
	if f.scan != nil {
		f.scan.closeTo(n)
		f.open = f.open[:n]
		return
	}
	for len(f.open) > n {
		i := len(f.open) - 1
		f.out.WriteString("</")
		f.out.WriteString(f.open[i].tag)
		f.out.WriteByte('>')
		f.open = f.open[:i]
	}
}

func (f *fragment) end(tag string) {
	for i := len(f.open) - 1; i >= 0; i-- {
		if f.open[i].tag == tag {
			f.closeTo(i)
			return
		}
	}
}

// Starting a new row, cell or list item can imply omitted end tags. Only
// emit it inside a matching container, without crossing a nested table.
func (f *fragment) parent(tags ...string) bool {
	for i := len(f.open) - 1; i >= 0; i-- {
		if slices.Contains(tags, f.open[i].tag) {
			f.closeTo(i + 1)
			return true
		}
		if f.open[i].tag == "table" {
			break
		}
	}
	return false
}

// Browsers move spans directly inside a table, row group or row before the
// table. That would break source ordering, even for indentation whitespace.
func (f *fragment) tableFrame() bool {
	if n := len(f.open); n != 0 {
		switch f.open[n-1].tag {
		case "table", "thead", "tbody", "tfoot", "tr":
			return true
		}
	}
	return false
}

// Indentation between column blocks must not create a layout item. Keep
// meaningful text and its original offsets, including nonbreaking spaces.
func (f *fragment) columnIndent(raw []byte) bool {
	n := len(f.open)
	if n == 0 || !f.open[n-1].columns {
		return false
	}
	const spaces = " \t\n\r\f"
	raw = bytes.Trim(raw, spaces)
	return len(raw) == 0 || raw[0] == '&' && strings.Trim(html.UnescapeString(string(raw)), spaces) == ""
}

func (f *fragment) start(t htmlToken, outline *htmlOutline) {
	tag := t.tag
	structural := true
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
		"ul", "ol", "dl", "table", "hr", "section", "aside", "figure", "figcaption",
		"details", "summary":
		// A new block ends the preceding paragraph. Count only actual
		// ancestors against the depth limit, not siblings missing </p>.
		f.end("p")
		if f.tableFrame() {
			return
		}
		structural = tag != "hr"
	case "br", "a", "em", "i", "strong", "b", "u",
		"s", "small", "sub", "sup", "del", "ins", "code", "kbd", "samp", "var", "mark":
		if f.tableFrame() {
			return
		}
		// HTML error recovery can clone inline formatting elements.
		structural = false
	default:
		return // unwrap unknown elements, including author-supplied spans
	}
	// Limit nesting (and searches for matching tags) on malformed input.
	if len(f.open) >= 128 {
		return
	}
	if f.scan != nil {
		f.scan.start(t, len(f.open))
	} else {
		f.writeStart(t, outline, structural)
	}
	if tag != "br" && tag != "hr" {
		f.open = append(f.open, htmlFrame{tag: tag, columns: t.layout == "doct-html-columns"})
	}
}

func (f *fragment) writeStart(t htmlToken, outline *htmlOutline, structural bool) {
	f.out.WriteByte('<')
	f.out.WriteString(t.tag)
	if structural {
		outline.writeTarget(&f.out, t.start)
	}
	if t.layout != "" {
		f.out.WriteString(` class="`)
		f.out.WriteString(t.layout)
		f.out.WriteByte('"')
	}
	if _, ok := f.artifactStarts[t.start]; ok {
		f.out.WriteString(` data-doct-html-artifact-start="`)
		f.out.WriteString(strconv.Itoa(t.start))
		f.out.WriteByte('"')
	}
	if t.tag == "details" {
		f.out.WriteString(` data-doct-disclosure="`)
		f.out.WriteString(strconv.Itoa(t.start))
		f.out.WriteByte('"')
		if t.open {
			f.out.WriteString(" open")
		}
	}
	f.out.WriteByte('>')
}

const (
	maxHTMLImageBytes  = 24 << 20 // encoded data URLs, including repeats
	maxHTMLImagePixels = 64 << 20
	maxHTMLImages      = 128

	maxHTMLDescriptionScan   = 8 << 20
	maxHTMLDescriptionOutput = 64 << 10
	htmlFallbackStart        = `<span class="doct-html-image-fallback">`
	htmlFallbackEnd          = `</span>`
)

type htmlPreviews struct {
	images                             asset.Set
	placements, bytes, pixels          int
	inlineBytes, inlineAttempts        int
	descriptionScanned, descriptionOut int
}

func (p *htmlPreviews) write(out *strings.Builder, t htmlToken, source []byte) {
	alt := t.alt
	var img asset.Image
	if t.svgEnd != 0 {
		candidate := source[t.start:t.svgEnd]
		// Bound even the attempted validations that produce no preview.
		if p.inlineAttempts < maxHTMLImages && len(candidate) <= asset.MaxBytes-p.inlineBytes {
			p.inlineAttempts++
			p.inlineBytes += len(candidate)
			// Decode original bytes, not the tokenizer's mutable buffer.
			img, _ = asset.Decode(candidate)
		}
		if img.DataURL() != "" {
			alt = img.SVGAlt()
		} else if p.descriptionOut < maxHTMLDescriptionOutput {
			// Description-only extraction never attempts image admission.
			n := min(len(candidate), asset.SVGDescriptionPrefixBytes, maxHTMLDescriptionScan-p.descriptionScanned)
			if n != 0 {
				p.descriptionScanned += n
				alt = asset.SVGDescription(candidate[:n])
			}
		}
	} else if t.src != "" {
		img = p.images[t.src]
	}

	url := img.DataURL()
	pixels := img.Pixels()
	if url == "" || p.placements == maxHTMLImages || len(url) > maxHTMLImageBytes-p.bytes ||
		pixels > maxHTMLImagePixels-p.pixels || t.svgEnd == 0 && !asset.ValidPath(t.src) {
		if alt != "" {
			escaped := html.EscapeString(alt)
			if t.svgEnd != 0 && url == "" {
				size := len(htmlFallbackStart) + len(escaped) + len(htmlFallbackEnd)
				if size > maxHTMLDescriptionOutput-p.descriptionOut {
					return
				}
				p.descriptionOut += size
			}
			out.WriteString(htmlFallbackStart)
			out.WriteString(escaped)
			out.WriteString(htmlFallbackEnd)
		}
		return
	}
	p.placements++
	p.bytes += len(url)
	p.pixels += pixels
	if t.svgEnd != 0 && alt == "" {
		alt = "SVG image"
	}
	w, h := img.Dimensions()
	out.WriteString(`<img class="doct-html-image" src="`)
	out.WriteString(url)
	out.WriteString(`" width="`)
	out.WriteString(strconv.Itoa(w))
	out.WriteString(`" height="`)
	out.WriteString(strconv.Itoa(h))
	out.WriteString(`" alt="`)
	out.WriteString(html.EscapeString(alt))
	out.WriteString(`">`)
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
