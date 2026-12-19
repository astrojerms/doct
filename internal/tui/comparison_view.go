package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Compared text uses the review's own roles. Text labels carry the meaning:
// a gutter of +, ~ or - and a label row for each change.
const (
	addedStyle   = markStyle
	rawPageBytes = 4 << 10
)

// comparisonBody is laid out for one width. Anchors index the label row of
// each change. No row here is a document row: nothing in it is selectable,
// and removed text never enters the current view's rows or source ranges.
type comparisonBody struct {
	head, tail []string
	lines      []string
	pages      []rawPage
	width      int
	anchors    []int
	source     []bool // the change is shown in source only
}

func (b comparisonBody) withMargins(head, tail []string) comparisonBody {
	b.head, b.tail = head, tail
	return b
}

func (b comparisonBody) len() int {
	n := len(b.head) + len(b.lines) + len(b.tail)
	if len(b.pages) > 0 {
		n += b.pages[len(b.pages)-1].end
	}
	return n
}

// appendRows adds the visible slice [start,end), including any margins.
func (b comparisonBody) appendRows(dst []string, start, end int) []string {
	add := func(lines []string) {
		dst = append(dst, lines[min(start, len(lines)):min(end, len(lines))]...)
		start, end = max(0, start-len(lines)), max(0, end-len(lines))
	}
	add(b.head)
	add(b.lines)
	if len(b.pages) > 0 && end > 0 {
		first := sort.Search(len(b.pages), func(i int) bool { return b.pages[i].end > start })
		if first > 0 {
			skipped := b.pages[first-1].end
			start, end = start-skipped, end-skipped
		}
		var rows []string
		for _, page := range b.pages[first:] {
			rows = page.rows(rows[:0], b.width)
			add(rows)
			if end == 0 {
				break
			}
		}
	}
	add(b.tail)
	return dst
}

type editCoverage struct {
	first  int    // first row with visible text, or -1
	hidden bool   // part of the source isn't represented by whole cells
	text   string // mapped text without whitespace, for comparing replacements
}

// Only the read-only panel can use whole transformed cells. Request them
// from the same renderer that decoded the page, never by parsing gaps in
// isolation (which could include link destinations or literal code).
type comparisonPage struct {
	Rows
	transforms []int // expected whole transforms per edit, nil if none
}

func layoutComparison(source string, width int, edits []revision.InlineEdit, before bool) comparisonPage {
	var page comparisonPage
	i := 0
	doc := markdown.TerminalComparison([]byte(source), func(start, end int) bool {
		for ; i < len(edits); i++ {
			r := edits[i].After
			if before {
				r = edits[i].Before
			}
			if r.End <= start {
				continue
			}
			if r.Start >= end || edits[i].Coarse {
				return false
			}
			if page.transforms == nil {
				page.transforms = make([]int, len(edits))
			}
			page.transforms[i]++
			return true
		}
		return false
	})
	p := pageLayout{width: max(1, width), compact: true, doc: &doc}
	page.Rows = p.renderFragment(doc.HTML)
	if len(page.Rows) == 0 {
		page.Rows = Rows{{origin: -1}}
	}
	return page
}

func editedCell(ch Cell, r revision.Range) bool {
	return ch.Start >= r.Start && ch.End <= r.End
}

