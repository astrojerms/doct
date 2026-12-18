package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/revision"
)

// Compared text uses the review's own roles. Text labels carry the meaning:
// a gutter of +, ~ or - and a label row for each change.
const (
	addedStyle   = markStyle
	removedStyle = "\x1b[9m" // Strikethrough on the old side's removed cells.
	rawQuoteMax  = 16 << 10
)

// comparisonBody is laid out for one width. Anchors index the label row of
// each change. No row here is a document row: nothing in it is selectable,
// and removed text never enters the current view's rows or source ranges.
type comparisonBody struct {
	lines   []string
	anchors []int
	source  []bool // the change is shown in source only
}

type compareInsert struct {
	edit  int
	after bool // after the anchor row, at an insertion point inside it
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
	rows := Layout(after, w, false)
	n := len(edits)
	body := comparisonBody{anchors: make([]int, n), source: make([]bool, n)}

	// Edits are ordered and disjoint on the after side, as on the before side.
	cellEdit := func(ch Cell) int {
		if ch.Start < 0 {
			return -1
		}
		j := sort.Search(n, func(j int) bool { return edits[j].After.End > ch.Start })
		if j < n && edits[j].After.Start < edits[j].After.End && edits[j].After.Start < ch.End {
			return j
		}
		return -1
	}
	first := make([]int, n)
	for i := range first {
		first[i] = -1
	}
	for r, row := range rows {
		for _, ch := range row.Cells {
			if j := cellEdit(ch); j >= 0 && first[j] < 0 {
				first[j] = r
			}
		}
	}
	removed := make([]Rows, n)
	for i, e := range edits {
		if e.Before.Start < e.Before.End && !e.Coarse {
			removed[i] = removedRows(before, e.Before, w)
		}
		body.source[i] = e.Coarse ||
			e.After.Start < e.After.End && first[i] < 0 ||
			e.Before.Start < e.Before.End && len(removed[i]) == 0
	}

	inserts := make(map[int][]compareInsert)
	var tail []int
	for i, e := range edits {
		if !body.source[i] && first[i] >= 0 {
			inserts[first[i]] = append(inserts[first[i]], compareInsert{edit: i})
			continue
		}
		p := e.After.Start
		r := sort.Search(len(rows), func(r int) bool { return rows[r].through > p })
		if r == len(rows) {
			tail = append(tail, i)
			continue
		}
		start := -1
		for _, ch := range rows[r].Cells {
			if ch.Start >= 0 {
				start = ch.Start
				break
			}
		}
		inserts[r] = append(inserts[r], compareInsert{edit: i, after: start >= 0 && start < p})
	}

	emit := func(i int) {
		body.anchors[i] = len(body.lines)
		body.lines = wrapStyled(body.lines, accentStyle, changeLabel(edits[i], i, n, body.source[i]), width)
		if body.source[i] {
			return
		}
		e := edits[i]
		from := lineStart(before, e.Before.Start)
		for _, row := range removed[i] {
			text := paintCells(row.Cells, func(ch Cell) string {
				if ch.Start >= 0 && ch.Start < e.Before.End-from && ch.End > e.Before.Start-from {
					return removedStyle
				}
				return mutedStyle
			})
			body.lines = append(body.lines, prefixed(gutter, "- ", text))
		}
	}
	for r, row := range rows {
		for _, in := range inserts[r] {
			if !in.after {
				emit(in.edit)
			}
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
		for _, in := range inserts[r] {
			if in.after {
				emit(in.edit)
			}
		}
	}
	for _, i := range tail {
		emit(i)
	}
	return body
}

// The old side is laid out from the complete lines containing the removed
// bytes, and only rows showing some of those bytes are kept.
func removedRows(before string, r revision.Range, width int) Rows {
	from := lineStart(before, r.Start)
	to := len(before)
	if i := strings.IndexByte(before[r.End:], '\n'); i >= 0 {
		to = r.End + i + 1
	}
	var kept Rows
	for _, row := range Layout(before[from:to], width, false) {
		for _, ch := range row.Cells {
			if ch.Start >= 0 && ch.Start < r.End-from && ch.End > r.Start-from {
				kept = append(kept, row)
				break
			}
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

// rawComparison shows the exact bytes of each change and the complete lines
// containing them on both sides, quoted so line endings stay visible.
func rawComparison(before, after string, edits []revision.InlineEdit, width int) comparisonBody {
	body := comparisonBody{anchors: make([]int, len(edits)), source: make([]bool, len(edits))}
	for i, e := range edits {
		body.anchors[i] = len(body.lines)
		body.lines = wrapStyled(body.lines, accentStyle, changeLabel(e, i, len(edits), false), width)
		body.lines = wrap(body.lines, fmt.Sprintf("- bytes %d–%d %s", e.Before.Start, e.Before.End, rawQuote(before[e.Before.Start:e.Before.End])), width)
		body.lines = wrap(body.lines, fmt.Sprintf("+ bytes %d–%d %s", e.After.Start, e.After.End, rawQuote(after[e.After.Start:e.After.End])), width)
		body.lines = wrap(body.lines, rawLines("- ", before, e.Before), width)
		body.lines = wrap(body.lines, rawLines("+ ", after, e.After), width)
	}
	return body
}

func rawLines(sign, source string, r revision.Range) string {
	from, to := lineStart(source, r.Start), lineEnd(source, r.End)
	if r.End > r.Start && source[r.End-1] == '\n' {
		to = r.End
	}
	return fmt.Sprintf("%sline %d %s", sign, 1+strings.Count(source[:from], "\n"), rawQuote(source[from:to]))
}

// Bound what one change can put on screen, saying so explicitly.
func rawQuote(text string) string {
	if len(text) <= rawQuoteMax {
		return strconv.Quote(text)
	}
	cut := rawQuoteMax
	for cut > 0 && !utf8Start(text[cut]) {
		cut--
	}
	return fmt.Sprintf("%s … first %d of %d bytes", strconv.Quote(text[:cut]), cut, len(text))
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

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
