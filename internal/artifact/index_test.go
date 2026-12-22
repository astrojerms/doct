package artifact

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/technical"
)

func diagramBlock(body string) string { return "```mermaid\n" + body + "\n```\n\n" }
func index(md string) *Index          { return Build("design.md", []byte(md), nil) }

func member(t *testing.T, e Entry, kind, key string) Target {
	t.Helper()
	for _, m := range e.Elements {
		if m.Kind == kind && (key == "" || m.Key == key) && !m.Target.IsZero() {
			return m.Target
		}
	}
	t.Fatalf("no selectable %s %q in %+v", kind, key, e)
	return Target{}
}

func placed(t *testing.T, idx *Index, target Target, quote string) {
	t.Helper()
	l := idx.Locate(target)
	if l.State != "attached" || l.Start == nil || l.End == nil || string(idx.source[*l.Start:*l.End]) != quote {
		t.Fatalf("wanted %s at %q; got %+v in %q", target, quote, l, idx.source)
	}
	rev := document.Snapshot{Markdown: idx.source}.Revision()
	a, err := idx.Select(target, rev)
	if err != nil || a.Revision != rev || a.Start != *l.Start || a.Quote != quote || target.ValidateAnchor(a) != nil {
		t.Fatalf("selection of %s: %+v, %v", target, a, err)
	}
	start, end, ok := Lookup(idx.Entries(), target)
	if !ok || start != *l.Start || end != *l.End {
		t.Fatalf("draft placement disagrees: %d:%d", start, end)
	}
}

func lost(t *testing.T, idx *Index, target Target, state string) {
	t.Helper()
	l := idx.Locate(target)
	if l.State != state || l.Start != nil || l.End != nil || l.Reason == "" {
		t.Fatalf("wanted %s %s, got %+v", target, state, l)
	}
	if _, _, ok := Lookup(idx.Entries(), target); ok {
		t.Fatalf("stale draft %s accepted", target)
	}
	if _, err := idx.Select(target, document.Snapshot{Markdown: idx.source}.Revision()); err == nil {
		t.Fatalf("stale selection %s accepted", target)
	}
}

func TestUnnamedDrawingMovesWithoutChangingMeaning(t *testing.T) {
	orig := diagramBlock("flowchart LR\nA[Run] --> B[Run] --> C\nC --> A")
	idx := index(orig)
	e := idx.Entries()[0]
	b := member(t, e, "node", "B")
	var chain []Target
	for _, m := range e.Elements {
		if m.Kind == "edge" && strings.Contains(orig[m.Start:m.End], "Run") {
			chain = append(chain, m.Target)
		}
	}
	if len(chain) != 2 || chain[0] == chain[1] {
		t.Fatalf("chain not independently selectable: %+v", e)
	}
	for _, edge := range chain {
		placed(t, idx, edge, "A[Run] --> B[Run] --> C")
	}
	current := diagramBlock("flowchart TD\nC --> A\nA --> B\nB[Execute] --> C")
	moved := index("# Café\n\nUnrelated text.\n\n" + current + "Trailing paragraph.\n")
	placed(t, moved, e.Target, strings.TrimSpace(current))
	placed(t, moved, b, "B[Execute] --> C")
	placed(t, moved, chain[0], "A --> B")
	placed(t, moved, chain[1], "B[Execute] --> C")
	lost(t, index(orig+current), b, "ambiguous")
	named := strings.Replace(current, "flowchart TD", "flowchart TD\n%% id: other", 1)
	both := index(named + orig)
	lost(t, both, b, "ambiguous")
	placed(t, both, member(t, both.Entries()[0], "node", "B"), "B[Execute] --> C")
	lost(t, index(strings.Replace(current, "C --> A", "A --> C", 1)), b, "detached")
}

