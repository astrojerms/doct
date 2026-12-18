package revisionhtml

import (
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
	"golang.org/x/net/html"
)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// The inline view keeps the mapping contract: every span[data-start] still
// holds exactly the source bytes at its offset, so selections target current
// bytes, and removed text never sits in a mapped run.
func TestInlineView(t *testing.T) {
	diagram := "```mermaid\nflowchart LR\nA --> B\n```\n"
	cases := []struct {
		name, before, after string
		labels              []string
		removed             []string // text of each removed run
		added               string   // all ins text, concatenated
	}{
		{"replace a word", "# Plan\n\nShip the old plan.\n", "# Plan\n\nShip the new plan.\n",
			[]string{"Change 1 · changed"}, []string{"old"}, "new"},
		{"insert a paragraph", "one\n\nthree\n", "one\n\ntwo\n\nthree\n",
			[]string{"Change 1 · added"}, nil, "two"},
		{"delete the final paragraph", "one\n\ntwo\n", "one\n",
			[]string{"Change 1 · removed"}, []string{"\ntwo\n"}, ""},
		{"remove everything", "a\nb\n", "",
			[]string{"Change 1 · removed"}, []string{"a\nb\n"}, ""},
		{"fill an empty file", "", "hello\n",
			[]string{"Change 1 · added"}, nil, "hello"},
		{"unicode and crlf", "Café olé\r\nnext\r\n", "Café olé!\r\nnext\r\n",
			[]string{"Change 1 · added"}, nil, "!"},
		{"syntax only", "Some *text* here\n", "Some **text** here\n",
			[]string{"Change 1 · changed · see source"}, []string{"text"}, "text"},
		{"diagram source", "a\n\n" + diagram, "a\n\n" + strings.Replace(diagram, "B", "C", 1),
			[]string{"Change 1 · changed · see source"}, []string{"B"}, "C"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var cmp revision.Comparison
			cmp.Before.Markdown, cmp.After.Markdown = []byte(c.before), []byte(c.after)
			cmp.Hunks, cmp.Inline = revision.Changes(cmp.Before.Markdown, cmp.After.Markdown)
			view := inlineComparison(cmp).View
			doc, err := html.Parse(strings.NewReader(string(view)))
			if err != nil {
				t.Fatal(err)
			}
			var labels, removed []string
			var added strings.Builder
			for n := range doc.Descendants() {
				if n.Type != html.ElementNode {
					continue
				}
				switch {
				case n.Data == "span" && attr(n, "data-start") != "":
					start, _ := strconv.Atoi(attr(n, "data-start"))
					got := text(n)
					if !strings.HasPrefix(c.after[start:], got) || got == "" {
						t.Errorf("run %d holds %q", start, got)
					}
					for p := n.Parent; p != nil; p = p.Parent {
						if p.Data == "del" {
							t.Errorf("removed text in a mapped run")
						}
					}
				case n.Data == "span" && attr(n, "id") != "":
					labels = append(labels, text(n))
				case n.Data == "del":
					removed = append(removed, strings.TrimPrefix(text(n), "Removed source "))
				case n.Data == "ins":
					added.WriteString(text(n))
				}
			}
			if strings.Join(labels, "|") != strings.Join(c.labels, "|") ||
				strings.Join(removed, "|") != strings.Join(c.removed, "|") || added.String() != c.added {
				t.Fatalf("labels %q, removed %q, added %q", labels, removed, added.String())
			}
		})
	}
}

func TestSourceOnlyChange(t *testing.T) {
	for _, c := range []struct{ before, after string }{
		{"[Read](old) next.\n", "[Read]() next.\n"},
		{"[Read]() next.\n", "[Read](old) next.\n"},
		{"a &amp; b\n", "a & b\n"},
		{"one  \ntwo\n", "one\ntwo\n"},
	} {
		var cmp revision.Comparison
		cmp.Before.Markdown, cmp.After.Markdown = []byte(c.before), []byte(c.after)
		cmp.Hunks, cmp.Inline = revision.Changes(cmp.Before.Markdown, cmp.After.Markdown)
		v := inlineComparison(cmp)
		if len(v.Changes) != 1 || !v.Changes[0].Hidden || strings.Contains(string(v.View), "change-tag") {
			t.Errorf("%q → %q: expected source fallback, not a position in prose: %+v, %s", c.before, c.after, v.Changes, v.View)
		}
	}
}

func TestInlineViewCoarse(t *testing.T) {
	before := strings.Repeat("removed line\n", 70000)
	after := strings.Repeat("added line\n", 70000)
	var c revision.Comparison
	c.Before.Markdown, c.After.Markdown = []byte(before), []byte(after)
	c.Hunks, c.Inline = revision.Changes(c.Before.Markdown, c.After.Markdown)
	v := inlineComparison(c)
	if len(v.Changes) != 1 || !v.Changes[0].Coarse || !strings.Contains(string(v.View), "Change 1 · changed · coarse") {
		t.Fatalf("coarse change not labeled: %+v", v.Changes[0].InlineEdit)
	}
}
