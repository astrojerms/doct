package diagram

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestD2MixedCaseAdjacency(t *testing.T) {
	d, err := ParseD2("Cache\ncache -> Worker\nWORKER -> CACHE")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 2 || d.Nodes[0].Label != "Cache" || d.Nodes[1].Label != "Worker" {
		t.Fatalf("expected one node per ID with authored labels, got %#v", d.Nodes)
	}
	if len(d.Edges) != 2 ||
		d.Edges[0].From != d.Nodes[0].ID || d.Edges[0].To != d.Nodes[1].ID ||
		d.Edges[1].From != d.Nodes[1].ID || d.Edges[1].To != d.Nodes[0].ID {
		t.Fatalf("mixed-case references did not connect the same nodes: %#v", d.Edges)
	}
}

func TestD2ExplicitLabelsSurviveBareDeclarations(t *testing.T) {
	for _, tc := range []struct{ source, label string }{
		{"cache: Hot Cache; CACHE; cache -> worker", "Hot Cache"},
		{"cache; CACHE: Hot Cache; cache -> worker", "Hot Cache"},
		{"cache: Stale; CACHE: Hot Cache; Cache", "Hot Cache"},
		{`cache: ""; CACHE`, ""},
	} {
		d, err := ParseD2(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Nodes[0].Label; got != tc.label {
			t.Errorf("label for %q = %q, want %q", tc.source, got, tc.label)
		}
	}
}

func TestD2Directions(t *testing.T) {
	for _, tc := range []struct {
		name       string
		horizontal bool
		reversed   bool
	}{
		{"right", true, false},
		{"left", true, true},
		{"down", false, false},
		{"up", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := ParseD2("direction: " + tc.name + "\norigin -> destination")
			if err != nil {
				t.Fatal(err)
			}
			var svg struct {
				Groups []struct {
					Text struct {
						X int `xml:"x,attr"`
						Y int `xml:"y,attr"`
					} `xml:"text"`
					Node string `xml:"data-node,attr"`
				} `xml:"g"`
			}
			if err := xml.NewDecoder(strings.NewReader(SVG(d))).Decode(&svg); err != nil {
				t.Fatal(err)
			}
			positions := make(map[string]point)
			for _, group := range svg.Groups {
				if group.Node != "" {
					positions[group.Node] = point{group.Text.X, group.Text.Y}
				}
			}
			from, to := positions["0"], positions["1"]
			if len(positions) != 2 || tc.horizontal && (from.y != to.y || from.x == to.x || (from.x > to.x) != tc.reversed) ||
				!tc.horizontal && (from.x != to.x || from.y == to.y || (from.y > to.y) != tc.reversed) {
				t.Fatalf("nodes drawn at %v and %v, not in direction %s", from, to, tc.name)
			}
		})
	}
}
