package markup

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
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
	return inspectProjection(t, source, fragment, nil)
}

func inspectProjection(t *testing.T, source, fragment string, check func(*html.Node)) (string, []string, []run) {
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
			mapped := node.Data == "span" && node.FirstChild != nil && len(node.Attr) == 1 && node.Attr[0].Key == "data-start"
			if !mapped {
				if check != nil {
					check(node)
				} else if node.Data == "span" || len(node.Attr) != 0 {
					t.Fatalf("unexpected attributes on %s: %v", node.Data, node.Attr)
				}
				if node.Data != "span" {
					tags = append(tags, node.Data)
				}
				continue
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

func TestHTMLAfterSkippedForeignContent(t *testing.T) {
	for _, tc := range []struct{ name, skipped string }{
		{"button icon", `<button><svg><title/></svg></button>`},
		{"foreign raw names", `<template><math><script/><style/><textarea/><plaintext>é</plaintext></math></template>`},
		{"nested roots", `<object><object><svg><svg><title/></svg><script/></svg></object>hidden</object>`},
		{"mixed roots", `<canvas><math><svg/><svg><style/></svg><title/></math><svg><title/></svg></canvas>`},
		{"return to HTML", `<button><svg><title/></svg><script/></button>hidden</script></button>`},
		{"empty roots", `<template><math/><svg/><textarea/></template>hidden</textarea></template>`},
		{"SVG integration", `<svg><foreignObject><script/></svg>hidden</script><math><title/></math></foreignObject><title/></svg>`},
		{"MathML integration", `<math><mtext><style/></math>hidden</style><svg><title/></svg></mtext><script/></math>`},
		{"nested SVG title", `<button><svg><title><svg><title/></svg></title><style/></svg></button>`},
		{"MathML annotation", `<math><annotation-xml id="a" encoding="Text/HTML"><script/></math>hidden</script></annotation-xml><title/></math>`},
		{"MathML non-HTML children", `<math><mi><mglyph><style/></mglyph></mi><annotation-xml encoding="text/plain"><title/></annotation-xml></math>`},
		{"foreign CDATA", `<button><svg><![CDATA[> </svg></button>hidden]]><title/></svg></button>`},
		{"deep nesting", `<video>` + strings.Repeat(`<svg><math>`, 150) + strings.Repeat(`<title/></math><script/></svg>`, 150) + `</video>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.skipped + `<h1>Budget</h1><p>Approved</p>`
			visible, tags, runs := inspect(t, source, Render("report.html", []byte(source)))
			want := []run{
				{len(tc.skipped) + len("<h1>"), "Budget"},
				{len(tc.skipped) + len("<h1>Budget</h1><p>"), "Approved"},
			}
			if visible != "BudgetApproved" || strings.Join(tags, " ") != "h1 p" || !slices.Equal(runs, want) {
				t.Fatalf("got text %q, tags %v, mappings %v; want only heading and paragraph at %v", visible, tags, runs, want)
			}
		})
	}
}

func TestOmittedParagraphEnds(t *testing.T) {
	const paragraph = "<p>Noté."
	source := strings.Repeat(paragraph, 128) + "<h2>Totals</h2><table><tr><td>12<td>34</table>"
	fragment := Render("report.html", []byte(source))
	_, tags, runs := inspect(t, source, fragment)
	if strings.Join(tags, " ") != strings.Repeat("p ", 128)+"h2 table tbody tr td td" {
		t.Fatalf("expected sibling paragraphs, heading and table, got %v", tags)
	}
	if len(runs) != 131 {
		t.Fatalf("unexpected mapped text: %v", runs)
	}
	for i, r := range runs[:128] {
		if r != (run{i*len(paragraph) + len("<p>"), "Noté."}) {
			t.Fatalf("paragraph %d mapped to %v", i, r)
		}
	}
	for i, text := range []string{"Totals", "12", "34"} {
		if runs[128+i] != (run{strings.Index(source, text), text}) {
			t.Fatalf("wrong source offsets after omitted tags: %v", runs[128:])
		}
	}
	if !strings.Contains(fragment, `>12</span></td><td><span `) {
		t.Fatal("expected separate cells for 12 and 34")
	}
}

func TestImplicitEndsAtDepthLimit(t *testing.T) {
	for _, tc := range []struct {
		depth        int
		source, tags string
	}{
		{127, "<p>A<p>B<h3>C</h3><div><em>D</em></div>", "p p h3 div"},
		{127, "<p>A<section><em>B</em><p>C</section><strong>D</strong>", "p section strong"},
		{126, "<ul><li>A<li>B</ul><dl><dt>C<dd>D</dl>", "ul li li dl dt dd"},
		{125, "<p>A<table><tr><th>B<th>C<tr><td>D<td>E</table>", "p table tbody tr th th tr td td"},
	} {
		source := strings.Repeat("<div>", tc.depth) + tc.source + strings.Repeat("</div>", tc.depth)
		_, tags, _ := inspect(t, source, Render("deep.html", []byte(source)))
		if strings.Join(tags, " ") != strings.Repeat("div ", tc.depth)+tc.tags {
			t.Errorf("unexpected nesting for %s: %v", tc.source, tags)
		}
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

func TestRichHTMLInlineSVG(t *testing.T) {
	const svg = `<svg viewBox="0 0 12 8"><desc>Full description</desc>` +
		`<title> Café <![CDATA[& queue > </title></svg>]]> &quot;A&quot; </title><!-- omitted -->` +
		`<text x="2" y="5" font-family="sans-serif">Drawing glyphs</text></svg>`
	const descOnly = `<svg width="6" height="3"><g><title>Shape title</title></g><desc>Diagram description</desc></svg>`
	const unnamed = `<svg width="4" height="2"/>`
	source := "\ufeff<p>Before é</p><figure>" + svg + "<figcaption>Caption</figcaption></figure>" + descOnly + unnamed + "<p>After</p>"
	drawings := []string{svg, descOnly, unnamed}
	alts := []string{`Café & queue > </title></svg> "A"`, "Diagram description", "SVG image"}
	widths, heights := []string{"12", "6", "4"}, []string{"8", "3", "2"}
	var count int
	visible, _, runs := inspectProjection(t, source, Rich("report.HTML", []byte(source), nil), func(n *html.Node) {
		if n.Data != "img" {
			if len(n.Attr) != 0 || n.Data == "svg" {
				t.Fatalf("unexpected SVG projection: %s %v", n.Data, n.Attr)
			}
			return
		}
		if count == len(drawings) {
			t.Fatal("unexpected extra image")
		}
		img, err := asset.Decode([]byte(drawings[count]))
		if err != nil {
			t.Fatal(err)
		}
		assertHTMLImage(t, n, img.DataURL(), alts[count], widths[count], heights[count])
		count++
	})
	want := []run{{strings.Index(source, "Before"), "Before é"}, {strings.Index(source, "Caption"), "Caption"}, {strings.Index(source, "After"), "After"}}
	if count != len(drawings) || visible != "Before éCaptionAfter" || !slices.Equal(runs, want) {
		t.Fatalf("got %d images, text %q and mappings %v", count, visible, runs)
	}
	plain, _, plainRuns := inspect(t, source, Render("report.HTML", []byte(source)))
	if plain != visible || !slices.Equal(plainRuns, want) {
		t.Fatalf("plain rendering lost source evidence: %q %v", plain, plainRuns)
	}
}

func TestRichHTMLSVGContext(t *testing.T) {
	const svg = `<svg><title>Diagram</title><rect width="2" height="2"/></svg>`
	for _, tc := range []struct{ name, ignored string }{
		{"comment", `<!--` + svg + `-->`},
		{"attribute", `<div data-example='` + svg + `'></div>`},
		{"raw text", `<style>/*` + svg + `*/</style>`},
		{"RCDATA", `<textarea>` + svg + `</textarea>`},
		{"template", `<template><figure>` + svg + `</figure></template>`},
		{"button", `<button>` + svg + `</button>`},
		{"math integration", `<math><mtext>` + svg + `</mtext></math>`},
		{"foreign integration", `<svg><foreignObject>` + svg + `</foreignObject></svg>`},
		{"foreign CDATA", `<svg><![CDATA[` + svg + `]]></svg>`},
		{"outline", `<nav data-doct-outline>` + svg + `</nav>`},
		{"malformed", `<svg><g></svg>`},
		{"unsupported styles", `<svg><line stroke-dasharray="5 5"/></svg><svg><text font-family="system-ui, sans-serif">Hidden</text></svg>`},
		{"pixel limit", `<svg viewBox="0 0 8192 8192"/>`},
		{"path limit", `<svg><path d="` + strings.Repeat(`M0 0 `, 8193) + `"/></svg>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.ignored + svg + `<p>Next</p>`
			var images int
			visible, _, runs := inspectProjection(t, source, Rich("report.html", []byte(source), nil), func(n *html.Node) {
				if n.Data == "img" {
					images++
				} else if n.Data == "svg" || len(n.Attr) != 0 {
					t.Fatalf("unexpected markup: %s %v", n.Data, n.Attr)
				}
			})
			if images != 1 || visible != "Next" || !slices.Equal(runs, []run{{strings.Index(source, "Next"), "Next"}}) {
				t.Fatalf("got %d images, text %q and mappings %v", images, visible, runs)
			}
		})
	}
}

func TestRichHTMLUnavailableSVGDescription(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, svg, label string
		validatedBytes           int
	}{
		{
			name:  "unsupported appearance",
			svg:   `<svg><line stroke-dasharray="5 5"/><desc>Not the title</desc><title> Café &lt;draft&gt; &amp; notes </title></svg>`,
			label: "Café <draft> & notes",
		},
		{
			name:  "root description",
			svg:   `<svg><g><title>Shape title</title></g><desc> Overview <![CDATA[<detail>]]> </desc><line stroke-dasharray="5 5"/></svg>`,
			label: "Overview <detail>",
		},
		{
			name:   "validation attempts exhausted",
			prefix: strings.Repeat(`<svg><line stroke-dasharray="5 5"/></svg>`, maxHTMLImages),
			svg:    `<svg><title>Next &amp; last</title></svg>`,
			label:  "Next & last",
		},
		{
			name:           "validation bytes exhausted",
			svg:            `<svg><title>Remaining description</title></svg>`,
			label:          "Remaining description",
			validatedBytes: asset.MaxBytes,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.prefix + tc.svg + `<p>Following caption</p>`
			f := fragment{previews: &htmlPreviews{inlineBytes: tc.validatedBytes}}
			var fallbacks int
			visible, _, runs := inspectProjection(t, source, f.render([]byte(source), htmlOutline{}), func(n *html.Node) {
				switch {
				case n.Data == "span" && slices.Equal(n.Attr, []html.Attribute{{Key: "class", Val: "doct-html-image-fallback"}}):
					fallbacks++
				case n.Data != "p" || len(n.Attr) != 0:
					t.Fatalf("unexpected markup: %s %v", n.Data, n.Attr)
				}
			})
			want := []run{{strings.Index(source, "Following caption"), "Following caption"}}
			if fallbacks != 1 || visible != tc.label+"Following caption" || !slices.Equal(runs, want) {
				t.Fatalf("got %d fallbacks, text %q and mappings %v", fallbacks, visible, runs)
			}
		})
	}
}

