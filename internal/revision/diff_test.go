package revision

import (
	"reflect"
	"strings"
	"testing"
)

func TestDiffExactLines(t *testing.T) {
	const head = "# Plan\r\n"
	const diagram = "```mermaid\nflowchart LR\n"
	before := head + "Café  \r\n" + diagram + "A --> B\n```\n"
	after := head + "Café\t\n" + diagram + "A --> C\n```"
	want := []Hunk{{Before: 1, After: 1, Blocks: []Block{
		{"context", head}, {"remove", "Café  \r\n"}, {"add", "Café\t\n"},
		{"context", diagram}, {"remove", "A --> B\n```\n"}, {"add", "A --> C\n```"},
	}}}
	if got := Diff([]byte(before), []byte(after)); !reflect.DeepEqual(got, want) {
		t.Fatalf("source changes: %#v", got)
	}
}

func TestDiffSeparatedHunks(t *testing.T) {
	gap := "a\nb\nc\nd\ne\nf\ng\n"
	before := "keep\n" + gap + "old\n"
	after := "first\nsecond\nkeep\n" + gap + "new\n"
	want := []Hunk{
		{1, 1, []Block{{"add", "first\nsecond\n"}, {"context", "keep\na\nb\n"}}},
		{6, 8, []Block{{"context", "e\nf\ng\n"}, {"remove", "old\n"}, {"add", "new\n"}}},
	}
	if got := Diff([]byte(before), []byte(after)); !reflect.DeepEqual(got, want) {
		t.Fatalf("incorrect context or numbering after insert: %#v", got)
	}
}

func TestDiffDivergentReplacement(t *testing.T) {
	left := strings.Repeat("removed\n", 100000)
	right := strings.Repeat("added\n", 100000) + "last"
	d := Diff([]byte("same\n"+left), []byte("same\n"+right))
	if len(d) != 1 || !reflect.DeepEqual(d[0].Blocks, []Block{{"context", "same\n"}, {"remove", left}, {"add", right}}) {
		t.Fatal("large divergent files lost changes or common context")
	}
}

// Replaying just the hunks must reconstruct the other exact file, even with
// repeated lines and independent insertions and deletions in the same hunk.
func TestDiffRoundTrip(t *testing.T) {
	sources := []string{"", "\n", "\n\n", "\r", "\r\n", "one\ntwo\none\n", "two\none\ntwo", "one\n\ntwo\n", "two\n\none\n", "one\n" + strings.Repeat("z\n", 20) + "one\n", "two\n" + strings.Repeat("z\n", 20) + "two"}
	for _, before := range sources {
		for _, after := range sources {
			left, right := before, after
			l, r := 1, 1
			for _, h := range Diff([]byte(before), []byte(after)) {
				for l < h.Before {
					line, rest, ok := strings.Cut(left, "\n")
					if !ok || !strings.HasPrefix(right, line+"\n") {
						t.Fatalf("%q → %q: omitted a difference at line %d", before, after, l)
					}
					left, right = rest, right[len(line)+1:]
					l++
					r++
				}
				if h.Before != l || h.After != r {
					t.Fatalf("%q → %q: hunk out of sequence: %+v", before, after, h)
				}
				for _, b := range h.Blocks {
					if b.Kind != "add" {
						if !strings.HasPrefix(left, b.Text) {
							t.Fatalf("%q → %q: unexpected before block %+v", before, after, b)
						}
						left = left[len(b.Text):]
						l += strings.Count(b.Text, "\n")
					}
					if b.Kind != "remove" {
						if !strings.HasPrefix(right, b.Text) {
							t.Fatalf("%q → %q: unexpected after block %+v", before, after, b)
						}
						right = right[len(b.Text):]
						r += strings.Count(b.Text, "\n")
					}
				}
			}
			if left != right {
				t.Fatalf("%q → %q left unmatched %q / %q", before, after, left, right)
			}
		}
	}
}
