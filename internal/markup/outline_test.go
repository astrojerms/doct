package markup

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// Compare all additional attributes after HTML error recovery, including the
// number of generated IDs in the article and the absence of forged spans.
func inspectOutline(t *testing.T, source string, want []outlineEntry, attributes ...string) (string, []string, []run) {
	t.Helper()
	input := []byte(source)
	fragment := Render("report.HtMl", input)
	if string(input) != source || Rich("report.htm", input, nil) != fragment {
		t.Fatal("browser and terminal must project the same unmodified HTML")
	}
	var entries []outlineEntry
	var attrs []string
	visible, tags, runs := inspectProjection(t, source, fragment, func(n *html.Node) {
		if n.Data == "span" {
			if len(n.Attr) != 2 || n.Attr[0].Key != "hidden" || n.Attr[1].Key != "data-doct-outline" ||
				n.Parent.Data != "article" || n.NextSibling != nil || n.FirstChild != nil {
				t.Fatalf("unexpected metadata span: %s", fragment)
			}
			if err := json.Unmarshal([]byte(n.Attr[1].Val), &entries); err != nil || len(entries) == 0 {
				t.Fatalf("invalid outline %q: %v", n.Attr[1].Val, err)
			}
		} else if len(n.Attr) != 0 {
			start := html.Token{Type: html.StartTagToken, Data: n.Data, Attr: n.Attr}
			attrs = append(attrs, start.String())
		}
	})
	if !slices.Equal(entries, want) || !slices.Equal(attrs, attributes) {
		t.Fatalf("got outline %+v and attributes %v; want %+v and %v", entries, attrs, want, attributes)
	}
	return visible, tags, runs
}

func TestPassiveDisclosures(t *testing.T) {
	source := "\ufeff<p>é go now" + `<section id=bad onclick=bad><aside class=bad>Tip</aside>` +
		`<figure style=bad><img src=bad><figcaption data-start=0>Plate</figcaption></figure>` +
		`<details name=bad open="false" ontoggle=bad data-doct-disclosure=0><summary role=bad>More</summary>` +
		`<details id=bad><summary>Again</summary><p>go <strong>now</strong></details></details></section>After`
	outer := strconv.Itoa(strings.Index(source, "<details"))
	inner := strconv.Itoa(strings.LastIndex(source, "<details"))
	visible, tags, runs := inspectOutline(t, source, nil,
		`<details data-doct-disclosure="`+outer+`" open="">`, `<details data-doct-disclosure="`+inner+`">`)
	if visible != "é go nowTipPlateMoreAgaingo nowAfter" || strings.Join(tags, " ") != "p section aside figure figcaption details summary details summary p strong" {
		t.Fatalf("lost passive structure or closed disclosure content: %q %v", visible, tags)
	}
	want := []run{{strings.LastIndex(source, "go "), "go "}, {strings.LastIndex(source, "now"), "now"}, {strings.Index(source, "After"), "After"}}
	if len(runs) < len(want) || !slices.Equal(runs[len(runs)-len(want):], want) {
		t.Fatalf("wrong second passage or trailing mappings: %v", runs)
	}
}

func TestCuratedHTMLOutline(t *testing.T) {
	source := "\ufeff<h1 id='café'>Title</h1>" +
		`<nav><a href="https://bad">Plain link</a></nav><NAV DATA-DOCT-OUTLINE data-doct-outline class=bad>` +
		`<ol><li><a href="#a&amp;b">  A <em>&amp;</em><br> B <script>hidden</script><svg>hidden</svg></a>` +
		`<ul><li><a href="#caf%C3%A9">&lt;img src=bad&gt; &quot;Title&quot;</a></ul>` +
		`<li><a href="#a&amp;b">Duplicate</a><a href="#more">See <span>more</span></a></ol></NAV>` +
		`<section id="a&amp;b" style=bad>First<details id=more><summary>Open</summary>Second</details></section>` +
		`<span hidden data-doct-outline="[]" data-start="1">End</span>`
	section := "doct-html-" + strconv.Itoa(strings.Index(source, "<section"))
	heading := "doct-html-" + strconv.Itoa(strings.Index(source, "<h1"))
	details := strconv.Itoa(strings.Index(source, "<details"))
	want := []outlineEntry{{"A & B", section, 1}, {`<img src=bad> "Title"`, heading, 2}, {"See more", "doct-html-" + details, 1}}
	visible, tags, _ := inspectOutline(t, source, want, `<h1 id="`+heading+`">`, `<section id="`+section+`">`,
		`<details id="doct-html-`+details+`" data-doct-disclosure="`+details+`">`)
	if visible != "TitlePlain linkFirstOpenSecondEnd" || strings.Join(tags, " ") != "h1 a section details summary" {
		t.Fatalf("menu duplicated, escaped into content, or lost ordinary text: %q %v", visible, tags)
	}
}

