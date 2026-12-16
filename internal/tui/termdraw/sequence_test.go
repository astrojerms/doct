package termdraw

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"

	"github.com/astrojerms/doct/internal/diagram"
)

func drawFixture(t *testing.T, source string, width int) []string {
	t.Helper()
	d, err := diagram.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	lines, ok := Draw(d, width)
	if !ok {
		t.Fatalf("no drawing for %q at width %d", source, width)
	}
	for _, line := range lines {
		if uniseg.StringWidth(line) > width {
			t.Fatalf("drawing overflows %d cells: %q", width, line)
		}
	}
	return lines
}

func expectFallback(t *testing.T, source string, width int) {
	t.Helper()
	d, err := diagram.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if lines, ok := Draw(d, width); ok || len(lines) != 0 {
		t.Fatalf("expected source fallback; got %q", lines)
	}
}

func TestSequenceClaims(t *testing.T) {
	const source = `sequenceDiagram
participant W as Worker
participant Q as Queue
W->>+Q: Claim next job
Note right of Q: Start timer
Q-->>-W: Job 42 and token
W->>Q: Result and token
Q-->>W: Saved`
	lines := drawFixture(t, source, 68)
	text := strings.Join(lines, "\n")
	remaining := text
	for _, part := range []string{"Worker", "Queue", "Claim next job", "─→┃", "┃┄┄│ Start timer", "Job 42 and token", "│←┄", "┄┃", "Result and token", "─→│", "Saved", "│←┄", "┄│"} {
		var found bool
		_, remaining, found = strings.Cut(remaining, part)
		if !found {
			t.Fatalf("missing or out of order %q:\n%s", part, text)
		}
	}
	expectFallback(t, source, 24)
}

func TestSequenceNotesAndSelfMessages(t *testing.T) {
	lines := drawFixture(t, `sequenceDiagram
actor A as 読者
participant B as 読者
Note left of A: 受付
activate A
A->>+A: 確認
A--)-A: done
Note over A,B: Café
A-xB: lost
B-->A: back
deactivate A`, 68)
	text := strings.Join(lines, "\n")
	for _, part := range []string{"actor: 読者 [A]", "読者 [B]", "受付 │┄┄│", "確認", "─╮", "┃┃←─", "┃┃‹┄", "┄╯", "Café", "─×│", "┄●│", "╹"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q:\n%s", part, text)
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "Café") && strings.Count(line, "│") != 2 {
			t.Fatalf("lifeline through spanning note: %s", line)
		}
	}
}

func TestSequenceLongLabelAndRowLimit(t *testing.T) {
	label := strings.Repeat("界", 45)
	lines := drawFixture(t, "sequenceDiagram\nA->>B: "+label, 28)
	if text := strings.Join(lines, "\n"); strings.Count(text, "界") != 45 || !strings.Contains(text, "─→│") {
		t.Fatalf("lost message:\n%s", text)
	}
	expectFallback(t, "sequenceDiagram\n"+strings.Repeat("A->>B: hello\n", 80), 68)
}
