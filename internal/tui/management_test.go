package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func discussion(t *testing.T, bodies ...string) *model {
	t.Helper()
	m := localModel(t, "Passage")
	for i, body := range bodies {
		key := "r"
		if i == 0 {
			key = "v$c"
		}
		deliver(t, m, runes(key+body))
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	}
	return m
}

func peerChange(t *testing.T, m *model, op, id, body string) {
	t.Helper()
	v, err := session.LocalView(m.target)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := v.Control(id)
	if !ok {
		t.Fatal("missing target", id)
	}
	a := session.Action{Op: op, ID: id, Revision: v.Revision, Guard: c.Guard, Body: body}
	if op == "undo" {
		a.Undo = c.Undo
	}
	if _, err := session.LocalApply(m.target, a); err != nil {
		t.Fatal(err)
	}
}

func TestSelectIdenticalReplyEditAndUndo(t *testing.T) {
	m := discussion(t, "opener", "same", "same")
	deliver(t, m, tea.WindowSizeMsg{Width: 160, Height: 24})
	th := m.current()
	id := th.Messages[2].ID
	deliver(t, m, runes("mnnL"))
	if v := m.View(); !strings.Contains(v, "#message?document="+m.view.DocumentID+"&id="+id+"&thread="+th.ID) || strings.Contains(v, m.target) || strings.Contains(v, "same") {
		t.Fatalf("wrong portable link:\n%s", v)
	}
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	deliver(t, m, esc)
	deliver(t, m, runes("E!"))
	deliver(t, m, esc)
	deliver(t, m, runes("mnnE"))
	if v := plainView(m.View()); !strings.Contains(v, "Edit: same▏") || !strings.Contains(v, id) {
		t.Fatal(v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, enter)
	if !strings.Contains(m.View(), "cannot be blank") {
		t.Fatal(m.View())
	}
	const correction = "changed\x1b]0;unsafe\x07"
	deliver(t, m, runes(correction))
	deliver(t, m, enter)
	got := m.current().Messages
	if got[2].Body != correction || got[2].ID != id || got[2].EditedAt == nil || got[2].Author != th.Messages[2].Author || !got[2].CreatedAt.Equal(th.Messages[2].CreatedAt) || got[1].Body != "same" || got[1].EditedAt != nil {
		t.Fatalf("wrong correction: %+v", got)
	}
	if v := m.View(); strings.Contains(v, "\x1b]") || !strings.Contains(v, "edited by local") {
		t.Fatal(v)
	}
	deliver(t, m, runes("mnn"))
	if v := m.View(); strings.Contains(v, "\x1b]") || !strings.Contains(v, "edited "+got[2].EditedAt.Format(time.RFC3339Nano)+" by local") {
		t.Fatal(v)
	}
	deliver(t, m, runes("d"))
	if !strings.Contains(m.View(), "Delete reply") || !strings.Contains(m.View(), id) {
		t.Fatal(m.View())
	}
	deliver(t, m, esc)
	deliver(t, m, runes("md"))
	if !strings.Contains(m.View(), "Delete comment") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("y"))
	deliver(t, m, runes("mnnu"))
	deliver(t, m, runes("y"))
	got = m.current().Messages
	if !got[0].Deleted || got[2].Body != "same" || got[2].EditedAt != nil || strings.Contains(m.View(), "opener") {
		t.Fatalf("undo changed the wrong target: %+v", got)
	}
}

func TestStaleEditRequiresSameTargetAndFreshChoice(t *testing.T) {
	for _, mode := range []string{"race", "reconnect"} {
		t.Run(mode, func(t *testing.T) {
			m := discussion(t, "first", "withdrawn text")
			id := m.current().Messages[1].ID
			deliver(t, m, runes("mnE"))
			deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
			deliver(t, m, runes("my unsent text"))
			if mode == "reconnect" {
				deliver(t, m, connectionMsg{false})
			}
			peerChange(t, m, "edit", id, "peer correction")
			if mode == "reconnect" {
				deliver(t, m, connectionMsg{true})
			}
			enter := tea.KeyMsg{Type: tea.KeyEnter}
			deliver(t, m, enter)
			deliver(t, m, enter)
			if v := m.View(); !strings.Contains(v, "Draft stale") || !strings.Contains(v, "my unsent text") || !strings.Contains(v, "peer correction") || strings.Contains(v, "withdrawn text") {
				t.Fatal(v)
			}
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			deliver(t, m, esc)
			deliver(t, m, runes("mE"))
			if !strings.Contains(m.View(), "Edit: first") {
				t.Fatal("draft crossed message identity")
			}
			deliver(t, m, esc)
			deliver(t, m, runes("mnE"))
			deliver(t, m, enter)
			if msg := m.current().Messages[1]; msg.ID != id || msg.Body != "my unsent text" {
				t.Fatalf("did not recover the requested correction: %+v", msg)
			}
		})
	}
}