func TestOutlineOnlyTargetsUniqueRenderedBlocks(t *testing.T) {
	source := `<nav data-doct-outline>` +
		`<a href="#dup">Ambiguous</a><a href="#hidden">Skipped</a><a href="#menu">Menu</a>` +
		`<h3 id=menu>Menu heading</h3><a href="#same">Unsupported duplicate</a><a href="#foreign">Foreign duplicate</a>` +
		`<a href="#one">First ID attribute</a><a href="#two">Ignored ID attribute</a><a href="#inline">Formatting clone</a>` +
		`<a href="#frame">Table frame</a><a href="#deep">Depth limit</a>` +
		`<a href="#ok" href="#two">First href attribute</a><a href="#ok"><svg>hidden</svg></a>` +
		`<a href="#ok">Unclosed<a href="#ok">Valid</a></nav>` +
		`<h2 id=dup>A</h2><p ID=dup>B</p><template><section id=hidden>hidden</section></template>` +
		`<span id=same>C</span><p id=same>D</p><svg id="foreign"/><h3 id=foreign>E</h3>` +
		`<aside id=one ID=two>F</aside><a id=inline><div>G<a>H</a></div></a>` +
		`<table><section id=frame></section><tr><td id=ok>I<td>J</table>` +
		strings.Repeat("<div>", 128) + `<section id=deep>K</section>` + strings.Repeat("</div>", 128) + "End"
	aside := "doct-html-" + strconv.Itoa(strings.Index(source, "<aside"))
	cell := "doct-html-" + strconv.Itoa(strings.Index(source, "<td id=ok"))
	visible, _, _ := inspectOutline(t, source,
		[]outlineEntry{{"First ID attribute", aside, 1}, {"First href attribute", cell, 1}},
		`<aside id="`+aside+`">`, `<td id="`+cell+`">`)
	if visible != "ABCDEFGHIJKEnd" {
		t.Fatalf("lost or duplicated text around malformed markup: %q", visible)
	}
}

func TestHTMLOutlineIgnoresIDsInTemplateContents(t *testing.T) {
	source := `<nav data-doct-outline><a href="#schedule">Reading order</a></nav>` +
		`<template><section id="schedule">Separate template fragment</section></template>` +
		`<h2 id="schedule">Schedule</h2>`
	id := "doct-html-" + strconv.Itoa(strings.Index(source, "<h2"))
	visible, _, _ := inspectOutline(t, source, []outlineEntry{{"Reading order", id, 1}}, `<h2 id="`+id+`">`)
	if visible != "Schedule" {
		t.Fatalf("displayed the wrong target: %q", visible)
	}
}

func TestHTMLOutlineTracksTemplatesInSkippedContent(t *testing.T) {
	for _, tc := range []struct{ name, start, end string }{
		{"button", `<button>`, `</button>`},
		{"canvas", `<canvas>`, `</canvas>`},
		{"SVG integration point", `<svg><foreignObject>`, `</foreignObject></svg>`},
		{"MathML integration point", `<math><annotation-xml encoding="text/html">`, `</annotation-xml></math>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `<nav data-doct-outline><a href="#heading">Reading order</a>` +
				`<a href="#before">Before fragment</a><a href="#owner">Template element</a>` +
				`<a href="#after">After fragment</a><a href="#foreign">Foreign duplicate</a></nav>` +
				tc.start + `<span id=before>Skipped</span><template id=owner>` +
				`<span id=heading>Before nesting</span>` + strings.Repeat(`<template id=heading>`, 3) +
				`<span id=heading>Deepest fragment</span>` + strings.Repeat(`</template>`, 3) +
				`<span id=heading>After nesting</span></template><span id=after>Skipped</span>` + tc.end +
				`<svg><template><g id=foreign></g></template></svg>` +
				`<h2 id=heading>Heading</h2><p id=before>Before</p><p id=owner>Owner</p>` +
				`<p id=after>After</p><p id=foreign>Foreign</p>`
			id := "doct-html-" + strconv.Itoa(strings.Index(source, "<h2"))
			visible, _, _ := inspectOutline(t, source, []outlineEntry{{"Reading order", id, 1}}, `<h2 id="`+id+`">`)
			if visible != "HeadingBeforeOwnerAfterForeign" {
				t.Fatalf("displayed the wrong targets or skipped content: %q", visible)
			}
		})
	}
}

func TestHTMLOutlineFallback(t *testing.T) {
	const menu = `<nav data-doct-outline><a href="#here">Entry</a></nav>`
	for _, tc := range []struct{ name, before, visible string }{
		{"multiple menus", menu + "Between" + menu, "Between"},
		{"nested menus", `<nav data-doct-outline>` + menu + `</nav>`, ""},
		{"unclosed menu", `<nav data-doct-outline><a href="#here">Still visible</a>`, "Still visible"},
		{"no links", `<nav data-doct-outline><h2>Empty</h2></nav>`, ""},
		{"skipped menu", `<template>` + menu + `</template><svg><foreignObject>` + menu + `</foreignObject></svg>`, ""},
		{"no eligible links", `<nav data-doct-outline><a href="https://example.org/#here">Offsite</a>` +
			`<a href="report.html#here">Relative</a><a href="//bad/#here">Remote</a><a href="javascript:bad()">Code</a>` +
			`<a href="#">Empty</a><a href="#missing">Missing</a><a href="#bad%">Bad escape</a>` +
			`<a href="#a%20b">Space</a><a href="#here"> &#10; </a><a href="#here">Unclosed</nav>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.before + `<h2 id=here>Heading</h2><p id="a b">Body</p><p id="bad%">Tail</p>`
			visible, _, _ := inspect(t, source, Render("notes.html", []byte(source)))
			if visible != tc.visible+"HeadingBodyTail" {
				t.Fatalf("unexpected fallback text %q", visible)
			}
		})
	}
}
