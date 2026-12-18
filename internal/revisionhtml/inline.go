package revisionhtml

import (
	"cmp"
	_ "embed"
	stdhtml "html"
	"html/template"
	"maps"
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
	Hidden         bool // only the source shows the whole change
	SourceOnly     bool // no rendered location for a label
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
		removed, _ := coverage(before, e.Before)
		added, diagram := coverage(after, e.After)
		// A diagram has a known figure for its label. For a change with no
		// visible text on either side, don't borrow the next prose run.
		ch.SourceOnly = removed == 0 && added == 0 && !diagram
		ch.Hidden = ch.SourceOnly || removed < visibleBytes(ch.Removed) || added < visibleBytes(ch.Added)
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
		for _, f := range figures {
			if f[0] < r.at && r.end < f[1] {
				r.figure = f[0]
			}
		}
		runs = append(runs, r)
	}
	return runs
}

// coverage counts non-spacing bytes in the edit's exact mapped runs.
// A diagram's runs are in its source, not in the drawing.
func coverage(runs []run, edit revision.Range) (shown int, diagram bool) {
	if edit.Start == edit.End {
		return 0, false
	}
	first, _ := slices.BinarySearchFunc(runs, edit.Start, func(r run, at int) int {
		return cmp.Compare(r.start+len(r.text), at+1)
	})
	for _, r := range runs[first:] {
		if r.start >= edit.End {
			break
		}
		if r.figure >= 0 {
			diagram = true
			continue
		}
		from, to := max(edit.Start-r.start, 0), min(edit.End-r.start, len(r.text))
		shown += visibleBytes(r.text[from:to])
	}
	return shown, diagram
}

// mark splits mapped runs at edit boundaries, wraps added bytes in ins and
// puts a text label and any removed source at each edit's insertion point:
// the first mapped byte at or after it, or before a diagram holding it.
func mark(page string, runs []run, changes []inlineChange) string {
	// Labels for diagrams go just before the figure, keyed by its HTML start.
	figureLabels := map[int]string{}
	anchors := make([]map[int][]inlineChange, len(runs))
	next := 0
	for i, r := range runs {
		end := r.start + len(r.text)
		for next < len(changes) && changes[next].After.Start < end {
			ch := changes[next]
			if r.figure >= 0 {
				figureLabels[r.figure] += label(ch)
			} else {
				if anchors[i] == nil {
					anchors[i] = map[int][]inlineChange{}
				}
				offset := max(0, ch.After.Start-r.start)
				anchors[i][offset] = append(anchors[i][offset], ch)
			}
			next++
		}
	}
	figures := slices.Sorted(maps.Keys(figureLabels))
	var b strings.Builder
	emit := func(from, to int) {
		for _, at := range figures {
			if at >= from && at < to {
				b.WriteString(page[from:at])
				b.WriteString(`<p class="inline-diagram">` + figureLabels[at] + `</p>`)
				from = at
			}
		}
		b.WriteString(page[from:to])
	}
	copied := 0
	for i, r := range runs {
		end := r.start + len(r.text)
		cuts := []int{0, len(r.text)}
		anchored := anchors[i]
		for offset := range anchored {
			cuts = append(cuts, offset)
		}
		first, last := overlapping(changes, r.start, end)
		window := changes[first:last]
		for _, ch := range window {
			for _, p := range []int{ch.After.Start, ch.After.End} {
				if p > r.start && p < end {
					cuts = append(cuts, p-r.start)
				}
			}
		}
		slices.Sort(cuts)
		cuts = slices.Compact(cuts)
		emit(copied, r.at)
		for i, u := range cuts[:len(cuts)-1] {
			for _, ch := range anchored[u] {
				b.WriteString(label(ch))
			}
			v := cuts[i+1]
			piece := `<span data-start="` + strconv.Itoa(r.start+u) + `">` + stdhtml.EscapeString(r.text[u:v]) + `</span>`
			if n := addedBy(window, r.start+u); n > 0 {
				piece = `<ins class="inline-added" data-change="` + strconv.Itoa(n) + `">` + piece + `</ins>`
			}
			b.WriteString(piece)
		}
		copied = r.end
	}
	emit(copied, len(page))
	if next < len(changes) {
		b.WriteString(`<p class="inline-end">`)
		for _, ch := range changes[next:] {
			b.WriteString(label(ch))
		}
		b.WriteString(`</p>`)
	}
	return b.String()
}

// overlapping returns the index range of changes whose after range ends
// after start and begins before end. Edits are ordered and disjoint.
func overlapping(changes []inlineChange, start, end int) (int, int) {
	first, _ := slices.BinarySearchFunc(changes, start, func(ch inlineChange, at int) int {
		return cmp.Compare(ch.After.End, at+1)
	})
	last := first
	for last < len(changes) && changes[last].After.Start < end {
		last++
	}
	return first, last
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

func addedBy(changes []inlineChange, at int) int {
	for _, ch := range changes {
		if at >= ch.After.Start && at < ch.After.End {
			return ch.N
		}
	}
	return 0
}

// label names the change in text and shows removed bytes as inert source,
// since a fragment of old Markdown cannot be rendered without guessing.
func label(ch inlineChange) string {
	n := strconv.Itoa(ch.N)
	s := `<span class="change-tag" id="v` + n + `">` + stdhtml.EscapeString(ch.Label()) + `</span>`
	if ch.Removed != "" {
		s += `<del class="removed-run" data-change="` + n + `"><span class="change-tag">Removed source</span> ` +
			stdhtml.EscapeString(visible(ch.Removed, false)) + `</del>`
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
