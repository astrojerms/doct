package editor

import (
	"bytes"
	"strings"
	"testing"
)

func typeText(t *testing.T, b *buffer, text string) {
	t.Helper()
	if err := b.insert(text); err != nil {
		t.Fatal(err)
	}
}

func TestBufferCorrectParagraph(t *testing.T) {
	const original = "# Café \t\r\n\r\n界 e\u0301 wrng  \n\tending"
	src := []byte(original)
	b := newBuffer(src)
	b.vertical(2)
	for range 6 {
		b.right()
	}
	typeText(t, b, "o")
	want := strings.Replace(original, "wrng", "wrong", 1)
	if got := string(b.bytes()); got != want || !b.dirty() || string(src) != original {
		t.Fatalf("draft %q, dirty %t, original %q", got, b.dirty(), src)
	}
	b.finish()
	b.start()
	b.saved(b.bytes())
	b.vertical(2)
	b.home()
	b.delete()
	typeText(t, b, "洲")
	if !b.dirty() {
		t.Fatal("same-length substitution reported clean")
	}
	b.backspace()
	typeText(t, b, "界")
	if b.dirty() || string(b.bytes()) != want {
		t.Fatal("reversed edit did not restore the saved snapshot")
	}
}

func TestBufferPasteAndBreaks(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n", "\r"} {
		b := newBuffer([]byte("a" + eol + "b"))
		b.end()
		typeText(t, b, "\n")
		typeText(t, b, "1\r2\r\n3\n\t\x13\x11\x1b[31m")
		want := strings.Join([]string{"a", "1", "2", "3", "\t\x13\x11\x1b[31m", "b"}, eol)
		if got := string(b.bytes()); got != want {
			t.Fatalf("paste with %q: got %q, want %q", eol, got, want)
		}
		b.right()
		v := b.view(20, 3)
		if v.total != 6 || v.line != 6 || v.column != 1 {
			t.Fatalf("after %q: %+v", eol, v)
		}
		b.backspace()
		if got := string(b.bytes()); got != strings.TrimSuffix(want, eol+"b")+"b" {
			t.Fatalf("backspace left a partial %q: %q", eol, got)
		}
	}
}

func TestBufferJoinedClusters(t *testing.T) {
	for _, tc := range []struct{ left, insert, right string }{
		{"e", "", "\u0301"},
		{"👩", "\u200d", "💻"},
		{"🇬", "", "🇧"},
		{"\r", "", "\n"},
	} {
		// Remove the separator between two clusters, then complete the
		// join where necessary. A tab breaks even a combining sequence.
		b := newBuffer([]byte(tc.left + "\t" + tc.right + "!"))
		b.right()
		b.delete()
		typeText(t, b, tc.insert)
		b.backspace()
		if got := string(b.bytes()); got != "!" || b.view(10, 2).total != 1 {
			t.Errorf("backspace after joining %q left %q", tc, got)
		}
	}
	b := newBuffer([]byte("🇺🇸🇨🇦!"))
	typeText(t, b, "🇬")
	b.backspace()
	b.delete()
	if got := string(b.bytes()); got != "🇦!" {
		t.Fatalf("regional indicators did not regroup: %q", got)
	}
}

func TestBufferLargePasteBetweenLines(t *testing.T) {
	b := newBuffer([]byte("before\r\nend\r\nafter"))
	b.vertical(1)
	part := strings.Repeat("界\n", 2048)
	typeText(t, b, part)
	typeText(t, b, "the ")
	b.vertical(-2049)
	if got := b.view(12, 2).line; got != 1 {
		t.Fatalf("lost previous lines after paste: line %d", got)
	}
	b.vertical(2049)
	b.home()
	if got := b.view(12, 1).rows[0]; got != "the end" {
		t.Fatalf("lost suffix after paste: %q", got)
	}
	if got := string(b.bytes()); got != "before\r\n"+strings.Repeat("界\r\n", 2048)+"the end\r\nafter" {
		t.Fatal("paste lost or normalized surrounding text")
	}
}

func TestBufferRejectsInvalidInsertAtomically(t *testing.T) {
	b := newBuffer([]byte("abc"))
	b.right()
	if b.insert("ok\xff") == nil || b.insert(strings.Repeat("x", 16<<20)) == nil {
		t.Fatal("accepted invalid or oversized insert")
	}
	if !bytes.Equal(b.bytes(), []byte("abc")) || b.dirty() || b.view(10, 1).column != 2 {
		t.Fatal("refused insert changed the draft or caret")
	}
}

func TestBufferEmptyDocument(t *testing.T) {
	b := newBuffer(nil)
	b.backspace()
	b.delete()
	b.left()
	b.right()
	typeText(t, b, "ab\r\n")
	if got := string(b.bytes()); got != "ab\n" {
		t.Fatalf("new document: %q", got)
	}
	b.start()
	for range 3 {
		b.delete()
	}
	if b.dirty() || len(b.bytes()) != 0 || b.view(1, 1).rows[0] != " " {
		t.Fatal("could not return to empty clean buffer")
	}
}
