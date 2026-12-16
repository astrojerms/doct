package diagram

import (
	"encoding/xml"
	"slices"
	"strings"
	"testing"
)

func TestDiagramMemberEvidence(t *testing.T) {
	for _, tc := range []struct {
		family, source string
		// Each row gives kind, key (or implicit key prefix), and the exact
		// defining statement, without separator or outer indentation.
		want [][3]string
	}{
		{"flowchart", "flowchart LR\r\n  A --> B[Run] -->|ok| C ; A[Début] \r\n", [][3]string{
			{"node", "B", "A --> B[Run] -->|ok| C"},
			{"node", "C", "A --> B[Run] -->|ok| C"},
			{"edge", "A->B@sha256:", "A --> B[Run] -->|ok| C"},
			{"edge", "B->C@sha256:", "A --> B[Run] -->|ok| C"},
			{"node", "A", "A[Début]"},
		}},
		{"state", "stateDiagram-v2\n[*] --> Busy\nBusy --> [*]: done\nstate \"In progress\" as Busy\n%% edge: retry\nBusy --> Busy: again", [][3]string{
			{"node", "[*]:start", "[*] --> Busy"},
			{"edge", "[*]:start->Busy@sha256:", "[*] --> Busy"},
			{"node", "[*]:end", "Busy --> [*]: done"},
			{"edge", "Busy->[*]:end@sha256:", "Busy --> [*]: done"},
			{"node", "Busy", `state "In progress" as Busy`},
			{"edge", "id:retry", "Busy --> Busy: again"},
		}},
		{"sequence", "sequenceDiagram\nNote over Q: open\n%% edge: send\nW->>+Q: ping\nQ-->>-W: pong\nactor W as Worker\nactivate W\ndeactivate W", [][3]string{
			{"participant", "Q", "Note over Q: open"},
			{"edge", "id:send", "W->>+Q: ping"},
			{"edge", "Q->W@sha256:", "Q-->>-W: pong"},
			{"participant", "W", "actor W as Worker"},
		}},
		{"er", "erDiagram\r\n%% edge: _placed-2\r\nJOB ||--o{ QUEUE : places\r\n JOB[Task] {\r\n  int id PK\r\n  %% comment\r\n }\r\n", [][3]string{
			{"node", "QUEUE", "JOB ||--o{ QUEUE : places"},
			{"edge", "id:_placed-2", "JOB ||--o{ QUEUE : places"},
			{"node", "JOB", "JOB[Task] {\r\n  int id PK\r\n  %% comment\r\n }"},
		}},
	} {
		t.Run(tc.family, func(t *testing.T) {
			_, got := Identity(readGraph(t, tc.source))
			if len(got) != len(tc.want) {
				t.Fatalf("wrong set of choices: %+v", got)
			}
			for i, e := range got {
				want := tc.want[i]
				key := e.Key
				if strings.HasSuffix(want[1], "@sha256:") {
					key = key[:len(key)-64]
				}
				if e.Kind != want[0] || key != want[1] || tc.source[e.Start:e.End] != want[2] || e.Reason != "" || !ValidElement(tc.family, e.Kind, e.Key) {
					t.Errorf("member %d: %+v (%q), want %q", i, e, tc.source[e.Start:e.End], want)
				}
			}
		})
	}
}

func TestDiagramReferencesAndCompetingDeclarations(t *testing.T) {
	for _, source := range []string{
		"graph LR; A[Run] --> B; A[Run] --> C; C --> B; B --> B",
		"graph LR; A; B --> A; A; A --> B",
		"stateDiagram\nA: Run\nA --> B\nB --> A\nstate \"Run\" as A",
	} {
		_, elements := Identity(readGraph(t, source))
		seen := false
		for _, e := range elements {
			if e.Key == "A" {
				if seen || e.Reason != "ambiguous" {
					t.Fatalf("competing definitions given a target: %+v", e)
				}
				seen = true
			} else if e.Reason != "" {
				t.Errorf("ordinary references made choice unavailable: %+v", e)
			}
		}
		if !seen {
			t.Fatalf("lost the ambiguous choice: %s", source)
		}
	}
	for _, source := range []string{
		"sequenceDiagram\nparticipant A as Worker\nparticipant A as Worker",
		"erDiagram\nJOB { int id }\nJOB { int id }",
	} {
		if d, err := Parse(source); d != nil || err == nil {
			t.Errorf("expanded grammar to allow unsupported duplicate: %s", source)
		}
	}
}