// Check the entire interval, not just its first visible byte. Row breaks
// don't have cells, and whitespace alone doesn't give us a visible change.
// Compare the mapped text of replacements: narrowing a syntax-only edit
// can leave unchanged words between the two changed delimiters.
func (page comparisonPage) coverage(source string, r revision.Range, edit int, replacement bool) editCoverage {
	rows := page.Rows
	c := editCoverage{first: -1}
	remaining := 0
	if page.transforms != nil {
		remaining = page.transforms[edit]
	}
	mapped := false
	// Most word edits fit in a single source slice. Only join separated
	// runs when comparing text across whitespace or hidden markup.
	var text strings.Builder
	from, to := r.Start, r.Start
	next := r.Start
	start := sort.Search(len(rows), func(i int) bool { return rows[i].through > next })
	for i := start; i < len(rows); i++ {
		for _, ch := range rows[i].Cells {
			if !editedCell(ch, r) {
				continue
			}
			if next < ch.Start && strings.Trim(source[next:ch.Start], "\r\n") != "" {
				c.hidden = true
			}
			next = ch.End
			transformed := remaining > 0 && source[ch.Start:ch.End] != ch.Text && source[ch.Start:ch.End] != "\t"
			if transformed {
				remaining--
				c.hidden = true
			}
			if strings.TrimSpace(ch.Text) == "" {
				continue
			}
			if c.first < 0 {
				c.first = i
			}
			mapped = mapped || !transformed
			if replacement {
				if transformed {
					text.WriteString(source[from:to])
					text.WriteString(ch.Text)
					from, to = ch.End, ch.End
					continue
				}
				if ch.Start != to {
					text.WriteString(source[from:to])
					from = ch.Start
				}
				to = ch.End
			}
		}
		if rows[i].through >= r.End {
			break
		}
	}
	// Splitting an entity or a grapheme loses its whole cell. Don't
	// paint its neighbors or use transformed text alone as an anchor.
	if remaining != 0 || !mapped {
		return editCoverage{first: -1}
	}
	c.hidden = c.hidden || strings.Trim(source[next:r.End], "\r\n") != ""
	c.text = source[from:to]
	if text.Len() != 0 {
		text.WriteString(c.text)
		c.text = text.String()
	}
	return c
}

// insertionRow returns the gap before a row (len(rows) for EOF). A caption
// has a source origin but no text cells, so searching by through alone can
// skip an entire block. A line boundary between known rows belongs in their
// gap; within a line require an exact cell edge, never part of a transform.
func insertionRow(rows Rows, source string, from, p int) (int, bool) {
	if p == len(source) {
		return len(rows), true
	}
	if p == 0 {
		return 0, true
	}
	line := source[p-1] == '\n'
	knownGap := line
	for i := from; i < len(rows); i++ {
		row := rows[i]
		if !rows.hasText(i) {
			start, ok := row.constructOffset()
			if !ok {
				// A generated row such as a rule may be on either side.
				knownGap = false
				continue
			}
			if p <= start {
				return i, p == start || knownGap
			}
			if row.drawing && p < row.media.end {
				return i, false
			}
			knownGap = line
			continue
		}
		if row.through < p {
			// Literal panels preserve line breaks, even before blank rows
			// or a closing fence with no mapped cell of its own.
			if row.panel && line {
				if gap := source[row.through:p]; gap == "\n" || gap == "\r\n" {
					return i + 1, true
				}
			}
			knownGap = line
			continue
		}
		first := true
		for _, ch := range row.Cells {
			if ch.Start < 0 {
				continue
			}
			if first && p <= ch.Start {
				return i, p == ch.Start || knownGap
			}
			if p <= ch.End {
				// Put a deletion within a rendered row just after that row.
				return i + 1, p == ch.Start || p == ch.End
			}
			first = false
		}
	}
	return len(rows), knownGap
}

