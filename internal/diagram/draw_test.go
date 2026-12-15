package diagram

import (
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func drawingModel(t *testing.T, source string) *Diagram {
	t.Helper()
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSVGOffline(t *testing.T) {
	for _, tc := range []struct {
		source string
		labels []string
	}{
		{"flowchart LR\nA[Read & write] --> B{Ready?}", []string{"Read & write", "Ready?"}},
		{"stateDiagram-v2\nstate \"In progress\" as Busy\n[*] --> Busy\nBusy --> Failed: timeout\nFailed --> Busy: retry\nBusy --> [*]: done", []string{"In progress", "Failed", "timeout", "retry", "done"}},
		{"sequenceDiagram\nparticipant A as App\nA->>+B: Read\nNote right of B: Cached\nB-->>-A: Result", []string{"App", "B", "Read", "Cached", "Result"}},
		{"erDiagram\nCUSTOMER ||--o{ ORDER : places\nCUSTOMER {\nint id PK\n}\nORDER {\nint customer_id FK\n}", []string{"CUSTOMER", "ORDER", "places", "id", "PK", "customer_id", "FK"}},
	} {
		d := drawingModel(t, tc.source)
		t.Run(string(d.Kind), func(t *testing.T) {
			markup := SVG(d)
			if markup != SVG(d) {
				t.Fatal("drawing changed on repeat render")
			}
			var root struct {
				XMLName xml.Name `xml:"svg"`
				Role    string   `xml:"role,attr"`
				Title   string   `xml:"title"`
				Desc    string   `xml:"desc"`
				Width   int      `xml:"width,attr"`
				Height  int      `xml:"height,attr"`
				View    string   `xml:"viewBox,attr"`
				Labels  []string `xml:"g>text"`
			}
			if err := xml.Unmarshal([]byte(markup), &root); err != nil {
				t.Fatal(err)
			}
			if root.Role != "img" || root.Title != string(d.Kind) || root.Desc == "" || root.Width <= 0 || root.Height <= 0 || root.View != fmt.Sprintf("0 0 %d %d", root.Width, root.Height) {
				t.Fatalf("inaccessible drawing or incomplete bounds: %+v", root)
			}
			for _, label := range tc.labels {
				if !slices.Contains(root.Labels, label) {
					t.Errorf("missing %q from %q", label, root.Labels)
				}
			}
			// Exercise escaping independently of the parser's stricter label policy.
			const hostile = `</text><image href="https://example.invalid/" onload="attack()"/><text>&`
			if d.Kind == Sequence {
				d.Messages[0].Label = hostile
			} else {
				d.Nodes[0].Label = hostile
			}
			decoder := xml.NewDecoder(strings.NewReader(SVG(d)))
			found := false
			for {
				token, err := decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				switch tok := token.(type) {
				case xml.CharData:
					found = found || string(tok) == hostile
				case xml.StartElement:
					switch tok.Name.Local {
					case "svg", "title", "desc", "g", "text", "line", "polyline", "polygon", "rect", "circle":
					default:
						t.Fatalf("unexpected element %v", tok.Name)
					}
					for _, attr := range tok.Attr {
						name := attr.Name.Local
						if name == "id" || name == "style" || name == "href" || strings.HasPrefix(name, "on") || strings.Contains(attr.Value, "url(") {
							t.Errorf("unsafe or non-local attribute: %v", attr)
						}
					}
				}
			}
			if !found {
				t.Fatal("label not preserved as literal text")
			}
		})
	}
}

type drawnGroup struct {
	Node *int `xml:"data-node,attr"`
	Edge *int `xml:"data-edge,attr"`
	Text struct {
		Label string `xml:",chardata"`
		X     int    `xml:"x,attr"`
		Y     int    `xml:"y,attr"`
	} `xml:"text"`
	Path struct {
		Points string `xml:"points,attr"`
		Dash   string `xml:"stroke-dasharray,attr"`
	} `xml:"polyline"`
	Head struct {
		Points string `xml:"points,attr"`
	} `xml:"polygon"`
	Circles []struct{} `xml:"circle"`
}

func graphDrawing(t *testing.T, source string) (nodes, edges []drawnGroup) {
	t.Helper()
	d := drawingModel(t, source)
	var drawing struct {
		Groups []drawnGroup `xml:"g"`
	}
	if err := xml.Unmarshal([]byte(SVG(d)), &drawing); err != nil {
		t.Fatal(err)
	}
	nodes, edges = make([]drawnGroup, len(d.Nodes)), make([]drawnGroup, len(d.Edges))
	for _, g := range drawing.Groups {
		if g.Node != nil {
			nodes[*g.Node] = g
		} else if g.Edge != nil {
			edges[*g.Edge] = g
		}
	}
	return nodes, edges
}

func drawnPoints(t *testing.T, points string) []point {
	t.Helper()
	var result []point
	for field := range strings.FieldsSeq(points) {
		var p point
		if _, err := fmt.Sscanf(field, "%d,%d", &p.x, &p.y); err != nil {
			t.Fatal(err)
		}
		result = append(result, p)
	}
	if len(result) < 2 {
		t.Fatalf("missing geometry: %q", points)
	}
	return result
}

func TestGraphBranchesAndReturn(t *testing.T) {
	for _, dir := range []string{"LR", "RL", "TD", "TB", "BT"} {
		t.Run(dir, func(t *testing.T) {
			nodes, edges := graphDrawing(t, "graph "+dir+"\nA[Start] --> B{Ready?}\nB -->|yes| C[Run] --> D[Done]\nB -->|no| E[Run]\nE --> B")
			axis := func(p point) int {
				switch dir {
				case "LR":
					return p.x
				case "RL":
					return -p.x
				case "BT":
					return -p.y
				default:
					return p.y
				}
			}
			position := func(i int) point { return point{nodes[i].Text.X, nodes[i].Text.Y} }
			if nodes[2].Text.Label != "Run" || nodes[4].Text.Label != "Run" || position(2) == position(4) || edges[1].Text.Label != "yes" || edges[3].Text.Label != "no" {
				t.Fatal("branches or repeated labels merged")
			}
			for i, pair := range [][2]int{{0, 1}, {1, 2}, {2, 3}, {1, 4}, {4, 1}} {
				from, to := axis(position(pair[0])), axis(position(pair[1]))
				path := drawnPoints(t, edges[i].Path.Points)
				arrow := drawnPoints(t, edges[i].Head.Points)
				tip := path[len(path)-1]
				if (i == 4) != (from > to) || axis(path[0]) <= from || axis(tip) >= to || arrow[0] != tip || axis(arrow[1]) >= axis(tip) {
					t.Errorf("edge %d does not leave and enter in %s: %v to %v, route %v, head %v", i, dir, from, to, path, arrow)
				}
			}
		})
	}
}

func TestGraphCrossedTracks(t *testing.T) {
	for _, dir := range []string{"LR", "RL", "TD", "TB", "BT"} {
		t.Run(dir, func(t *testing.T) {
			for _, source := range []string{
				"A; B; C; D; C -->|c| W; A -->|a| X; D -->|d| Y; B -->|b| Z",
				"A; B; C; D; W -->|c| C; X -->|a| A; Y -->|d| D; Z -->|b| B",
				"W; X; Y; Z; C -->|c| W; A -->|a| X; D -->|d| Y; B -->|b| Z; A --> W; D --> Z; W --> C; Z --> B",
				"A --> B; A --> C; B --> E; B --> D; C --> D; C --> E; E --> A; D --> D; A --> D",
			} {
				_, edges := graphDrawing(t, "flowchart "+dir+"\n"+source)
				checkGraphCrossings(t, source, edges)
			}
		})
	}
}

// At a crossing both paths must continue straight through. No turn or
// endpoint may lie on another path.
func checkGraphCrossings(t *testing.T, source string, edges []drawnGroup) {
	t.Helper()
	paths := make([][]point, len(edges))
	for i, edge := range edges {
		paths[i] = slices.Compact(drawnPoints(t, edge.Path.Points))
	}
	for i, path := range paths {
		for h, p := range path {
			if h > 0 && h+1 < len(path) {
				a, b := path[h-1], path[h+1]
				if a.x == b.x || a.y == b.y {
					continue // straight run
				}
			}
			for j, other := range paths {
				if i == j {
					continue
				}
				for k, b := range other[1:] {
					a := other[k]
					if min(a.x, b.x) <= p.x && p.x <= max(a.x, b.x) && min(a.y, b.y) <= p.y && p.y <= max(a.y, b.y) {
						t.Fatalf("%s: edge %d meets edge %d at %v: %v and %v", source, i, j, p, path, other)
					}
				}
			}
		}
	}
}

func TestGraphDistinctPaths(t *testing.T) {
	nodes, edges := graphDrawing(t, "stateDiagram\n[*] --> Busy\nBusy --> Busy: retry\nBusy --> [*]: done")
	if len(nodes[0].Circles) != 1 || len(nodes[2].Circles) != 2 {
		t.Fatal("entry and exit not distinguishable")
	}
	loop := drawnPoints(t, edges[1].Path.Points)
	outside := false
	for _, p := range loop {
		outside = outside || p.x > nodes[1].Text.X+40 || p.x < nodes[1].Text.X-40
	}
	if !outside || edges[1].Text.Label != "retry" {
		t.Errorf("self-transition hidden behind state: %v", loop)
	}
	_, edges = graphDrawing(t, "flowchart LR\nA --- B\nA -.-> B\nA ==> B")
	if edges[0].Head.Points != "" || edges[1].Path.Dash == "" || edges[1].Head.Points == "" || edges[1].Head.Points == edges[2].Head.Points {
		t.Fatal("parallel edges lost their different arrowheads or endpoints")
	}
}

func TestSVGLayoutLimit(t *testing.T) {
	var source strings.Builder
	source.WriteString("flowchart LR\n")
	for i := range 10 {
		if i > 0 {
			source.WriteString(" --> ")
		}
		fmt.Fprintf(&source, "N%d[%s]", i, strings.Repeat("W", 120))
	}
	if SVG(drawingModel(t, source.String())) != "" {
		t.Fatal("over-wide drawing should fall back in full")
	}
}
