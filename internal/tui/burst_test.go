package tui

import (
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDeniedCompositionStopsBurst(t *testing.T) {
	for _, keys := range []string{"+- item", "Q-Jo", "rx", "c-"} {
		t.Run(keys, func(t *testing.T) {
			m := discussion(t, "Question")
			enterField(t, m, "=Jo")
			if _, err := session.LocalApply(m.target, session.Action{Op: "resolve", ID: m.current().ID}); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			deliver(t, m, runes(keys))
			if th := m.current(); th.Assignee != "Jo" || th.Status != "resolved" || m.draft != nil {
				t.Fatalf("refused text executed as commands: assignee=%q status=%q draft=%+v", th.Assignee, th.Status, m.draft)
			}
			// The next read is a new command, not part of the refused text.
			deliver(t, m, runes("-"))
			if m.current().Assignee != "" {
				t.Fatal("explicit unassignment ignored")
			}
		})
	}
}

func TestMissingComposerTargetStopsBurst(t *testing.T) {
	m := localModel(t, "Passage")
	deliver(t, m, runes("v$H"))
	enterField(t, m, "=Jo")
	// No message to edit: neither E nor the edit text is a review command.
	deliver(t, m, runes("mE- item"))
	if m.draft != nil || m.current().Assignee != "Jo" {
		t.Fatal("missing message allowed editing or unassignment")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc}) // Close the highlight's details.
	// A selection blocks a request. Its recipient must not create a highlight.
	deliver(t, m, runes("v$QHenry"))
	if len(m.view.Threads) != 1 || m.mark == nil {
		t.Fatal("recipient became a highlight command")
	}
}

func TestUnauthorizedCompositionStopsBurst(t *testing.T) {
	for _, keys := range []string{"=reply", "Qreply", "Areply"} {
		t.Run(keys, func(t *testing.T) {
			m := actorModel(t, "commenter")
			deliver(t, m, runes(keys))
			if m.draft != nil {
				t.Fatalf("refused text became a %s: %q", m.draft.Op, m.draft.Body)
			}
			deliver(t, m, runes("r-xq"))
			if m.draft == nil || m.draft.Op != "reply" || m.draft.Body != "-xq" {
				t.Fatalf("lost valid reply text: %+v", m.draft)
			}
		})
	}
}

func TestDeniedPanelCompositionStopsBurst(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
		stale      bool
	}{
		{"ordinary message cannot complete", "mcnaEvidence", false},
		{"ordinary message cannot approve", "mancEvidence", false},
		{"request cannot be edited", "mnEpEchanged", false},
		{"stale request cannot be approved", "mnapEchanged", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := discussion(t, "Question")
			enterField(t, m, "QAda")
			enterField(t, m, "What did you check?")
			if tc.stale {
				if err := os.WriteFile(m.target, []byte("Passage\n\nMore"), 0600); err != nil {
					t.Fatal(err)
				}
				deliver(t, m, connectionMsg{true})
			}
			enterField(t, m, tc.keys)
			if msgs := m.current().Messages; len(msgs) != 2 || msgs[0].Body != "Question" {
				t.Fatalf("refused text acted on another message: %d messages, opener %q", len(msgs), msgs[0].Body)
			}
		})
	}
}
