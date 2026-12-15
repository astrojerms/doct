package diagram

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

func TestSequenceTrace(t *testing.T) {
	source := "sequenceDiagram\r\n  %% id: cache\r\n  participant A as App\r\n  A->>+B: Read\r\n  Note right of B: Cached\r\n  B-->>-A: Result\r\n"
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Participants) != 2 || d.Participants[0].ID != "A" || d.Participants[0].Label != "App" || d.Participants[1].ID != "B" || len(d.Participants[1].Refs) != 3 {
		t.Fatalf("participants: %+v", d.Participants)
	}
	if len(d.Messages) != 3 || d.Messages[0].Activation != 1 || d.Messages[1].Note != noteRight || d.Messages[2].Activation != -1 {
		t.Fatalf("events: %+v", d.Messages)
	}
	for i, want := range []string{"A->>+B: Read", "Note right of B: Cached", "B-->>-A: Result"} {
		span := d.Messages[i].Span
		if got := source[span.Start:span.End]; got != want {
			t.Fatalf("event %d source = %q", i, got)
		}
	}
	type line struct {
		X1   int    `xml:"x1,attr"`
		X2   int    `xml:"x2,attr"`
		Y    int    `xml:"y1,attr"`
		Dash string `xml:"stroke-dasharray,attr"`
	}
	type rect struct {
		X      int `xml:"x,attr"`
		Y      int `xml:"y,attr"`
		Width  int `xml:"width,attr"`
		Height int `xml:"height,attr"`
	}
	var svg struct {
		Groups []struct {
			Text string `xml:"text"`
			Line []line `xml:"line"`
			Box  rect   `xml:"rect"`
			Head struct {
				Points string `xml:"points,attr"`
			} `xml:"polygon"`
		} `xml:"g"`
		Rects []rect `xml:"rect"`
	}
	if err := xml.Unmarshal([]byte(SVG(d)), &svg); err != nil {
		t.Fatal(err)
	}
	g := svg.Groups
	if len(g) != 5 || g[0].Text != "App" || g[1].Text != "B" || g[2].Text != "Read" || g[3].Text != "Cached" || g[4].Text != "Result" {
		t.Fatalf("drawn events: %+v", g)
	}
	a, b := g[0].Line[0].X1, g[1].Line[0].X1
	request, response := g[2].Line[0], g[4].Line[0]
	if a >= b || request.X1 != a || response.X2 != a || request.Dash != "" || response.Dash == "" {
		t.Fatalf("lifelines %d,%d: request %+v, response %+v", a, b, request, response)
	}
	for _, i := range []int{2, 4} {
		l := g[i].Line[0]
		var tipX, tipY, baseX int
		if _, err := fmt.Sscanf(g[i].Head.Points, "%d,%d %d,", &tipX, &tipY, &baseX); err != nil || tipX != l.X2 || tipY != l.Y || (tipX-baseX)*(l.X2-l.X1) <= 0 {
			t.Fatalf("arrow %q does not point to receiver on %+v", g[i].Head.Points, l)
		}
	}
	note := g[3].Box
	if note.X <= b || note.Y <= request.Y || note.Y+note.Height >= response.Y {
		t.Fatalf("note out of order or on wrong side: %+v", note)
	}
	for _, bar := range svg.Rects {
		if bar.X == request.X2 && bar.X == response.X1 && bar.X < b && bar.X+bar.Width > b && bar.Y == request.Y && bar.Y+bar.Height == response.Y {
			return
		}
	}
	t.Fatalf("no B activation connecting request and response: %+v", svg.Rects)
}

