package revision

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/insight"
)

type inlineFixture struct {
	Name     string       `json:"name"`
	Before   string       `json:"before"`
	After    string       `json:"after"`
	Inline   []InlineEdit `json:"inline"`
	Sections []string     `json:"sections"`
}

// replay applies edits in order to before.
func replay(t *testing.T, before, after string, edits []InlineEdit) string {
	t.Helper()
	var out strings.Builder
	x := 0
	for _, e := range edits {
		if e.Before.Start < x || e.Before.End < e.Before.Start {
			t.Fatalf("unordered edit %+v", e)
		}
		out.WriteString(before[x:e.Before.Start])
		if out.Len() != e.After.Start {
			t.Fatalf("after offset %d, want %d", e.After.Start, out.Len())
		}
		out.WriteString(after[e.After.Start:e.After.End])
		x = e.Before.End
	}
	out.WriteString(before[x:])
	return out.String()
}

// The browser port asserts the same fixture byte for byte.
func TestInlineSharedFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/inline.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []inlineFixture
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	swap := map[string]string{"added": "removed", "removed": "added", "changed": "changed"}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			_, got := Changes([]byte(c.Before), []byte(c.After))
			if !reflect.DeepEqual(got, c.Inline) {
				t.Fatalf("inline %+v, want %+v", got, c.Inline)
			}
			if c.Sections != nil {
				touched := TouchedSections([]byte(c.Before), []byte(c.After), got)
				for _, side := range [][]insight.Section{touched.Before, touched.After} {
					var names []string
					for _, s := range side {
						names = append(names, s.Heading)
					}
					if !reflect.DeepEqual(names, c.Sections) {
						t.Errorf("touched %q, want %q", names, c.Sections)
					}
				}
			}
			if replay(t, c.Before, c.After, got) != c.After {
				t.Fatal("replay does not yield after")
			}
			_, back := Changes([]byte(c.After), []byte(c.Before))
			if replay(t, c.After, c.Before, back) != c.Before {
				t.Fatal("reverse replay does not yield before")
			}
			if len(back) != len(got) {
				t.Fatalf("reverse edits %+v", back)
			}
			for i, e := range got {
				if back[i].Kind != swap[e.Kind] || back[i].Before != e.After || back[i].After != e.Before {
					t.Errorf("reverse edit %+v of %+v", back[i], e)
				}
				for _, s := range []string{c.Before[e.Before.Start:e.Before.End], c.After[e.After.Start:e.After.End]} {
					if !utf8.ValidString(s) || strings.HasPrefix(s, "\n") && strings.HasSuffix(c.Before[:e.Before.Start], "\r") {
						t.Errorf("edit splits a sequence: %q", s)
					}
				}
			}
		})
	}
}

func TestInlineEqualAndEdges(t *testing.T) {
	if h, e := Changes([]byte("same\n"), []byte("same\n")); len(h) != 0 || len(e) != 0 || e == nil {
		t.Fatalf("equal sides: %v %v", h, e)
	}
	if h, e := Changes(nil, nil); len(h) != 0 || len(e) != 0 {
		t.Fatal("empty sides changed")
	}
	// Hunks stay exactly what Diff reports.
	before, after := []byte("a\nold\nb\n"), []byte("a\nnew\nb\n")
	if h, _ := Changes(before, after); !reflect.DeepEqual(h, Diff(before, after)) {
		t.Fatal("hunks differ from Diff")
	}
}

func TestInlineCoarseFallback(t *testing.T) {
	left := strings.Repeat("removed\n", 100000)
	right := strings.Repeat("added\n", 100000) + "last"
	before, after := "same\n"+left, "same\n"+right
	_, edits := Changes([]byte(before), []byte(after))
	want := []InlineEdit{{Kind: "changed", Before: Range{5, len(before)}, After: Range{5, len(after)}, Coarse: true}}
	if !reflect.DeepEqual(edits, want) {
		t.Fatalf("coarse edits: %+v", edits)
	}
}