func TestConnectionNameConflicts(t *testing.T) {
	for _, body := range []string{
		"A --> B\nA --> B",
		"%% edge: retry\nA --> B\n%% edge: retry\nB --> C",
		"%% edge: retry\nA --> B --> C",
		"%% edge: retry\nA --> B; B --> C",
		"%% edge: retry\n%% edge: other\nA --> B",
		"%% edge: retry\nA --> B\n%% edge: retry\n\n",
		"%% edge: retry\nA --> B\n%% edge: retry\nC",
		"%% edge: not a name\nA --> B",
	} {
		_, elements := Identity(readGraph(t, "flowchart LR\n"+body+"\nC --> D"))
		blocked, available := 0, 0
		for _, e := range elements {
			if e.Kind != "edge" {
				continue
			}
			if strings.HasPrefix(e.Key, "C->D@") && e.Reason == "" {
				available++
			} else if e.Reason == "ambiguous" {
				blocked++
			} else {
				t.Errorf("%s: unexpected choice %+v", body, e)
			}
		}
		if blocked == 0 || available != 1 {
			t.Errorf("%s: lost conflict or unrelated choice: %+v", body, elements)
		}
	}
	_, elements := Identity(readGraph(t, "flowchart TD\n%% edge: retry\nA --> B\nA --> B\n%% edge: other\nA --> B\nB --> A"))
	for _, e := range elements {
		if strings.HasPrefix(e.Key, "A->B@") != (e.Reason == "ambiguous") {
			t.Errorf("distinguish named edges without inventing an anonymous identity: %+v", e)
		}
	}
}

func TestStructureIgnoresLayoutNotRelationships(t *testing.T) {
	for _, tc := range []struct{ original, moved, changed string }{
		{"graph LR; A[Run] -->|yes| B; B --> C", "flowchart TD; B --> C; A[Go] -- yes --> B", "flowchart TD; B --> C; A[Go] -- yes --> B; A -->|yes| B"},
		{"graph LR; A --> B", "flowchart BT; A[Other] --> B", "flowchart BT; B --> A"},
		{"graph LR; A -->|yes| B", "flowchart TB; A -- yes --> B", "graph LR; A -->|no| B"},
		{"stateDiagram\nA --> B: send\nB: Ready", "stateDiagram-v2\ndirection LR\nB: Run\nA --> B: send", "stateDiagram\nA --> B: retry"},
		{"sequenceDiagram\nA->>B: ping", "sequenceDiagram\nparticipant B as Q\nA->>B: ping", "sequenceDiagram\nA-->>B: ping"},
		{"erDiagram\nA ||--o{ B : links", "erDiagram\nB[Other]\nA ||--o{ B : links", "erDiagram\nA ||--|{ B : links"},
	} {
		original, before := Identity(readGraph(t, tc.original))
		moved, after := Identity(readGraph(t, tc.moved))
		changed, _ := Identity(readGraph(t, tc.changed))
		if original != moved || original == changed {
			t.Errorf("wrong parent identity: %+v", tc)
		}
		for _, e := range before {
			if !slices.ContainsFunc(after, func(candidate Element) bool {
				return candidate.Kind == e.Kind && candidate.Key == e.Key && candidate.Reason == ""
			}) {
				t.Errorf("%s: lost %s on move", tc.moved, e.Key)
			}
		}
	}
}

