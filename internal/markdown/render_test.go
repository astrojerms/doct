package markdown

import (
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type run struct {
	start int
	text  string
}

// Decode the renderer's text and entities rather than comparing serialized
// HTML lengths. Every mapped run must be a single nonempty text node.
func mapped(t *testing.T, fragment string) []run {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(fragment))
	var runs []run
	for {
		token, err := d.Token()
		if err == io.EOF {
			return runs
		}
		if err != nil {
			t.Fatal(err)
		}
		e, ok := token.(xml.StartElement)
		if !ok || e.Name.Local != "span" {
			continue
		}
		if len(e.Attr) != 1 || e.Attr[0].Name.Local != "data-start" {
			t.Fatalf("unexpected span attributes: %v", e.Attr)
		}
		start, err := strconv.Atoi(e.Attr[0].Value)
		if err != nil {
			t.Fatal(err)
		}
		token, err = d.Token()
		text, ok := token.(xml.CharData)
		if err != nil || !ok || len(text) == 0 {
			t.Fatalf("missing text at %d: %v, %v", start, token, err)
		}
		runs = append(runs, run{start, string(text)})
		token, err = d.Token()
		if err != nil || token != e.End() {
			t.Fatalf("nested markup at %d: %v, %v", start, token, err)
		}
	}
}

func TestSourceSpans(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		tags         []string
		want         []run
	}{
		{"unicode and repeats", "# é 👩‍💻\r\n\r\né **e\u0301**\r\n[é](u)",
			[]string{"<h1>", "<p>", "<strong>", "<a>"},
			[]run{{2, "é 👩‍💻"}, {20, "é "}, {25, "e\u0301"}, {33, "é"}}},
		{"across markup", "A *ok*\r\n[go](u) \\! Z",
			[]string{"<em>", "<a>"},
			[]run{{0, "A "}, {3, "ok"}, {9, "go"}, {15, " "}, {18, " Z"}}},
		{"tabs", "a\tb\n界\tx", nil,
			[]run{{0, "a\tb"}, {4, "界\tx"}}},
		{"inline code", "`x\r\ny` and `<&>`", []string{"<code>", "</span> <span"},
			[]run{{1, "x"}, {4, "y"}, {6, " and "}, {12, "<&>"}}},
		{"unclosed fence", "```\r\nα<&\r\nβ", []string{"<pre><code>", "</span>\n</code>"},
			[]run{{5, "α<&"}, {11, "β"}}},
		{"nested list", "> 3. `é`\n> 4. *two*", []string{"<blockquote>", `<ol start="3">`, "<li>"},
			[]run{{6, "é"}, {16, "two"}}},
		{"table", "| a | b |\r\n|---|---|\r\n| a | b |", []string{"<table>", "<th>", "<td>"},
			[]run{{2, "a"}, {6, "b"}, {24, "a"}, {28, "b"}}},
		{"autolink", "<https://example.org/?a=&amp;>", []string{"<a>"},
			[]run{{1, "https://example.org/?a=&amp;"}}},
		{"transforms", "a &amp; b \\* c\x00d\re", []string{"</span>&amp;<span", "</span>*<span", "\ufffd"},
			[]run{{0, "a "}, {7, " b "}, {12, " c"}, {15, "d"}, {17, "e"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fragment := Render([]byte(tc.source))
			for _, tag := range tc.tags {
				if !strings.Contains(fragment, tag) {
					t.Errorf("missing %q in %s", tag, fragment)
				}
			}
			got := mapped(t, fragment)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v in %s", got, tc.want, fragment)
			}
			for _, r := range got {
				if !strings.HasPrefix(tc.source[r.start:], r.text) {
					t.Errorf("%q not at byte %d", r.text, r.start)
				}
			}
		})
	}
}

func TestWideSparseTableKeepsMappedText(t *testing.T) {
	header := strings.Repeat("a|", 95) + "a"
	delimiter := strings.Repeat("---|", 95) + "---"
	source := header + "\r\n" + delimiter + "\r\nx\r\nx\r\nlast"
	fragment := Render([]byte(source))
	if strings.Contains(fragment, "<table>") {
		t.Fatal("expanded a wide sparse table instead of keeping its text")
	}
	want := []run{
		{0, header},
		{len(header) + 2, delimiter},
		{len(source) - len("x\r\nx\r\nlast"), "x"},
		{len(source) - len("x\r\nlast"), "x"},
		{len(source) - len("last"), "last"},
	}
	if got := mapped(t, fragment); !slices.Equal(got, want) {
		t.Fatalf("lost text or offsets: got %v, want %v", got, want)
	}
}

func TestCommentFormattingIsPassiveAndUnmapped(t *testing.T) {
	source := "**bold** *emphasis* `x < y` [label](javascript:evil) ![alt](https://invalid.test/pixel)\n\n" +
		"before <button data-start=\"5\">click</button> <https://example.org/?a=&amp;>\n\n" +
		"<script>\nalert('&amp;')\n</script>\n\n" +
		"```js\"onload=evil\n</code><img>\n```\n\n- [x] item"
	fragment := Comment([]byte(source))
	for _, want := range []string{
		"<strong>bold</strong>", "<em>emphasis</em>", "<code>x &lt; y</code>", "label alt",
		"&lt;button data-start=", "&gt;click&lt;/button&gt;", "https://example.org/?a=&amp;amp;",
		"&lt;script&gt;\nalert(", "&amp;amp;", "&lt;/script&gt;",
		"<pre><code>&lt;/code&gt;&lt;img&gt;", "[x] item",
	} {
		if !strings.Contains(fragment, want) {
			t.Errorf("missing %q in %s", want, fragment)
		}
	}
	for _, forbidden := range []string{"<span", "<a", "<button", "<input", "<img", "<script", "evil", "invalid.test", "class="} {
		if strings.Contains(fragment, forbidden) {
			t.Errorf("unexpected %q in %s", forbidden, fragment)
		}
	}
}

func TestInertHTML(t *testing.T) {
	source := `<script>evil()</script>

before <span data-start="777" onclick="evil()">inside</span> <img src="//evil">

[label](javascript:evil) ![alt](https://evil/track) [file](file:///evil)

<javascript:alert(1)> &#60;iframe&#62;` + "\n\n```x\"onload=evil\n</code><img>\n```"
	fragment := Render([]byte(source))
	for _, forbidden := range []string{"evil", "777", "<script", "<img", "<iframe", "href=", "src=", "onclick=", "onload="} {
		if strings.Contains(fragment, forbidden) {
			t.Errorf("unsafe %q in %s", forbidden, fragment)
		}
	}
	for _, visible := range []string{"inside", "label", "alt", "file", "javascript:alert(1)", "&lt;<span", "iframe</span>&gt;", "&lt;/code&gt;&lt;img&gt;"} {
		if !strings.Contains(fragment, visible) {
			t.Errorf("missing %q in %s", visible, fragment)
		}
	}
}