func TestNamedParentAndMemberAreIndependent(t *testing.T) {
	const head = "flowchart LR\n%% id: dispatch\n"
	original := diagramBlock(head + "A[Run] --> B[Run]\nB --> C")
	e := index(original).Entries()[0]
	b := member(t, e, "node", "B")
	moved := diagramBlock(head + "A[Run] --> D[Run]\nB[Waiting] --> C\nD --> B")
	placed(t, index(moved), b, "B[Waiting] --> C")
	without := diagramBlock(head + "A[Run] --> D[Run]")
	lost(t, index(original+without), b, "ambiguous")
	lost(t, index(original+"<!-- id: dispatch -->\n![Panel](image.png)\n"), b, "ambiguous")
	lost(t, index(without), b, "detached")
	lost(t, index(strings.Replace(original, "dispatch", "other", 1)), b, "detached")
	lost(t, index(diagramBlock(head+"A -->")), b, "detached")
	placed(t, index(original), b, "A[Run] --> B[Run]")
}

func TestDuplicateEdgesAndDeclarationsDoNotBorrowASelection(t *testing.T) {
	const head = "flowchart LR\n%% id: dispatch\nA -->|yes| B\n"
	e := index(diagramBlock(head + "A -->|no| B")).Entries()[0]
	yes := member(t, e, "edge", "")
	for _, line := range []string{"A -->|yes| B", "%% edge: retry\nA -->|yes| B"} {
		dup := index(diagramBlock(head + line))
		lost(t, dup, yes, "ambiguous")
	}
	seq := diagramBlock("sequenceDiagram\n%% id: queue\nparticipant W as Worker\nW->>Q: Claim")
	w := member(t, index(seq).Entries()[0], "participant", "W")
	placed(t, index(strings.Replace(seq, "Worker", "Runner", 1)), w, "participant W as Runner")
	lost(t, index(strings.Replace(seq, "W->>", "participant W as Worker\nW->>", 1)), w, "detached")
	flow := diagramBlock(head + "B[Run]")
	b := member(t, index(flow).Entries()[0], "node", "B")
	lost(t, index(diagramBlock(head+"B[Run]\nB[Run]")), b, "ambiguous")
}

func TestNamedConnectionsFollowTheirOwnNames(t *testing.T) {
	const head = "flowchart LR\n%% id: queue\n"
	const first = "%% edge: retry\nA --> B"
	const second = "%% edge: discard\nA --> B"
	original := index(diagramBlock(head + first + "\n" + second))
	retry := member(t, original.Entries()[0], "edge", "id:retry")
	moved := index(diagramBlock(head + second + "\n%% edge: retry\nB --> A"))
	placed(t, moved, retry, "B --> A")
	lost(t, index(diagramBlock(head+first+"\n"+first)), retry, "ambiguous")
	lost(t, index(diagramBlock(head+first+" --> C")), retry, "ambiguous")
}

func TestStateAndEntityIdentity(t *testing.T) {
	for _, tc := range []struct{ header, id, statement string }{
		{"stateDiagram-v2", "Busy", "Busy --> Queued: timeout"},
		{"erDiagram", "JOB", "QUEUE ||--o{ JOB : contains"},
	} {
		md := diagramBlock(tc.header + "\n" + tc.statement)
		e := index(md).Entries()[0]
		moved := index("Unrelated café.\n\n" + md)
		placed(t, moved, member(t, e, "node", tc.id), tc.statement)
		placed(t, moved, member(t, e, "edge", ""), tc.statement)
	}
}

func TestExactWholeSource(t *testing.T) {
	for _, construct := range []string{"~~~go\r\nvar café = 42\r\n~~~", "| A | B |\r\n|---|---|\r\n| x | 42 |"} {
		source := construct + "\r\n\r\n"
		e := index(source).Entries()[0]
		placed(t, index("# Café\r\n\r\n"+source), e.Target, construct)
		lost(t, index(strings.Replace(source, "42", "43", 1)), e.Target, "detached")
		lost(t, index(source+source), e.Target, "ambiguous")
		altered := strings.Replace(source, "42", "4321", 1)
		const name = "<!-- id: foo -->\r\n"
		named := index(name + source).Entries()[0].Target
		placed(t, index(name+altered), named, strings.TrimSpace(altered))
		if err := e.Target.ValidateAnchor(anchor.Anchor{Revision: document.Snapshot{Markdown: []byte(source)}.Revision(), Quote: altered}); err == nil {
			t.Fatal("changed original accepted")
		}
	}
}

