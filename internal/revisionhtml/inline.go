package revisionhtml

import (
	"cmp"
	_ "embed"
	stdhtml "html"
	"html/template"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/revision"
)

//go:embed inline.html
var inlinePartial string

// inlineChange is one edit with its exact text on each side.
type inlineChange struct {
	revision.InlineEdit
	N              int
	Removed, Added string
	Hidden         bool   // only the source shows the whole change
	SourceOnly     bool   // no rendered location for a label
	removedText    string // mapped text only, never Markdown syntax
	anchor         int    // after run, -1 for document start, len(runs) for EOF
}

func (c inlineChange) Label() string {
	label := "Change " + strconv.Itoa(c.N) + " · " + c.Kind
	if c.Coarse {
		label += " · coarse"
	}
	if c.Hidden {
		label += " · see source"
	}
	return label
}

// inline is the rendered after side with the edits marked in place.
type inline struct {
	Before, After         revision.Side
	Touched               revision.Touched
	Changes               []inlineChange
	BeforeView, AfterView template.HTML
	View                  template.HTML
}

// Render emits each mapped text run as exactly one span[data-start] holding
// the escaped original bytes. Nothing else in the fragment uses this form.
var mappedRun = regexp.MustCompile(`<span data-start="(\d+)">([^<]*)</span>`)

// Diagram previews draw SVG; their mapped runs sit in collapsed source.
var diagramFigure = regexp.MustCompile(`<figure class="document-diagram[^>]*>(?s:.*?)</figure>`)

type run struct {
	at, end int // HTML bytes
	start   int // source offset
	text    string
	figure  int // HTML start of the enclosing diagram, or -1
}

func inlineComparison(c revision.Comparison) inline {
	out := inline{
		Before: c.Before, After: c.After, Touched: c.Touched,
		BeforeView: preview(c.Before), AfterView: preview(c.After),
	}
	out.View = out.AfterView
	if len(c.Inline) == 0 {
		return out
	}
	before, after := mappedRuns(string(out.BeforeView)), mappedRuns(string(out.AfterView))
	out.Changes = make([]inlineChange, len(c.Inline))
	for i, e := range c.Inline {
		ch := &out.Changes[i]
		ch.InlineEdit, ch.N = e, i+1
		ch.Removed = string(c.Before.Markdown[e.Before.Start:e.Before.End])
		ch.Added = string(c.After.Markdown[e.After.Start:e.After.End])
		old := project(before, e.Before, ch.Removed)
		new := project(after, e.After, ch.Added)
		ch.removedText = old.text
		ch.Hidden = old.hidden || new.hidden
		ch.anchor = new.first
		switch {
		case ch.Added == "":
			// Only an exact endpoint can locate a deletion. Another run
			// across a syntax gap may belong to a different block.
			var ok bool
			ch.anchor, ok = endpoint(after, e.After.Start, len(c.After.Markdown))
			ch.SourceOnly = !ok || old.text == ""
		case new.diagram:
			// A diagram can carry a label at the figure, but its code
			// belongs to source, not the visible drawing.
			ch.Hidden = true
		default:
			// An entity can become literal text without changing the
			// rendered prose. Don't present a one-sided replacement.
			ch.SourceOnly = new.text == "" || ch.Removed != "" && old.text == "" || old.text == new.text
		}
		ch.Hidden = ch.Hidden || ch.SourceOnly
	}
	changes := out.Changes
	sourceOnly := func(ch inlineChange) bool { return ch.SourceOnly }
	if slices.ContainsFunc(changes, sourceOnly) {
		changes = slices.DeleteFunc(slices.Clone(changes), sourceOnly)
	}
	if len(changes) > 0 {
		out.View = template.HTML(mark(string(out.AfterView), after, changes))
	}
	return out
}

func mappedRuns(page string) []run {
	figures := diagramFigure.FindAllStringIndex(page, -1)
	var runs []run
	for _, m := range mappedRun.FindAllStringSubmatchIndex(page, -1) {
		start, _ := strconv.Atoi(page[m[2]:m[3]])
		r := run{at: m[0], end: m[1], start: start, text: stdhtml.UnescapeString(page[m[4]:m[5]]), figure: -1}
		for len(figures) > 0 && figures[0][1] <= r.at {
			figures = figures[1:]
		}
		if len(figures) > 0 && figures[0][0] < r.at && r.end < figures[0][1] {
			r.figure = figures[0][0]
		}
		runs = append(runs, r)
	}
	return runs
}

type projection struct {
	first   int
	text    string
	hidden  bool
	diagram bool
}

func runEndingAtOrAfter(runs []run, pos int) int {
	i, _ := slices.BinarySearchFunc(runs, pos, func(r run, at int) int {
		return cmp.Compare(r.start+len(r.text), at)
	})
	return i
}

