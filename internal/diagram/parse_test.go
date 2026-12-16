package diagram

import (
	"fmt"
	"strings"
	"testing"
)

func readGraph(t *testing.T, source string) *Diagram {
	t.Helper()
	d, err := Parse(source)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	return d
}

func TestFlowBranchIdentityAndEvidence(t *testing.T) {
	const source = "  %% id: 稼働\r\nflowchart LR\r\n\r\n" +
		"  A[Start] --> B{Ready?}\r\n" +
		"  B -->|yes| C[Run] --> D[Done]\r\n" +
		"  B -->|no| E[Run]\r\n  E --> B\r\n  E --> B\r\n"
	d := readGraph(t, source)
	if d.Kind != Flowchart || d.Direction != LR || len(d.Nodes) != 5 || len(d.Edges) != 6 {
		t.Fatalf("incomplete graph: %+v", d)
	}
	for i, label := range []string{"Start", "Ready?", "Run", "Done", "Run"} {
		n := d.Nodes[i]
		if n.ID != string("ABCDE"[i]) || n.Label != label {
			t.Errorf("node %d: %+v", i, n)
		}
	}
	if d.Nodes[1].Shape != Diamond || d.Nodes[2].Shape != Rectangle {
		t.Errorf("wrong branch shapes: %+v", d.Nodes)
	}
	for i, want := range []struct{ from, to, label, statement string }{
		{"A", "B", "", "A[Start] --> B{Ready?}"},
		{"B", "C", "yes", "B -->|yes| C[Run]"},
		{"C", "D", "", "C[Run] --> D[Done]"},
		{"B", "E", "no", "B -->|no| E[Run]"},
		{"E", "B", "", "E --> B"},
		{"E", "B", "", "E --> B"},
	} {
		e := d.Edges[i]
		if e.Arrow != Directed || e.From != want.from || e.To != want.to || e.Label != want.label || source[e.Span.Start:e.Span.End] != want.statement {
			t.Errorf("edge %d: %+v, want %+v", i, e, want)
		}
	}
	if d.Edges[5].Span.Start != strings.LastIndex(source, "E --> B") || d.Edges[4].Span.Start != strings.Index(source, "E --> B") {
		t.Errorf("repeated edges lost their positions: %+v", d.Edges)
	}
	refs := d.Nodes[4].Refs
	if len(refs) != 3 || source[refs[0].Start:refs[0].End] != "E[Run]" || refs[1].Start != d.Edges[4].Span.Start || refs[2].Start != d.Edges[5].Span.Start {
		t.Errorf("wrong evidence for second Run: %+v", refs)
	}
}

func TestGraphShapesAndDirections(t *testing.T) {
	for _, dir := range []Direction{LR, RL, TB, TD, BT} {
		source := fmt.Sprintf(`graph   %s; a-1-->b; a-1(["Café; [ready] %s"]); b(Check) -- "it's ok" --> c((Finish)) -.->|retry| b; b ==> d --- e`, dir, dir)
		d := readGraph(t, source)
		if d.Direction != dir || len(d.Nodes) != 5 || len(d.Edges) != 5 {
			t.Fatalf("%s: %+v", dir, d)
		}
		for i, want := range []Shape{Stadium, Rounded, Circle, Rectangle, Rectangle} {
			if d.Nodes[i].Shape != want {
				t.Errorf("%s node %d: %+v", dir, i, d.Nodes[i])
			}
		}
		if n := d.Nodes[0]; n.ID != "a-1" || n.Label != "Café; [ready] "+string(dir) || len(n.Refs) != 2 || source[n.Refs[0].Start:n.Refs[0].End] != "a-1" {
			t.Errorf("late declaration replaced identity: %+v", n)
		}
		for i, want := range []Arrow{Directed, Directed, Dotted, Thick, Open} {
			if d.Edges[i].Arrow != want {
				t.Errorf("%s edge %d: %+v", dir, i, d.Edges[i])
			}
		}
		if d.Edges[1].Label != "it's ok" || d.Edges[2].Label != "retry" {
			t.Errorf("wrong edge labels: %+v", d.Edges)
		}
	}
}

