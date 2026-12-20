package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestPaletteReadingChoicesPreserveSelection(t *testing.T) {
	m := localModel(t, "é go *go*")
	m.reader.Width, m.reader.Confirm, m.reader.HideResolved = 32, true, true
	deliver(t, m, runes("$vh"))
	for _, option := range []string{
		"View: Focus", "Density: compact", "Theme: dark",
		"View: Reader", "Theme: light", "Density: comfortable",
		"Density: automatic", "Theme: system", "View: Review",
	} {
		enterField(t, m, ":"+option)
		deliver(t, m, runes(":"+option))
		if screen := m.View(); !strings.Contains(screen, "* "+option) {
			t.Fatalf("missing current choice %q:\n%s", option, screen)
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	}
	enterField(t, m, "cSecond")
	if m.draft == nil || !m.draft.confirming || m.draft.Quote != "go" || m.draft.Start == nil || *m.draft.Start != 7 || m.reader.Width != 32 || !m.reader.HideResolved {
		t.Fatalf("lost target or preferences after changing appearance:\n%s", m.View())
	}
}

func TestCompactIdentityAndSettingsHelp(t *testing.T) {
	local := localModel(t, "Passage")
	deliver(t, local, tea.WindowSizeMsg{Width: 52, Height: 16})
	local.reader.Confirm = true
	deliver(t, local, runes("?"))
	requireScreen(t, local, "Your display name is not a sign-in.",
		"Theme and density changes last for this session.",
		"User settings.json supplies saved defaults.",
		"Confirm before sending comments and replies: on.",
		"Required destructive prompts still apply.")
	requireFits(t, local)
	deliver(t, local, runes("?A"))
	requireScreen(t, local, "Default for this user in the CLI and terminal", "Enter save")
	requireFits(t, local)

	protected := actorModel(t, "commenter")
	deliver(t, protected, tea.WindowSizeMsg{Width: 52, Height: 16})
	protected.reader.Confirm = false
	deliver(t, protected, runes("?"))
	requireScreen(t, protected, "Alice (commenter)", "Signed-in account and role control access.",
		"Confirm before sending comments and replies: off.")
	if strings.Contains(protected.View(), "display name") || strings.Contains(protected.View(), "Fake") {
		t.Fatal("protected help disclosed a local identity")
	}
}

func TestFinishedPresentationShowsReplyConfirmation(t *testing.T) {
	m := presentationModel(t)
	m.view.Presentation.Finished = true
	m.reader.Confirm = true
	deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
	deliver(t, m, runes("?"))
	requireScreen(t, m, "Confirm before sending replies: on.")
	requireFits(t, m)
}

func TestReaderInspectsBareHighlight(t *testing.T) {
	local := localModel(t, "Passage")
	deliver(t, local, runes("v$H"))
	id := local.current().ID
	m := newModel(t.Context(), "https://localhost", "")
	m.streaming = true
	refresh := func() {
		t.Helper()
		a := review.Access{Name: "Jo", Role: "reader"}
		v, err := session.LocalViewAs(local.target, a)
		if err != nil {
			t.Fatal(err)
		}
		v.Actor, v.Instance = &session.Actor{Name: a.Name, Role: a.Role}, "live"
		deliver(t, m, snapshotMsg{view: v})
	}
	refresh()
	deliver(t, m, tea.WindowSizeMsg{Width: 20, Height: 14})
	for _, key := range []string{"m", ":details"} {
		if key == "m" {
			deliver(t, m, runes(key))
		} else {
			enterField(t, m, key)
		}
		if m.panel == nil || !strings.Contains(m.View(), "Thread details") {
			t.Fatal(m.View())
		}
		details := strings.Join(m.panel.lines, "")
		if !strings.Contains(details, id) || !strings.Contains(details, m.view.DocumentID) || !strings.Contains(details, "No messages") || strings.Contains(details, "Edit") || strings.Contains(details, "Undo") {
			t.Fatal(details)
		}
		for _, action := range []string{"n", "p", "E", "d", "P", "u", "c", "L"} {
			deliver(t, m, runes(action))
			if m.panel == nil || m.panel.pending.Op != "" || m.panel.link != "" || m.draft != nil {
				t.Fatalf("action %q acquired a target: %s", action, m.View())
			}
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		if m.panel != nil || m.threads || m.current().ID != id {
			t.Fatal(m.View())
		}
	}
	deliver(t, m, runes("m"))
	enterField(t, local, "rFirst reply")
	refresh()
	if !strings.Contains(m.View(), "New replies") || strings.Contains(m.View(), "First reply") || !m.unread(m.current()) {
		t.Fatalf("refresh selected an unseen message:\n%s", m.View())
	}
	peerChange(t, local, "delete-thread", id, "")
	refresh()
	if m.panel != nil || m.current() != nil || strings.Contains(m.View(), id) {
		t.Fatal("details retained a deleted thread")
	}
}

func TestInspectMatchingRepliesByIDAndTime(t *testing.T) {
	m := discussion(t, "Question", "Same", "Same")
	deliver(t, m, tea.WindowSizeMsg{Width: 120, Height: 28})
	thread := m.current()
	focused := m.threads
	deliver(t, m, runes("m"))
	for _, step := range []struct {
		key   string
		index int
	}{{"n", 1}, {"n", 2}, {"p", 1}} {
		deliver(t, m, runes(step.key))
		msg := thread.Messages[step.index]
		screen := m.View()
		for _, value := range []string{m.view.DocumentID, thread.ID, msg.ID, msg.CreatedAt.Format(time.RFC3339Nano)} {
			if !strings.Contains(screen, value) {
				t.Fatalf("missing %s:\n%s", value, screen)
			}
		}
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.threads != focused || m.current().ID != thread.ID || m.panel != nil {
		t.Fatal(m.View())
	}
}
