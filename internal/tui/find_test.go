package tui

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func enterField(t *testing.T, m *model, text string) {
	t.Helper()
	deliver(t, m, runes(text))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
}

func TestSearchAndFollowHiddenDrawingStatement(t *testing.T) {
	source := strings.ReplaceAll(dispatch+"\n"+dispatch+"\nAfter", "\n", "\r\n")
	m := localModel(t, source)
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	start := strings.LastIndex(source, "Run")
	enterField(t, m, "/Run")
	deliver(t, m, runes("N"))
	if !m.raw || cell(m.rows, m.cursor).Start != start {
		t.Fatalf("search skipped the last hidden occurrence: %s", m.View())
	}
	deliver(t, m, runes("Ct"))
	if m.raw || !m.rows[m.cursor.row].drawing || m.rows[m.cursor.row].media.start != strings.LastIndex(source, "```mermaid") {
		t.Fatalf("did not return to second drawing: %s", m.View())
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "highlight", Author: "Kai", Quote: "Run", Start: &start}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if m.raw || len(m.highlights.merged) != 0 || len(m.highlights.mediaMarks) != 0 {
		t.Fatalf("repaint invented a mark or moved to raw: %s", m.View())
	}
	deliver(t, m, runes("g]"))
	if !m.raw || cell(m.rows, m.cursor).Start != start || m.activeSpan() != (span{start, start + 3}) {
		t.Fatalf("followed the wrong statement: %s", m.View())
	}
	deliver(t, m, runes("t"))
	if m.raw || !m.rows[m.cursor.row].drawing || m.activeSpan() != (span{}) {
		t.Fatalf("return to drawing projected a text mark: %s", m.View())
	}
}

func TestSearchAndOutlineKeepExactSource(t *testing.T) {
	const source = "é go *go*\r\n\r\n# Repeat\r\n\r\nfirst\r\n\r\n# Repeat\r\n\r\n[second](hidden-link)"
	m := localModel(t, source)
	deliver(t, m, tea.WindowSizeMsg{Width: 23, Height: 7})
	enterField(t, m, ":search")
	if !strings.Contains(m.View(), "Search:") {
		t.Fatal(m.View())
	}
	enterField(t, m, "GO")
	for _, tc := range []struct {
		key   string
		start int
	}{{"", 3}, {"n", 7}, {"N", 3}, {"N", 7}} {
		deliver(t, m, runes(tc.key))
		if got := cell(m.rows, m.cursor).Start; got != tc.start {
			t.Fatalf("after %q cursor at byte %d, want %d: %s", tc.key, got, tc.start, m.View())
		}
	}
	deliver(t, m, runes("oj"))
	if v := m.View(); !strings.Contains(v, "Outline 2/2") || !strings.Contains(v, "> 2 # Repeat") {
		t.Fatal(v)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 15})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := cell(m.rows, m.cursor).Start; got != strings.LastIndex(source, "Repeat") {
		t.Fatalf("wrong heading at %d: %s", got, m.View())
	}
	enterField(t, m, "C/hidden-link")
	if !m.raw || cell(m.rows, m.cursor).Start != strings.Index(source, "hidden-link") {
		t.Fatalf("jumped past hidden markup: %s", m.View())
	}
	enterField(t, m, "C/absent")
	if !strings.Contains(m.View(), "No matches") {
		t.Fatal(m.View())
	}
	if _, err := os.Stat(m.target + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("navigation initialized the review: %v", err)
	}
}

