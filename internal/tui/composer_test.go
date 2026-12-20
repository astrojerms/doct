package tui

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func composeKeys(t *testing.T, m *model, keys ...tea.KeyType) {
	t.Helper()
	for _, key := range keys {
		deliver(t, m, tea.KeyMsg{Type: key})
	}
}

func TestComposeAcrossResizeAndConfirmation(t *testing.T) {
	m := discussion(t, "opener")
	m.reader.Confirm = true
	deliver(t, m, runes("ra界e\u0301z"))
	composeKeys(t, m, tea.KeyCtrlJ)
	deliver(t, m, runes("abcd"))
	composeKeys(t, m, tea.KeyCtrlP, tea.KeyBackspace, tea.KeyLeft, tea.KeyRight)
	if !strings.Contains(plainView(m.View()), "a界▏z") {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyCtrlN, tea.KeyLeft, tea.KeyLeft, tea.KeyLeft, tea.KeyBackspace)
	if m.draft.Body != "a界zabcd" {
		t.Fatal(m.draft.Body)
	}
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyRight, tea.KeyCtrlL)
	deliver(t, m, tea.WindowSizeMsg{Width: 16, Height: 7})
	composeKeys(t, m, tea.KeyCtrlL, tea.KeyCtrlL, tea.KeyTab, tea.KeyTab, tea.KeyUp, tea.KeyDown, tea.KeyHome, tea.KeyEnd)
	paste := "q\n\x0c\x1b]0;hi\ay\n"
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(paste)})
	want := "a界z\na" + paste + "bcd"
	if m.draft.Body != want || !strings.Contains(plainView(m.View()), "▏bcd") || strings.Contains(m.View(), "\x1b]") {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyEnter)
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("y")})
	if !m.draft.confirming || len(m.current().Messages) != 1 {
		t.Fatal("paste confirmed a reply")
	}
	composeKeys(t, m, tea.KeyEsc, tea.KeyEnter)
	deliver(t, m, runes("y"))
	if got := m.current().Messages; len(got) != 2 || got[1].Body != want {
		t.Fatalf("saved %+v", got)
	}
}

func TestComposerWrapKeepsCaret(t *testing.T) {
	m := localModel(t, "passage")
	deliver(t, m, runes("vc"+strings.Repeat("界e\u0301", 60)+"\r\nend"))
	composeKeys(t, m, tea.KeyCtrlP)
	for _, width := range []int{1, 3, 8, 12, 25, 72} {
		deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 8})
		lines := m.composerLines()
		if len(lines) != m.composerExtra()+2 || len(lines) > 5 || strings.Count(strings.Join(lines, ""), "▏") != 1 {
			t.Fatalf("width %d: %q", width, lines)
		}
		for _, s := range lines {
			if uniseg.StringWidth(plainView(s)) > width {
				t.Fatalf("width %d: %q", width, s)
			}
		}
	}
	composeKeys(t, m, tea.KeyBackspace, tea.KeyBackspace)
	if m.draft.Body != strings.Repeat("界e\u0301", 59)+"\r\nend" {
		t.Fatal(m.draft.Body)
	}
	composeKeys(t, m, tea.KeyCtrlU)
	deliver(t, m, runes("new"))
	if m.draft.Body != "new" {
		t.Fatal(m.draft.Body)
	}
}

func TestPageWrappedReply(t *testing.T) {
	m := discussion(t, "Original question")
	deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
	deliver(t, m, runes("r"))
	// Each 36-cell segment fills one draft row at this width. The last
	// hard line starts after a CRLF and gives Page Up a column to preserve.
	segment := strings.Repeat("界", 18)
	body := strings.Repeat(segment, 10) + "\r\nFinish"
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(body)})
	composeKeys(t, m, tea.KeyPgUp, tea.KeyPgDown)
	if m.draft.caret() != len(body) {
		t.Fatal("paging back down did not return to the same column")
	}
	composeKeys(t, m, tea.KeyPgUp)
	at := 6*len(segment) + len("界界界")
	if m.draft.caret() != at {
		t.Fatalf("page up skipped the wrapped draft: caret at %d, want %d", m.draft.caret(), at)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	composeKeys(t, m, tea.KeyTab)
	deliver(t, m, runes("e\u0301"))
	if got := m.draft.Body; got != body[:at]+"e\u0301"+body[at:] {
		t.Fatalf("reflow moved the caret or changed draft bytes: %q", got)
	}
	composeKeys(t, m, tea.KeyEnter)
	if got := m.current().Messages; len(got) != 2 || got[1].Body != body[:at]+"e\u0301"+body[at:] {
		t.Fatalf("reply was not saved to the original discussion: %+v", got)
	}
}

func TestComposerIdentityAndQuestion(t *testing.T) {
	for _, start := range []string{"A", "=", "Q", "reviewer"} {
		t.Run(start, func(t *testing.T) {
			m := discussion(t, "opener")
			if start == "reviewer" {
				m = presentationModel(t)
				start = "A"
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: 8})
			deliver(t, m, runes(start+"Sam"))
			if view := m.View(); !strings.Contains(view, "Enter") || !strings.Contains(view, "Esc cancel") || strings.Contains(view, "Ctrl+J") {
				t.Fatal(view)
			}
			composeKeys(t, m, tea.KeyLeft, tea.KeyCtrlJ)
			if m.draft == nil || m.draft.Body != "Sam" {
				t.Fatal(m.View())
			}
			if start == "Q" {
				composeKeys(t, m, tea.KeyEnter)
				deliver(t, m, runes("question"))
				composeKeys(t, m, tea.KeyCtrlJ)
				deliver(t, m, runes("details"))
				if m.draft.Assignee != "Sam" || m.draft.Body != "question\ndetails" {
					t.Fatal(m.View())
				}
			} else {
				deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("\r\nX")})
				if strings.ContainsAny(m.draft.Body, "\r\n") {
					t.Fatal(m.draft.Body)
				}
			}
		})
	}
}