// Project only spans from the complete preview. A fragment parsed on its
// own could reveal a link destination or lose a reference defined elsewhere.
// Preserve line breaks between rows but never copy syntax from the gaps.
func project(runs []run, edit revision.Range, source string) projection {
	if source == "" {
		return projection{}
	}
	p := projection{first: runEndingAtOrAfter(runs, edit.Start+1)}
	var text strings.Builder
	last := edit.Start
	for _, r := range runs[p.first:] {
		if r.start >= edit.End {
			break
		}
		if r.figure >= 0 {
			p.diagram = true
			continue
		}
		from, to := max(edit.Start, r.start), min(edit.End, r.start+len(r.text))
		gap := source[last-edit.Start : from-edit.Start]
		if strings.Contains(gap, "\n") {
			text.WriteByte('\n')
		}
		text.WriteString(r.text[from-r.start : to-r.start])
		last = to
	}
	if strings.HasSuffix(source[last-edit.Start:], "\n") {
		text.WriteByte('\n')
	}
	p.text = text.String()
	shown := visibleBytes(p.text)
	p.hidden = shown < visibleBytes(source)
	if shown == 0 {
		p.text = ""
	}
	return p
}

func endpoint(runs []run, pos, size int) (int, bool) {
	i := runEndingAtOrAfter(runs, pos)
	if i < len(runs) && runs[i].start <= pos {
		return i, true
	}
	if pos == size {
		return len(runs), true
	}
	return -1, pos == 0
}

// mark splits mapped runs at edit boundaries. Each change has exactly one
// label, even if the text it adds spans several runs or whole paragraphs.
func mark(page string, runs []run, changes []inlineChange) string {
	var b strings.Builder
	edges := func(index int) {
		for _, ch := range changes {
			if ch.anchor == index {
				b.WriteString(`<p class="inline-end">` + label(ch) + `</p>`)
			}
		}
	}
	edges(-1)
	copied := 0
	pending := changes
	for i, r := range runs {
		// Edits are ordered and disjoint. Include empty ranges at the
		// start or end of this run only if it owns the label.
		for len(pending) > 0 && pending[0].After.End <= r.start && pending[0].anchor != i {
			pending = pending[1:]
		}
		end := r.start + len(r.text)
		count := 0
		for count < len(pending) && (pending[count].After.Start < end || pending[count].anchor == i) {
			count++
		}
		if count == 0 {
			continue
		}
		if r.figure >= copied {
			// The first touched run in a figure may continue a prose
			// edit. Only labels anchored inside precede the drawing.
			b.WriteString(page[copied:r.figure])
			for _, ch := range pending {
				if ch.anchor < i {
					continue
				}
				if ch.anchor >= len(runs) || runs[ch.anchor].figure != r.figure {
					break
				}
				b.WriteString(`<p class="inline-diagram">` + label(ch) + `</p>`)
			}
			copied = r.figure
		}
		b.WriteString(page[copied:r.at])
		write := func(from, to int) {
			if from < to {
				b.WriteString(`<span data-start="` + strconv.Itoa(from) + `">`)
				b.WriteString(stdhtml.EscapeString(r.text[from-r.start : to-r.start]))
				b.WriteString(`</span>`)
			}
		}
		pos := r.start
		for _, ch := range pending[:count] {
			from, to := max(r.start, ch.After.Start), min(end, ch.After.End)
			write(pos, from)
			if ch.anchor == i && r.figure < 0 {
				b.WriteString(label(ch))
			}
			if from < to {
				b.WriteString(`<ins class="inline-added" data-change="` + strconv.Itoa(ch.N) + `">`)
				write(from, to)
				b.WriteString(`</ins>`)
			}
			pos = to
		}
		write(pos, end)
		copied = r.end
	}
	b.WriteString(page[copied:])
	edges(len(runs))
	return b.String()
}

func visibleBytes(s string) int {
	n := 0
	for i := range len(s) {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
		default:
			n++
		}
	}
	return n
}

// Removed runs are inert text, outside every current source span.
func label(ch inlineChange) string {
	n := strconv.Itoa(ch.N)
	s := `<span class="change-tag" id="v` + n + `">` + stdhtml.EscapeString(ch.Label()) + `</span>`
	if ch.removedText != "" {
		s += `<del class="removed-run" data-change="` + n + `"><span class="change-tag">Removed</span> ` +
			stdhtml.EscapeString(ch.removedText) + `</del>`
	}
	return s
}

// marked escapes source and wraps each edit's range, or its insertion
// point, in an anchor target the change index links to.
func marked(source []byte, edits []revision.InlineEdit, before bool) template.HTML {
	prefix := "a"
	if before {
		prefix = "b"
	}
	var out strings.Builder
	x := 0
	for i, e := range edits {
		r := e.After
		if before {
			r = e.Before
		}
		out.WriteString(template.HTMLEscapeString(visible(string(source[x:r.Start]), false)))
		n := strconv.Itoa(i + 1)
		out.WriteString(`<mark id="` + prefix + n + `" class="` + e.Kind + `">`)
		if r.Start == r.End {
			out.WriteString(`<span class="change-tag">⁁ change ` + n + `</span>`)
		}
		out.WriteString(template.HTMLEscapeString(visible(string(source[r.Start:r.End]), false)))
		out.WriteString("</mark>")
		x = r.End
	}
	out.WriteString(template.HTMLEscapeString(visible(string(source[x:]), false)))
	return template.HTML(out.String())
}
