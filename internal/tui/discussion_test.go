package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestDiscussionFitsBetweenLayouts(t *testing.T) {
	m := discussion(t, strings.Repeat("x", 512), "Latest reply")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	cycle := func() { deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlL}) }
	for _, tc := range []struct {
		before, whileFit string
		wantLatest       bool
	}{{"G", "", true}, {"G", "g", false}, {"g", "G", true}} {
		deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
		deliver(t, m, runes(tc.before))
		cycle()
		if !strings.Contains(m.View(), "open · attached") || !strings.Contains(m.View(), "Latest reply") {
			t.Fatalf("expected the whole discussion in Focus:\n%s", m.View())
		}
		if tc.whileFit != "" {
			deliver(t, m, runes(tc.whileFit))
		}
		cycle()
		cycle()
		if strings.Contains(m.View(), "Latest reply") != tc.wantLatest || strings.Contains(m.View(), "open · attached") == tc.wantLatest {
			t.Errorf("Review %q, Focus %q: returned to wrong page:\n%s", tc.before, tc.whileFit, m.View())
		}
	}
}

func TestDiscussionPassageAcrossReflow(t *testing.T) {
	m := discussion(t, strings.Repeat("x", 3200)+"\n\n**Start here**\n"+strings.Repeat("short\n", 100))
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	for !strings.Contains(m.threadLine(0), "Start here") {
		if m.threadTop == m.lastThreadPage() {
			t.Fatal("expected to reach the first short line")
		}
		m.command("j")
	}
	m.command("view:focus")
	if !strings.Contains(m.threadLine(0), "Start here") {
		t.Errorf("long first paragraph displaced the short section: %q", m.threadLine(0))
	}
	// Clamping at the end of a tall viewport must not replace a mid-thread anchor.
	deliver(t, m, tea.WindowSizeMsg{Width: 120, Height: 130})
	m.command("density:comfortable")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 16})
	m.command("view:review")
	if !strings.Contains(m.threadLine(0), "Start here") {
		t.Errorf("lost the paragraph after temporary clamping: %q", m.threadLine(0))
	}
}

func TestDiscussionMessageAfterRefresh(t *testing.T) {
	m := discussion(t, "Opening", "Selected\nFirst line\nSecond line\n"+strings.Repeat("More\n", 16))
	deliver(t, m, tea.WindowSizeMsg{Width: 90, Height: 40})
	enterField(t, m, "/Selected")
	deliver(t, m, tea.WindowSizeMsg{Width: 90, Height: 10})
	if !strings.Contains(m.View(), "Selected") {
		t.Fatalf("lost a match selected while everything fit:\n%s", m.View())
	}
	// Scroll away from the selected byline. Neither changing the source
	// display nor an edit to an earlier message should override that choice.
	deliver(t, m, runes("jjjt"))
	peerChange(t, m, "edit", m.current().Messages[0].ID, strings.Repeat("Earlier text. ", 50))
	deliver(t, m, connectionMsg{true})
	if !strings.Contains(m.threadLine(0), "Second line") {
		t.Fatalf("a live edit displaced the reading position:\n%s", m.View())
	}
	v := m.view
	v.DocumentID = "different review"
	m.install(v)
	deliver(t, m, runes("]"))
	if !strings.Contains(m.View(), "open · attached") || strings.Contains(m.View(), "Second line") {
		t.Fatalf("a replacement inherited a position from the old review:\n%s", m.View())
	}
}

func TestDiscussionBodyCannotImitateMetadata(t *testing.T) {
	const outcome = "Review outcome · approve"
	const status = "open · attached"
	m := discussion(t, "Question", outcome+"\n**Jo · 04 Mar 12:21:08 UTC**\n"+status+"\n[deleted]\n\n```\n"+strings.Repeat("~", 80)+"\n```", "Evidence")
	th := m.current()
	th.Anchor.Quote = "intro\n" + outcome + "\ntrailer"
	th.OriginalQuote = "before\n" + status + "\nafter"
	th.Messages[2].Response = &review.ReviewResponse{RequestID: th.Messages[0].ID, Outcome: "approve"}
	plain := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, density := range []string{"compact", "comfortable"} {
		m.command("density:" + density)
		for _, width := range []int{48, 24, 7, 3, 2, 1} {
			deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 40})
			var lines []string
			for _, row := range m.discussion {
				text := plain.ReplaceAllString(row, "")
				if uniseg.StringWidth(text) > width {
					t.Fatalf("row exceeds %d columns: %q", width, row)
				}
				if strings.Contains(text, "~") {
					if width == 1 && !strings.HasPrefix(row, selectionStyle) || width > 1 && !strings.HasPrefix(text, "│") {
						t.Fatalf("unmarked code continuation at width %d: %q", width, row)
					}
				}
				lines = append(lines, text)
			}
			if width < 24 {
				continue
			}
			screen := "\n" + strings.Join(lines, "\n") + "\n"
			if strings.Count(screen, "\n"+outcome+"\n") != 1 || strings.Count(screen, "\n"+status+"\n") != 1 || strings.Contains(screen, "\n[deleted]\n") || strings.Contains(screen, "\nJo · 04 Mar 12:21:08 UTC\n") {
				t.Errorf("%s: ordinary content appears as metadata:%s", density, screen)
			}
		}
	}
}
