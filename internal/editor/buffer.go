package editor

import (
	"bytes"
	"errors"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

// The caret is the gap between data[:at] and data[tail:]. Moving the gap
// costs only the bytes crossed; only save and compare need a flat snapshot.
type buffer struct {
	position
	data      []byte
	tail      int
	eol       string
	goal, top int

	// Sparse grapheme boundaries before the gap let Left and horizontal
	// scrolling restart nearby even on a single very long line. After the
	// gap, line starts are distances from EOF, nearest at the end.
	marks     []position
	following []uint32

	// Prefix/suffix matching the saved bytes, capped at the gap. A manual
	// reversal becomes clean without comparing the whole file per edit.
	base           []byte
	prefix, suffix int
}

type position struct {
	at, row, col, cells int
}

const initialGap = 4096

func (p position) next(g []byte) position {
	p.at += len(g)
	if isBreak(g) {
		p.row++
		p.col, p.cells = 0, 0
	} else {
		p.col++
		p.cells += cellWidth(g, p.cells)
	}
	return p
}

func isBreak(g []byte) bool { return g[0] == '\r' || g[0] == '\n' }

func newBuffer(src []byte) *buffer {
	b := &buffer{base: src, suffix: len(src), goal: -1, eol: "\n"}
	if i := bytes.IndexAny(src, "\r\n"); i >= 0 {
		b.eol = string(graphemes.FromBytes(src[i:]).First())
	}
	b.tail = initialGap
	b.data = make([]byte, len(src)+b.tail)
	copy(b.rest(), src)
	b.indexLines(src, 0)
	return b
}

// Index only the text newly exposed to the right of the gap. A CRLF
// belongs to a single grapheme and never straddles the gap.
func (b *buffer) indexLines(text []byte, after int) {
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] == '\n' || text[i] == '\r' {
			b.following = append(b.following, uint32(after+len(text)-i-1))
			if text[i] == '\n' && i > 0 && text[i-1] == '\r' {
				i--
			}
		}
	}
}

func (b *buffer) rest() []byte { return b.data[b.tail:] }

func (b *buffer) bytes() []byte {
	s := make([]byte, b.at+len(b.rest()))
	copy(s, b.data[:b.at])
	copy(s[b.at:], b.rest())
	return s
}

func (b *buffer) dirty() bool {
	return b.at+len(b.rest()) != len(b.base) || b.prefix+b.suffix != len(b.base)
}

// src is the immutable snapshot just accepted by Save.
func (b *buffer) saved(src []byte) {
	b.base = src
	b.prefix, b.suffix = b.at, len(b.rest())
}

// A mark is always at a complete cluster boundary. Search strictly before
// the destination so that previous() can find the preceding cluster too.
func (b *buffer) before(test func(position) bool) position {
	i := sort.Search(len(b.marks), func(i int) bool { return test(b.marks[i]) })
	if i == 0 {
		return position{}
	}
	return b.marks[i-1]
}

func (b *buffer) previous() position {
	p := b.before(func(p position) bool { return p.at >= b.at })
	for g := graphemes.FromBytes(b.data[p.at:b.at]); g.Next() && p.at+len(g.Value()) < b.at; {
		p = p.next(g.Value())
	}
	return p
}

func (b *buffer) rewind(p position) {
	text := b.data[p.at:b.at]
	b.indexLines(text, len(b.rest()))
	b.tail -= len(text)
	copy(b.rest(), text)
	b.position = p
	for len(b.marks) > 0 && b.marks[len(b.marks)-1].at > p.at {
		b.marks = b.marks[:len(b.marks)-1]
	}
	b.prefix = min(b.prefix, b.at)
	for b.suffix < min(len(b.base), len(b.rest())) && b.data[len(b.data)-1-b.suffix] == b.base[len(b.base)-1-b.suffix] {
		b.suffix++
	}
}

// Advance over whole clusters until reaching the desired byte (rounded
// forward after an edit), or up to a display column on a logical line.
func (b *buffer) advance(to position) {
	p := b.position
	g := graphemes.FromBytes(b.rest())
	for p.at < to.at || p.row < to.row || p.row == to.row && p.cells < to.cells {
		if !g.Next() {
			break
		}
		next := p.next(g.Value())
		if p.at >= to.at && p.row == to.row && (next.row != to.row || next.cells > to.cells) {
			break
		}
		p = next
		if p.at >= 512 && (len(b.marks) == 0 || p.at-b.marks[len(b.marks)-1].at >= 512) {
			b.marks = append(b.marks, p)
		}
	}
	copy(b.data[b.at:p.at], b.rest())
	b.tail += p.at - b.at
	b.position = p
	for n := len(b.following); n > 0 && int(b.following[n-1]) >= len(b.rest()); n-- {
		b.following = b.following[:n-1]
	}
	b.suffix = min(b.suffix, len(b.rest()))
	for b.prefix < min(b.at, len(b.base)) && b.data[b.prefix] == b.base[b.prefix] {
		b.prefix++
	}
}

func (b *buffer) left() {
	b.goal = -1
	b.rewind(b.previous())
}

func (b *buffer) right() {
	b.goal = -1
	b.advance(position{at: b.at + 1})
}

func (b *buffer) vertical(delta int) {
	row := min(max(0, b.row+delta), b.row+len(b.following))
	if row == b.row {
		return
	}
	if b.goal < 0 {
		b.goal = b.cells
	}
	if row < b.row {
		b.rewind(b.before(func(p position) bool { return p.row >= row }))
	}
	b.advance(position{row: row, cells: b.goal})
}

func (b *buffer) home() {
	b.goal = -1
	row := b.row
	b.rewind(b.before(func(p position) bool { return p.row >= row }))
	b.advance(position{row: row})
}

func (b *buffer) end() {
	b.goal = -1
	b.advance(position{row: b.row, cells: math.MaxInt})
}

func (b *buffer) start() {
	b.goal = -1
	b.rewind(position{})
}

func (b *buffer) finish() {
	b.goal = -1
	b.advance(position{at: b.at + len(b.rest())})
}

func (b *buffer) insert(text string) error {
	if !utf8.ValidString(text) {
		return errors.New("insert requires valid UTF-8")
	}
	if strings.ContainsAny(text, "\r\n") {
		text = strings.NewReplacer("\r\n", b.eol, "\r", b.eol, "\n", b.eol).Replace(text)
	}
	if len(text) > (16<<20)-b.at-len(b.rest()) {
		return errors.New("insert would exceed the 16 MiB Markdown limit")
	}
	if len(text) != 0 {
		b.replace(text, 0)
	}
	return nil
}

func (b *buffer) backspace() {
	if b.at > 0 {
		b.left()
		b.delete()
	}
}

func (b *buffer) delete() {
	if len(b.rest()) > 0 {
		b.replace("", len(graphemes.FromBytes(b.rest()).First()))
	}
}

func (b *buffer) replace(text string, remove int) {
	b.goal = -1
	end := b.at + len(text)
	b.tail += remove
	b.suffix = min(b.suffix, len(b.rest()))
	if b.tail-b.at < len(text) {
		tail := b.at + max(len(text)+initialGap, len(b.data)/2)
		data := make([]byte, tail+len(b.rest()))
		copy(data, b.data[:b.at])
		copy(data[tail:], b.rest())
		b.data, b.tail = data, tail
	}
	b.tail -= len(text)
	copy(b.rest(), text)
	// Either seam may join clusters (combining marks, ZWJ, flags, even
	// CR followed by LF). Re-segment starting one stop before the edit.
	b.rewind(b.previous())
	b.advance(position{at: end})
}
