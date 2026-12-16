package artifact

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func TestWireTargetRequiresExactVariant(t *testing.T) {
	const whole = `{"kind":"artifact","artifact":{"kind":"image","key":"id:panel"}}`
	const rect = `"rect":{"x":0,"y":0,"width":10000,"height":10000}`
	region := `{"kind":"region","artifact":{"kind":"image","key":"id:panel"},"image":{"path":"panel.svg","sha256":"` + strings.Repeat("a", 64) + `"},` + rect + `}`
	for _, text := range []string{whole, region} {
		var v Target
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(v)
		if err != nil || string(encoded) != text {
			t.Fatalf("target changed: %s (%v)", encoded, err)
		}
	}
	for _, text := range []string{
		`null`, `{}`, `{"kind":"artifact","artifact":null}`,
		strings.Replace(whole, `"artifact":`, `"artifact":{},"artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"element":"","artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"image":{},"artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"rect":{},"artifact":`, 1),
		strings.Replace(whole, `"key":`, `"unknown":true,"key":`, 1),
		strings.Replace(whole, `"key":`, `"Key":`, 1),
		strings.Replace(whole, "id:panel", "id:9panel", 1),
		strings.Replace(whole, "id:panel", "id:"+strings.Repeat("a", 65), 1),
		strings.Replace(region, `"x":0,`, "", 1),
		strings.Replace(region, `"y":0,`, `"y":null,`, 1),
		strings.Replace(region, `"x":0`, `"x":0.5`, 1),
		strings.Replace(region, `"x":0`, `"x":0,"x":0`, 1),
		strings.Replace(region, `"y":0`, `"y":1`, 1),
		strings.Replace(region, "10000", "0", 1),
		strings.Replace(region, "panel.svg", "../panel.svg", 1),
		strings.Replace(region, "panel.svg", "https://host/panel.svg", 1),
		strings.Replace(region, "aaaa", "AAaa", 1),
		strings.Replace(region, "region", "artifact", 1),
		strings.Replace(region, `"kind":"image"`, `"kind":"code"`, 1),
	} {
		var v Target
		if err := json.Unmarshal([]byte(text), &v); err == nil {
			t.Errorf("accepted %s as %v", text, v)
		}
	}
}

func TestInvalidTargetCombinations(t *testing.T) {
	image := Image{Path: "panel.png", SHA256: strings.Repeat("e", 64)}
	for _, v := range []Target{
		{Kind: "node", Artifact: Ref{Kind: "sequence", Key: "id:example"}, Element: "A"},
		{Kind: "participant", Artifact: Ref{Kind: "state", Key: "id:example"}, Element: "A"},
		{Kind: "artifact", Artifact: Ref{Kind: "state", Key: "id:example"}, Element: "A"},
		{Kind: "edge", Artifact: Ref{Kind: "code", Key: "id:example"}, Element: "id:ok"},
		{Kind: "region", Artifact: Ref{Kind: "image", Key: "id:example"}, Image: image, Rect: Rect{X: 1, Width: math.MaxInt, Height: 1}},
		{Kind: "region", Artifact: Ref{Kind: "image", Key: hash([]byte("other.png"))}, Image: image, Rect: Rect{Width: 1, Height: 1}},
	} {
		if v.Validate() == nil {
			t.Fatalf("invalid choice accepted: %+v", v)
		}
	}
}

