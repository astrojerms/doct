package technical

import (
	"fmt"
	"strings"
	"testing"
)

func TestD2PreviewEvidence(t *testing.T) {
	edge := `first->second: "draw \"this\" #; \\"`
	explicit := `first: Shared`
	source := "# a comment\r\n direction: left\r\n  " + edge + " # edge comment\r\n ; " + explicit + "; third: Shared\r\n"
	preview, err := parseD2(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.Markup, `class="diagram"`) || !strings.Contains(preview.Markup, `draw &#34;this&#34; #; \`) {
		t.Fatal("preview did not draw the decoded label in a zoomable diagram")
	}
	want := []struct{ kind, key, quote string }{
		{D2Node, "second", edge}, // An implicit endpoint is evidenced by the full edge.
		{D2Edge, "", edge},
		{D2Node, "first", explicit}, // The explicit declaration supersedes the implicit endpoint.
		{D2Node, "third", "third: Shared"},
	}
	if len(preview.Elements) != len(want) {
		t.Fatalf("elements = %#v", preview.Elements)
	}
	for i, el := range preview.Elements {
		w := want[i]
		if el.Kind != w.kind || w.key != "" && el.Key != w.key || el.Reason != "" || source[el.Start:el.End] != w.quote ||
			!d2Member(el.Kind, el.Key, w.quote) || !strings.Contains(preview.Markup, fmt.Sprintf(` data-element="%d"`, i)) {
			t.Errorf("element %d = %#v, want %s %q at %q and matching SVG ordinal", i, el, w.kind, w.key, w.quote)
		}
	}
	key := preview.Elements[1].Key
	for _, wrong := range []string{`second -> first: "draw \"this\" #; \\"`, `first -> second: different`, edge + " # trailing", edge + "; third"} {
		if d2Member(D2Edge, key, wrong) {
			t.Errorf("different statement matches edge: %q", wrong)
		}
	}
	if d2Member(D2Node, "third", edge) {
		t.Fatal("edge evidence matched a node that is not its endpoint")
	}
}

func TestD2CaseStableEvidence(t *testing.T) {
	const (
		upperNode = `CACHE: Hot Cache`
		upperEdge = `Cache->WORKER: "Hit"`
		lowerNode = `cache: Hot Cache`
		lowerEdge = `cache -> worker: Hit`
	)
	var upperKeys map[[2]string]string
	for _, input := range []struct{ node, edge string }{{upperNode, upperEdge}, {lowerNode, lowerEdge}} {
		source := "  " + input.node + "\r\n  " + input.edge + " # inline comment"
		p, err := Parse(D2, source)
		if err != nil {
			t.Fatal(err)
		}
		quotes := make(map[[2]string]string)
		if len(p.Elements) != 3 {
			t.Fatalf("expected two nodes and an edge for %q, got %#v", source, p.Elements)
		}
		for _, el := range p.Elements {
			id := [2]string{el.Kind, el.Key}
			quote := input.edge
			if id == [2]string{D2Node, "cache"} {
				quote = input.node
			}
			if el.Reason != "" || source[el.Start:el.End] != quote || !MatchesMember(el.Kind, el.Key, quote) {
				t.Errorf("unexpected evidence for %q: %#v, want %q", source, el, quote)
			}
			quotes[id] = quote
		}
		if upperKeys == nil {
			upperKeys = quotes
			continue
		}
		for id, upperQuote := range upperKeys {
			if _, ok := quotes[id]; !ok || !MatchesMember(id[0], id[1], upperQuote) {
				t.Errorf("lowercase drawing does not retain %v with stored evidence %q", id, upperQuote)
			}
			if id[0] == D2Edge && MatchesMember(D2Edge, id[1], "CACHE -> WORKER: hit") {
				t.Error("folding IDs must not fold the edge label")
			}
		}
	}
}

func TestD2DuplicateChoices(t *testing.T) {
	preview, err := parseD2("a: First\nA: Renamed\nb: Renamed\na -> b: copied\nA->B: 'copied'\na -> b: separate")
	if err != nil {
		t.Fatal(err)
	}
	var ambiguousNodes, ambiguousEdges, uniqueNodes, uniqueEdges int
	for _, el := range preview.Elements {
		switch {
		case el.Kind == D2Node && el.Key == "a" && el.Reason != "":
			ambiguousNodes++
		case el.Kind == D2Node && el.Key == "b" && el.Reason == "":
			uniqueNodes++
		case el.Kind == D2Edge && strings.HasSuffix(el.Description, ": copied") && el.Reason != "":
			ambiguousEdges++
		case el.Kind == D2Edge && strings.HasSuffix(el.Description, ": separate") && el.Reason == "":
			uniqueEdges++
		default:
			t.Errorf("unexpected choice %#v", el)
		}
	}
	if ambiguousNodes != 1 || ambiguousEdges != 2 || uniqueNodes != 1 || uniqueEdges != 1 {
		t.Fatalf("duplicate choices = %#v", preview.Elements)
	}
}

func TestD2Fallback(t *testing.T) {
	for _, source := range []string{
		"direction", "direction: sideways", "direction: right\ndirection: up", `direction: "left"`,
		"a: { x: hidden }", "a.style.fill: red", "style: unsupported", "a: |md text", "a: @import", "...@import", "_ -> a", "a -> _.b",
		"a -> b -> c", "a <- b", "a -- b", `a: "unterminated`, `a: "unknown\q"`, `a: "foo" extra`, "b\ra",
		"valid: null", "valid:  null  # delete", "Valid: null; other: replacement",
	} {
		preview, err := parseD2("valid -> neighbor\n" + source)
		if err != ErrUnsupported || preview.Markup != "" || len(preview.Elements) != 0 {
			t.Errorf("invalid suffix %q left a preview or returned the wrong error: %v", source, err)
		}
	}
	var large strings.Builder
	for i := range MaxElements / 2 {
		fmt.Fprintf(&large, "left%d -> right%d\n", i, i)
	}
	for _, source := range []string{large.String(), strings.Repeat("#", MaxSource+1), "a: " + strings.Repeat("x", 129)} {
		preview, err := parseD2(source)
		if err != ErrLimit || preview.Markup != "" || len(preview.Elements) != 0 {
			t.Errorf("over-limit input (%d bytes) left a preview or returned the wrong error: %v", len(source), err)
		}
	}
}

func TestD2QuotedNullStaysLabel(t *testing.T) {
	for _, quote := range []string{`Node: "null"`, `Node: 'null'`} {
		p, err := Parse(D2, quote)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Elements) != 1 || !strings.Contains(p.Markup, ">null</text>") {
			t.Fatalf("%q did not render a node labeled null", quote)
		}
		el := p.Elements[0]
		if el.Kind != D2Node || el.Key != "node" || quote[el.Start:el.End] != quote ||
			!MatchesMember(el.Kind, el.Key, quote) || MatchesMember(el.Kind, el.Key, "Node: null") {
			t.Fatalf("bad null evidence for %q: %#v", quote, el)
		}
	}
}

func TestD2LabelsStayText(t *testing.T) {
	preview, err := parseD2(`a: "<em>text</em>"; b: 'Reviewer''s #; text'; c: Plain label, with apostrophe's punctuation!`)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`&lt;em&gt;text&lt;/em&gt;`, `Reviewer&#39;s #; text`, `Plain label, with apostrophe&#39;s punctuation!`} {
		if !strings.Contains(preview.Markup, text) {
			t.Errorf("SVG is missing label text %q", text)
		}
	}
}
