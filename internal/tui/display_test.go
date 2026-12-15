package tui

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

type testTerminal struct {
	term.File
	output io.Writer
}

func (f testTerminal) Write(buf []byte) (int, error) {
	return f.output.Write(buf)
}

func flushProposal(t *testing.T, m *model) string {
	t.Helper()
	var output bytes.Buffer
	m.display.File = testTerminal{output: &output}
	m.display.size = func() (int, int, error) { return m.width, m.height, nil }
	view := m.View()
	if n, err := m.display.Write([]byte(view)); err != nil || n != len(view) {
		t.Fatalf("proposal output: %d/%d, %v", n, len(view), err)
	}
	return output.String()
}

func TestUnflushedProposalCannotBeAccepted(t *testing.T) {
	m := discussion(t, "question")
	enterField(t, m, "+unseen replacement")
	deliver(t, m, tea.WindowSizeMsg{Width: 100, Height: 11})
	deliver(t, m, runes("p"))
	read := &inputRead{frame: m.display.Load()}
	m.Update(inputKey{tea.KeyMsg{Type: tea.KeyDown}, read, read})
	if !strings.Contains(m.View(), "unseen replacement") {
		t.Fatal("expected the replacement in the buffered frame")
	}
	// Bubble Tea can replace this frame before flushing it.
	deliver(t, m, inputKey{runes("a"), read, read})
	deliver(t, m, runes("y"))
	if m.view.Markdown != "Passage" || m.current().Suggestions[0].Status != "pending" {
		t.Fatalf("unflushed proposal applied: %q", m.view.Markdown)
	}
}

func TestDecisionUsesOutputBeforeInputRead(t *testing.T) {
	for _, decision := range []string{"a", "r"} {
		t.Run(decision, func(t *testing.T) {
			m := discussion(t, "question")
			enterField(t, m, "+replacement")
			deliver(t, m, tea.WindowSizeMsg{Width: 100, Height: 11})
			deliver(t, m, runes("p"))
			read := &inputRead{frame: m.display.Load()}
			deliver(t, m, inputKey{tea.KeyMsg{Type: tea.KeyDown}, read, read})
			// A flush between decoding and dispatch cannot bless an earlier key.
			deliver(t, m, inputKey{runes(decision), read, read})
			if m.panel.pending.Op != "" {
				t.Fatal("decision initiated by input preceding the last row")
			}
			read = &inputRead{frame: m.display.Load()}
			m.Update(inputKey{runes(decision), read, read})
			if !strings.Contains(m.View(), "y confirm") {
				t.Fatal("missing confirmation")
			}
			if _, cmd := m.Update(runes("y")); cmd != nil {
				t.Fatal("decision submitted before confirmation was written")
			}
			flushProposal(t, m)
			deliver(t, m, inputKey{runes("y"), read, read})
			if m.current().Suggestions[0].Status != "pending" {
				t.Fatal("pre-confirmation key submitted decision after flush")
			}
			deliver(t, m, runes("y"))
			if m.current().Suggestions[0].Status == "pending" {
				t.Fatal("deliberate decision did not submit")
			}
		})
	}
}

func consoleProposal(t *testing.T) *model {
	t.Helper()
	m := discussion(t, "question")
	enterField(t, m, "+replacement")
	m.console = &inputRead{}
	deliver(t, m, runes("p"))
	return m
}

func TestConsoleQueuedDecision(t *testing.T) {
	for _, decision := range []string{"a", "r"} {
		t.Run(decision, func(t *testing.T) {
			m := consoleProposal(t)
			// Native events from the same read are dispatched individually.
			// deliver flushes the confirmation between the two queued keys.
			deliver(t, m, runes(decision))
			deliver(t, m, runes("y"))
			if m.current().Suggestions[0].Status != "pending" || m.view.Markdown != "Passage" {
				t.Fatalf("queued %sy decided proposal: %q", decision, m.view.Markdown)
			}
		})
	}
}

func consoleCode(t *testing.T, screen string) string {
	t.Helper()
	match := regexp.MustCompile(`Type ([0-9]{6}) · Esc cancel`).FindStringSubmatch(screen)
	if match == nil || strings.Contains(screen, "y confirm") {
		t.Fatalf("missing console prompt:\n%s", screen)
	}
	return match[1]
}

func typeConsole(t *testing.T, m *model, text string) {
	t.Helper()
	for _, r := range text {
		deliver(t, m, runes(string(r)))
	}
}