func TestStateRetryPath(t *testing.T) {
	for _, name := range []string{"stateDiagram", "stateDiagram-v2"} {
		source := name + `
	state "In progress" as Busy
	[*] --> Busy
	Busy --> Failed: timeout
	Failed --> Busy: retry
	Busy --> [*]: done`
		d := readGraph(t, source)
		if d.Kind != State || d.Direction != TB || len(d.Nodes) != 4 || len(d.Edges) != 4 {
			t.Fatalf("%s: %+v", name, d)
		}
		busy, entry, failed, exit := d.Nodes[0], d.Nodes[1], d.Nodes[2], d.Nodes[3]
		if busy.ID != "Busy" || busy.Label != "In progress" || len(busy.Refs) != 5 || failed.Label != "Failed" || failed.Shape != Rounded {
			t.Errorf("%s: wrong states: %+v", name, d.Nodes)
		}
		if entry.Shape != Start || exit.Shape != End || entry.ID == exit.ID || entry.Refs[0].Start != strings.Index(source, "[*]") || exit.Refs[0].Start != strings.LastIndex(source, "[*]") {
			t.Errorf("%s: entry/exit confused: %+v %+v", name, entry, exit)
		}
		for i, want := range []struct{ from, to, label string }{
			{entry.ID, "Busy", ""}, {"Busy", "Failed", "timeout"}, {"Failed", "Busy", "retry"}, {"Busy", exit.ID, "done"},
		} {
			e := d.Edges[i]
			if e.From != want.from || e.To != want.to || e.Label != want.label || e.Arrow != Directed {
				t.Errorf("%s transition %d: %+v", name, i, e)
			}
		}
	}
	d := readGraph(t, "stateDiagram-v2\r\n direction\tRL\r\nBusy-->Busy: retry: 1\r\nBusy: In progress")
	if d.Direction != RL || len(d.Nodes) != 1 || d.Nodes[0].Label != "In progress" || len(d.Edges) != 1 || d.Edges[0].Label != "retry: 1" {
		t.Errorf("self-loop with late description: %+v", d)
	}
}