func panel(t *testing.T, color string) asset.Image {
	t.Helper()
	image, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect x="1" y="2" width="50" height="30" fill="` + color + `"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func TestImageReferenceAndBytesAreIndependent(t *testing.T) {
	const quote = "![Preview](panel.svg)"
	md := []byte(quote + "\n")
	grants := asset.Set{"panel.svg": panel(t, "#112233"), "secret.svg": panel(t, "#abcdef")}
	idx := Build("review", md, grants)
	e := idx.Entries()[0]
	region := Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: Rect{X: 5000, Width: 5000, Height: 5000}}
	placed(t, idx, region, quote)
	noGrant := Build("review", md, nil)
	placed(t, noGrant, e.Target, quote)
	lost(t, noGrant, region, "detached")
	if !strings.Contains(noGrant.Locate(region).Reason, "unverified") {
		t.Fatal("missing grant not distinguished")
	}
	grants["panel.svg"] = grants["secret.svg"]
	changed := Build("review", md, grants)
	placed(t, changed, e.Target, quote)
	lost(t, changed, region, "detached")
	if !strings.Contains(changed.Locate(region).Reason, "changed") {
		t.Fatal("changed image not distinguished")
	}
	placed(t, idx, region, quote)
	lost(t, Build("review", []byte(quote+" and "+quote), grants), region, "ambiguous")
	remote, err := FromEntries("review", md, idx.Entries())
	if err != nil {
		t.Fatal(err)
	}
	placed(t, remote, region, quote)
	for _, edit := range []func(*Entry){func(e *Entry) { e.Image.Path = "secret.svg" }, func(e *Entry) { e.Image.SHA256 = "bad" }, func(e *Entry) { e.Start++ }, func(e *Entry) { e.Target = Target{} }} {
		forged := e
		edit(&forged)
		if _, err := FromEntries("review", md, []Entry{forged}); err == nil {
			t.Fatalf("forged inventory accepted: %+v", forged)
		}
	}
	data, err := json.Marshal(e)
	if err != nil || strings.Contains(string(data), "secret") || strings.Contains(string(data), "data:") {
		t.Fatalf("image registry or bytes in projection: %s, %v", data, err)
	}
}

func TestNamedRegionsFollowReferencesNotSharedBytes(t *testing.T) {
	const name = "<!-- id: left -->\n"
	const quote = "![Panel](panel.svg)"
	const other = "<!-- id: right -->\n" + quote + "\n\n"
	grants := asset.Set{"panel.svg": panel(t, "#123456")}
	grants["replacement.svg"] = grants["panel.svg"]
	original := Build("review.md", []byte(name+quote+"\n\n"+other), grants)
	e := original.Entries()[0]
	region := Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: Rect{Width: 5000, Height: 5000}}
	moved := Build("review.md", []byte(other+name+quote), grants)
	placed(t, moved, region, quote)
	if start := *moved.Locate(region).Start; start != len(other+name) {
		t.Fatalf("attached to wrong reference at %d", start)
	}
	renamed := Build("review.md", []byte(other+name+"![Panel](replacement.svg)"), grants)
	lost(t, renamed, region, "detached")
	placed(t, renamed, e.Target, "![Panel](replacement.svg)")
}

