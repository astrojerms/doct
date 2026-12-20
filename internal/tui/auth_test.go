package tui

import (
	"crypto/rand"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func actorModel(t *testing.T, role string) *model {
	t.Helper()
	m := newModel(t.Context(), "https://localhost", "Fake")
	if strings.Contains(m.View(), "Fake") {
		t.Fatal("displayed unverified author while connecting")
	}
	var thread session.Thread
	thread.ID, thread.Status, thread.Location.State = "t", "open", "detached"
	v := session.View{
		Path: "note.md", Instance: "server", Revision: "r", Markdown: "Private text",
		Actor: &session.Actor{Name: "Alice", Role: role}, Threads: []session.Thread{thread},
	}
	m.streaming = true
	deliver(t, m, snapshotMsg{view: v})
	if screen := m.View(); !strings.Contains(screen, "as Alice ("+role+")") || strings.Contains(screen, "Fake") {
		t.Fatalf("wrong authenticated banner:\n%s", screen)
	}
	return m
}

func TestTerminalRoleControls(t *testing.T) {
	reader := actorModel(t, "reader")
	for _, key := range []string{"v", "c", "H", "r", "x"} {
		if cmd := reader.command(key); cmd != nil || reader.mark != nil || reader.draft != nil || !strings.Contains(reader.notice, "Read-only") {
			t.Errorf("reader could activate %q", key)
		}
	}
	deliver(t, reader, tea.WindowSizeMsg{Width: 80, Height: 40})
	deliver(t, reader, runes("?"))
	if v := reader.View(); strings.Contains(v, "comment / highlight") || strings.Contains(v, "resolve") || !strings.Contains(v, "previous / next thread") {
		t.Fatal(v)
	}
	commenter := actorModel(t, "commenter")
	if cmd := commenter.command("x"); cmd != nil || !strings.Contains(commenter.notice, "editors") {
		t.Fatal("commenter could change thread status")
	}
	for _, keys := range []string{"vcQuestion", "rResponse"} {
		deliver(t, commenter, runes(keys))
		d := commenter.draft
		if d == nil || d.Author != "" || d.Instance != "server" || d.Revision != "r" {
			t.Fatal("authenticated draft needs both guards and no local display author")
		}
		deliver(t, commenter, tea.KeyMsg{Type: tea.KeyEsc})
	}
	editor := actorModel(t, "editor")
	if cmd := editor.command("x"); cmd == nil || editor.task != "resolve" {
		t.Fatal("discussion editor cannot resolve an open thread")
	}
}

func TestTerminalEndsSessionOnAccessLoss(t *testing.T) {
	for _, cause := range []string{"replacement login", "renamed", "demoted", "anonymous", "revoked stream", "revoked snapshot", "revoked write"} {
		t.Run(cause, func(t *testing.T) {
			m := actorModel(t, "editor")
			deliver(t, m, runes("vcPrivate draft"))
			var msg tea.Msg
			switch cause {
			case "revoked stream":
				msg = stoppedMsg{err: session.ErrAccess}
			case "revoked snapshot":
				m.obsolete = true
				msg = snapshotMsg{err: session.ErrAccess}
			case "revoked write":
				m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				msg = appliedMsg{err: session.ErrAccess}
			default:
				v := m.view
				switch cause {
				case "replacement login":
					v.Instance = "replacement"
				case "renamed":
					v.Actor = &session.Actor{Name: "Bob", Role: "editor"}
				case "demoted":
					v.Actor = &session.Actor{Name: "Alice", Role: "reader"}
				case "anonymous":
					v.Actor = nil
				}
				msg = snapshotMsg{view: v}
			}
			_, quit := m.Update(msg)
			requireQuit(t, quit)
			if m.fatal == nil || strings.Contains(m.View(), "Private") {
				t.Fatal("terminal retained protected content after losing its identity")
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil {
				t.Fatal("queued Enter reused a draft under a different identity")
			}
		})
	}
}

func TestEditorDoesNotInheritSessionToken(t *testing.T) {
	token := rand.Text() + rand.Text()
	t.Setenv("DOCT_TOKEN", token)
	t.Setenv("EDITOR_SETTING", "preserve")
	cmd, err := editorCommand("vi", "local.md", 1)
	if err != nil {
		t.Fatal(err)
	}
	env := strings.Join(cmd.Environ(), "\n")
	if strings.Contains(env, token) || !strings.Contains(env, "EDITOR_SETTING=preserve") {
		t.Fatal("editor must keep its settings but not the session credential")
	}
}
