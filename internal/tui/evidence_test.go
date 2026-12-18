package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func reportRange(t *testing.T, m *model, start, end int) {
	t.Helper()
	th := m.current()
	if _, err := session.LocalApply(m.target, session.Action{
		Op: "address", ID: th.ID, MessageID: th.Messages[0].ID, Author: "Sam", Body: "Checked the link",
		Revision: m.view.Revision, Guard: threadGuard(th), Start: &start, End: &end,
	}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
}

func TestFollowReportedRange(t *testing.T) {
	const source = "[Read](new.pdf).\n\nSee the plan."
	for _, tc := range []struct {
		name       string
		start, end int
		raw        bool
	}{
		{"visible label", 1, 5, false},
		{"hidden destination", 7, 14, true},
		{"destination and period", 7, 16, true},
		{"visible ends with hidden middle", 1, 16, true},
		{"hidden suffix", 1, 14, true},
		{"empty in destination", 9, 9, true},
		{"empty in label", 2, 2, true},
		{"empty at EOF", len(source), len(source), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := localModel(t, source)
			enterField(t, m, "G0vllcQuestion")
			id := m.current().ID
			reportRange(t, m, tc.start, tc.end)
			enterField(t, m, ">n")
			if m.raw != tc.raw || m.threads || m.mark != nil || !strings.Contains(m.notice, "reported, not verified") {
				t.Fatalf("incorrect evidence view: %s", m.View())
			}
			if tc.start < len(source) && cell(m.rows, m.cursor).Start != tc.start {
				t.Fatalf("cursor skipped to %+v: %s", cell(m.rows, m.cursor), m.View())
			}
			if tc.start == tc.end && !strings.Contains(m.View(), "▏") {
				t.Fatalf("no insertion marker: %s", m.View())
			}
			deliver(t, m, runes("<"))
			if m.raw || !m.threads || m.current().ID != id || m.current().Status != "open" || cell(m.rows, m.cursor).Start != strings.Index(source, "See") {
				t.Fatalf("did not return to original rendered card: %s", m.View())
			}
		})
	}
}

func TestReportedRangeSurvivesDiagramResize(t *testing.T) {
	const source = "See the diagram.\n\n" + dispatch
	m := localModel(t, source)
	enterField(t, m, "vllcQuestion")
	start := strings.LastIndex(source, "Run")
	reportRange(t, m, start, start+3)
	deliver(t, m, tea.WindowSizeMsg{Width: 12, Height: 17})
	enterField(t, m, ">n")
	if m.raw || cell(m.rows, m.cursor).Start != start {
		t.Fatalf("narrow fallback did not show the second occurrence: %s", m.View())
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	if !m.raw || cell(m.rows, m.cursor).Start != start || !strings.Contains(m.View(), "Run") {
		t.Fatalf("diagram hid the reported bytes: %s", m.View())
	}
	deliver(t, m, runes("<"))
	if m.raw || !m.threads || cell(m.rows, m.cursor).Start != 0 {
		t.Fatalf("return lost the original card after resize: %s", m.View())
	}
}

func TestReportedRangeExpiresOnSourceChange(t *testing.T) {
	const source = "[Read](new.pdf)."
	m := localModel(t, source)
	enterField(t, m, "vlllcQuestion")
	reportRange(t, m, 7, 16)
	deliver(t, m, runes("t"))
	enterField(t, m, ">n")
	deliver(t, m, runes("<"))
	if !m.raw {
		t.Fatal("return discarded the reader's raw mode")
	}
	deliver(t, m, runes("t"))
	enterField(t, m, ">n")
	if err := os.WriteFile(m.target, []byte(source+" More."), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if strings.Contains(m.notice, "Linked range") {
		t.Fatalf("stale location still shown after refresh: %s", m.View())
	}
	deliver(t, m, runes("<"))
	enterField(t, m, ">n")
	if !strings.Contains(m.notice, "Range not shown") || m.raw || !m.threads {
		t.Fatalf("followed matching bytes on a different revision: %s", m.View())
	}
}

func TestAppliedRangeRequiresMatchingBytes(t *testing.T) {
	m := localModel(t, "é new.pdf")
	enterField(t, m, "vcQuestion")
	v := m.view
	v.Threads = []session.Thread{*m.current()}
	th := &v.Threads[0]
	// Same claimed result revision, but the replacement is only present
	// elsewhere, or the claimed deletion splits a UTF-8 character.
	th.Suggestions = []review.Suggestion{
		{ID: "wrong", Anchor: th.Anchor, Status: "accepted", AppliedRevision: v.Revision, Replacement: "new.pdf"},
		{ID: "split", Anchor: th.Anchor, Status: "accepted", AppliedRevision: v.Revision},
	}
	th.Suggestions[1].Anchor.Start = 1
	deliver(t, m, snapshotMsg{view: v})
	for _, keys := range []string{"p>", "n>"} {
		deliver(t, m, runes(keys))
		if m.panel == nil || strings.Contains(m.View(), "> applied change") {
			t.Fatalf("offered a mismatched result: %s", m.View())
		}
	}
}

func TestFollowAppliedRange(t *testing.T) {
	for _, replacement := range []string{"new.pdf", ""} {
		t.Run("replace with "+replacement, func(t *testing.T) {
			m := localModel(t, "[Read](old.pdf).")
			enterField(t, m, "t0lllllllvllllllcQuestion")
			enterField(t, m, "+"+replacement)
			if replacement == "" {
				deliver(t, m, runes("y"))
			}
			deliver(t, m, runes("p"))
			deliver(t, m, runes("a"))
			deliver(t, m, runes("y"))
			if m.view.Markdown != "[Read]("+replacement+")." {
				t.Fatalf("failed to apply proposal: %s", m.View())
			}
			deliver(t, m, runes("tp>"))
			if !m.raw || m.threads || m.panel != nil || cell(m.rows, m.cursor).Start != 7 || !strings.Contains(m.notice, "Applied") {
				t.Fatalf("applied range not shown at the recorded offset: %s", m.View())
			}
			if replacement == "" && !strings.Contains(m.View(), "▏") {
				t.Fatalf("deletion presented as nonempty: %s", m.View())
			}
			deliver(t, m, runes("<"))
			if m.raw || !m.threads || m.current().Anchor.Quote != "old.pdf" {
				t.Fatalf("did not restore the original card: %s", m.View())
			}
			if err := os.WriteFile(m.target, []byte(m.view.Markdown+" More."), 0600); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			deliver(t, m, runes("p>"))
			if m.panel == nil || strings.Contains(m.View(), "> applied change") {
				t.Fatalf("offered an old applied revision: %s", m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			if m.panel != nil || !m.threads {
				t.Fatal("Enter did not return to the discussion")
			}
		})
	}
}