func TestValidateOriginalChecksReviewedMemberNotLaterPlacement(t *testing.T) {
	const head = "graph LR\n%% id: plan\n"
	original := index(diagramBlock(head + "%% edge: first\nA --> B\n%% edge: second\nA --> B\nC --> D"))
	e := original.Entries()[0]
	first := member(t, e, "edge", "id:first")
	second := member(t, e, "edge", "id:second")
	a, err := original.Select(first, original.revision())
	if err != nil {
		t.Fatal(err)
	}
	if err := original.ValidateOriginal(first, a); err != nil {
		t.Fatal(err)
	}
	if original.ValidateOriginal(second, a) == nil {
		t.Fatal("accepted a competing name on an identical statement at a different start")
	}
	moved := index("# Changed\n\n" + diagramBlock(head+"%% edge: first\nB --> C"))
	if err := moved.ValidateOriginal(first, a); err != nil {
		t.Fatal(err)
	}
	placed(t, moved, first, "B --> C")
	// Even once the original revision is gone, an implicit key must still
	// describe the selected statement, not some other valid connection.
	implicit := member(t, index(diagramBlock(head + "C --> D")).Entries()[0], "edge", "")
	if moved.ValidateOriginal(implicit, a) == nil {
		t.Fatal("accepted incompatible old statement after source change")
	}
	for _, idx := range []*Index{index(""), index("ordinary prose"), Build("plan.html", original.source, nil)} {
		a.Revision = idx.revision()
		if idx.ValidateOriginal(first, a) == nil {
			t.Fatal("accepted selection on a reviewed revision without artifacts")
		}
	}
}

func TestValidateOriginalImageUsesReferenceNotGrant(t *testing.T) {
	const source = "<!-- id: panel -->\r\n![Panel][ref]\r\n\r\n[ref]: old/panel.svg\r\n"
	grants := asset.Set{"old/panel.svg": panel(t, "#abcdef")}
	orig := Build("design.md", []byte(source), grants)
	e := orig.Entries()[0]
	target := Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: Rect{Width: 1, Height: 1}}
	a, err := orig.Select(target, orig.revision())
	if err != nil {
		t.Fatal(err)
	}
	grants["old/panel.svg"] = panel(t, "#112233")
	for _, idx := range []*Index{index(source), Build("design.md", []byte(source), grants)} {
		if err := idx.ValidateOriginal(target, a); err != nil {
			t.Fatal(err)
		}
		lost(t, idx, target, "detached")
		wrong := target
		wrong.Image.Path = "panel.svg"
		if idx.ValidateOriginal(wrong, a) == nil {
			t.Fatal("accepted a different path from the reviewed definition")
		}
		altered := a
		altered.Quote = "![Other][ref]"
		if idx.ValidateOriginal(target, altered) == nil {
			t.Fatal("accepted different source at the same range")
		}
	}
	moved := index(strings.Replace(source, "old/panel.svg", "new/panel.svg", 1))
	if err := moved.ValidateOriginal(target, a); err != nil {
		t.Fatal(err)
	}
	lost(t, moved, target, "detached")
}

func TestValidateOriginalRejectsChangedInlineEvidenceAfterMove(t *testing.T) {
	const name = "<!-- id: panel -->\n"
	const quote = "![Panel](old/panel.svg)"
	grants := asset.Set{"old/panel.svg": panel(t, "#123456")}
	grants["panel.svg"] = grants["old/panel.svg"]
	orig := Build("design.md", []byte(name+quote), grants)
	e := orig.Entries()[0]
	target := Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: Rect{Width: 1, Height: 1}}
	a, err := orig.Select(target, orig.revision())
	if err != nil {
		t.Fatal(err)
	}
	moved := Build("design.md", []byte(name+"![Panel](panel.svg)"), grants)
	if err := moved.ValidateOriginal(target, a); err != nil {
		t.Fatal(err)
	}
	lost(t, moved, target, "detached")
	target.Image.Path = "panel.svg"
	if moved.ValidateOriginal(target, a) == nil {
		t.Fatal("allowed the current path to replace the originally selected path")
	}
}

func TestLimitsDoNotCreateFalseUniqueness(t *testing.T) {
	const img = "![Panel](panel.svg)\n\n"
	target := index(img).Entries()[0].Target
	tooMany := index(img + strings.Repeat("![Other](other.svg)\n\n", MaxArtifacts-1) + img)
	lost(t, tooMany, target, "detached")
	chart := diagramBlock("flowchart TD\nA --> B")
	a := member(t, index(chart).Entries()[0], "node", "A")
	lost(t, index(chart+strings.Repeat(diagramBlock("flowchart LR\nA -->"), 63)+chart), a, "detached")
	if len(Build("diagram.HTmL", []byte(chart), nil).Entries()) != 0 {
		t.Fatal("HTML offered diagram choices")
	}
}

