package diagram

import (
	"encoding/xml"
	"strings"
	"testing"
)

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
