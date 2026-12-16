package diagram

import (
	"encoding/xml"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestEREntitiesAndRelationshipEvidence(t *testing.T) {
	source := strings.ReplaceAll(`erDiagram
  %% id: checkout
  CUSTOMER ||--o{ ORDER : places
  CUSTOMER[Client] {
    int id PK
    varchar(80) email UK "Address & login"
  }
  ORDER {
    int id PK
    int customer_id PK, FK
    string[] products
  }
  ORDER }o..|| CUSTOMER : "billed to"
  CUSTOMER ||--o{ ORDER : places
`, "\n", "\r\n")
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 2 || d.Nodes[0].ID != "CUSTOMER" || d.Nodes[0].Label != "Client" || len(d.Nodes[0].Refs) != 4 || len(d.Nodes[1].Attributes) != 3 {
		t.Fatalf("entities: %+v", d.Nodes)
	}
	fk := d.Nodes[1].Attributes[1]
	if fk.Type != "int" || fk.Name != "customer_id" || !slices.Equal(fk.Keys, []string{"PK", "FK"}) || source[fk.Span.Start:fk.Span.End] != "int customer_id PK, FK" {
		t.Fatalf("foreign key: %+v", fk)
	}
	if len(d.Edges) != 3 || d.Edges[0].Left != one || d.Edges[0].Right != many || d.Edges[1].From != "ORDER" || d.Edges[1].To != "CUSTOMER" || d.Edges[1].Arrow != ".." || d.Edges[1].Label != "billed to" || d.Edges[2].Span.Start <= d.Edges[0].Span.End {
		t.Fatalf("relations: %+v", d.Edges)
	}
	for _, i := range []int{0, 2} {
		span := d.Edges[i].Span
		if source[span.Start:span.End] != "CUSTOMER ||--o{ ORDER : places" {
			t.Fatalf("relation %d span: %+v", i, span)
		}
	}
	out := SVG(d)
	if !strings.Contains(out, "Address &amp; login") || strings.Count(out, ">places</text>") != 2 {
		t.Fatalf("incomplete or unescaped: %s", out)
	}
	var svg struct {
		Groups []struct {
			Texts []string `xml:"text"`
			Boxes []struct {
				Y      int `xml:"y,attr"`
				Height int `xml:"height,attr"`
			} `xml:"rect"`
			Paths []struct {
				Dash   string `xml:"stroke-dasharray,attr"`
				Points string `xml:"points,attr"`
			} `xml:"polyline"`
		} `xml:"g"`
	}
	if err := xml.Unmarshal([]byte(out), &svg); err != nil {
		t.Fatal(err)
	}
	g := svg.Groups
	if len(g) != 5 || !slices.Contains(g[0].Texts, "Client") || !slices.Contains(g[0].Texts, "varchar(80)") || slices.Contains(g[0].Texts, "customer_id") || !slices.Contains(g[1].Texts, "customer_id") || !slices.Contains(g[1].Texts, "PK, FK") {
		t.Fatalf("entity grouping: %+v", g)
	}
	ports := make(map[int]bool)
	for i, e := range d.Edges {
		group := g[i+2]
		path := group.Paths[0]
		if (path.Dash != "") != (e.Arrow == "..") || !slices.Contains(group.Texts, e.Label) || !slices.Contains(group.Texts, "1") || !slices.Contains(group.Texts, "0..*") {
			t.Fatalf("relationship %d: %+v", i, group)
		}
		var x1, x2, x3, x4, y1, y2, y3, y4 int
		if _, err := fmt.Sscanf(path.Points, "%d,%d %d,%d %d,%d %d,%d", &x1, &y1, &x2, &y2, &x3, &y3, &x4, &y4); err != nil {
			t.Fatal(err)
		}
		if x1 != x4 || x2 != x3 || x1 >= x2 || y1 != y2 || y3 != y4 {
			t.Fatalf("disconnected path %q", path.Points)
		}
		for j, y := range []int{y1, y4} {
			if e.From == "ORDER" {
				j = 1 - j
			}
			box := g[j].Boxes[0]
			if ports[y] || y <= box.Y || y >= box.Y+box.Height {
				t.Fatalf("overlapping or wrong port %d for %s", y, e.Label)
			}
			ports[y] = true
		}
	}
}

func TestERCardinalityAndSelfReference(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		want        Cardinality
	}{
		{"||", "||", one}, {"|o", "o|", optional}, {"}o", "o{", many}, {"}|", "|{", oneOrMore},
	} {
		d, err := Parse("erDiagram\nTEAM { int id PK }\nTEAM " + tc.left + "--" + tc.right + " TEAM : manages")
		if err != nil || len(d.Nodes) != 1 || len(d.Edges) != 1 || d.Edges[0].Left != tc.want || d.Edges[0].Right != tc.want {
			t.Fatalf("%+v: %+v %v", tc, d, err)
		}
		out := SVG(d)
		if strings.Count(out, ">"+string(tc.want)+"</text>") != 2 || !strings.Contains(out, ">manages</text>") {
			t.Fatalf("missing endpoint: %s", out)
		}
	}
}

func TestERRefusesIncompleteModels(t *testing.T) {
	for _, bad := range []string{
		"A ||--o{ B", "A o|--o{ B : bad", "A ||--}o B : bad", "A ||--o{ B :", "A ||--o{ B : link ||--o{ C : hides", "A ||--o{ B : \"<script>\"",
		"A[A] ||--o{ B : rel\nA[Other] ||--o{ B : rel",
		"A {\nint id PK", "A {\nint id NO\n}", "A { int id PK, PK }", "A {\nint id\nstring id\n}", "A { int id }\nA { string a }", "A[Alias]\nA[Conflict] ||--o{ B : test", "A { int id PK \"<img>\" }", "A { int id } junk", "classDef x red", "direction LR", "click A href test", "A {\nint " + strings.Repeat("x", maxLabel+1) + "\n}",
	} {
		if d, err := Parse("erDiagram\nA ||--o{ B : rel\n" + bad); err == nil || d != nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
