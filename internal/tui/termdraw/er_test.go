package termdraw

import (
	"fmt"
	"strings"
	"testing"
)

func TestERStorage(t *testing.T) {
	const source = `erDiagram
QUEUE ||--o{ JOB : contains
QUEUE {
 int id PK
 string name
}
JOB {
 int id PK
 int queue_id FK
 string token
 timestamp expires_at
 int attempts
}`
	lines := drawFixture(t, source, 68)
	text := strings.Join(lines, "\n")
	if !strings.Contains(lines[0], "contains") || !strings.Contains(lines[1], "QUEUE") || !strings.Contains(lines[1], "JOB") || !strings.Contains(lines[1], "├─ 1 ─") || !strings.Contains(lines[1], "→ 0..* ─┤") {
		t.Fatalf("missing relationship:\n%s", text)
	}
	if strings.Count(text, "PK") != 2 {
		t.Fatalf("lost key:\n%s", text)
	}
	for _, field := range []string{"string name", "queue_id FK", "string token", "timestamp expires_at", "int attempts"} {
		if !strings.Contains(strings.Join(strings.Fields(text), " "), field) {
			t.Fatalf("missing %q:\n%s", field, text)
		}
	}
	stack := strings.Join(drawFixture(t, source, 48), "\n")
	if !strings.Contains(stack, "├─ 1 ─ contains ─") || !strings.Contains(stack, "├─ 0..* ←─") {
		t.Fatalf("missing reflowed relationship:\n%s", stack)
	}
	expectFallback(t, source, 24)
}

func TestERReturnsAndReflexiveEdges(t *testing.T) {
	lines := drawFixture(t, `erDiagram
A["記録"] {
 int num PK, UK "主キー"
}
B["記録"]
A |o..|{ B : "参照"
B ||--o{ A : owns
A }o--|| A : parent
A ||--o| B : mirrors`, 68)
	text := strings.Join(lines, "\n")
	for _, part := range []string{"記録 [A]", "記録 [B]", "int num PK, UK", `"主キー"`, "├┄ 0..1 ┄ 参照 ┄", "├┄ 1..* ←┄", "├─ 1 ─ owns ─", "├─ 0..* ←─", "├─ 0..* ─ parent ─", "├─ 1 ←─", "├─ 1 ─ mirrors ─", "├─ 0..1 ←─"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q:\n%s", part, text)
		}
	}
	if strings.Count(text, "╮") != 4 || strings.Count(text, "╯") != 4 {
		t.Fatalf("lost return path:\n%s", text)
	}
}

func TestERBounds(t *testing.T) {
	var source strings.Builder
	source.WriteString("erDiagram\n")
	for i := range 48 {
		fmt.Fprintf(&source, "N%d\n", i)
	}
	expectFallback(t, source.String(), 68)
	expectFallback(t, "erDiagram\n"+strings.Repeat("A ||--o{ B : contains\n", 40), 68)
}