func TestConsoleDecisionNeedsFullDiffAndRoom(t *testing.T) {
	m := consoleProposal(t)
	deliver(t, m, tea.WindowSizeMsg{Width: 25, Height: 8})
	deliver(t, m, runes("a"))
	if screen := flushProposal(t, m); strings.Contains(screen, "Type ") || !strings.Contains(screen, "Space next page") {
		t.Fatal(screen)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 20, Height: 50})
	deliver(t, m, runes("a"))
	if screen := flushProposal(t, m); strings.Contains(screen, "Type ") || !strings.Contains(screen, "Enlarge terminal") {
		t.Fatal(screen)
	}
}

func TestConsoleDisplayedDecision(t *testing.T) {
	for _, decision := range []string{"a", "r"} {
		t.Run(decision, func(t *testing.T) {
			m := consoleProposal(t)
			deliver(t, m, tea.WindowSizeMsg{Width: 25, Height: 40})
			deliver(t, m, runes(decision))
			screen := flushProposal(t, m)
			code := consoleCode(t, screen)
			status, source, warning := "accepted", "replacement", "Accept · write source"
			if decision == "r" {
				status, source, warning = "rejected", "Passage", "Reject · source unchanged"
			}
			if !strings.Contains(screen, warning) {
				t.Fatal(screen)
			}
			typeConsole(t, m, code[:5])
			if m.current().Suggestions[0].Status != "pending" {
				t.Fatal("partial code decided proposal")
			}
			typeConsole(t, m, code[5:])
			if m.current().Suggestions[0].Status != status || m.view.Markdown != source {
				t.Fatalf("decision failed:\n%s", m.View())
			}
		})
	}
}

func TestConsoleInvalidDecision(t *testing.T) {
	for _, cause := range []string{"unflushed", "wrong", "resize", "cancel", "failed", "stale"} {
		t.Run(cause, func(t *testing.T) {
			m := consoleProposal(t)
			m.Update(runes("a"))
			code := consoleCode(t, m.View())
			if cause != "unflushed" {
				flushProposal(t, m)
			}
			switch cause {
			case "wrong":
				typeConsole(t, m, "yq-")
				if m.ctx.Err() != nil {
					t.Fatal("invalid code interpreted as commands")
				}
			case "resize":
				deliver(t, m, tea.WindowSizeMsg{Width: 20, Height: 40})
				deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
			case "cancel":
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			case "failed":
				m.display.File = testTerminal{output: shortScreen{}}
				if _, err := m.display.Write([]byte(m.View())); err != io.ErrShortWrite {
					t.Fatal(err)
				}
			case "stale":
				peerChange(t, m, "edit", m.current().Messages[0].ID, "changed")
				deliver(t, m, connectionMsg{true})
			}
			typeConsole(t, m, code)
			if m.current().Suggestions[0].Status != "pending" || strings.Contains(m.View(), "Type "+code) {
				t.Fatalf("invalid confirmation remained usable:\n%s", m.View())
			}
		})
	}
}

func TestProposalReceiptBoundToInspectionAndViewport(t *testing.T) {
	m := discussion(t, "question")
	enterField(t, m, "+one")
	enterField(t, m, "+two")
	deliver(t, m, runes("p"))
	old := m.View()
	m.Update(runes("n"))
	if _, err := m.display.Write([]byte(old)); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, runes("a"))
	if m.panel.pending.Op != "" {
		t.Fatal("previous proposal credited after switching")
	}
	deliver(t, m, runes("a"))
	deliver(t, m, tea.WindowSizeMsg{Width: 8, Height: 6})
	deliver(t, m, runes("y"))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if _, cmd := m.Update(runes("y")); cmd != nil {
		t.Fatal("tiny or previous confirmation credited after resize")
	}
	screen := flushProposal(t, m)
	if strings.Contains(screen, frameStart) || !strings.Contains(screen, "doct · ") || !strings.Contains(screen, "y confirm") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("y"))
	if m.view.Markdown != "two" {
		t.Fatal("could not confirm visible proposal after resize")
	}
}

func TestFailedOutputCannotCreditProposal(t *testing.T) {
	m := discussion(t, "question")
	enterField(t, m, "+unwritten")
	m.Update(runes("p"))
	m.display.File = testTerminal{output: shortScreen{}}
	if _, err := m.display.Write([]byte(m.View())); err != io.ErrShortWrite {
		t.Fatal(err)
	}
	// Even another successful incremental frame may omit the lost rows.
	flushProposal(t, m)
	deliver(t, m, runes("a"))
	deliver(t, m, runes("y"))
	if m.current().Suggestions[0].Status != "pending" {
		t.Fatal("credited a short write")
	}
}

type shortScreen struct{}

func (shortScreen) Write(buf []byte) (int, error) { return len(buf) / 2, nil }
