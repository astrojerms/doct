package termdraw

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rivo/uniseg"

	"github.com/astrojerms/doct/internal/diagram"
)

func drawGraph(t *testing.T, source string, width int) []string {
	t.Helper()
	d, err := diagram.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	lines, ok := Draw(d, width)
	if !ok {
		t.Fatalf("could not draw %q in %d columns", source, width)
	}
	for _, line := range lines {
		if uniseg.StringWidth(line) > width {
			t.Fatalf("overwide: %q", line)
		}
	}
	return lines
}

func TestQueueBranches(t *testing.T) {
	const source = `flowchart LR
    A[Check] --> B[Check]
    B --> Q{Current claim?}
    Q -->|yes| S[Save result]
    Q -->|no| D[Discard result]`
	for _, width := range []int{68, 72, 96} {
		lines := drawGraph(t, source, width)
		joined := strings.Join(lines, "\n")
		if len(lines) != 7 || strings.Count(joined, "→") != 4 {
			t.Fatalf("untraceable branch at %d:\n%s", width, joined)
		}
		middle := strings.ReplaceAll(lines[3], "─", "")
		if middle != "│ Check A │→│ Check B │→│ Current claim? │" {
			t.Fatalf("distinct checks and decision not in sequence:\n%s", joined)
		}
		// Other boxes can extend past the decision in these same rows.
		// Trace each wire from the decision's right side to its destination.
		port := uniseg.StringWidth(lines[3]) - 1
		for _, path := range []struct {
			row        int
			elbow, arm string
		}{{1, "├─╯", "╭yes→│ Save result │"}, {5, "├─╮", "╰no→│ Discard result │"}} {
			branch := []rune(lines[path.row])
			turn := []rune(lines[(path.row+3)/2])
			if len(turn) < port+3 || string(turn[port:port+3]) != path.elbow || len(branch) <= port+2 ||
				strings.ReplaceAll(string(branch[port+2:]), "─", "") != path.arm {
				t.Fatalf("branch disconnected from decision:\n%s", joined)
			}
		}
	}
}

func TestBranchPortsFaceDestinations(t *testing.T) {
	for _, tc := range []struct{ dir, junction, arrow string }{
		{"RL", "┤", "←"}, {"BT", "┴", "↑"}, {"TB", "┬", "↓"},
	} {
		picture := strings.Join(drawGraph(t, "graph "+tc.dir+"\nQ --> A\nQ --> B", 68), "\n")
		if strings.Count(picture, tc.junction) != 2 || strings.Count(picture, tc.arrow) != 2 {
			t.Fatalf("disconnected %s ports:\n%s", tc.dir, picture)
		}
	}
}
func TestQueueStateReturn(t *testing.T) {
	lines := drawGraph(t, `stateDiagram-v2
    state "In progress" as Busy
    [*] --> Queued
    Queued --> Busy: claim
    Busy --> Queued: timeout
    Busy --> [*]: finish`, 68)
	picture := strings.Join(lines, "\n")
	if len(lines) != 14 || strings.TrimSpace(lines[0]) != "●" || !strings.Contains(lines[4], "│ Queued │←") ||
		!strings.Contains(lines[6], "│ claim") || !strings.Contains(lines[7], "│ timeout") ||
		!strings.Contains(lines[9], "│ In progress │─") || !strings.Contains(lines[11], "│ finish") ||
		strings.TrimSpace(lines[13]) != "◉" || strings.Count(picture, "↓") != 3 {
		t.Fatalf("missing transition:\n%s", picture)
	}
	x := len([]rune(lines[4])) - 1
	for i, ch := range []rune("╮││││╯") {
		row := []rune(lines[4+i])
		if x < 0 || x >= len(row) || row[x] != ch {
			t.Fatalf("broken return track:\n%s", picture)
		}
	}
}

func TestGraphDirectionsAndCycles(t *testing.T) {
	for _, direction := range []string{"RL", "LR", "BT", "TB", "TD"} {
		lines := drawGraph(t, "graph "+direction+"\nA[First] --> B[Second]\nB -->|retry| A", 68)
		picture := strings.Join(lines, "\n")
		forward, back := "→", "↑"
		switch direction {
		case "RL":
			forward = "←"
		case "BT":
			forward, back = "↑", "←"
		case "TB", "TD":
			forward, back = "↓", "←"
		}
		first, second := strings.Index(picture, "First"), strings.Index(picture, "Second")
		reverse := direction == "RL" || direction == "BT"
		if first < 0 || second < 0 || (first > second) != reverse || strings.Count(picture, forward) != 1 || strings.Count(picture, back) != 1 || !strings.Contains(picture, "retry") {
			t.Fatalf("lost direction or return for %s:\n%s", direction, picture)
		}
	}
}

