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
		{"replace styled text", "Some *old* here\n", "Some **new** here\n",
			[]string{"Change 1 · changed · see source"}, []string{"old"}, "new"},
		{"replace text spanning entities", "1&#46;2&#46;3\n", "1.9.3\n",
			[]string{"Change 1 · changed · see source"}, []string{".2."}, ".9."},
		{"add text spanning entities", "1.9.3\n", "1&#46;2&#46;3\n",
			[]string{"Change 1 · changed · see source"}, []string{".9."}, ".2."},
		{"escaped markup remains text", "old\n", "&lt;script&gt;&amp;\n",
			[]string{"Change 1 · changed · see source"}, []string{"old"}, "<script>&"},
		{"replace link and heading", "[old](hidden&#46;path)\n# Before\n", "[new](other)\n# After\n",
			[]string{"Change 1 · changed · see source"}, []string{"old\nBefore"}, "newAfter"},
		{"remove fenced line", "```\na\nb\nc\n```\n", "```\na\nc\n```\n",
			[]string{"Change 1 · removed"}, []string{"b\n"}, ""},
		{"replace fenced text with spacing", "```\nfoo\nbar\n```\n", "```\nfoo  \nbaz  \n```\n",
			[]string{"Change 1 · changed"}, []string{"\nbar"}, "  baz  "},
		{"remove formatted document", "**bold** [guide](destination)", "",
			[]string{"Change 1 · removed · see source"}, []string{"bold guide"}, ""},
		{"remove before heading", "Done\n\n# Heading\n", "# Heading\n",
			[]string{"Change 1 · removed"}, []string{"Done\n"}, ""},
		{"diagram source", "a\n\n" + diagram, "a\n\n" + strings.Replace(diagram, "B", "C", 1),
			[]string{"Change 1 · changed · see source"}, nil, "C"},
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
					removed = append(removed, strings.TrimPrefix(text(n), "Removed "))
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

func TestRemovalAtMappedEndpoint(t *testing.T) {
	for _, tc := range []struct{ old, want string }{
		{"old", "old"},
		{"**bold** [guide](destination)", "bold guide"},
		{"**bold** [guide][ref]", "bold guide"},
		{"**R&amp;D** [guide](hidden&#46;path)", "R&D guide"},
	} {
		const tail = "\n\n# Heading\n\n[ref]: hidden\n"
		var c revision.Comparison
		c.Before.Markdown = []byte("A " + tc.old + tail)
		c.After.Markdown = []byte("A" + tail)
		c.Hunks, c.Inline = revision.Changes(c.Before.Markdown, c.After.Markdown)
		doc, err := html.Parse(strings.NewReader(string(inlineComparison(c).View)))
		if err != nil {
			t.Fatal(err)
		}
		var removed, parent string
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && n.Data == "del" {
				removed = strings.TrimSpace(strings.TrimPrefix(text(n), "Removed "))
				parent = n.Parent.Data
			}
		}
		if parent != "p" || removed != tc.want {
			t.Errorf("deleting %q: got %q in <%s>, want %q in paragraph", tc.old, removed, parent, tc.want)
		}
	}
}

func TestInlineNewlineLabel(t *testing.T) {
	for _, tc := range []struct{ before, after, want string }{
		{"the old plan\n", "the new plan\n", "old|new"},
		{"the old plan", "the new plan", "old|new"},
		{"the old", "the new\n", "old [no final newline]|new\\n\n"},
		{"the old\n", "the new", "old\\n\n|new [no final newline]"},
	} {
		var c revision.Comparison
		c.Before.Markdown, c.After.Markdown = []byte(tc.before), []byte(tc.after)
		c.Hunks, c.Inline = revision.Changes(c.Before.Markdown, c.After.Markdown)
		var blocks []string
		for n := range document(t, c).Descendants() {
			if id(n) == "c1" {
				for sub := range n.Descendants() {
					if sub.Type == html.ElementNode && sub.Data == "pre" {
						blocks = append(blocks, text(sub))
					}
				}
			}
		}
		if got := strings.Join(blocks, "|"); got != tc.want {
			t.Errorf("%q → %q: got %q, want %q", tc.before, tc.after, got, tc.want)
		}
	}
}

func TestSourceOnlyChange(t *testing.T) {
	for _, c := range []struct{ before, after string }{
		{"[Read](old) next.\n", "[Read]() next.\n"},
		{"[Read]() next.\n", "[Read](old) next.\n"},
		{"a &amp; b\n", "a & b\n"},
		{"a &eacute; b\n", "a é b\n"},
		{"a é b\n", "a &eacute; b\n"},
		{"1&#46;2&#46;3\n", "1.2.3\n"},
		{"1&#46;&#46;2&#46;&#46;3\n", "1..2..3\n"},
		{"1.2.3\n", "1&#x2E;2&period;3\n"},
		{"a&eacute;b&eacute;c\n", "aébéc\n"},
		{"a &amp; b &amp; c\n", "a & b & c\n"},
		{"1\\.2\\.3\n", "1.2.3\n"},
		{"[1&#46;2&#46;3](old)\n\n# Heading\n", "[1.2.3](new)\n\n# Heading\n"},
		{"Some *text* here\n", "Some **text** here\n"},
		{"one  \ntwo\n", "one\ntwo\n"},
		{"```\nfoo\nbar\n```\n", "```\nfoo  \nbar  \n```\n"},
		{"```\nfoo  \nbar  \n```\n", "```\nfoo\nbar\n```\n"},
		{"```\nfoo\r\nbar\r\nbaz\r\n```\r\n", "```\nfoo\t\r\nbar  \r\nbaz\t\r\n```\r\n"},
		{"```\nfoo\nbar\n```\n", "```\nfoo\u2003\nbar\u2003\n```\n"},
		{"```\nfoo\n```\n", "```\nfoo\u2003\n```\n"},
		{"one&#46;two\nthree\n", "one.two  \nthree  \n"},
		{"[Read](destination) old\n\n# Heading\n", "[Read](destination)\n\n# Heading\n"},
	} {
		var cmp revision.Comparison
		cmp.Before.Markdown, cmp.After.Markdown = []byte(c.before), []byte(c.after)
		cmp.Hunks, cmp.Inline = revision.Changes(cmp.Before.Markdown, cmp.After.Markdown)
		v := inlineComparison(cmp)
		if len(v.Changes) != 1 || !v.Changes[0].SourceOnly || v.View != v.AfterView {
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
