package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNarrowComposerControls(t *testing.T) {
	host := twoRequests(t)
	for _, tc := range []struct {
		name, keys, action    string
		presentation, confirm bool
	}{
		{"comment", "vc", "send", false, false},
		{"reply", "r", "send", false, false},
		{"confirm", "r", "send (asks first)", false, true},
		{"edit", "mE", "save", false, false},
		{"proposal", "+", "suggest", false, false},
		{"question", "Q", "send", false, false},
		{"completion", "mc", "send", false, false},
		{"approval", "ma", "send", false, false},
		{"private", "vc", "queue", true, false},
		{"revision", "Ve", "save", true, false},
		{"note", "VN", "save", true, false},
		{"private reply", "r", "queue", true, true},
		{"immediate", "r", "send", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m *model
			switch {
			case tc.presentation:
				m = presentView(t, host.view)
				m.view.Presentation.Finished = tc.name == "immediate"
				if tc.keys == "Ve" {
					enterField(t, m, "vcfirst")
				}
			case tc.name == "edit":
				m = discussion(t, "opener")
			default:
				m = newModel(t.Context(), host.target, host.author)
				m.streaming = true
				deliver(t, m, snapshotMsg{view: host.view})
			}
			m.reader.Confirm = tc.confirm
			deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: 9})
			deliver(t, m, runes(tc.keys))
			if tc.keys == "Q" {
				enterField(t, m, "Sam")
			}
			deliver(t, m, runes("?"))
			composeKeys(t, m, tea.KeyCtrlJ)
			deliver(t, m, runes("x"))
			screen := plainView(m.View())
			for _, want := range []string{"Enter " + tc.action, "Esc cancel", "Ctrl+J newline", "x▏"} {
				if !strings.Contains(screen, want) {
					t.Errorf("missing %q:\n%s", want, screen)
				}
			}
			if m.draft == nil || !strings.HasSuffix(m.draft.Body, "?\nx") || m.help {
				t.Fatal("typing escaped the composer")
			}
			if tc.name == "immediate" && !strings.Contains(screen, "Immediate") {
				t.Fatal("ordinary reply looks queued privately")
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 14, Height: 8})
			if view := plainView(m.View()); !strings.Contains(view, "Ctrl+J newline") || !strings.Contains(view, "Esc cancel") || !strings.Contains(view, "Enter ") || !strings.Contains(view, "x▏") {
				t.Fatal(view)
			}
		})
	}
}

func TestInspectLongRequestRecipient(t *testing.T) {
	m := twoRequests(t)
	deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
	handle := strings.Repeat("Prefix", 10) + strings.Repeat("Middle", 10) + strings.Repeat("Suffix", 10)
	enterField(t, m, "Q"+handle)
	deliver(t, m, runes("Check this?"))
	composeKeys(t, m, tea.KeyLeft)
	requireScreen(t, m, "Enter send", "Esc cancel", "Ctrl+J newline", "to "+handle[:29]+"…", "Ctrl+T recipient", "PgUp/PgDn draft")

	composeKeys(t, m, tea.KeyCtrlT)
	requireScreen(t, m, "Request recipient", "Esc close", "Left/Right", "Home/End", "PgUp/PgDn", handle[:52], "1-52 of 180")
	composeKeys(t, m, tea.KeyRight)
	requireScreen(t, m, handle[1:53], "2-53 of 180")
	composeKeys(t, m, tea.KeyLeft, tea.KeyPgDown)
	requireScreen(t, m, handle[52:104], "53-104 of 180")
	composeKeys(t, m, tea.KeyEnd)
	requireScreen(t, m, handle[128:], "129-180 of 180")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	requireScreen(t, m, handle[100:], "101-180 of 180")
	composeKeys(t, m, tea.KeyHome)
	requireScreen(t, m, handle[:80], "1-80 of 180")

	// Neither a submit key nor typed input belongs to the read-only screen.
	composeKeys(t, m, tea.KeyEnter, tea.KeyCtrlU)
	deliver(t, m, runes("ignored"))
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes(" too"))
	requireScreen(t, m, "Check this too▏?")
	if m.draft.Assignee != handle || len(m.current().Messages) != 2 {
		t.Fatal("inspection changed the request recipient or sent a request")
	}
}

func TestInspectRequestRecipientAtTinySizes(t *testing.T) {
	m := twoRequests(t)
	deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
	handle := "Mira.QA-" + strings.Repeat("team-", 20) + "west"
	enterField(t, m, "Q"+handle)
	deliver(t, m, runes("Check this?"))
	composeKeys(t, m, tea.KeyCtrlT)

	for _, tc := range []struct {
		width, height int
		hints         []string
	}{
		{width: 1, height: 1},
		{width: 8, height: 2, hints: []string{"←→", "Esc"}},
		{width: 3, height: 3, hints: []string{"←/→", "Esc"}},
		{width: 52, height: 2, hints: []string{"Left/Right", "Esc close"}},
	} {
		composeKeys(t, m, tea.KeyHome)
		deliver(t, m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
		requireFits(t, m)
		requireScreen(t, m, handle[:tc.width])
		requireScreen(t, m, tc.hints...)
		composeKeys(t, m, tea.KeyRight)
		requireScreen(t, m, handle[1:1+tc.width])
	}

	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
	requireScreen(t, m, "Question: Check this?▏")
}

func TestDisconnectedComposerKeepsExitAndCaret(t *testing.T) {
	m := discussion(t, "Opening")
	deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: 8})
	deliver(t, m, runes("rPending"))
	deliver(t, m, connectionMsg{false})
	deliver(t, m, runes("qt:"))
	view := plainView(m.View())
	for _, want := range []string{"Waiting for connection", "Esc cancel", "Pendingqt:▏"} {
		if !strings.Contains(view, want) {
			t.Fatalf("interrupted composer missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Enter send") {
		t.Fatalf("offered an unavailable action:\n%s", view)
	}
	deliver(t, m, connectionMsg{true})
	if m.draft == nil || m.draft.Body != "Pendingqt:" || len(m.current().Messages) != 1 {
		t.Fatalf("reconnect changed or sent the draft:\n%s", m.View())
	}
}

func TestNarrowComposerPromptsOverrideControls(t *testing.T) {
	m := discussion(t, "opener")
	deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: 8})
	deliver(t, m, runes("+"))
	composeKeys(t, m, tea.KeyEnter)
	if screen := m.View(); !strings.Contains(screen, "y propose deletion") || !strings.Contains(screen, "Esc back") || strings.Contains(screen, "Ctrl+J") {
		t.Fatal(screen)
	}
	composeKeys(t, m, tea.KeyEsc, tea.KeyEsc)
	m.reader.Confirm = true
	enterField(t, m, "ranswer")
	if screen := m.View(); !strings.Contains(screen, "y send") || !strings.Contains(screen, "Esc back") || strings.Contains(screen, "Ctrl+J") {
		t.Fatal(screen)
	}
	v := m.view
	v.Revision, v.Markdown = "changed", "new passage"
	deliver(t, m, snapshotMsg{view: v})
	if screen := m.View(); !strings.Contains(screen, "Draft stale") || !strings.Contains(screen, "Esc keep") || strings.Contains(screen, "y send") || strings.Contains(screen, "Enter send") {
		t.Fatal(screen)
	}
}
