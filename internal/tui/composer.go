package tui

import (
	"slices"
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

func (m *model) multiline() bool {
	d := m.draft
	switch d.Op {
	case "author", "reviewer", "assign":
		return false
	case "request":
		return d.Assignee != ""
	}
	return true
}

const recipientPrefix = "to "

func (d *draft) recipientOverflow(width int) bool {
	return d.Op == "request" && d.Assignee != "" && len(d.Assignee) > width-len(recipientPrefix)
}

func (d *draft) recipientLast(width int) int {
	return max(0, len(d.Assignee)-width)
}

func (m *model) insertText(text string) {
	if !m.multiline() {
		text = Safe(text)
	}
	d := m.draft
	d.replace(d.caret(), d.caret(), text)
	m.checkpointInput(d)
}

// An edit inherits slices of one visible message. Track only surviving spans,
// not an undo log or a second copy of the original. Offsets are UTF-8 bytes
// even if typed combining marks and inherited text form a single grapheme.
type sourceSpan struct {
	at, from, size int // position in editor, position in original, bytes
}

func (d *draft) typedText() string {
	if d.stale || len(d.prefill) == 0 {
		return d.Body
	}
	var b strings.Builder
	start := 0
	for _, s := range d.prefill {
		b.WriteString(d.Body[start:s.at])
		start = s.at + s.size
	}
	b.WriteString(d.Body[start:])
	return b.String()
}

// Split at the two cut points so that inherited text within the cut can
// be removed as a unit. Spans never overlap and each owns at least one byte.
func (d *draft) splitAt(pos int) int {
	for i, s := range d.prefill {
		if pos <= s.at {
			return i
		}
		if n := pos - s.at; n < s.size {
			d.prefill[i].size = n
			d.prefill = slices.Insert(d.prefill, i+1, sourceSpan{pos, s.from + n, s.size - n})
			return i + 1
		}
	}
	return len(d.prefill)
}

func (d *draft) replace(start, end int, text string) {
	if d.stale {
		// The visible text no longer contains the old message. Editing
		// this typed-only version supersedes the old reconstruction.
		d.prefill = nil
	} else if len(d.prefill) > 0 {
		i := d.splitAt(start)
		j := d.splitAt(end)
		d.prefill = slices.Delete(d.prefill, i, j)
		for k := i; k < len(d.prefill); k++ {
			d.prefill[k].at += start + len(text) - end
		}
	}
	d.Body = d.Body[:start] + text + d.Body[end:]
	// Both insertion and backspace end at the caret, so tail is unchanged
	// unless the edit joined two graphemes (e.g. a ZWJ before an emoji).
	if d.tail > 0 && d.caret() > 0 {
		at := d.caret()
		// A newline breaks grapheme context (except inside CRLF).
		lineStart := strings.LastIndexByte(d.Body[:at], '\n') + 1
		if lineStart == at {
			return
		}
		for g := graphemes.FromString(d.Body[lineStart:]); g.Next(); {
			if next := lineStart + g.Start() + len(g.Value()); next >= at {
				d.tail = len(d.Body) - next
				break
			}
		}
	}
}

func (d *draft) caret() int { return len(d.Body) - d.tail }

func (d *draft) previous() int {
	at := d.caret()
	if at == 0 {
		return 0
	}
	start := strings.LastIndexByte(d.Body[:at-1], '\n') + 1
	prev := start
	for g := graphemes.FromString(d.Body[start:at]); g.Next(); {
		prev = start + g.Start()
	}
	return prev
}

func (d *draft) right() {
	if d.tail > 0 {
		d.tail -= len(graphemes.FromString(d.Body[d.caret():]).First())
	}
}

// Start at a hard break so wrapping can be computed without walking the
// whole draft. Each preceding display row can cross at most one hard break.
func (d *draft) previousLineStart(lines int) int {
	end := d.caret()
	for {
		end = strings.LastIndexAny(d.Body[:end], "\r\n")
		if end < 0 || lines == 0 {
			return end + 1
		}
		if d.Body[end] == '\n' && end > 0 && d.Body[end-1] == '\r' {
			end--
		}
		lines--
	}
}

func (d *draft) changePage(width, step int, down bool) {
	type row struct {
		start, end int
		soft       bool
	}
	var previous [composerRows]row
	back, n := 0, 0
	if !down {
		back = step
	}
	at := d.caret()
	col, remaining := 0, step
	target := row{}
	found := false
	d.walkRows(d.previousLineStart(back), width, func(start, end int, caret, soft bool) bool {
		current := row{start, end, soft}
		if caret {
			col, found = uniseg.StringWidth(Safe(d.Body[start:at])), true
			if !down {
				if n > 0 {
					target = previous[(n-min(n, step))%len(previous)]
				} else {
					target = current
				}
				return false
			}
		} else if found {
			remaining--
		}
		if found {
			target = current
			return remaining > 0
		}
		previous[n%len(previous)] = current
		n++
		return true
	})
	if at >= target.start && (at < target.end || at == target.end && !target.soft) {
		return
	}
	at = target.start
	for g := graphemes.FromString(d.Body[target.start:target.end]); g.Next(); {
		col -= uniseg.StringWidth(Safe(g.Value()))
		// A soft row's end is the next row's first caret position.
		if col < 0 || target.soft && target.start+g.End() == target.end {
			break
		}
		at = target.start + g.End()
	}
	d.tail = len(d.Body) - at
}

// Move by actual lines, not the wraps of the current terminal size. Clamp
// the display column at a whole grapheme, including on shorter lines.
func (d *draft) changeLine(down bool) {
	at := d.caret()
	start := strings.LastIndexAny(d.Body[:at], "\r\n") + 1
	col := uniseg.StringWidth(Safe(d.Body[start:at]))
	if down {
		n := strings.IndexAny(d.Body[at:], "\r\n")
		if n < 0 {
			return
		}
		start = at + n + 1
		if strings.HasPrefix(d.Body[start-1:], "\r\n") {
			start++
		}
	} else {
		if start == 0 {
			return
		}
		end := start - 1
		if strings.HasSuffix(d.Body[:start], "\r\n") {
			end--
		}
		start = strings.LastIndexAny(d.Body[:end], "\r\n") + 1
	}
	at = start
	for g := graphemes.FromString(d.Body[start:]); g.Next(); {
		s := g.Value()
		if s[0] == '\n' || s[0] == '\r' {
			break
		}
		col -= uniseg.StringWidth(Safe(s))
		if col < 0 {
			break
		}
		at += len(s)
	}
	d.tail = len(d.Body) - at
}