func TestSearchCombinesFiltersAndFollowsUnreadMessage(t *testing.T) {
	m := localModel(t, "needle in source")
	target := session.Thread{Thread: review.Thread{
		ID: "target", Author: "Pat", Assignee: "Kim", Status: "open",
		Messages: []review.Message{{ID: "opener", Body: strings.Repeat("older\n", 35), Author: "Pat"}, {ID: "reply", Body: "Needle in reply", Author: "Jo"}},
	}}
	target.Anchor.Quote, target.OriginalQuote, target.Location.State = "old quote", "old quote", "detached"
	v := m.view
	v.DocumentID = "review"
	v.Threads = []session.Thread{target, target, target, target}
	v.Threads[1].ID, v.Threads[1].Status = "closed", "resolved"
	v.Threads[1].Messages = []review.Message{{ID: "closed-reply", Author: "Jo", Body: "needle"}}
	v.Threads[2].ID, v.Threads[2].Assignee = "theirs", "Pat"
	v.Threads[2].Messages = []review.Message{{ID: "theirs-reply", Author: "Jo", Body: "needle"}}
	v.Threads[3].ID, v.Threads[3].Messages = "other", []review.Message{{ID: "other-reply", Author: "Kim", Body: "needle"}}
	m.install(v)
	enterField(t, m, "fJo")
	enterField(t, m, "aKim")
	deliver(t, m, runes("sw"))
	if !m.unread(m.current()) {
		t.Fatal("rendering and filtering acknowledged an unseen reply")
	}
	enterField(t, m, "/needle")
	if screen := m.View(); !strings.Contains(screen, "Match 1/1 · detached") || !strings.Contains(screen, "Needle in reply") || m.current().ID != "target" || m.unread(m.current()) {
		t.Fatalf("did not reach matching reply: %s", screen)
	}
	deliver(t, m, runes("m"))
	if !strings.Contains(m.View(), "Messages 2/2") {
		t.Fatalf("matching identity did not reach message controls: %s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("z"))
	if !strings.Contains(m.View(), "No unread") || m.current().ID != "target" {
		t.Fatalf("read selection lost or re-visited: %s", m.View())
	}
	// Same number of messages after a withdrawal and a new reply; the
	// selected conversation also moves and becomes ambiguous.
	v.Threads = []session.Thread{v.Threads[3], v.Threads[2], v.Threads[1], target}
	newTarget := &v.Threads[3]
	newTarget.Location.State = "ambiguous"
	newTarget.Messages = []review.Message{target.Messages[1], {ID: "new", Author: "Kai", Body: "new answer"}}
	before := m.cursor
	m.install(v)
	if m.current().ID != "target" || !m.unread(m.current()) {
		t.Fatalf("refresh acknowledged or moved the discussion: %s", m.View())
	}
	deliver(t, m, runes("z"))
	if v := m.View(); !strings.Contains(v, "Unread") || !strings.Contains(v, "new answer") || m.cursor != before || m.unread(m.current()) {
		t.Fatalf("could not revisit an unplaced discussion: %s", v)
	}
}

func TestResolvedPreferenceAndExplicitStatus(t *testing.T) {
	m := localModel(t, "old passage then open passage")
	m.reader.HideResolved, m.reader.Width = true, 20
	deliver(t, m, tea.WindowSizeMsg{Width: 90, Height: 12})
	if len(m.rows) < 2 {
		t.Fatal("saved reading width did not constrain document wrapping")
	}
	old, err := session.LocalApply(m.target, session.Action{Op: "comment", Quote: "old", Body: "done", Author: "Jo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "resolve", ID: old.Thread.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "comment", Quote: "open", Body: "waiting", Author: "Kim"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, runes("]"))
	if th := m.current(); th == nil || th.Status != "open" || strings.Contains(m.documentLine(0), highlightStyle) {
		t.Fatalf("resolved mark remained visible: %s", m.View())
	}
	enterField(t, m, "/old")
	if !strings.Contains(m.View(), "Match 1/1") || cell(m.rows, m.cursor).Start != 0 || m.current() != nil {
		t.Fatalf("display preference hid source or showed a resolved thread: %s", m.View())
	}
	deliver(t, m, runes("s"))
	if th := m.current(); th == nil || th.ID != old.Thread.ID || !strings.Contains(m.View(), "Status: resolved") {
		t.Fatalf("could not inspect resolved thread: %s", m.View())
	}
	deliver(t, m, runes("C"))
	if th := m.current(); th == nil || th.Status != "open" {
		t.Fatalf("clearing filters did not restore the preference: %s", m.View())
	}
}

func TestOutlineCannotJumpAcrossRevisionsOrHTML(t *testing.T) {
	m := localModel(t, "# Start\n\n# Same")
	deliver(t, m, runes("oj"))
	if err := os.WriteFile(m.target, []byte("# Start\n\n# Other\n\n# Same"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); !strings.Contains(v, "Review changed") || strings.Contains(v, "Same") {
		t.Fatalf("stale outline selection survived: %s", v)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m.view.Path = "page.HTML"
	deliver(t, m, runes("o"))
	if !strings.Contains(m.View(), "Markdown only") {
		t.Fatal(m.View())
	}
}

func TestLostSearchTargetCannotMoveToNeighbor(t *testing.T) {
	m := discussion(t, "question")
	id := m.current().ID
	if _, err := session.LocalApply(m.target, session.Action{Op: "comment", Author: "Jo", Body: "second question", Quote: "Passage"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	enterField(t, m, "/question")
	if m.current().ID != id {
		t.Fatal(m.View())
	}
	deliver(t, m, runes(":delete"))
	peerChange(t, m, "delete-thread", id, "")
	deliver(t, m, connectionMsg{true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.panel != nil || !strings.Contains(m.View(), "Review changed") {
		t.Fatalf("palette retargeted across deletion: %s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(m.View(), "disappeared") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("r"))
	if m.draft != nil || m.current() != nil {
		t.Fatal("a reply was transferred to the remaining match")
	}
	deliver(t, m, runes("n"))
	if m.current() == nil || m.current().ID == id || !strings.Contains(m.View(), "second question") {
		t.Fatal(m.View())
	}
}

func TestPalettePermissionsAndLiteralInput(t *testing.T) {
	m := actorModel(t, "reader")
	for _, input := range []string{":reply", ":delete", ":select passage", ":display author", ":editor"} {
		enterField(t, m, input)
		if !strings.Contains(m.View(), "No commands") || m.draft != nil || m.panel != nil {
			t.Fatalf("reader offered %q: %s", input, m.View())
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	}
	m = discussion(t, "visible")
	enterField(t, m, ":delete thread")
	if m.panel == nil || !strings.Contains(m.View(), "Delete thread") {
		t.Fatalf("missing destructive confirmation: %s", m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("y")})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.current() == nil {
		t.Fatal("pasted confirmation deleted the thread")
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 21, Height: 6})
	deliver(t, m, runes("/q:rv"))
	paste := "D\r\x1b]0;title\x07\u202eq界"
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(paste)})
	if m.ctx.Err() != nil || m.draft != nil || m.panel != nil || m.find.dialog == nil || m.find.dialog.text != "q:rv"+paste {
		t.Fatalf("input was interpreted as commands: %s", m.View())
	}
	for row := range strings.SplitSeq(m.View(), "\n") {
		if strings.ContainsAny(row, "\x1b\x07\u202e") || uniseg.StringWidth(row) > 21 {
			t.Fatalf("unsafe or overflowing row %q", row)
		}
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, runes("visibleक्त"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyBackspace})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "Match 1/1") {
		t.Fatal(m.View())
	}
}