func TestPrivateMultilineEditorsReturnToPreview(t *testing.T) {
	m := presentationModel(t)
	deliver(t, m, runes("vcfirst"))
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyCtrlL)
	deliver(t, m, runes("line"))
	composeKeys(t, m, tea.KeyEnter)
	deliver(t, m, runes("Ve"))
	composeKeys(t, m, tea.KeyLeft, tea.KeyTab, tea.KeyCtrlJ, tea.KeyEnter)
	deliver(t, m, runes("Ncover"))
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyCtrlL)
	deliver(t, m, runes("note"))
	composeKeys(t, m, tea.KeyEnter)
	if !m.batch.preview || m.batch.pending != nil || m.batch.comments[0].Body != "first\nlin\ne" || m.batch.note != "cover\nnote" || m.keptCount() != 0 {
		t.Fatal(m.View())
	}
}

func TestWithdrawnMultilineCorrection(t *testing.T) {
	m := discussion(t, "secret\nprivate")
	id := m.current().Messages[0].ID
	deliver(t, m, runes("mE"))
	composeKeys(t, m, tea.KeyLeft, tea.KeyLeft)
	deliver(t, m, runes("mine"))
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyLeft, tea.KeyLeft, tea.KeyLeft, tea.KeyLeft, tea.KeyLeft, tea.KeyBackspace)
	deliver(t, m, runes("also "))
	composeKeys(t, m, tea.KeyCtrlL, tea.KeyCtrlL)
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	composeKeys(t, m, tea.KeyCtrlL, tea.KeyEnter)
	if !m.draft.stale || m.draft.Body != "also mine\n" {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("R"))
	if screen := m.View(); strings.Contains(screen, "secret") || strings.Contains(screen, "priva") || !strings.Contains(screen, "also mine") {
		t.Fatal(screen)
	}
	peerChange(t, m, "undo", id, "")
	deliver(t, m, connectionMsg{true})
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("mE"))
	if m.draft.Body != "secret\nprivalso mine\nte" {
		t.Fatal(m.draft.Body)
	}
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("R"))
	if strings.Contains(m.View(), "secret") {
		t.Fatal(m.View())
	}
}

func TestCorrectionProvenanceAcrossCombinedGraphemes(t *testing.T) {
	m := discussion(t, "a界")
	deliver(t, m, runes("mE"))
	composeKeys(t, m, tea.KeyLeft)
	deliver(t, m, runes("\u0301mine"))
	// The accent joins an inherited letter, but neither that letter nor
	// the wide glyph to the right belongs in a detached review.
	v := m.view
	v.DocumentID = "different review"
	deliver(t, m, snapshotMsg{view: v})
	if d := m.draft; d == nil || d.Op != "" || d.Body != "\u0301mine" {
		t.Fatalf("detached correction: %+v", d)
	}
	composeKeys(t, m, tea.KeyEnter, tea.KeyEsc)
	if m.panel == nil || m.panel.detached == nil || m.panel.detached.body != "\u0301mine" {
		t.Fatal(m.View())
	}
}

func TestProposalEditingStillRequiresDeletionConfirmation(t *testing.T) {
	m := discussion(t, "change this")
	deliver(t, m, runes("+one"))
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyCtrlL, tea.KeyTab)
	deliver(t, m, runes("two"))
	if m.draft.Body != "one\ntwo" || len(m.current().Suggestions) > 0 {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyCtrlU, tea.KeyEnter, tea.KeyCtrlJ, tea.KeyCtrlL)
	if !m.draft.confirming || len(m.current().Suggestions) > 0 {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("actual"))
	composeKeys(t, m, tea.KeyCtrlJ)
	deliver(t, m, runes("replacement"))
	composeKeys(t, m, tea.KeyEnter)
	if got := m.current().Suggestions; len(got) != 1 || got[0].Replacement != "actual\nreplacement" {
		t.Fatalf("saved %+v", got)
	}
}

func TestWorkspaceCorrectionHandoff(t *testing.T) {
	w := testWorkspace(t, "http://localhost")
	peer := discussion(t, "hidden\nsource")
	v := peer.view
	v.Instance = "live"
	m := openWorkspaceView(t, w, v)
	deliver(t, m, runes("mE"))
	composeKeys(t, m, tea.KeyLeft, tea.KeyLeft)
	deliver(t, m, runes("typed"))
	composeKeys(t, m, tea.KeyCtrlJ)
	deliver(t, m, runes("here"))
	// Lose the target while retaining authority to review the document.
	peerChange(t, peer, "delete", peer.current().Messages[0].ID, "")
	updated, err := session.LocalView(peer.target)
	if err != nil {
		t.Fatal(err)
	}
	v.Threads = updated.Threads
	deliver(t, m, snapshotMsg{view: v})
	composeKeys(t, m, tea.KeyEsc)
	leaveWorkspaceView(t, m, runes("W"))
	m = openWorkspaceView(t, w, v)
	deliver(t, m, runes("R"))
	if screen := m.View(); strings.Contains(screen, "hidden") || strings.Contains(screen, "sour") || !strings.Contains(screen, "typed") || !strings.Contains(screen, "here") {
		t.Fatal(screen)
	}
}
