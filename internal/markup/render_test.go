package markup

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
)

type run struct {
	start int
	text  string
}

// Parse as part of the host page, not as XML: HTML error recovery can move
// text outside its parent or change the order of otherwise valid mappings.
func inspect(t *testing.T, source, fragment string) (string, []string, []run) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(`<!doctype html><body><article>` + fragment + `</article><aside>review</aside></body>`))
	if err != nil {
		t.Fatal(err)
	}
	body := doc.LastChild.LastChild
	article, aside := body.FirstChild, body.LastChild
	if article.Data != "article" || article.NextSibling != aside || aside.Data != "aside" || aside.FirstChild.Data != "review" {
		t.Fatalf("fragment escaped the document container: %s", fragment)
	}
	var visible strings.Builder
	var tags []string
	var runs []run
	end := 0
	for node := range article.Descendants() {
		switch node.Type {
		case html.TextNode:
			visible.WriteString(node.Data)
		case html.ElementNode:
			if node.Data != "span" {
				if len(node.Attr) != 0 {
					t.Fatalf("unexpected attributes on %s: %v", node.Data, node.Attr)
				}
				tags = append(tags, node.Data)
				continue
			}
			if len(node.Attr) != 1 || node.Attr[0].Key != "data-start" {
				t.Fatalf("unexpected span attributes: %v", node.Attr)
			}
			text := node.FirstChild
			if text == nil || text.Type != html.TextNode || text.NextSibling != nil || text.Data == "" {
				t.Fatalf("expected a single text node in mapped span: %s", fragment)
			}
			start, err := strconv.Atoi(node.Attr[0].Val)
			if err != nil || start < end || start > len(source) || !strings.HasPrefix(source[start:], text.Data) {
				t.Fatalf("invalid or out-of-order mapping %d:%q in %q", start, text.Data, source)
			}
			end = start + len(text.Data)
			runs = append(runs, run{start, text.Data})
		default:
			t.Fatalf("unexpected node %v", node)
		}
	}
	return visible.String(), tags, runs
}

func TestHTMLSourceSpans(t *testing.T) {
	for _, tc := range []struct {
		name, source, visible string
		runs                  []run
	}{
		{
			"unicode and duplicates",
			"\ufeff<P>é &amp; go <strong>go</strong> 👩‍💻 e\u0301</p>",
			"é & go go 👩‍💻 e\u0301",
			[]run{{6, "é "}, {14, " go "}, {26, "go"}, {37, " 👩‍💻 e\u0301"}},
		},
		{
			"normalized bytes",
			"<pre>α\r\nβ\r\tγ\nδ\x00x\xffy�</pre>",
			"α\nβ\n\tγ\nδ�x�y�",
			[]run{{5, "α"}, {9, "β"}, {12, "\tγ\nδ"}, {19, "x"}, {21, "y�"}},
		},
		{
			"entities are gaps",
			"a&#x1F600;b&#128;c&#0;d&NotEqualTilde;e",
			"a😀b€c�d≂\u0338e",
			[]run{{0, "a"}, {10, "b"}, {17, "c"}, {22, "d"}, {38, "e"}},
		},
		{
			"legacy and malformed references",
			"a&amp b&#65!&notit; &bogus; R&D < 5",
			"a& bA!¬it; &bogus; R&D < 5",
			[]run{{0, "a"}, {5, " b"}, {11, "!"}, {19, " &bogus; R&D < 5"}},
		},
		{
			"escaped markup is text",
			"&lt;script&gt;&amp;lt;&#13;!",
			"<script>&lt;\r!",
			[]run{{4, "script"}, {19, "lt;"}, {27, "!"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := []byte(tc.source)
			fragment := Render("notes.HtM", source)
			if string(source) != tc.source {
				t.Fatal("renderer changed the source")
			}
			visible, _, runs := inspect(t, tc.source, fragment)
			if visible != tc.visible || !slices.Equal(runs, tc.runs) {
				t.Fatalf("got %q, %#v; want %q, %#v", visible, runs, tc.visible, tc.runs)
			}
		})
	}
}

func TestPassiveHTML(t *testing.T) {
	source := `<!doctype html><html><head><title>hidden</title><base href="//bad"><meta http-equiv=refresh content="0;url=//bad"><link rel=stylesheet href=bad><STYLE>hidden</STYLE></head>` +
		`<body onload="bad()"><h2 id=bad>Heading</h2><!--hidden--><p style="background:url(bad)"><a href="javascript:bad()" ping="//bad" target=_top>label</a>` +
		`<img srcset="//bad" onerror="bad()"><span data-start="0" class=bad>text</span><br><em>here</em></p>` +
		`<ScRiPt src="//bad">hidden</ScRiPt><iframe srcdoc=bad>hidden</iframe><svg><foreignObject><p>hidden</p></foreignObject></svg>` +
		`<math><mi>hidden</mi></math><object data=bad><object>hidden</object>hidden</object><embed src=bad><video poster=bad>hidden</video>` +
		`<template><script>hidden</script>hidden</template><form action=bad><input autofocus><button>hidden</button><textarea>hidden</textarea></form>` +
		`<blockquote><pre><code>safe</code></pre></blockquote><hr><ol><li>one<li>two</ol></body></html>`
	visible, tags, _ := inspect(t, source, Render("notes.HTML", []byte(source)))
	want := "h2 p a br em blockquote pre code hr ol li li"
	if visible != "Headinglabeltextheresafeonetwo" || strings.Join(tags, " ") != want {
		t.Fatalf("unexpected text %q or structure %v", visible, tags)
	}
}

func TestTableSourceOrder(t *testing.T) {
	source := "<table>\n<caption>Title</caption>\n<thead><tr><th>Col A<th>Col B</thead>\n<tbody>\n<tr><td>α</td> <td>β</td>\n<tr><td>γ<td>δ</table>after"
	visible, tags, runs := inspect(t, source, Render("table.html", []byte(source)))
	if visible != "TitleCol ACol Bαβγδafter" || len(runs) != 8 || strings.Join(tags, " ") != "table caption thead tr th th tbody tr td td tr td td" {
		t.Fatalf("lost table content or structure: %q %v %v", visible, tags, runs)
	}
}

func TestMalformedHTML(t *testing.T) {
	for _, tc := range []struct{ source, visible string }{
		{`</article></main><p>before<b>bold</p>after</b><img src="`, "beforeboldafter"},
		{`<p>safe<script/>hidden</script>after<style>hidden`, "safeafter"},
		{`<svg/><p>safe</p><iframe>hidden<p>hidden</p>`, "safe"},
		{`<svg><script href="//bad"/><title/></svg><p>after</p>`, "after"},
		{`<a href=bad>go</a><!-- truncated <script>`, "go"},
		{strings.Repeat("<div>", 1000) + "deep" + strings.Repeat("</div>", 1000) + "after", "deepafter"},
	} {
		visible, _, runs := inspect(t, tc.source, Render("bad.html", []byte(tc.source)))
		if visible != tc.visible || len(runs) == 0 {
			t.Fatalf("unexpected visible content %q or mappings %v", visible, runs)
		}
	}
}

func TestMarkdownPassthrough(t *testing.T) {
	source := []byte("# Heading\n\n**strong**\n\n<script>bad()</script>")
	want := markdown.Render(source)
	for _, path := range []string{"notes.md", "file.html.md", "dir.htm/README", "notes.txt"} {
		if got := Render(path, source); got != want {
			t.Errorf("%s: expected Markdown output, got %q", path, got)
		}
	}
}