func TestTechnicalPlacementUsesUniqueParentAndMember(t *testing.T) {
	const name = "<!-- id: expressions -->\n"
	const original = "```math\nx^2\ny+1\n```"
	first := index(name + original)
	e := first.Entries()[0]
	x := member(t, e, technical.Equation, "")
	if e.Format != technical.Math || e.PreviewReason != "" || x.Artifact != e.Target.Artifact || x.Artifact.Kind != "code" {
		t.Fatalf("unexpected rich inventory: %+v", e)
	}
	placed(t, first, e.Target, original)
	placed(t, first, x, "x^2")

	const reordered = "```math\ny+1\nx^2\n```"
	moved := index("# Café\n\n" + name + reordered)
	placed(t, moved, x, "x^2")
	placed(t, moved, e.Target, reordered)

	const duplicate = "```math\nx^2\ny+1\nx^2\n```"
	conflict := index(name + duplicate)
	lost(t, conflict, x, "ambiguous")
	placed(t, conflict, member(t, conflict.Entries()[0], technical.Equation, ""), "y+1")

	const unsupported = "```math\n\\unknown{x}\n```"
	fallback := index(name + unsupported)
	f := fallback.Entries()[0]
	lost(t, fallback, x, "detached")
	if f.Format != technical.Math || len(f.Elements) != 0 || fallback.Locate(x).Reason != f.PreviewReason {
		t.Fatalf("unavailable model lost its diagnostic: %+v", f)
	}
	placed(t, fallback, e.Target, unsupported)
	lost(t, index(name+original+"\n\n"+name+unsupported), x, "ambiguous")
	lost(t, index(name+"```math\ny+1\n```"), x, "detached")

	for _, test := range []struct {
		idx    *Index
		change func(*Entry)
	}{
		{first, func(e *Entry) { e.Format = technical.D2 }},
		{fallback, func(e *Entry) { e.PreviewReason = "" }},
	} {
		entry := test.idx.Entries()[0]
		test.change(&entry)
		if _, err := FromEntries("design.md", test.idx.source, []Entry{entry}); err == nil {
			t.Fatalf("accepted substituted preview metadata: %+v", entry)
		}
	}
}

func TestTechnicalSelectionPreservesContainerBytes(t *testing.T) {
	const row = "{\r\n>     \"id\": \"latency\", \"label\": \"P95\", \"value\": -2\r\n>   }"
	const source = "> ```chart-json\r\n> [\r\n>   " + row + "\r\n> ]\r\n> ```\r\n"
	idx := index(source)
	target := member(t, idx.Entries()[0], technical.ChartValue, "latency")
	placed(t, idx, target, row)
	a, err := idx.Select(target, idx.revision())
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []Target{
		{Kind: technical.ChartValue, Artifact: target.Artifact, Element: "other"},
		{Kind: technical.ChartValue, Artifact: Ref{Kind: "flowchart", Key: target.Artifact.Key}, Element: target.Element},
		{Kind: technical.ChartValue, Artifact: target.Artifact, Element: "late\nncy"},
		{Kind: technical.ChartValue, Artifact: target.Artifact, Element: strings.Repeat("x", 513)},
	} {
		if changed.ValidateAnchor(a) == nil {
			t.Fatalf("accepted substituted chart identity: %+v", changed)
		}
	}
}

func TestCurrentQuoteKeepsUTF8AndUsesCurrentRange(t *testing.T) {
	start, end := 2, 604
	text := "x:" + strings.Repeat("é", 301) + "tail"
	preview := CurrentQuote([]byte(text), anchor.Location{State: "attached", Start: &start, End: &end})
	if !utf8.ValidString(preview) || preview != strings.Repeat("é", 254)+"…" {
		t.Fatalf("unexpected preview: %q", preview)
	}
}