func TestReadWithdrawnEditAfterPurge(t *testing.T) {
	m := discussion(t, "opener", "original reply")
	th := m.current()
	id := th.Messages[1].ID
	deliver(t, m, runes("mnE plus my change\n"+strings.Repeat("more text\n", 40)+"last line"))
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, esc)
	deliver(t, m, runes("R"))
	if v := m.View(); strings.Contains(v, "original reply") || !strings.Contains(v, "plus my change") || !strings.Contains(v, id) {
		t.Fatalf("expected only the reviewer's changes to the withdrawn reply:\n%s", v)
	}
	peerChange(t, m, "delete-thread", th.ID, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("G"))
	if !strings.Contains(m.View(), "last line") {
		t.Fatal(m.View())
	}
	deliver(t, m, esc)
	peerChange(t, m, "purge", th.ID, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("REduPyY"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); strings.Contains(v, "original reply") || !strings.Contains(v, "plus my change") || m.draft != nil || m.current() != nil {
		t.Fatalf("expected read-only recovery without a thread:\n%s", v)
	}
}

func TestUnchangedWithdrawnEditNotKept(t *testing.T) {
	m := discussion(t, "private")
	deliver(t, m, runes("mE"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, runes("private"))
	peerChange(t, m, "delete", m.current().Messages[0].ID, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("R"))
	if v := m.View(); strings.Contains(v, "private") || len(m.edits) != 0 {
		t.Fatalf("recovered an unchanged message:\n%s", v)
	}
}

func TestDeletionWhileEditingHidesPrefillAndLink(t *testing.T) {
	m := discussion(t, "confidential")
	id := m.current().Messages[0].ID
	deliver(t, m, runes("mE plus more"))
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	if v := m.View(); strings.Contains(v, "confidential") || !strings.Contains(v, "[deleted]") || !strings.Contains(v, "plus more") {
		t.Fatal(v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	peerChange(t, m, "undo", id, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("mE"))
	if !strings.Contains(m.View(), "Edit: confidential plus more") {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("mL"))
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	if v := m.View(); strings.Contains(v, "#message?") || strings.Contains(v, "confidential") || !strings.Contains(v, "[deleted]") {
		t.Fatal(v)
	}
}

func TestOverlappingMarksAndThreadRecovery(t *testing.T) {
	m := discussion(t, "opener", "other message")
	th := m.current()
	deliver(t, m, runes("gv$H"))
	deliver(t, m, runes("[U"))
	deliver(t, m, runes("y"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if v := m.View(); !strings.Contains(v, "highlight removed") || !strings.Contains(v, highlightStyle+"Passage") || strings.Contains(v, activeStyle) {
		t.Fatal(v)
	}
	deliver(t, m, runes("D"))
	if v := m.View(); !strings.Contains(v, th.ID) || !strings.Contains(v, "all 2 messages") || !strings.Contains(v, "retained") {
		t.Fatal(v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("D"))
	if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: th.ID, Author: "Kai", Body: "intervening"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("y"))
	if v := m.View(); !strings.Contains(v, "Action stale") || !strings.Contains(v, "intervening") {
		t.Fatal(v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("D"))
	deliver(t, m, runes("y"))
	if len(m.view.Threads) != 1 || strings.Contains(m.View(), "intervening") {
		t.Fatal(m.View())
	}
	m = newModel(t.Context(), m.target, "Kai")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("Tu"))
	if v := m.View(); !strings.Contains(v, th.ID) || strings.Contains(v, "opener") {
		t.Fatal(v)
	}
	deliver(t, m, runes("y"))
	if got := m.current(); got.ID != th.ID || !got.Unhighlighted || len(got.Messages) != 3 {
		t.Fatalf("wrong restored thread: %+v", got)
	}
}

func TestPurgeRequiresLocalScopeAndFreshConfirmation(t *testing.T) {
	m := discussion(t, "old secret", "another message")
	id := m.current().Messages[0].ID
	peerChange(t, m, "edit", id, "visible")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("mPY")) // One input burst is not a distinct confirmation.
	v := m.View()
	for _, want := range []string{id, "Irreversible purge", "undo", "Git history", "other branches", "backups", "archives", "old exports", "recipients' copies"} {
		if !strings.Contains(v, want) {
			t.Fatalf("missing %q in preview:\n%s", want, v)
		}
	}
	if strings.Contains(v, "old secret") || strings.Contains(v, "visible") {
		t.Fatal(v)
	}
	deliver(t, m, runes("y"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: 8})
	deliver(t, m, runes("mP"))
	deliver(t, m, runes("Y")) // Warning still extends below the viewport.
	peerChange(t, m, "undo", id, "")
	peerChange(t, m, "edit", id, "visible again")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("G"))
	deliver(t, m, runes("Y"))
	if !strings.Contains(m.View(), "Action stale") {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("mP"))
	deliver(t, m, runes("G"))
	deliver(t, m, runes("Y"))
	b, err := os.ReadFile(m.target + ".doct.json")
	if err != nil || strings.Contains(string(b), "old secret") || m.current().Messages[0].Body != "visible again" {
		t.Fatalf("wrong purge scope: %v\n%s", err, m.View())
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	deliver(t, m, runes("D"))
	deliver(t, m, runes("y"))
	deliver(t, m, runes("TP"))
	if v := m.View(); !strings.Contains(v, "descendants") || strings.Contains(v, "another message") {
		t.Fatal(v)
	}
	deliver(t, m, runes("Y"))
	deliver(t, m, runes("T"))
	if v := m.View(); !strings.Contains(v, "Trash empty") || m.current() != nil {
		t.Fatal(v)
	}
}

func TestReplacementServerCannotInheritPendingIntent(t *testing.T) {
	local := discussion(t, "existing")
	for _, keys := range []string{"mE!", "md", "D", "U"} {
		t.Run(keys, func(t *testing.T) {
			m := newModel(t.Context(), "https://localhost", "Ada")
			m.streaming = true
			v := local.view
			v.Instance = "first"
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, runes(keys))
			deliver(t, m, connectionMsg{false})
			m.streaming = true
			v.Instance = "second"
			deliver(t, m, snapshotMsg{view: v})
			var key = runes("y")
			if m.draft != nil {
				key = tea.KeyMsg{Type: tea.KeyEnter}
			}
			if _, cmd := m.Update(key); cmd != nil || !strings.Contains(m.View(), "stale") {
				t.Fatalf("the new instance must require a new choice:\n%s", m.View())
			}
		})
	}
}

func TestProtectedControlsAndIdentityChange(t *testing.T) {
	local := discussion(t, "legacy")
	a := review.Access{Role: "commenter", Name: "Ada", Key: []byte("account")}
	if _, err := session.LocalApplyAs(local.target, session.Action{Op: "reply", ID: local.current().ID, Body: "verified", Author: a.Name}, a); err != nil {
		t.Fatal(err)
	}
	v, err := session.LocalViewAs(local.target, a)
	if err != nil {
		t.Fatal(err)
	}
	v.Actor, v.Instance = &session.Actor{Name: a.Name, Role: a.Role}, "live"
	m := newModel(t.Context(), "https://localhost", "fake")
	m.streaming = true
	deliver(t, m, snapshotMsg{view: v})
	for _, key := range []string{"A", "D", "T", "U", "mE", "d"} {
		deliver(t, m, runes(key))
		if m.draft != nil || !strings.Contains(m.View(), "Not permitted") {
			t.Fatalf("unexpected authority for %q:\n%s", key, m.View())
		}
	}
	deliver(t, m, runes("nP"))
	if v := m.View(); !strings.Contains(v, "Local path only") || strings.Contains(v, "Purge history") {
		t.Fatal(v)
	}
	deliver(t, m, runes("E my correction"))
	if d := m.draft; d == nil || d.Author != "" || d.Body != "verified my correction" || d.Instance != "live" || d.Guard == "" {
		t.Fatalf("authenticated edit: %+v", d)
	}
	peerChange(t, local, "edit", v.Threads[0].Messages[1].ID, "new body")
	v, err = session.LocalViewAs(local.target, a)
	if err != nil {
		t.Fatal(err)
	}
	v.Actor, v.Instance = &session.Actor{Name: a.Name, Role: a.Role}, "live"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("R"))
	if screen := m.View(); strings.Contains(screen, "verified") || !strings.Contains(screen, "my correction") {
		t.Fatalf("expected typed text without the superseded message:\n%s", screen)
	}
	v.Actor = &session.Actor{Name: "different", Role: "commenter"}
	_, quit := m.Update(snapshotMsg{view: v})
	requireQuit(t, quit)
	if m.View() != "" || len(m.edits) != 0 || m.panel != nil {
		t.Fatal("new actor inherited session content")
	}
}

func TestKeyboardAuthorPreference(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(name, home)
	}
	fixed := localModel(t, "Passage")
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	deliver(t, fixed, runes("AMira"))
	deliver(t, fixed, enter)
	if fixed.author != "Ada" {
		t.Fatal("preference overrode explicit author")
	}
	restart := func() *model {
		m := newModel(t.Context(), fixed.target, "")
		deliver(t, m, connectionMsg{true})
		return m
	}
	m := restart()
	deliver(t, m, runes("vcQuestion"))
	deliver(t, m, enter)
	deliver(t, m, runes("ANew"))
	deliver(t, m, enter)
	deliver(t, m, runes("rAnswer"))
	deliver(t, m, enter)
	if messages := m.current().Messages; messages[0].Author != "Mira" || messages[1].Author != "New" {
		t.Fatalf("preference failed to apply to new contributions: %+v", messages)
	}
	deliver(t, m, runes("A"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if restart().author != "New" {
		t.Fatal("cancel cleared preference")
	}
	deliver(t, m, runes("A"))
	deliver(t, m, enter)
	if m.author != "local" || restart().author != "local" {
		t.Fatal("clearing did not restore fallback")
	}
}