func TestInlineMaximumLine(t *testing.T) {
	before := bytes.Repeat([]byte{'a'}, 16<<20)
	after := bytes.Clone(before)
	after[0] = 'b'
	_, edits := Changes(before, after)
	want := InlineEdit{Kind: "changed", Before: Range{0, 1}, After: Range{0, 1}}
	if len(edits) != 1 || edits[0] != want {
		t.Fatalf("first character: %+v", edits)
	}
	touched := TouchedSections(before, after, edits)
	for _, side := range [][]insight.Section{touched.Before, touched.After} {
		if len(side) != 1 || side[0].ID != "preamble" || side[0].End != len(before) {
			t.Fatalf("expected the complete preamble, got %v", side)
		}
	}
}

func TestOutlineLimitsPerSide(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"# " + strings.Repeat("a", (256<<10)-2), "# " + strings.Repeat("b", (256<<10)-1)},
		{strings.Repeat("# A\r\n", 4096), strings.Repeat("# B\r", 4097)},
	} {
		if len(HeadingIndex(tc.before)) == 0 || HeadingIndex(tc.after) != nil {
			t.Fatal("browser index did not apply the same per-side limits")
		}
		before, after := []byte(tc.before), []byte(tc.after)
		_, edits := Changes(before, after)
		got := TouchedSections(before, after, edits)
		if got.BeforeLimited || len(got.Before) == 0 || !got.AfterLimited || got.After == nil || len(got.After) != 0 {
			t.Errorf("before: %d (limited %v), after: %d (limited %v)", len(got.Before), got.BeforeLimited, len(got.After), got.AfterLimited)
		}
		if replay(t, tc.before, tc.after, edits) != tc.after {
			t.Fatal("section limit lost source")
		}
	}
}

func TestHeadingIndex(t *testing.T) {
	for _, source := range []string{"", strings.Repeat("plain\r", 4097), strings.Repeat("a", (256<<10)+1)} {
		if headings := HeadingIndex(source); headings == nil || len(headings) != 0 {
			t.Fatalf("marker-free source: want an unlimited empty index, got %v", headings)
		}
	}
	const source = "# Costs\r\n\r\n[id]: /a\r\n---\r\n\r\n> 123\tA\r> B\tC\r> \t===\r\n\r\n- A\n  - B\n    ### Child\n\n>\t#"
	want := insight.Outline(source)
	got := HeadingIndex(source)
	if len(got) != len(want) {
		t.Fatalf("unexpected index %+v for outline %+v", got, want)
	}
	for i, h := range got {
		var label []string
		for _, span := range h.Label {
			label = append(label, source[span[0]:span[1]])
		}
		s := want[i]
		if h.Start != s.Start || h.Level != s.Level || strings.Join(label, "\n") != s.Heading {
			t.Errorf("heading %d: %+v (%q), want %+v", i, h, label, s)
		}
	}
}

func TestTouchedSections(t *testing.T) {
	before := "intro\n\n# Same\n\none\n\n# Same\n\ntwo\n\n# Moved\n\nm\n\n# End\n\nz\n"
	after := "INTRO\n\n# Same\n\none\n\n# Same\n\nTWO\n\n# End\n\nz\n\n# Moved\n\nm\n"
	var c Comparison
	_, c.Inline = Changes([]byte(before), []byte(after))
	c.Touched = TouchedSections([]byte(before), []byte(after), c.Inline)
	var got [2][]string
	for i, side := range [][]insight.Section{c.Touched.Before, c.Touched.After} {
		for _, s := range side {
			got[i] = append(got[i], s.Heading)
		}
	}
	// Moved appears as a removal on one side and an addition on the other.
	want := [2][]string{{"", "Same", "Moved", "End"}, {"", "Same", "End", "Moved"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("touched %v", got)
	}
	if b := c.Touched.Before; b[0].ID != "preamble" || !strings.HasSuffix(b[1].ID, "-2") || b[1].Start != strings.Index(before, "# Same\n\ntwo") {
		t.Fatalf("repeated heading not distinguished: %+v", b[:2])
	}
	for _, e := range c.Inline {
		if e.Coarse {
			t.Fatal("small change reported coarse")
		}
	}
}
