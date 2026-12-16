package editor

import (
	"strings"
	"testing"
	"unicode"

	"github.com/rivo/uniseg"
)

func checkCaret(t *testing.T, b *buffer, width, height int, want string) {
	t.Helper()
	v := b.view(width, height)
	if len(v.rows) > height || v.y < 0 || v.y >= len(v.rows) || v.line != v.first+v.y {
		t.Fatalf("caret not visible in %dx%d: %+v", width, height, v)
	}
	for _, row := range v.rows {
		if uniseg.StringWidth(row) > width || strings.IndexFunc(row, unicode.IsControl) >= 0 {
			t.Fatalf("unsafe or overflowing row at width %d: %q", width, row)
		}
	}
	row := v.rows[v.y]
	if got := row[v.offset : v.offset+v.size]; got != want || v.x != uniseg.StringWidth(row[:v.offset]) || v.x >= width {
		t.Fatalf("want caret on %q, got %q at %+v", want, got, v)
	}
}

func TestViewportVerticalMotion(t *testing.T) {
	b := newBuffer([]byte("界\tab\r\nx\n1234e\u0301\r\n"))
	b.right()
	checkCaret(t, b, 10, 2, "→ ")
	b.right()
	checkCaret(t, b, 10, 2, "a")
	b.vertical(1)
	checkCaret(t, b, 3, 1, " ")
	b.vertical(1)
	checkCaret(t, b, 4, 2, "e\u0301")
	b.vertical(1)
	checkCaret(t, b, 1, 1, " ")
	b.vertical(-3)
	checkCaret(t, b, 10, 4, "a")
	v := b.view(10, 4)
	if v.first != 1 || v.column != 3 || v.x != 4 || v.rows[1] != "x" || v.rows[2] != "1234e\u0301" || v.rows[3] != "" {
		t.Fatalf("unexpected lines after resize: %+v", v)
	}
}

func TestViewportControlsAndNarrowCells(t *testing.T) {
	b := newBuffer([]byte("\x1b[2J\u009b\u202e\u2028\x00\t界"))
	checkCaret(t, b, 50, 1, `\x1b`)
	if got := b.view(50, 1).rows[0]; !strings.HasPrefix(got, `\x1b[2J\u009b\u202e\u2028\x00`) {
		t.Fatalf("controls not visible: %q", got)
	}
	checkCaret(t, b, 1, 1, "…")
	b.end()
	b.left()
	checkCaret(t, b, 1, 1, "…")
	checkCaret(t, b, 2, 1, "界")
	b.left()
	checkCaret(t, b, 4, 1, "→  ")
	b = newBuffer([]byte("…abc"))
	if got := b.view(4, 1).rows[0]; got != "…abc" {
		t.Fatalf("literal ellipsis hid following text: %q", got)
	}
}

func TestViewportScrollLargeLines(t *testing.T) {
	long := strings.Repeat("a界e\u0301", 3000)
	src := long + "\r\n" + long + "!\nlast"
	b := newBuffer([]byte(src))
	b.vertical(1)
	b.end()
	b.left()
	checkCaret(t, b, 5, 2, "!")
	if got := b.view(5, 2).rows[1]; got != "a界e\u0301!" {
		t.Fatalf("horizontal scroll split a grapheme: %q", got)
	}
	b.backspace()
	typeText(t, b, "o\u0302")
	checkCaret(t, b, 3, 1, "!")
	b.finish()
	checkCaret(t, b, 8, 3, " ")
	b.home()
	checkCaret(t, b, 3, 2, "l")
	b.vertical(-2)
	checkCaret(t, b, 1, 1, "a")
	if got := string(b.bytes()); got != strings.Replace(src, "e\u0301!", "o\u0302!", 1) {
		t.Fatal("moving across edits or resizing changed the source")
	}
}
