package tui

import (
	"context"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDraftDiscussionScrolling(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
	}{{"collapsed", 40, 10}, {"tiny", 22, 7}, {"split", 128, 7}} {
		t.Run(tc.name, func(t *testing.T) {
			m := localModel(t, "First and last")
			deliver(t, m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			deliver(t, m, runes("vH"))
			other := m.current().ID
			// Leave enough earlier content to scroll even in full-height Review.
			enterField(t, m, "$vcEarlier\n\nContext")
			target := m.current().ID
			deliver(t, m, runes("rKeep"))
			tab := tea.KeyMsg{Type: tea.KeyTab}
			if tc.name == "tiny" {
				deliver(t, m, tab)
			}
			reply := func(id, body string) {
				t.Helper()
				if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: id, Author: "Kai", Body: body}); err != nil {
					t.Fatal(err)
				}
				deliver(t, m, connectionMsg{true})
			}
			reply(target, "arrived")
			if tc.name == "tiny" {
				if v := m.View(); !strings.Contains(v, "Document focus") || strings.Contains(v, "arrived") {
					t.Fatalf("incoming reply took over the document:\n%s", v)
				}
				deliver(t, m, tab)
			}
			if v := m.View(); strings.Count(v, "arrived") != 1 || !strings.Contains(v, "Reply: Keep") {
				t.Fatal(v)
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyHome})
			reply(other, "elsewhere")
			deliver(t, m, connectionMsg{true})
			if v := m.View(); !strings.Contains(v, "open · attached") || strings.Contains(v, "arrived") {
				t.Fatalf("lost place while reading the thread:\n%s", v)
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyDown})
			if strings.Contains(m.View(), "open · attached") {
				t.Fatal(m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyUp})
			if !strings.Contains(m.View(), "open · attached") {
				t.Fatal(m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnd})
			if !showsPostedMessage(m.View(), "Kai", "arrived") {
				t.Fatal(m.View())
			}
			deliver(t, m, runes("G")) // Printable navigation keys remain draft text.
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			th := m.current()
			if th.ID != target || len(th.Messages) != 3 || th.Messages[1].Body != "arrived" || th.Messages[2].Body != "KeepG" {
				t.Fatalf("draft lost or retargeted: %+v", th)
			}
		})
	}
}

func TestCommentDraftCanVisitDiscussion(t *testing.T) {
	m := localModel(t, "exact passage")
	deliver(t, m, tea.WindowSizeMsg{Width: 28, Height: 7})
	deliver(t, m, runes("v$cQuestion"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(m.View(), "No threads yet") {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(m.View(), selectionStyle) {
		t.Fatalf("lost the selection while composing:\n%s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if th := m.current(); th == nil || th.Anchor.Quote != "exact passage" || len(th.Messages) != 1 || th.Messages[0].Body != "Question" {
		t.Fatalf("wrong comment: %+v", th)
	}
}

func TestLocalSnapshotReconcilesTransientRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const source = "Stable"
		m := localModel(t, source)
		deliver(t, m, runes("vH"))
		id := m.current().ID
		deliver(t, m, runes("rPending"))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan tea.Msg)
		m.ctx = ctx
		m.send = func(msg tea.Msg) {
			select {
			case events <- msg:
			case <-ctx.Done():
			}
		}
		watch := m.Init()
		go watch()
		next := func() tea.Msg {
			t.Helper()
			select {
			case msg := <-events:
				return msg
			case <-time.After(20 * time.Second):
				t.Fatal("no local reconciliation notification")
				return nil
			}
		}
		deliver(t, m, next())
		if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: id, Author: "Kai", Body: "External"}); err != nil {
			t.Fatal(err)
		}
		change := next() // The watcher now knows about the reply and the complete Markdown.
		if err := os.WriteFile(m.target, nil, 0600); err != nil {
			t.Fatal(err)
		}
		deliver(t, m, change)
		if m.view.Markdown != "" || m.current().Location.State != "detached" {
			t.Fatal("expected a snapshot taken mid-save")
		}
		if err := os.WriteFile(m.target, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		deliver(t, m, next()) // The save ended before another poll, with no net change.
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
		th := m.current()
		if m.view.Markdown != source || th.ID != id || th.Location.State != "attached" || len(th.Messages) != 1 || th.Messages[0].Body != "External" {
			t.Fatalf("failed to reconcile the original discussion: %+v", th)
		}
		if v := m.View(); !strings.Contains(v, "stale") || !strings.Contains(v, "Pending") {
			t.Fatalf("restoring the original bytes must not retarget the draft:\n%s", v)
		}
	})
}

func TestEditorLineOnBlankOrUnmappedRow(t *testing.T) {
	t.Setenv("EDITOR", "vi")
	m := localModel(t, "Intro\r\n\r\n&copy;")
	deliver(t, m, runes("G")) // The entity, not the gap between paragraphs.
	if cmd := m.keys(runes("e")); cmd != nil || !strings.Contains(m.View(), "raw Markdown") {
		t.Fatalf("unmapped row should suggest raw mode, not open line one:\n%s", m.View())
	}
	deliver(t, m, runes("gtj"))
	if line, ok := m.editorLine(); !ok || line != 2 {
		t.Fatalf("blank source row: line %d, ok=%v", line, ok)
	}
	deliver(t, m, runes("j"))
	if line, ok := m.editorLine(); !ok || line != 3 {
		t.Fatalf("entity source row: line %d, ok=%v", line, ok)
	}
}