// renderComparison lays out the current side as an ordinary rendered page and
// inserts each removed run as inert rows of the old side at its insertion
// point. A change without a mapped rendered position is labeled a source
// change instead of being painted at a guessed boundary.
func renderComparison(before, after string, edits []revision.InlineEdit, width int) comparisonBody {
	gutter := width >= 6
	w := width
	if gutter {
		w -= 2
	}
	n := len(edits)
	body := comparisonBody{anchors: make([]int, n), source: make([]bool, n)}

	// Parse the complete old page once: a removed line may be inside a
	// fence, or its markup may depend on a definition elsewhere on the page.
	// Keep only the painted deletions before laying out the current page.
	var old comparisonPage
	removed := make([][]string, n)
	prior := make([]editCoverage, n)
	for i, e := range edits {
		body.source[i] = e.Coarse
		if e.Before.Start < e.Before.End && !e.Coarse {
			if old.Rows == nil {
				old = layoutComparison(before, w, edits, true)
			}
			prior[i] = old.coverage(before, e.Before, i, e.Kind == "changed")
			if prior[i].first < 0 {
				body.source[i] = true
				continue
			}
			removed[i] = removedRows(old.Rows, e.Before, gutter)
		}
	}

	page := layoutComparison(after, w, edits, false)
	rows := page.Rows
	// Edits are ordered and disjoint on the after side, as on the before side.
	cellEdit := func(ch Cell) int {
		if ch.Start < 0 {
			return -1
		}
		j := sort.Search(n, func(j int) bool { return edits[j].After.End > ch.Start })
		if j < n && editedCell(ch, edits[j].After) {
			return j
		}
		return -1
	}
	inserts := make(map[int][]int)
	from := 0
	for i, e := range edits {
		if !body.source[i] && e.After.Start < e.After.End {
			current := page.coverage(after, e.After, i, e.Kind == "changed")
			if current.first >= 0 && (e.Kind != "changed" || current.text != prior[i].text) {
				prior[i].hidden = prior[i].hidden || current.hidden
				inserts[current.first] = append(inserts[current.first], i)
				continue
			}
			body.source[i] = true
			removed[i] = nil
		}
		r, exact := insertionRow(rows, after, from, e.After.Start)
		if !exact {
			body.source[i] = true
			removed[i] = nil
		}
		inserts[r] = append(inserts[r], i)
		// The next edit may share the row just before this insertion.
		from = max(0, r-1)
	}

	emit := func(i int) {
		body.anchors[i] = len(body.lines)
		label := changeLabel(edits[i], i, n, body.source[i])
		if !body.source[i] && prior[i].hidden {
			label += " · source change · t raw for hidden bytes"
		}
		body.lines = wrapStyled(body.lines, accentStyle, label, width)
		body.lines = append(body.lines, removed[i]...)
	}
	for r, row := range rows {
		for _, i := range inserts[r] {
			emit(i)
		}
		mark := "  "
		text := paintCells(row.Cells, func(ch Cell) string {
			if j := cellEdit(ch); j >= 0 && !body.source[j] {
				if edits[j].Kind == "added" && mark != "~ " {
					mark = "+ "
				} else {
					mark = "~ "
				}
				return addedStyle
			}
			return cellStyle(ch)
		})
		body.lines = append(body.lines, prefixed(gutter, mark, text))
	}
	for _, i := range inserts[len(rows)] {
		emit(i)
	}
	return body
}

// Keep only rows showing some of the removed bytes. Cells on both sides
// use absolute source offsets, even when a rendered row spans several lines.
func removedRows(rows Rows, r revision.Range, gutter bool) []string {
	start := sort.Search(len(rows), func(i int) bool { return rows[i].through > r.Start })
	var kept []string
	for i := start; i < len(rows); i++ {
		row := rows[i]
		if i > 0 && row.through == rows[i-1].through {
			continue // generated rows have no source cells
		}
		visible := false
		text := paintCells(row.Cells, func(ch Cell) string {
			if editedCell(ch, r) {
				visible = true
				return removedStyle
			}
			return mutedStyle
		})
		if visible {
			kept = append(kept, prefixed(gutter, "- ", text))
		}
		if row.through >= r.End {
			break
		}
	}
	return kept
}

func lineStart(source string, offset int) int {
	return strings.LastIndexByte(source[:offset], '\n') + 1
}

func lineEnd(source string, offset int) int {
	if i := strings.IndexByte(source[offset:], '\n'); i >= 0 {
		return offset + i + 1
	}
	return len(source)
}

func changeLabel(e revision.InlineEdit, i, n int, source bool) string {
	label := fmt.Sprintf("› Change %d/%d · ", i+1, n)
	switch {
	case source:
		label += "source change · rendered position not shown · t raw"
	case e.Kind == "removed":
		label += "removed · not in current source"
	default:
		label += e.Kind
	}
	if e.Coarse {
		label += " · coarse"
	}
	return label
}

// A raw page indexes a bounded slice of the inspected source, not a copy
// of its escaped text or an array of every display row at this width.
type rawPage struct {
	end    int // cumulative row count, excluding margins
	label  string
	prefix string // only the first page of a quote has a prefix
	text   string
	more   bool
	ascii  bool // a single grapheme exceeds the page budget
}

