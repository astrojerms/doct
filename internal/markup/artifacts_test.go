package markup

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
)

func TestRichHTMLArtifactsUseWholeUTF8SourceRanges(t *testing.T) {
	const code = "<pre DATA-DOCT-ARTIFACT=sample data-doct-html-artifact-start=\"0\">β\r\n&amp;</pre>"
	const table = `<table data-doct-artifact='grid'><tr><td>é<tr><td>β` + code + `</table>`
	const figure = `<FIGURE data-doct-artifact="&#112;anel"><figcaption>Café</figcaption>` + table + `</FIGURE >`
	const source = "\ufeff<h1>élan</h1>\n" + figure + `<figure id="fake" data-doct-html-artifact-start="0">unclaimed</figure>`
	want := []HTMLArtifact{
		{Kind: "html-figure", Name: "panel", Start: strings.Index(source, figure), End: strings.Index(source, figure) + len(figure)},
		{Kind: "html-table", Name: "grid", Start: strings.Index(source, table), End: strings.Index(source, table) + len(table)},
		{Kind: "html-code", Name: "sample", Start: strings.Index(source, code), End: strings.Index(source, code) + len(code)},
	}
	if got, complete := HTMLArtifacts([]byte(source)); !complete || !slices.Equal(got, want) {
		t.Fatalf("artifacts = %+v, complete = %v; want %+v", got, complete, want)
	}
	wantDOM := map[int]string{want[0].Start: "figure", want[1].Start: "table", want[2].Start: "pre"}
	plain := Render("report.html", []byte(source))
	inspect(t, source, plain) // Rich must be the only renderer to add markers.
	rich := Rich("report.html", []byte(source), nil)
	if got := htmlArtifactMarkers(t, source, rich); !maps.Equal(got, wantDOM) {
		t.Fatalf("DOM markers = %v; want %v", got, wantDOM)
	}
	for start := range wantDOM {
		rich = strings.Replace(rich, fmt.Sprintf(` data-doct-html-artifact-start="%d"`, start), "", 1)
	}
	if rich != plain {
		t.Fatalf("artifact markers changed the HTML text projection: %s", rich)
	}
}

func htmlArtifactMarkers(t *testing.T, source, fragment string) map[int]string {
	t.Helper()
	got := make(map[int]string)
	inspectProjection(t, source, fragment, func(node *html.Node) {
		for _, attr := range node.Attr {
			switch attr.Key {
			case "data-doct-artifact", "id":
				t.Errorf("authored %s leaked into the DOM", attr.Key)
			case "data-doct-html-artifact-start":
				start, err := strconv.Atoi(attr.Val)
				if err != nil || got[start] != "" {
					t.Fatalf("invalid or repeated artifact marker: %v", attr)
				}
				got[start] = node.Data
			}
		}
	})
	return got
}

func TestHTMLArtifactsRequireRenderedCompleteElements(t *testing.T) {
	const valid = `<figure data-doct-artifact=live>live</figure>`
	for _, source := range []string{
		`<script><figure data-doct-artifact=not>active</figure></script>` + valid,
		`<svg><foreignObject><figure data-doct-artifact=not>foreign</figure></foreignObject></svg>` + valid,
		`<template><figure data-doct-artifact=not>template</figure></template>` + valid,
		`<object><figure data-doct-artifact=not>object</figure></object>` + valid,
		`<nav data-doct-outline><figure data-doct-artifact=not>menu</figure></nav>` + valid,
		`<table><figure data-doct-artifact=not></figure></table>` + valid,
		strings.Repeat("<div>", 128) + `<pre data-doct-artifact=not></pre>` + strings.Repeat("</div>", 128) + valid,
		`<div><pre data-doct-artifact=not></div></pre>` + valid,
		`<figure data-doct-artifact=not><pre></figure></pre>` + valid,
		`<figure data-doct-artifact=not></figure extra>` + valid,
		`<figure data-doct-artifact="not"/></figure>` + valid,
		`<figure/data-doct-artifact=not></figure>` + valid,
		`<table data-doct-artifact=not><table></table></table>` + valid,
		valid + `<figure data-doct-artifact=not>unclosed`,
		valid + `<pre data-doct-artifact=not>truncated</pre`,
	} {
		got, complete := HTMLArtifacts([]byte(source))
		start := strings.Index(source, valid)
		want := []HTMLArtifact{{Kind: "html-figure", Name: "live", Start: start, End: start + len(valid)}}
		if !complete || !slices.Equal(got, want) {
			t.Fatalf("artifacts = %+v, complete = %v for %s", got, complete, source)
		}
		if markers := htmlArtifactMarkers(t, source, Rich("report.html", []byte(source), nil)); !maps.Equal(markers, map[int]string{start: "figure"}) {
			t.Fatalf("unexpected DOM artifact markers %v for %s", markers, source)
		}
	}
}