func TestNameHintsAndStoredKeys(t *testing.T) {
	maxName := strings.Repeat("A", 64)
	unsupported := " \t%% id: Job-1\r\nunknownDiagram\n%% id: _\n%% id: Job-1\nignored %% id: B\n%% id: 0\n%% id: " + maxName + "\n%% id: " + maxName + "a"
	if names := Names(unsupported); !slices.Equal(names, []string{"Job-1", "_", "Job-1", "", maxName, ""}) {
		t.Fatalf("lost competing, invalid or unsupported name hints: %q", names)
	}
	for _, invalid := range [][3]string{
		{"sequence", "node", "A"}, {"state", "participant", "A"}, {"flowchart", "node", "[*]:start"},
		{"state", "node", "A-B"}, {"state", "edge", "[*]:end->A@sha256:" + strings.Repeat("0", 64)},
		{"flowchart", "edge", "A->B@sha256:" + strings.Repeat("F", 64)}, {"sequence", "edge", "id:two words"},
		{"er", "edge", "A->B"}, {"unknown", "edge", "id:send"}, {"flowchart", "edge", "id:" + maxName + "a"},
	} {
		if ValidElement(invalid[0], invalid[1], invalid[2]) {
			t.Errorf("accepted invalid key %q", invalid)
		}
	}
}

func TestDrawingMembersMapToTheirOwnGeometry(t *testing.T) {
	for _, tc := range []struct {
		source string
		// Keys in drawing order, not in the order of the source declarations.
		groups []string
	}{
		{"flowchart LR\n%% edge: first\nA --> B[Run]\nA[Run]\n%% edge: second\nB --> A", []string{"id:first", "id:second", "A", "B"}},
		{"stateDiagram\n%% edge: enter\n[*] --> A\n%% edge: leave\nA --> [*]", []string{"id:enter", "id:leave", "[*]:start", "A", "[*]:end"}},
		{"sequenceDiagram\nNote right of W: waiting\n%% edge: call\nW ->> Q: ask\nparticipant W as Worker", []string{"W", "Q", "", "id:call"}},
		{"erDiagram\n%% edge: places\nA ||--o{ B : runs\nA[Job]", []string{"A", "B", "id:places"}},
	} {
		d := readGraph(t, tc.source)
		_, members := Identity(d)
		var root struct {
			Groups []struct {
				Index   *int       `xml:"data-element,attr"`
				Labels  []string   `xml:"text"`
				Paths   []struct{} `xml:"polyline"`
				Lines   []struct{} `xml:"line"`
				Boxes   []struct{} `xml:"rect"`
				Circles []struct{} `xml:"circle"`
			} `xml:"g"`
		}
		if err := xml.Unmarshal([]byte(SVG(d)), &root); err != nil || len(root.Groups) != len(tc.groups) {
			t.Fatalf("%s: missing drawing groups: %v", d.Kind, err)
		}
		seen := make(map[int]bool)
		for i, g := range root.Groups {
			if tc.groups[i] == "" {
				if g.Index != nil {
					t.Fatal("sequence note offered as a message")
				}
				continue
			}
			if g.Index == nil || *g.Index >= len(members) || seen[*g.Index] {
				t.Fatalf("%s group %d: invalid geometry mapping", d.Kind, i)
			}
			seen[*g.Index] = true
			e := members[*g.Index]
			if e.Key != tc.groups[i] || e.Reason != "" {
				t.Errorf("%s group %d: mapped %+v, want %s", d.Kind, i, e, tc.groups[i])
			}
			if e.Kind == "edge" && len(g.Paths)+len(g.Lines) == 0 || e.Kind != "edge" && len(g.Boxes)+len(g.Circles) == 0 {
				t.Errorf("no hit geometry for %s", e.Key)
			}
			for _, label := range g.Labels {
				if !strings.Contains(e.Description, label) {
					t.Errorf("lost label %q from %q", label, e.Description)
				}
			}
		}
		if len(seen) != len(members) {
			t.Errorf("%s: some members lack a hit target", d.Kind)
		}
	}
}
