package revisionhtml

import (
	"cmp"
	_ "embed"
	stdhtml "html"
	"html/template"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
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
	removedText    string // rendered text only, never Markdown syntax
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

// Keep only the runs touched by an edit, including its insertion point.
// Adjacent transformed characters within an edit need only one range.
func inlinePreview(side revision.Side, edits []revision.InlineEdit, before bool) (template.HTML, []markdown.RichRun) {
	if len(edits) == 0 {
		return preview(side), nil
	}
	var runs []markdown.RichRun
	page := markdown.RichWithRuns(side.Markdown, side.Assets, func(r markdown.RichRun) {
		for len(edits) > 0 {
			edit := edits[0].After
			if before {
				edit = edits[0].Before
			}
			if edit.End < r.Start {
				edits = edits[1:]
				continue
			}
			if edit.Start > r.End {
				return
			}
			if r.Transformed && len(runs) > 0 {
				last := &runs[len(runs)-1]
				if last.Transformed && last.End == r.Start && last.Stop == r.At &&
					edit.Start <= last.Start && r.End <= edit.End {
					last.End, last.Stop = r.End, r.Stop
					return
				}
			}
			runs = append(runs, r)
			return
		}
	})
	return template.HTML(page), runs
}

func inlineComparison(c revision.Comparison) inline {
	beforeView, before := inlinePreview(c.Before, c.Inline, true)
	afterView, after := inlinePreview(c.After, c.Inline, false)
	out := inline{
		Before: c.Before, After: c.After, Touched: c.Touched,
		BeforeView: beforeView, AfterView: afterView, View: afterView,
	}
	if len(c.Inline) == 0 {
		return out
	}
	out.Changes = make([]inlineChange, len(c.Inline))
	for i, e := range c.Inline {
		ch := &out.Changes[i]
		ch.InlineEdit, ch.N = e, i+1
		ch.Removed = string(c.Before.Markdown[e.Before.Start:e.Before.End])
		ch.Added = string(c.After.Markdown[e.After.Start:e.After.End])
		old := project(beforeView, before, e.Before, ch.Removed)
		new := project(afterView, after, e.After, ch.Added)
		ch.removedText = old.text
		ch.Hidden = old.hidden || new.hidden
		ch.anchor = new.first
		switch {
		case old.partial || new.partial:
			// A source edit may split an escape or entity. No part of
			// the rendered character belongs to that exact byte range.
			ch.SourceOnly = true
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
			// A narrowed edit can span unchanged words between changes
			// to whitespace or entity spelling. Compare rendered content
			// without changing the text used for a real replacement.
			ch.SourceOnly = new.text == "" || ch.Removed != "" && (old.text == "" || sameVisibleText(old.text, new.text))
		}
		ch.Hidden = ch.Hidden || ch.SourceOnly
	}
	changes := out.Changes
	sourceOnly := func(ch inlineChange) bool { return ch.SourceOnly }
	if slices.ContainsFunc(changes, sourceOnly) {
		changes = slices.DeleteFunc(slices.Clone(changes), sourceOnly)
	}
	if len(changes) > 0 {
		out.View = template.HTML(mark(string(out.AfterView), c.After.Markdown, after, changes))
	}
	return out
}

type projection struct {
	partial bool
	first   int
	text    string
	hidden  bool
	diagram bool
}

func runEndingAtOrAfter(runs []markdown.RichRun, pos int) int {
	i, _ := slices.BinarySearchFunc(runs, pos, func(r markdown.RichRun, at int) int {
		return cmp.Compare(r.End, at)
	})
	return i
}

// Project only text from the complete preview. A fragment parsed on its
// own could reveal a link destination or lose a reference defined elsewhere.
// Preserve line breaks between rows but never copy syntax from the gaps.
func project(page template.HTML, runs []markdown.RichRun, edit revision.Range, source string) projection {
	p := projection{first: runEndingAtOrAfter(runs, edit.Start+1)}
	var text strings.Builder
	mapped := false
	last := edit.Start
	for _, r := range runs[p.first:] {
		if r.Start >= edit.End {
			break
		}
		if r.Figure >= 0 {
			p.diagram = true
			continue
		}
		from, to := max(edit.Start, r.Start), min(edit.End, r.End)
		if r.Transformed && (from != r.Start || to != r.End) {
			p.partial = true
			return p
		}
		gap := source[last-edit.Start : from-edit.Start]
		if strings.Contains(gap, "\n") {
			text.WriteByte('\n')
		}
		if r.Transformed {
			text.WriteString(stdhtml.UnescapeString(string(page[r.At:r.Stop])))
		} else {
			text.WriteString(source[from-edit.Start : to-edit.Start])
			mapped = true
		}
		last = to
	}
	if strings.HasSuffix(source[last-edit.Start:], "\n") {
		text.WriteByte('\n')
	}
	p.text = text.String()
	shown := visibleBytes(p.text)
	p.hidden = shown < visibleBytes(source)
	if !mapped || shown == 0 {
		p.text = ""
	}
	return p
}

func endpoint(runs []markdown.RichRun, pos, size int) (int, bool) {
	i := runEndingAtOrAfter(runs, pos)
	if i < len(runs) && runs[i].Transformed && runs[i].End == pos {
		i++
	}
	if i < len(runs) && !runs[i].Transformed && runs[i].Start <= pos {
		return i, true
	}
	if pos == size {
		return len(runs), true
	}
	return -1, pos == 0
}

// mark splits mapped runs at edit boundaries. Each change has exactly one
// label, even if the text it adds spans several runs or whole paragraphs.
func mark(page string, source []byte, runs []markdown.RichRun, changes []inlineChange) string {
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
		for len(pending) > 0 && pending[0].After.End <= r.Start && pending[0].anchor != i {
			pending = pending[1:]
		}
		end := r.End
		count := 0
		for count < len(pending) && (pending[count].After.Start < end || pending[count].anchor == i) {
			count++
		}
		if count == 0 {
			continue
		}
		if r.Figure >= copied {
			// The first touched run in a figure may continue a prose
			// edit. Only labels anchored inside precede the drawing.
			b.WriteString(page[copied:r.Figure])
			for _, ch := range pending {
				if ch.anchor < i {
					continue
				}
				if ch.anchor >= len(runs) || runs[ch.anchor].Figure != r.Figure {
					break
				}
				b.WriteString(`<p class="inline-diagram">` + label(ch) + `</p>`)
			}
			copied = r.Figure
		}
		b.WriteString(page[copied:r.At])
		write := func(from, to int) {
			if from >= to {
				return
			}
			if from == r.Start && to == r.End {
				// Transformed text always reaches mark whole. Preserve
				// the renderer's HTML without inventing a data-start.
				b.WriteString(page[r.At:r.Stop])
				return
			}
			b.WriteString(`<span data-start="` + strconv.Itoa(from) + `">`)
			template.HTMLEscape(&b, source[from:to])
			b.WriteString(`</span>`)
		}
		pos := r.Start
		for _, ch := range pending[:count] {
			from, to := max(r.Start, ch.After.Start), min(end, ch.After.End)
			write(pos, from)
			if ch.anchor == i && r.Figure < 0 {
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
		copied = r.Stop
	}
	b.WriteString(page[copied:])
	edges(len(runs))
	return b.String()
}

func visibleBytes(s string) int {
	n := 0
	for field := range strings.FieldsSeq(s) {
		n += len(field)
	}
	return n
}

func sameVisibleText(a, b string) bool {
	for _, r := range a {
		if unicode.IsSpace(r) {
			continue
		}
		b = strings.TrimLeftFunc(b, unicode.IsSpace)
		next, size := utf8.DecodeRuneInString(b)
		if size == 0 || r != next {
			return false
		}
		b = b[size:]
	}
	return strings.TrimSpace(b) == ""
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
