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

func TestD2BareRedeclarationPreservesLabelAndAmbiguousEvidence(t *testing.T) {
	const (
		explicit = "cache: Caché chaud"
		bare     = "CACHE"
		edge     = "cache -> worker"
		source   = "# Étape\r\n  " + explicit + "; " + bare + "; " + edge + " # comment\r\n"
	)
	p, err := Parse(D2, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Elements) != 3 || !strings.Contains(p.Markup, ">Caché chaud</text>") {
		t.Fatalf("expected the explicitly labeled cache and its edge, got %#v", p)
	}
	cache := p.Elements[0]
	if cache.Kind != D2Node || cache.Key != "cache" || cache.Reason != "ambiguous" ||
		source[cache.Start:cache.End] != explicit || !MatchesMember(cache.Kind, cache.Key, explicit) ||
		!MatchesMember(cache.Kind, cache.Key, bare) {
		t.Fatalf("unexpected cache evidence: %#v", cache)
	}
	for _, el := range p.Elements[1:] {
		if el.Reason != "" || source[el.Start:el.End] != edge || !MatchesMember(el.Kind, el.Key, edge) {
			t.Errorf("redeclaration affected edge or worker evidence: %#v", el)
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

func TestD2BooleanLabelsAndEvidence(t *testing.T) {
	const (
		node       = "a: FaLsE"
		quotedNode = `b: "FALSE"`
		plain      = `a -> b: TRUE`
		quoted     = `a -> b: "true"`
		distinct   = `a -> b: "TRUE"`
		source     = "  " + node + "; " + quotedNode + "\r\n  " + plain + " # comment\r\n  " + quoted + "; " + distinct
	)
	p, err := Parse(D2, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"false", "FALSE", "true", "TRUE"} {
		if !strings.Contains(p.Markup, ">"+label+"</text>") {
			t.Errorf("SVG did not render label %q", label)
		}
	}
	if len(p.Elements) != 5 {
		t.Fatalf("expected two nodes and three edges, got %#v", p.Elements)
	}
	for i, el := range p.Elements {
		quote := [...]string{node, quotedNode, plain, quoted, distinct}[i]
		if source[el.Start:el.End] != quote || !MatchesMember(el.Kind, el.Key, quote) {
			t.Errorf("element %d lost its authored evidence %q: %#v", i, quote, el)
		}
	}
	first, second, third := p.Elements[2], p.Elements[3], p.Elements[4]
	if first.Key != second.Key || first.Reason != "ambiguous" || second.Reason != "ambiguous" ||
		third.Key == first.Key || third.Reason != "" || !MatchesMember(D2Edge, first.Key, "a -> b: TrUe") ||
		MatchesMember(D2Edge, third.Key, plain) {
		t.Fatalf("unexpected choices for equivalent and distinct edge labels: %#v", p.Elements[2:])
	}
}

func TestD2ReservedIDsCannotSupplyEvidence(t *testing.T) {
	for _, tc := range []struct{ key, quote string }{
		{"opacity", "Opacity: 0.5"},
		{"opacity", "Opacity -> valid"},
		{"opacity", "valid -> Opacity"},
		{"valid", "Opacity -> valid"},
		{"valid", "valid -> Opacity"},
		{"valid", "valid -> direction"},
	} {
		if MatchesMember(D2Node, tc.key, tc.quote) {
			t.Errorf("unsupported statement supplied evidence for %q: %q", tc.key, tc.quote)
		}
	}
}

func TestD2Fallback(t *testing.T) {
	for _, source := range []string{
		"direction", "direction: sideways", "direction: right\ndirection: up", `direction: "left"`,
		"a: { x: hidden }", "a.style.fill: red", "style: unsupported", "a: |md text", "a: @import", "...@import", "_ -> a", "a -> _.b",
		"a -> b -> c", "a <- b", "a -- b", `a: "unterminated`, `a: "unknown\q"`, `a: "foo" extra`, "b\ra",
		"valid: null", "valid:  null  # delete", "VALID: NuLl; other: replacement", "valid -> neighbor: NuLl",
		"valid: SuSpEnD", "valid: UnSuSpEnD", "valid -> neighbor: suspend",
		"valid: [primary]", "valid: [primary; backup]", "valid -> neighbor: [primary]",
		"valid: Queue [primary]", "valid -> neighbor: Queue [primary]", "valid: primary]",
		"valid: \u00a0[primary]", "valid: NuLl\u00a0",
		"valid: $price", `valid -> neighbor: "$ {price}"`,
		"opacity: 0.5", "Opacity -> valid", "valid -> OPACITY", "valid -> direction",
		"stroke-width: 2", "valid -> text-transform", "3d: true", "source-arrowhead: triangle", "steps: unsupported",
	} {
		preview, err := Parse(D2, "valid -> neighbor\n"+source)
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

func TestD2QuotedStructuralValuesStayLabels(t *testing.T) {
	for _, tc := range []struct{ value, label string }{
		{`"null"`, "null"},
		{`'NuLl'`, "NuLl"},
		{`"[primary]"`, "[primary]"},
		{`'SuSpEnD'`, "SuSpEnD"},
	} {
		for _, tc2 := range []struct{ prefix, kind string }{
			{"node: ", D2Node},
			{"node -> peer: ", D2Edge},
		} {
			quote := tc2.prefix + tc.value
			p, err := Parse(D2, quote)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(p.Markup, ">"+tc.label+"</text>") {
				t.Fatalf("%q did not render its literal label %q", quote, tc.label)
			}
			el := p.Elements[len(p.Elements)-1]
			if el.Kind != tc2.kind || quote[el.Start:el.End] != quote ||
				!MatchesMember(el.Kind, el.Key, quote) || MatchesMember(el.Kind, el.Key, tc2.prefix+tc.label) {
				t.Fatalf("bad label evidence for %q: %#v", quote, el)
			}
			if MatchesMember(D2Node, "node", tc2.prefix+tc.label) {
				t.Errorf("unquoted structural value matched node evidence: %q", tc2.prefix+tc.label)
			}
		}
	}
}

func TestD2LabelsStayText(t *testing.T) {
	preview, err := parseD2(`a: "<em>text</em>"; b: 'Reviewer''s #; text'; c: Plain label, with apostrophe's punctuation!; d: "Queue [primary]"; e: '$5'; f: 01.50`)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`&lt;em&gt;text&lt;/em&gt;`, `Reviewer&#39;s #; text`, `Plain label, with apostrophe&#39;s punctuation!`, `Queue [primary]`, `$5`, `01.50`} {
		if !strings.Contains(preview.Markup, text) {
			t.Errorf("SVG is missing label text %q", text)
		}
	}
}