func TestMermaidKindDoesNotRequireValidBody(t *testing.T) {
	for source, want := range map[string]Kind{
		" \r\n %% id: title\r\n graph LR; A -->":      Flowchart,
		"flowchart XX":                                Flowchart,
		"stateDiagram-v2\nstate {":                    State,
		"sequenceDiagram\n???":                        Sequence,
		"erDiagram\nBAD {":                            ER,
		"graphical LR":                                "",
		"%% stateDiagram\nclassDiagram\nflowchart TB": "",
	} {
		if got := KindOf(source); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestMermaidEntityEscapesFallBackToSource(t *testing.T) {
	for _, source := range []string{
		"stateDiagram-v2\nPending --> Approved: age #62; 18",
		"sequenceDiagram\nA->>B: SELECT 1#59;",
		"sequenceDiagram\nA->>B: Retry#59; Note over B: Cached",
		`flowchart LR; A["Use #quot;quotes#quot;"] --> B`,
		`flowchart LR; A["Read &amp; write"] --> B`,
		`flowchart LR; A -->|retry #x3b;| B`,
		`sequenceDiagram; A->>B: Read &copy; B-->>A: Cached`,
		`erDiagram; CUSTOMER ||--o{ ORDER : "places #amp; tracks"`,
	} {
		if d, err := Parse(source); d != nil || err == nil {
			t.Errorf("accepted unsupported entity in %q: %+v", source, d)
		}
	}
}

func TestMermaidLiteralHashesAndComments(t *testing.T) {
	const source = "graph LR\r\n  %% #59; #quot;\r\n" + `A["C#; R&D #42 open"]; A --> B`
	d := readGraph(t, source)
	if len(d.Nodes) != 2 || d.Nodes[0].Label != "C#; R&D #42 open" || len(d.Edges) != 1 || d.Edges[0].Span.Start != strings.Index(source, "A --> B") {
		t.Fatalf("lost a literal or statement boundary: %+v", d)
	}
	if !strings.Contains(SVG(d), "C#; R&amp;D #42 open") {
		t.Error("literal label was not escaped as text")
	}
}

func TestFlowShapeBoundaries(t *testing.T) {
	const header = "flowchart LR\n"
	for _, body := range []string{
		"Client [Web app] --> API [Backend]",
		"Client --> API\t[Backend]",
		"Client --> API (Backend)",
		"Client --> API ([Backend])",
		"Client --> API ((Backend))",
		"Client --> API\nAPI {Ready?}",
	} {
		if d, err := Parse(header + body); d != nil || err == nil {
			t.Errorf("drew a detached shape in %q: %+v", body, d)
		}
	}
	const source = header + "\tClient[ Web app ]\t -->  \tAPI[ Backend ]  "
	d := readGraph(t, source)
	if len(d.Nodes) != 2 || d.Nodes[0].Label != "Web app" || d.Nodes[1].Label != "Backend" ||
		len(d.Edges) != 1 || d.Edges[0].From != "Client" || d.Edges[0].To != "API" {
		t.Fatalf("lost labels or connection around whitespace: %+v", d)
	}
}

func TestFlowQuotedLabelBoundaries(t *testing.T) {
	const start = "flowchart LR\nStart --> Client\n"
	for _, branch := range []string{
		`Client[ "Web app" ] --> API[Backend]`,
		"Client(\t\"Web app\")",
		`Client([ "Web app"])`,
		`Client(( "Web app"))`,
		`Client{ "Ready?"}`,
		`Client -->| "send"| API`,
		"Client --- |\t\"send\" | API",
		`Client -.-> | "send"| API`,
		`Client ==> | "send"| API`,
	} {
		if d, err := Parse(start + branch); d != nil || err == nil {
			t.Errorf("drew a graph with whitespace before a quote in %q: %+v", branch, d)
		}
	}

	const source = "flowchart LR\n" +
		`Client["Web app" ] --> |"send" | API("Backend") ---| cache | DB(["Store" ])` + "\n" +
		"DB --\t\"read\"--> Check((\"Check\"\t)) --  \"retry\"  --> Ready{\"Ready?\" }"
	d := readGraph(t, source)
	if len(d.Nodes) != 5 || len(d.Edges) != 4 {
		t.Fatalf("incomplete graph: %+v", d)
	}
	for i, want := range []string{"Web app", "Backend", "Store", "Check", "Ready?"} {
		if d.Nodes[i].Label != want {
			t.Errorf("node %d: got %q, want %q", i, d.Nodes[i].Label, want)
		}
	}
	for i, want := range []string{"send", "cache", "read", "retry"} {
		if d.Edges[i].Label != want {
			t.Errorf("edge %d: got %q, want %q", i, d.Edges[i].Label, want)
		}
	}
}

func TestFlowLinkBoundaries(t *testing.T) {
	const start = "flowchart LR\nA -- allow --> B\n"
	for _, branch := range []string{
		"A -- deny ---> C",
		"A -- deny ----> C",
		`A -- "deny" ---> C`,
		"A -- deny x--> C",
		"A -- deny o--> C",
		"A -- deny --- C --> D",
		"A --->|deny| C",
		"A -..-> C",
		"A ===> C",
	} {
		if d, err := Parse(start + branch); d != nil || err == nil {
			t.Errorf("drew unsupported branch %q: %+v", branch, d)
		}
	}
	d := readGraph(t, start+"A -- read-only\t--> C -->|retry-| D")
	if len(d.Edges) != 3 || d.Edges[0].Label != "allow" || d.Edges[1].Label != "read-only" || d.Edges[2].Label != "retry-" {
		t.Fatalf("lost supported branch text: %+v", d.Edges)
	}
}

func TestMermaidUnsupportedProductionsFallBackToSource(t *testing.T) {
	for _, source := range []string{
		"flowchart LR\nA(-Start-) --> B[Run]",
		"graph TD\nA --> B(-Start/)",
		"flowchart LR\nA --> B((-Start-))",
		"flowchart LR\nA --> B(-unfinished)",
		"flowchart LR\nA --> B[|key:value|Run]",
		"flowchart LR\nA --> B[fa:fa-user Account]",
		"flowchart LR\nA --> B\nflowchart-elk",
		"graph TD\nA --> B\ninterpolate",
		"graph TD\nA --> B\nx-->C",
		"stateDiagram-v2\n[*] --> In-Progress\nIn-Progress --> [*]",
		"stateDiagram\nIn-Progress --> [*]",
		"stateDiagram\nIn-Progress: retry",
		"stateDiagram-v2\nstate \"Working\" as In-Progress",
		"stateDiagram\n[*] --> Busy\nACCTITLE: Working",
		"stateDiagram-v2\nAccDescr: Workflow\nIdle --> Busy",
		"stateDiagram\nIdle --> Busy: direction LR",
		"stateDiagram\nIdle --> Busy: retry:::red",
		"stateDiagram-v2\nIdle --> Busy; Busy --> [*]",
		"sequenceDiagram\nA->>B: Hello\nloop->>B: Again",
		"sequenceDiagram\nparticipant End as Exit\nA->>End: Done",
		"sequenceDiagram\nA->>B: Hello\nNote over AUTONUMBER: Count",
		"erDiagram\naccDescr {\nCustomer orders\n}\nCUSTOMER ||--o{ ORDER : places",
		"erDiagram\nCUSTOMER ||--o{ ORDER : places\nACCDESCR{ Customer orders }",
		"erDiagram\nCUSTOMER ||--o{ ORDER : places\nsubgraph\nend",
		"erDiagram\nCUSTOMER ||--o{ ORDER : places()",
		"erDiagram\nCUSTOMER[New customer] { int id PK }",
		"erDiagram\nCUSTOMER[Client] ||--o{ ORDER : places",
		"erDiagram\nCUSTOMER { int PK }",
		"erDiagram\nO{ int id PK }",
		"erDiagram\nU||--o{ ORDER : places",
		"erDiagram\nCUSTOMER[\"100%\"]",
		"erDiagram\nCUSTOMER { int id PK }; ORDER",
	} {
		if d, err := Parse(source); d != nil || err == nil {
			t.Errorf("drew unsupported production in %q: %+v", source, d)
		}
	}
}

func TestMermaidQuotedLabelsKeepLiteralDelimiters(t *testing.T) {
	flow := readGraph(t, `flowchart LR
job-1("-Start-") --> job-2["/Run/"]`)
	if flow.Nodes[0].Shape != Rounded || flow.Nodes[0].Label != "-Start-" || flow.Nodes[1].Shape != Rectangle || flow.Nodes[1].Label != "/Run/" {
		t.Fatalf("wrong quoted shapes: %+v", flow.Nodes)
	}
	state := readGraph(t, `stateDiagram-v2
state "In-Progress" as In_Progress
[*] --> In_Progress
In_Progress --> [*]`)
	if state.Nodes[0].Label != "In-Progress" || state.Edges[0].To != "In_Progress" || state.Edges[1].From != "In_Progress" {
		t.Fatalf("wrong named state: %+v", state)
	}
	er := readGraph(t, `erDiagram
CUSTOMER["New customer"] { int id PK }
CUSTOMER ||--o{ ORDER : "places orders"`)
	if er.Nodes[0].Label != "New customer" || er.Edges[0].Label != "places orders" {
		t.Fatalf("wrong quoted entity or role: %+v", er)
	}
}

func TestMalformedOrActiveGraphHasNoPartialModel(t *testing.T) {
	for _, source := range []string{
		"", "graph LR", "graph LR\n%% comments only", "graph LR unexpected\nA", "graph other\nA", "pie\nA",
		"%%{init: {}}%%\ngraph LR\nA", "graph LR\nA\n  %% {config: {}}%%", "graph LR\nA\xff",
		"stateDiagram-v2\ndirection RL", "stateDiagram\nA --> B\nB -->", "stateDiagram\nA --> B:",
		"stateDiagram\nA --> B --> C", "stateDiagram\n[*]", "stateDiagram\nstate \"Busy\" as A B",
		"stateDiagram\nstate \"first\" as S\nS: second", "stateDiagram\nA --> B: <script>",
		"stateDiagram\nstate Parent {\n[*] --> A\n}", "stateDiagram\nA --> B\nnote right of A: details",
	} {
		if d, err := Parse(source); d != nil || err == nil {
			t.Errorf("accepted %q: %+v", source, d)
		}
	}
	for _, bad := range []string{
		`A -->`, `A --> B -->`, `A --x B`, `A---oB`, `A ---xB`, `A -->|| B`, `A -->|yes B`, `A --> B trailing`,
		`A{unfinished`, `B[label)`, `B["unterminated]`, `A["one" "two"]`, `A[]`, `A[" "]`, `A[[nested]]`, `A[/other/]`,
		`A[one]; A[two]`, `A[one]; A(one)`, `A@{ shape: rect }`, `A & B --> C`, `A --> B:::red`, `A <--> B`,
		`click B "https://example.invalid"`, `classDef red fill:red`, `style A stroke:red`, `subgraph`, `end`, `sequenceDiagram`,
		`A["<img src='https://example.invalid'>"]`, `A["[link](https://example.invalid)"]`, "A[\"`markup`\"]", "A[\x1b]", "A[\u202eabc]",
	} {
		if d, err := Parse("flowchart TD\nA --> B\n" + bad); d != nil || err == nil {
			t.Errorf("bad suffix %q gave a partial diagram: %+v", bad, d)
		}
	}
}

func TestGraphBudgetsRejectRatherThanTruncate(t *testing.T) {
	const head = "graph LR\n"
	var nodes strings.Builder
	for i := range maxNodes {
		fmt.Fprintf(&nodes, "N%d;", i)
	}
	for _, tc := range []struct{ what, atLimit, over string }{
		{"source bytes", head + "A\n%%" + strings.Repeat(" ", MaxSource-len(head)-4), " "},
		{"nodes", head + nodes.String(), "Extra"},
		{"edges in one chain", head + "A" + strings.Repeat("-->A", maxEdges), "-->A"},
		{"statements", head + strings.Repeat("A;", maxStatements), "A"},
		{"ID bytes", head + strings.Repeat("a", 64), "b"},
		{"label runes", head + "A[" + strings.Repeat("é", maxLabel) + "]", ""},
	} {
		t.Run(tc.what, func(t *testing.T) {
			readGraph(t, tc.atLimit)
			over := tc.atLimit + tc.over
			if tc.over == "" {
				over = strings.Replace(tc.atLimit, "]", "é]", 1)
			}
			if d, err := Parse(over); d != nil || err == nil {
				t.Fatalf("over-limit %s yielded a drawing", tc.what)
			}
		})
	}
}