func (p rawPage) rows(dst []string, width int) []string {
	if p.label != "" {
		return wrapStyled(dst, accentStyle, p.label, width)
	}
	// Only the first and last chunks carry quotes. Concatenating the
	// wrapped rows gives one exact quoted string, including CRLFs.
	format := func(quoted string) string {
		if p.more {
			quoted = quoted[:len(quoted)-1]
		}
		if p.prefix == "" {
			return quoted[1:]
		}
		return p.prefix + quoted
	}
	quote := strconv.Quote
	if p.ascii {
		quote = strconv.QuoteToASCII
	}
	text := format(quote(p.text))
	if utf8.RuneCountInString(text) == len(text) {
		// In a quoted ASCII chunk each byte occupies exactly one cell.
		for len(text) > 0 {
			n := min(width, len(text))
			dst = append(dst, text[:n])
			text = text[n:]
		}
		return dst
	}
	start := len(dst)
	for text != "" {
		part := line(text, width)
		if part == "" {
			// Ordinary wrapping substitutes an ellipsis for a grapheme
			// wider than the pane. Here its exact bytes must be reachable.
			return wrap(dst[:start], format(strconv.QuoteToASCII(p.text)), width)
		}
		dst = append(dst, part)
		text = text[len(part):]
	}
	return dst
}

// rawComparison shows the exact edits and their containing lines. Count
// the wrapped rows with one reusable scratch page; scrolling only needs
// to re-quote the pages intersecting the viewport.
func rawComparison(before, after string, edits []revision.InlineEdit, width int) comparisonBody {
	body := comparisonBody{anchors: make([]int, len(edits)), width: width}
	var scratch []string
	add := func(page rawPage) {
		scratch = page.rows(scratch[:0], width)
		page.end = body.len() + len(scratch)
		body.pages = append(body.pages, page)
	}
	quote := func(prefix, text string) {
		start := 0
		emit := func(end int, ascii bool) {
			add(rawPage{prefix: prefix, text: text[start:end], more: end < len(text), ascii: ascii})
			prefix, start = "", end
		}
		if len(text) > rawPageBytes {
			for g := graphemes.FromString(text); g.Next(); {
				if g.End()-start <= rawPageBytes {
					continue
				}
				if g.Start() > start {
					emit(g.Start(), false)
				}
				// Escape an exceptionally large cluster rather than
				// displaying its pieces as separate glyphs.
				if g.End()-start > rawPageBytes {
					for start < g.End() {
						cut := min(start+rawPageBytes, g.End())
						for cut < g.End() && !utf8.RuneStart(text[cut]) {
							cut--
						}
						emit(cut, true)
					}
				}
			}
		}
		if start < len(text) || text == "" {
			emit(len(text), false)
		}
	}
	context := func(sign, source string, r revision.Range) {
		from, to := lineStart(source, r.Start), lineEnd(source, r.End)
		if r.End > r.Start && source[r.End-1] == '\n' {
			to = r.End
		}
		quote(fmt.Sprintf("%s line %d ", sign, 1+strings.Count(source[:from], "\n")), source[from:to])
	}
	for i, e := range edits {
		body.anchors[i] = body.len()
		add(rawPage{label: changeLabel(e, i, len(edits), false)})
		quote(fmt.Sprintf("- bytes %d–%d ", e.Before.Start, e.Before.End), before[e.Before.Start:e.Before.End])
		quote(fmt.Sprintf("+ bytes %d–%d ", e.After.Start, e.After.End), after[e.After.Start:e.After.End])
		context("-", before, e.Before)
		context("+", after, e.After)
	}
	return body
}

func prefixed(gutter bool, mark, text string) string {
	if !gutter {
		return text
	}
	return mark + text
}

func wrapStyled(dst []string, style, text string, width int) []string {
	n := len(dst)
	dst = wrap(dst, text, width)
	for i := n; i < len(dst); i++ {
		dst[i] = style + dst[i] + reset
	}
	return dst
}

func cellStyle(ch Cell) string {
	if len(ch.Style) == 3 && ch.Style[0] == 0 {
		return fmt.Sprintf("\x1b[38;5;%d;48;5;%dm", ch.Style[1], ch.Style[2])
	}
	return textStyle[ch.Style]
}

func paintCells(cells []Cell, style func(Cell) string) string {
	var b strings.Builder
	current := ""
	for _, ch := range cells {
		if next := style(ch); next != current {
			if current != "" {
				b.WriteString(reset)
			}
			b.WriteString(next)
			current = next
		}
		b.WriteString(ch.Text)
	}
	if current != "" {
		b.WriteString(reset)
	}
	return b.String()
}