func TestHTMLArtifactClaimsInvalidateOtherCandidates(t *testing.T) {
	const figure = `<figure data-doct-artifact=panel>first</figure>`
	for _, competitor := range []string{
		`<table data-doct-artifact=panel></table>`,
		`<figure data-doct-artifact=panel>unclosed`,
		`<custom data-doct-artifact=panel></custom>`,
		`<svg data-doct-artifact=panel></svg>`,
		`<object><div data-doct-artifact=panel></div></object>`,
		`<template><div data-doct-artifact=panel></div></template>`,
		`<pre DATA-DOCT-ARTIFACT="other" data-doct-artifact="p&#97;nel"></pre>`,
	} {
		source := figure + competitor
		got, complete := HTMLArtifacts([]byte(source))
		if !complete || len(got) == 0 || !got[0].Ambiguous || got[0].Name != "panel" {
			t.Fatalf("ignored competing claim %q: %+v", competitor, got)
		}
		if markers := htmlArtifactMarkers(t, source, Rich("report.html", []byte(source), nil)); len(markers) != 0 {
			t.Fatalf("an ambiguous object gained a marker: %v", markers)
		}
	}
	const noise = `<!-- <figure data-doct-artifact=panel> -->` +
		`<script>const text = "<figure data-doct-artifact=panel>";</script>` +
		`<div title="data-doct-artifact=panel"></div>`
	got, complete := HTMLArtifacts([]byte(figure + noise))
	if !complete || len(got) != 1 || got[0].Ambiguous {
		t.Fatalf("counted marker-like text as an authored claim: %+v", got)
	}
}

func TestHTMLArtifactBoundsFailClosed(t *testing.T) {
	const box = `<figure data-doct-artifact=box></figure>`
	var source strings.Builder
	source.WriteString(box)
	for i := 1; i < markdown.MaxArtifacts; i++ {
		fmt.Fprintf(&source, `<pre data-doct-artifact=block_%d></pre>`, i)
	}
	if got, complete := HTMLArtifacts([]byte(source.String())); !complete || len(got) != markdown.MaxArtifacts {
		t.Fatalf("full inventory rejected: %d, complete=%v", len(got), complete)
	}
	const extra = `<pre data-doct-artifact=extra></pre>`
	if got, complete := HTMLArtifacts([]byte(source.String() + extra)); complete || len(got) != markdown.MaxArtifacts {
		t.Fatalf("overflow accepted: %d, complete=%v", len(got), complete)
	}
	const other = `<custom data-doct-artifact=other></custom>`
	claims := box + strings.Repeat(other, maxHTMLClaims-1)
	if got, complete := HTMLArtifacts([]byte(claims)); !complete || len(got) != 1 || got[0].Ambiguous {
		t.Fatalf("claim boundary rejected: %+v, complete=%v", got, complete)
	}
	claims += other + box
	if _, complete := HTMLArtifacts([]byte(claims)); complete {
		t.Fatal("unscanned claims could establish uniqueness")
	}
	if rich := Rich("report.html", []byte(claims), nil); strings.Contains(rich, "data-doct-html-artifact-start") {
		t.Fatal("incomplete inventory emitted a marker")
	}
}