func TestGraphConnections(t *testing.T) {
	lines := drawGraph(t, "graph LR\nA --- B -.-> C ==> D\nD -->|repeat| D", 68)
	picture := strings.Join(lines, "\n")
	if !strings.Contains(picture, "│ A │───│ B │┄┄→│ C │━━→│ D │") || !strings.Contains(picture, "↑") || !strings.Contains(picture, "repeat") {
		t.Fatalf("lost connector or self-loop:\n%s", picture)
	}
	lines = drawGraph(t, "flowchart LR\nA -->|one| B\nA -->|two| B\nC", 68)
	picture = strings.Join(lines, "\n")
	if strings.Count(picture, "→") != 2 || !strings.Contains(picture, "one") || !strings.Contains(picture, "two") || !strings.Contains(picture, "│ C │") {
		t.Fatalf("coalesced parallel paths or lost independent node:\n%s", picture)
	}
	lines = drawGraph(t, "graph TB\nA --> B\nC", 68)
	picture = strings.Join(lines, "\n")
	if strings.Count(picture, "↓") != 1 || !strings.Contains(picture, "│ C │") || !strings.Contains(picture, "│ A │") {
		t.Fatalf("lost independent node or extra edge:\n%s", picture)
	}
}

func TestGraphWrappedLabelIdentity(t *testing.T) {
	const flow = "graph LR\nA[NotificationService] --> B[Notification Service]"
	for _, tc := range []struct {
		source string
		width  int
	}{
		{flow, 40},
		{"graph TB\nA[Notification] --> B[Notification] --> C[NotificationA]", 16},
		{`stateDiagram-v2
state "Notification Server" as A
state "Notification  Server" as B
A --> B`, 16},
	} {
		d, err := diagram.Parse(tc.source)
		if err != nil {
			t.Fatal(err)
		}
		if lines, ok := Draw(d, tc.width); ok || lines != nil {
			t.Errorf("expected complete source fallback for %q, got:\n%s", tc.source, strings.Join(lines, "\n"))
		}
	}

	wide := strings.Join(drawGraph(t, flow, 60), "\n")
	if !strings.Contains(wide, "NotificationService") || !strings.Contains(wide, "Notification Service") {
		t.Fatalf("lost distinct labels at full width:\n%s", wide)
	}
}

func TestGraphWrapAndBounds(t *testing.T) {
	lines := drawGraph(t, "flowchart LR\nA[東京東京東京] --> B[Café Café]", 26)
	picture := strings.Join(lines, "\n")
	if strings.Count(picture, "東京") != 3 || strings.Count(picture, "Café") != 2 || !strings.Contains(picture, "→") {
		t.Fatalf("split or lost a grapheme:\n%s", picture)
	}
	var chain strings.Builder
	chain.WriteString("graph TD\nN0")
	for i := 1; i < 40; i++ {
		fmt.Fprintf(&chain, " --> N%d", i)
	}
	for _, source := range []string{
		chain.String(),
		"flowchart LR\nA -->|" + strings.Repeat("界", 100) + "| B",
		"graph LR\nA[\"bad\u2028label\"] --> B",
		"graph LR\nA[\"\u0301\"] --> B",
		"graph LR\nA[Check] --> B[Check] --> C[Check A]",
		"graph LR\nA --> D\nB --> C\nA --> C\nB --> D",
	} {
		d, err := diagram.Parse(source)
		if err != nil {
			t.Fatalf("invalid fixture: %s: %v", source, err)
		}
		if got, ok := Draw(d, 1000); ok || got != nil {
			t.Errorf("expected complete fallback for %q, got %q", source, got)
		}
	}
}

func TestCanvasRejectsPartialOutput(t *testing.T) {
	for _, tc := range []struct {
		x, y int
		text string
	}{
		{1, 0, "|"}, {3, 0, "界"}, {0, maxRows, "!"}, {0, 2, "\x1b[2J"}, {0, 2, "\u202e"}, {0, 2, "\t"},
		{0, 2, "\x9b"}, {0, 2, "\u009b"}, {0, 2, "a\xe2\x82"},
	} {
		c := newCanvas(4)
		c.put(0, 0, "界")
		c.put(tc.x, tc.y, tc.text)
		if lines, ok := c.lines(); ok || lines != nil {
			t.Errorf("unsafe partial output for %q at (%d,%d): %q", tc.text, tc.x, tc.y, lines)
		}
	}
}