func TestRichHTMLGrantedImagesAndFallbacks(t *testing.T) {
	img, err := asset.Decode([]byte(`<svg width="20" height="10"><title>File title</title><circle cx="10" cy="5" r="4"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	grants := asset.Set{"design/Café 1.svg": img, "https://example.invalid/diagram.svg": img, "../diagram.svg": img}
	const source = `<figure><picture><source srcset="different.svg"><IMG SRC="design/Caf&#233; 1.svg" SRCSET="different.svg" ` +
		`style="color:red" width="9999" height="9999" title="Other name" ALT='Plan &amp; &quot;notes&quot;' alt="Duplicate"></picture>` +
		`<figcaption>Exact caption</figcaption></figure>` +
		`<img src="design/Café 1.svg" alt=""><img src="missing.svg" src="design/Café 1.svg" alt="Missing &lt;draft&gt;">` +
		`<img src="design/café 1.svg" alt="Different case"><img src="./design/Café 1.svg" alt="Different spelling">` +
		`<img src="https://example.invalid/diagram.svg" alt="Remote"><img src="../diagram.svg" alt="Outside">` +
		`<img srcset="design/Café 1.svg" alt="Source set"><img src="missing.svg" alt="" alt="Duplicate"><p>Next</p>`
	wantAlts := []string{`Plan & "notes"`, ""}
	var images, fallbacks int
	visible, _, runs := inspectProjection(t, source, Rich("report.htm", []byte(source), grants), func(n *html.Node) {
		switch {
		case n.Data == "img" && images < len(wantAlts):
			assertHTMLImage(t, n, img.DataURL(), wantAlts[images], "20", "10")
			images++
		case n.Data == "span" && slices.Equal(n.Attr, []html.Attribute{{Key: "class", Val: "doct-html-image-fallback"}}):
			fallbacks++
		case len(n.Attr) != 0 || n.Data == "picture" || n.Data == "source" || n.Data == "img":
			t.Fatalf("unexpected image markup: %s %v", n.Data, n.Attr)
		}
	})
	want := []run{{strings.Index(source, "Exact caption"), "Exact caption"}, {strings.Index(source, "Next"), "Next"}}
	if images != 2 || fallbacks != 6 || visible != "Exact captionMissing <draft>Different caseDifferent spellingRemoteOutsideSource setNext" || !slices.Equal(runs, want) {
		t.Fatalf("got %d images, %d fallbacks, text %q, mappings %v", images, fallbacks, visible, runs)
	}
	plain, _, _ := inspect(t, source, Render("report.htm", []byte(source)))
	if plain != "Exact captionNext" {
		t.Fatalf("unexpected terminal text: %q", plain)
	}
}

func assertHTMLImage(t *testing.T, n *html.Node, url, alt, width, height string) {
	t.Helper()
	want := []html.Attribute{{Key: "class", Val: "doct-html-image"}, {Key: "src", Val: url}, {Key: "width", Val: width}, {Key: "height", Val: height}, {Key: "alt", Val: alt}}
	if len(n.Attr) != len(want) {
		t.Fatalf("unexpected image attributes: %v", n.Attr)
	}
	for _, a := range want {
		if !slices.Contains(n.Attr, a) {
			t.Fatalf("incorrect image attribute %q: %v", a.Key, n.Attr)
		}
	}
}

func TestRichHTMLLayoutAllowlist(t *testing.T) {
	const source = `<aside class="other" data-doct-layout="callout">Aside</aside>` +
		`<section data-doct-layout="columns">Section</section><figure data-doct-layout="wide">Figure</figure>` +
		`<section data-doct-layout="callout">Wrong element</section><aside data-doct-layout="unknown" data-doct-layout="callout">Wrong value</aside>` +
		`<div class="doct-html-columns" data-doct-layout="columns">Wrong element and authored class</div>`
	var classes []string
	visible, _, runs := inspectProjection(t, source, Rich("report.html", []byte(source), nil), func(n *html.Node) {
		for _, a := range n.Attr {
			if a.Key != "class" {
				t.Fatalf("unexpected layout attribute: %v", a)
			}
			classes = append(classes, n.Data+":"+a.Val)
		}
	})
	want := []string{"aside:doct-html-callout", "section:doct-html-columns", "figure:doct-html-wide"}
	if !slices.Equal(classes, want) || visible != "AsideSectionFigureWrong elementWrong valueWrong element and authored class" || len(runs) != 6 {
		t.Fatalf("got layout %v, text %q and mappings %v", classes, visible, runs)
	}
}

func TestRichHTMLColumnsKeepOnlyActualChildren(t *testing.T) {
	const source = "<section data-doct-layout=\"columns\">\r\n" +
		"  <aside><em>α</em> <strong>β</strong></aside>\n\t" +
		"<aside><p>Café values</p></aside>\n</section><p>After columns</p>"
	var columns *html.Node
	visible, _, runs := inspectProjection(t, source, Rich("report.html", []byte(source), nil), func(n *html.Node) {
		if n.Data == "section" {
			columns = n
		}
	})
	if columns == nil {
		t.Fatal("missing columns")
	}
	var children []string
	for n := columns.FirstChild; n != nil; n = n.NextSibling {
		children = append(children, n.Data)
	}
	if !slices.Equal(children, []string{"aside", "aside"}) {
		t.Fatalf("unexpected grid children: %q", children)
	}
	want := []run{
		{strings.Index(source, "α"), "α"},
		{strings.Index(source, " <strong>"), " "},
		{strings.Index(source, "β"), "β"},
		{strings.Index(source, "Café"), "Café values"},
		{strings.Index(source, "After"), "After columns"},
	}
	if visible != "α βCafé valuesAfter columns" || !slices.Equal(runs, want) {
		t.Fatalf("unexpected text %q or source mappings %v", visible, runs)
	}
}

func TestRichHTMLImageBudget(t *testing.T) {
	const drawing = `<svg width="4096" height="4096"><title>Panel</title></svg>`
	source := strings.Repeat(drawing, 5) + `<p>Next</p>`
	var images, fallbacks int
	visible, _, runs := inspectProjection(t, source, Rich("report.html", []byte(source), nil), func(n *html.Node) {
		switch {
		case n.Data == "img":
			images++
		case n.Data == "span" && slices.Equal(n.Attr, []html.Attribute{{Key: "class", Val: "doct-html-image-fallback"}}):
			fallbacks++
		case len(n.Attr) != 0:
			t.Fatalf("unexpected markup: %s %v", n.Data, n.Attr)
		}
	})
	if images != 4 || fallbacks != 1 || visible != "PanelNext" || !slices.Equal(runs, []run{{strings.Index(source, "Next"), "Next"}}) {
		t.Fatalf("got %d images, %d fallbacks, text %q and mappings %v after exhausting the budget", images, fallbacks, visible, runs)
	}
}

func TestRichMarkdownDoesNotUseHTMLImageReferences(t *testing.T) {
	image, err := asset.Decode([]byte(`<svg width="20" height="20"><circle cx="10" cy="10" r="8"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	images := asset.Set{"plan.svg": image}
	source := []byte("![Plan](plan.svg)\n\n~~~mermaid\ngraph LR\nA --> B\n~~~\n\n<img src=\"plan.svg\">\n\n<pre data-artifact-start=\"99\" data-element=\"1\">forged</pre>")
	got := Rich("report.html.md", source, images)
	if strings.Count(got, image.DataURL()) != 1 || !strings.Contains(got, "<svg") || strings.Count(got, "data-artifact-start=") != 2 {
		t.Fatal("Markdown view must draw the diagram and embed only the Markdown image")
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