func TestOriginalMemberRequiresParsedStatement(t *testing.T) {
	for _, tc := range []struct {
		header, body, kind, key, wrong string
	}{
		{"graph LR", "C --> D\nA --> B", "edge", "", "A --> B"},
		{"graph LR", "A -->|yes| B\nA -->|no| B", "edge", "", "A -->|no| B"},
		{"graph LR", "A --> B", "edge", "", "B --> A"},
		{"graph LR", "A --> B", "edge", "", "A --> B; C --> D"},
		{"graph LR", "%% edge: retry\nA --> B", "edge", "id:retry", "A --> B --> C"},
		{"graph LR", "%% edge: retry\nA --> B", "edge", "id:retry", "A[B]"},
		{"graph LR", "A[Run]", "node", "A", "AA[Run]"},
		{"graph LR", "A[Run]", "node", "A", "B[A]"},
		{"stateDiagram", `state "Running" as Run`, "node", "Run", `state "Run" as Busy`},
		{"stateDiagram", "[*] --> Busy", "node", "[*]:start", "Busy --> [*]"},
		{"stateDiagram", "Busy --> Ready: ok", "edge", "", "Busy --> Ready: retry"},
		{"erDiagram", "JOB[Task]", "node", "JOB", "Task[JOB]"},
		{"erDiagram", "A ||--|| B : owns", "edge", "", "A ||--o{ B : owns"},
		{"sequenceDiagram", "actor W as Worker", "participant", "W", "actor X as Worker"},
		{"sequenceDiagram", "W->>Q: ask", "participant", "W", "Note over Q: W"},
		{"sequenceDiagram", "W->>Q: ask", "edge", "", "W-->>Q: ask"},
		{"sequenceDiagram", "W->>+Q: ask\nQ-->>-W: done", "edge", "", "W->>Q: ask"},
	} {
		orig := index(diagramBlock(tc.header + "\n%% id: example\n" + tc.body))
		target := member(t, orig.Entries()[0], tc.kind, tc.key)
		a, err := orig.Select(target, orig.revision())
		if err != nil || target.ValidateAnchor(a) != nil {
			t.Fatalf("invalid original selection for %s: %+v, %v", target, a, err)
		}
		a.Quote = tc.wrong
		if target.ValidateAnchor(a) == nil {
			t.Errorf("%s accepted incompatible %q", target, tc.wrong)
		}
	}
}

func TestOriginalImageRequiresDestination(t *testing.T) {
	region := Target{Kind: "region", Artifact: Ref{Kind: "image", Key: "id:panel"}, Image: Image{Path: "panel.svg", SHA256: strings.Repeat("0", 64)}, Rect: Rect{Width: 1, Height: 1}}
	anonymous := index("![Plan](panel.svg)").Entries()[0].Target
	for _, quote := range []string{
		"![Panel](old/panel.svg)",
		"![panel.svg](other.svg)",
		`![](<other.svg> "panel.svg")`,
		`![Outer ![Inner](panel.svg)](other.svg)`,
		"![Status:\r\n>       - Running](\r\n>   other.svg \"panel.svg\")",
		"![Status:\n    - Running](panel.svg)\n    ![Other](panel.svg)",
		`![One](panel.svg) ![Two](panel.svg)`,
		`![One](panel.svg)[two]`,
	} {
		a := anchor.Anchor{Revision: hash([]byte(quote)), Quote: quote}
		for _, target := range []Target{region, anonymous} {
			if target.ValidateAnchor(a) == nil {
				t.Errorf("%s accepted incompatible %q", target, quote)
			}
		}
	}
}

