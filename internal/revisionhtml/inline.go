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

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/revision"
)

//go:embed inline.html
var inlinePartial string

// inlineChange is one edit with its exact text on each side and how much of
// the added text the rendered after side can show.
type inlineChange struct {
	revision.InlineEdit
	N              int
	Removed, Added string
	// Hidden is set when some added bytes are syntax, diagram source or
	// otherwise unmapped, so only the source shows the whole change.
	Hidden bool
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
	Before, After revision.Side
	Touched       revision.Touched
	Changes       []inlineChange
	View          template.HTML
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
	out := inline{Before: c.Before, After: c.After, Touched: c.Touched}
	before, after := c.Before.Markdown, c.After.Markdown
	for i, e := range c.Inline {
		out.Changes = append(out.Changes, inlineChange{
			InlineEdit: e, N: i + 1,
			Removed: string(before[e.Before.Start:e.Before.End]),
			Added:   string(after[e.After.Start:e.After.End]),
		})
	}
	page := markdown.Rich(after, c.After.Assets)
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
	// Only runs outside diagrams are visible in the preview.
	shown := make([]int, len(out.Changes))
	for _, r := range runs {
		if r.figure >= 0 {
			continue
		}
		first, last := overlapping(out.Changes, r.start, r.start+len(r.text))
		for i := first; i < last; i++ {
			ch := out.Changes[i]
			from, to := max(r.start, ch.After.Start), min(r.start+len(r.text), ch.After.End)
			if from < to {
				shown[i] += visibleBytes(r.text[from-r.start : to-r.start])
			}
		}
	}
	// Line breaks and spacing between blocks are never mapped; only other
	// unmapped bytes (syntax, diagram source, link targets) hide a change.
	for i := range out.Changes {
		ch := &out.Changes[i]
		ch.Hidden = shown[i] < visibleBytes(ch.Added)
	}
	out.View = template.HTML(mark(page, runs, out.Changes))
	return out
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
