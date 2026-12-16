package tui

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDiscussionTablePassage(t *testing.T) {
	table := "A | B\n---|---\nx | " + strings.Repeat("y", 45) + "\n" + strings.Repeat("x | y\n", 29)
	m := discussion(t, "Opening", table+"\nAfter table\nNext line\n"+strings.Repeat("More\n", 30))
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m.command("g")
	for !strings.Contains(m.threadLine(0), "After table") {
		if m.threadTop == m.lastThreadPage() {
			t.Fatal("could not reach the paragraph after the table")
		}
		m.command("j")
	}
	// Collapsing Review widens the discussion enough to align the table.
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if got := m.threadLine(0); !strings.Contains(got, "After table") {
		t.Fatalf("aligning the table moved the paragraph: %q", got)
	}
	m.command("j")
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	if got := m.threadLine(0); !strings.Contains(got, "Next line") {
		t.Fatalf("stacking the table moved the paragraph: %q", got)
	}
}

func TestDiscussionTableGraphemes(t *testing.T) {
	msg := review.Message{Body: "| A | B | C |\n|---|---|---|\n| 界 | | **e\u0301** |\n| | | |\n| end | | |"}
	for _, width := range []int{40, 12, 4} {
		stops := 0
		formatMessage(nil, &msg, width, func(n int) { stops += n })
		// Three headers, two graphemes and the three letters of "end".
		if stops != 8 {
			t.Errorf("width %d: got %d discussion stops, want 8", width, stops)
		}
	}
}

func TestDiscussionFencedCodeCue(t *testing.T) {
	msg := review.Message{Body: "run job\n\n```sh\nrun job\n```"}
	rows := formatMessage(nil, &msg, 40, nil)
	if len(rows) != 2 || plainView(rows[0]) != "│ run job" || plainView(rows[1]) != "│ run job" {
		t.Fatalf("expected prose and code on separate rows: %q", rows)
	}
	for _, p := range []*palette{mono, darkIndexed, lightIndexed, darkRGB, lightRGB} {
		prose := paint(surface(cardStyle, rows[0], 40), 40, p)
		code := paint(surface(cardStyle, rows[1], 40), 40, p)
		if strings.Contains(prose, title+"run job") || !strings.Contains(code, title+"run job") {
			t.Errorf("missing distinct code weight: prose %q, code %q", prose, code)
		}
	}
}