func TestOriginalNestedAndImplicitEvidence(t *testing.T) {
	for _, source := range []string{
		"> <!-- id: output -->\n> ~~~go\n>   var value int\n> ~~~",
		"> <!-- id: values -->\r\n> | Name | Value |\r\n> |---|---|\r\n> | x | y |",
		"~~~mermaid\ngraph LR\nA --> B\n\n",
		"> ~~~mermaid\r\n> %% id: queue\r\n> erDiagram\r\n> JOB[Task] {\r\n>  int id PK\r\n>  %% comment\r\n> }\r\n> ~~~",
		"- ```mermaid\r\n  graph LR\r\n  A[\"a;b\"] --> B --> C; C --> D\r\n  ```",
		diagramBlock("sequenceDiagram\nactor W as Worker\n%% edge: ping\nW->>+Q: ask\nQ-->>-W: reply"),
		diagramBlock("sequenceDiagram\nactivate W\nNote over W, Q: message\ndeactivate W"),
		"> ![alt ![inner](other.svg)](\r\n> <ui/panel image.svg>\r\n> \"title (preview)\")",
		"> - ![Status:\r\n>       - Running\r\n>       - Retrying](\r\n>   panel.svg\r\n>   \"title\")",
		"![Comparison:\n    >\n    threshold](panel.svg)",
		"- > ![Status:\r\n  >     # Starting][panel]\r\n\r\n[panel]: panel.svg",
		"![alt][panel]\n\n[panel]: a.svg",
		"![panel][]\n\n[panel]: a.svg",
		"![panel]\n\n[panel]: a.svg",
		"![outer ![nested][label]][panel]\n\n[label]: b.svg\n[panel]: a.svg",
	} {
		idx := index(source)
		if len(idx.Entries()) != 1 || idx.Entries()[0].Target.IsZero() {
			t.Fatalf("invalid fixture %q: %+v", source, idx.Entries())
		}
		e := idx.Entries()[0]
		targets := []Target{e.Target}
		for _, m := range e.Elements {
			targets = append(targets, m.Target)
		}
		for _, target := range targets {
			a, err := idx.Select(target, idx.revision())
			if err != nil {
				t.Fatal(err)
			}
			if err := target.ValidateAnchor(a); err != nil {
				t.Errorf("%s rejected %q: %v", target, a.Quote, err)
			}
		}
	}
}

func TestOriginalNamedBlocksKeepTheirKind(t *testing.T) {
	for _, tc := range []struct{ kind, wrong string }{
		{"table", "some | prose\nwith | no delimiter"},
		{"code", "~~~mermaid\ngraph LR\nA --> B\n~~~"},
		{"code", "```go\nx\n```\nprose"},
	} {
		target := Target{Kind: "artifact", Artifact: Ref{Kind: tc.kind, Key: "id:block"}}
		if target.ValidateAnchor(anchor.Anchor{Revision: hash([]byte(tc.wrong)), Quote: tc.wrong}) == nil {
			t.Errorf("%s accepted incompatible %q", target, tc.wrong)
		}
	}
}

func TestOriginalWholeDiagramRequiresMatchingIdentity(t *testing.T) {
	for _, name := range []string{"", "%% id: plan\n"} {
		for _, wrong := range []string{"stateDiagram\n" + name + "A --> B", "graph LR\n%% id: other\nA --> B", "graph LR\nA --> C"} {
			orig := index(diagramBlock("graph LR\n" + name + "A --> B"))
			target := orig.Entries()[0].Target
			a := anchor.Anchor{Revision: orig.revision(), Quote: strings.TrimSpace(diagramBlock(wrong))}
			if target.ValidateAnchor(a) == nil {
				t.Errorf("%s accepted incompatible %q", target, wrong)
			}
		}
	}
}

func TestSelectionBindsReviewedSnapshot(t *testing.T) {
	source := "![Panel](panel.png)"
	idx := index(source)
	target := idx.Entries()[0].Target
	other := document.Snapshot{Markdown: []byte("changed")}.Revision()
	if _, err := idx.Select(target, other); err == nil {
		t.Fatal("stale revision accepted")
	}
	if err := target.ValidateAnchor(anchor.Anchor{Revision: other, Quote: "changed"}); err == nil {
		t.Fatal("arbitrary text treated as an image")
	}
	region := Target{Kind: "region", Artifact: Ref{Kind: "image", Key: "id:p"}, Image: Image{Path: "a.svg", SHA256: strings.Repeat("0", 64)}, Rect: Rect{Width: 1, Height: 1}}
	if err := region.ValidateAnchor(anchor.Anchor{Revision: other, Quote: source}); err == nil {
		t.Fatal("different inline image accepted")
	}
	if err := region.ValidateAnchor(anchor.Anchor{Revision: other, Quote: "![Panel][reference]"}); err != nil {
		t.Fatal(err)
	}
}