func TestSequenceActorsNotesAndSelfCalls(t *testing.T) {
	d, err := Parse(`sequenceDiagram
actor U as Reader
participant V as Reader
Note left of U: Start
U ->> V: Search & open
activate V
V->>+V: Inspect
Note over U, V: Waiting
V-->>-V: Ready
V-->>U: Search & open
deactivate V`)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Participants) != 2 || !d.Participants[0].Actor || d.Participants[1].Actor || d.Participants[0].Label != d.Participants[1].Label {
		t.Fatalf("aliases: %+v", d.Participants)
	}
	if len(d.Messages) != 8 || d.Messages[0].Note != noteLeft || d.Messages[4].From != "U" || d.Messages[4].To != "V" || d.Messages[4].Note != noteOver || d.Messages[2].Activation != 1 || d.Messages[7].Activation != -1 {
		t.Fatalf("messages: %+v", d.Messages)
	}
	out := SVG(d)
	if strings.Count(out, ">Reader</text>") != 2 || strings.Count(out, "Search &amp; open") != 2 || !strings.Contains(out, "Inspect") || !strings.Contains(out, "Waiting") || strings.Count(out, "<polyline") < 2 {
		t.Fatalf("incomplete sequence: %s", out)
	}
}

func TestSequenceArrowVariants(t *testing.T) {
	for _, arrow := range []string{"->", "-->", "->>", "-->>", "-x", "--x", "-)", "--)"} {
		d, err := Parse("sequenceDiagram\nA" + arrow + "B: ping")
		if err != nil || len(d.Messages) != 1 || string(d.Messages[0].Arrow) != arrow {
			t.Fatalf("%s: %+v (%v)", arrow, d, err)
		}
		out := SVG(d)
		_, event, ok := strings.Cut(out, `data-event="0"`)
		if !ok || strings.Contains(event, "stroke-dasharray") != strings.HasPrefix(arrow, "--") || strings.Contains(event, "<polygon") != strings.HasSuffix(arrow, ">>") || strings.Contains(event, "<polyline") != strings.HasSuffix(arrow, ")") || (strings.Count(event, "<line ") == 3) != strings.HasSuffix(arrow, "x") {
			t.Fatalf("arrow %s: %s", arrow, event)
		}
	}
}

func TestSequenceTextBoundaries(t *testing.T) {
	for _, source := range []string{
		"sequenceDiagram\nA->>B: Read # optional response; B-->>A: Cached",
		"sequenceDiagram; A->>B: Read#cached",
		"sequenceDiagram\nA->>B: Read\nNote over B: Ready # now; B-->>A: Saved",
		"sequenceDiagram\nparticipant A as App # optional; participant B as Worker\nA->>B: Read",
		"sequenceDiagram\nA->>B: Read %% optional; B-->>A: Cached",
		`sequenceDiagram; A->>B: "Read; Note over B: Cached"`,
		"sequenceDiagram\nA->>B: wrap:Read",
		"sequenceDiagram\nA->>B: Read\nNote over B: :nowrap:Cached",
	} {
		if d, err := Parse(source); d != nil || err == nil {
			t.Errorf("drew unsupported sequence text in %q: %+v", source, d)
		}
	}
	d := readGraph(t, "sequenceDiagram\r\n  %% # optional; B-->>A: Cached\r\nA->>B: Read; B-->>A: Saved")
	if len(d.Messages) != 2 || d.Messages[0].Label != "Read" || d.Messages[1].Label != "Saved" {
		t.Fatalf("wrong message boundaries: %+v", d.Messages)
	}
}

func TestSequenceRefusesPartialTrace(t *testing.T) {
	for _, bad := range []string{
		"A->>B:", "A->>+B: missing return", "A-->>-B: not active", "activate A\ndeactivate B", "A-->+B: ask\nA-->>-B: answer",
		"actor C as", "actor C\nparticipant C as Other", "A->>>B: unknown", "Note left of A,B: misplaced", "Note over A,: lost", "loop 3", "click A href x", "Note over B: <img>", "participant D as <svg>", "A->>B: " + strings.Repeat("界", maxLabel+1),
	} {
		if d, err := Parse("sequenceDiagram\nA->>B: hello\n" + bad); err == nil || d != nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
