//go:build darwin || linux

package tui

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

// Private storage needs owner-only, symlink-free configuration parents.
func passHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(home, "config")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", config)
	return config
}

// A round needs an initialized review; a highlight starts one.
func reviewedModel(t *testing.T, text string) *model {
	t.Helper()
	passHome(t)
	m := localModel(t, text)
	deliver(t, m, runes("vH"))
	return m
}

func screenText(m *model) string { return plainView(m.View()) }

func requireScreen(t *testing.T, m *model, want ...string) {
	t.Helper()
	screen := screenText(m)
	for _, w := range want {
		if !strings.Contains(screen, w) {
			t.Fatalf("screen lacks %q:\n%s", w, screen)
		}
	}
}

func requireFits(t *testing.T, m *model) {
	t.Helper()
	lines := strings.Split(screenText(m), "\n")
	if len(lines) != m.height {
		t.Fatalf("screen has %d lines, want %d", len(lines), m.height)
	}
	for _, l := range lines {
		if w := uniseg.StringWidth(l); w > m.width {
			t.Fatalf("line %q is %d cells wide, terminal %d", l, w, m.width)
		}
	}
}

func roundOf(t *testing.T, path, handle string) revision.Round {
	t.Helper()
	r, err := revision.InspectRound(revision.RoundOptions{Options: revision.Options{Path: path}, Handle: handle})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func markPass(t *testing.T, path, handle string) {
	t.Helper()
	r := roundOf(t, path, handle)
	if _, err := revision.MarkReviewed(revision.RoundOptions{Options: revision.Options{Path: path}, Handle: handle}, r.Guard); err != nil {
		t.Fatal(err)
	}
}

func saveExternally(t *testing.T, m *model, text string) {
	t.Helper()
	if err := os.WriteFile(m.target, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
}

func TestLocalMarkReviewedOnlyOnConfirmation(t *testing.T) {
	// A plain file without a review compares and marks without creating one.
	passHome(t)
	m := localModel(t, "First draft.\n")
	deliver(t, m, runes("O"))
	requireScreen(t, m, "Comparison", "Baseline: missing", "Pass: durable · doct round --as Ada", "Full current document", "First draft.", "Remaining work")

	deliver(t, m, runes("M"))
	requireScreen(t, m, "Mark reviewed?", "As Ada", "Revision "+m.view.Revision, "visible discussion records", "y confirm · Esc cancel")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	requireScreen(t, m, "Cancelled · nothing recorded")
	if r := roundOf(t, m.target, "Ada"); r.Baseline.State != "missing" {
		t.Fatal("cancelling recorded a pass")
	}

	deliver(t, m, runes("My"))
	requireScreen(t, m, "Mark reviewed?")
	if roundOf(t, m.target, "Ada").Baseline.State != "missing" {
		t.Fatal("grouped keys marked an unseen pass")
	}
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Marked reviewed", "Baseline: available", "No source changes since the pass")
	if r := roundOf(t, m.target, "Ada"); r.Baseline.State != "available" || len(r.Comparison.Inline) != 0 || len(r.New)+len(r.Changed) != 0 {
		t.Fatalf("confirmed mark did not record the displayed state: %+v", r.Baseline)
	}
	if r := roundOf(t, m.target, "ada"); r.Baseline.State != "missing" {
		t.Fatal("another reviewer's pass moved")
	}
	if _, err := os.Stat(m.target + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("comparing or marking created a review")
	}

	// Opening, refreshing and quitting never mark.
	before := roundOf(t, m.target, "Ada").Baseline
	saveExternally(t, m, "Second draft.\n")
	requireScreen(t, m, "Outdated")
	deliver(t, m, runes("M"))
	requireScreen(t, m, "Outdated · u to inspect the new state before marking")
	deliver(t, m, runes("u"))
	deliver(t, m, runes("M"))
	requireScreen(t, m, "Mark reviewed?")
	if err := os.WriteFile(m.target, []byte("Third draft.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Mark refused", "u to inspect the new state")
	if after := roundOf(t, m.target, "Ada").Baseline; after != before {
		t.Fatalf("stale mark changed the pass: %+v -> %+v", before, after)
	}
	requireQuit(t, m.command("q"))
	if after := roundOf(t, m.target, "Ada").Baseline; after.Entry != before.Entry {
		t.Fatal("quit marked a pass")
	}
}

func TestLocalComparisonReopen(t *testing.T) {
	for _, change := range []string{"history removed", "another mark", "source replaced", "identical save"} {
		t.Run(change, func(t *testing.T) {
			m := reviewedModel(t, "Old plan.\n\nKeep.\n\nOld wording.\n")
			markPass(t, m.target, m.author)
			saveExternally(t, m, "New plan.\n\nKeep.\n\nNew wording.\n")
			deliver(t, m, runes("O"))
			deliver(t, m, runes("n"))
			requireScreen(t, m, "Baseline: available", "Comparison · Change 2/2")
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})

			// Change the files without delivering a watcher event. The parent
			// directory and the terminal's last snapshot remain the same.
			switch change {
			case "history removed":
				dir := roundOf(t, m.target, m.author).HistoryDirectory
				if err := os.Rename(dir, dir+".aside"); err != nil {
					t.Fatal(err)
				}
			case "another mark":
				markPass(t, m.target, m.author)
			default:
				text := m.view.Markdown
				if change == "source replaced" {
					text = "Latest plan.\n\nKeep.\n\nLatest wording.\n"
				}
				if err := os.WriteFile(m.target+".new", []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(m.target+".new", m.target); err != nil {
					t.Fatal(err)
				}
			}

			deliver(t, m, runes("O"))
			switch change {
			case "history removed":
				requireScreen(t, m, "Baseline: unavailable", "Full current document", "New plan.", "Remaining work", m.current().ID)
				if strings.Contains(screenText(m), "Old plan.") {
					t.Fatal("unavailable comparison exposed the previous baseline")
				}
			case "another mark":
				requireScreen(t, m, "Baseline: available", "No source changes since the pass")
			case "source replaced":
				requireScreen(t, m, "Comparison · Change 1/2", "Latest plan.")
			case "identical save":
				requireScreen(t, m, "Comparison · Change 1/2", "New plan.")
			}
		})
	}
}

func TestLocalComparisonReopenAtScrollPosition(t *testing.T) {
	passHome(t)
	m := localModel(t, "Old title.\n")
	markPass(t, m.target, m.author)
	saveExternally(t, m, "New title.\n\n"+strings.Repeat("Another paragraph.\n\n", 30)+"Last paragraph.\n")
	deliver(t, m, runes("O"))
	deliver(t, m, runes("FG"))
	requireScreen(t, m, "Last paragraph.", "No remaining work")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("O"))
	requireScreen(t, m, "Last paragraph.", "No remaining work")
}

func TestLocalComparisonParentReplacement(t *testing.T) {
	for _, when := range []string{"reopen", "refresh", "inspecting"} {
		t.Run(when, func(t *testing.T) {
			m := reviewedModel(t, "Private baseline\n")
			markPass(t, m.target, m.author)
			dir := filepath.Dir(m.target)
			save := filepath.Join(dir, "new.md")
			if err := os.WriteFile(save, []byte("Revised document\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(save, m.target); err != nil {
				t.Fatal(err)
			}
			deliver(t, m, connectionMsg{true})
			_, inspect := m.Update(runes("O"))
			result := inspect()
			if when != "inspecting" {
				deliver(t, m, result)
				requireScreen(t, m, "Baseline: available", "Private baseline")
				if when == "reopen" {
					deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				}
			}

			// The source, review and projected view are byte-for-byte identical.
			original := filepath.Join(t.TempDir(), "original")
			if err := os.Rename(dir, original); err != nil {
				t.Fatal(err)
			}
			if err := os.CopyFS(dir, os.DirFS(original)); err != nil {
				t.Fatal(err)
			}
			switch when {
			case "refresh":
				deliver(t, m, connectionMsg{true})
			case "inspecting":
				deliver(t, m, result)
			}
			if strings.Contains(screenText(m), "Private baseline") {
				t.Fatal("the copied directory inherited an inspected comparison")
			}
			deliver(t, m, runes("O"))
			requireScreen(t, m, "Baseline: missing", "Revised document")
		})
	}
}

func TestMarkRequiresCurrentDisplayReceipt(t *testing.T) {
	passHome(t)
	m := localModel(t, "Passage")
	deliver(t, m, runes("O"))
	deliver(t, m, runes("M"))
	old := &inputRead{frame: m.display.Load()}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m.Update(runes("M"))
	requireScreen(t, m, "Mark reviewed?")
	if _, cmd := m.Update(runes("y")); cmd != nil {
		t.Fatal("a buffered frame credited the cancelled confirmation")
	}
	flushProposal(t, m)
	deliver(t, m, inputKey{runes("y"), old, old})
	deliver(t, m, tea.WindowSizeMsg{Width: 14, Height: 1})
	m.Update(tea.WindowSizeMsg{Width: 128, Height: 24})
	if _, cmd := m.Update(runes("y")); cmd != nil {
		t.Fatal("confirmed before the reflow reached the terminal")
	}
	if roundOf(t, m.target, "Ada").Baseline.State != "missing" {
		t.Fatal("input read before the new confirmation marked a pass")
	}
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Marked reviewed")
}

func TestConsoleCompareConfirmation(t *testing.T) {
	home := passHome(t)
	m := connectedModel(t, connectedView("one", "Alpha"))
	m.console = &inputRead{}
	deliver(t, m, runes("OKS"))
	code := consoleCode(t, screenText(m))
	deliver(t, m, runes("y"))
	if passFiles(t, home, "passes") != 0 {
		t.Fatal("queued console input saved a pass without a code")
	}
	typeConsole(t, m, code)
	requireScreen(t, m, "Pass saved encrypted")
}

func TestMarkCountsOnlyInspectedRecords(t *testing.T) {
	passHome(t)
	m := discussion(t, "Question")
	reply := func(text string) {
		t.Helper()
		if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: m.current().ID, Author: "Sam", Body: text}); err != nil {
			t.Fatal(err)
		}
	}
	// The first reply reaches disk before the watcher sees it.
	reply("First reply")
	deliver(t, m, runes("M"))
	requireScreen(t, m, "3 visible discussion records")
	reply("Later reply")
	deliver(t, m, connectionMsg{true})
	requireScreen(t, m, "Outdated")
	if strings.Contains(screenText(m), "4 visible discussion records") {
		t.Fatal("the current count replaced the guarded count")
	}
	deliver(t, m, runes("y"))
	if roundOf(t, m.target, "Ada").Baseline.State != "missing" {
		t.Fatal("a stale confirmation marked the new state")
	}
}

func TestComparisonOutdatedWhenClipped(t *testing.T) {
	m := connectedModel(t, connectedView("listener", "Earlier"))
	deliver(t, m, runes("OK"))
	deliver(t, m, snapshotMsg{view: connectedView("listener", "Later")})
	for _, rows := range []int{8, 4, 1} {
		deliver(t, m, tea.WindowSizeMsg{Width: 24, Height: rows})
		requireFits(t, m)
		if !strings.Contains(screenText(m), "Outdated") {
			t.Errorf("%d rows: no outdated warning", rows)
		}
	}
}

func TestComparisonCannotSubmitHiddenDraft(t *testing.T) {
	passHome(t)
	m := discussion(t, "Question")
	deliver(t, m, runes("rUnsent"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
	deliver(t, m, runes("w"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.draft == nil || m.draft.Body != "Unsent" || len(m.current().Messages) != 1 || m.panel != nil || !m.compare.shown {
		t.Fatalf("work hid or submitted the reply: %s", screenText(m))
	}
	before := screenText(m)
	deliver(t, m, runes("qO")) // The trailing key belongs to the old view.
	requireScreen(t, m, draftQuitWarning, "to discard")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if screen := screenText(m); screen != before {
		t.Fatalf("cancel changed the comparison:\n%s\nwant:\n%s", screen, before)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
	requireScreen(t, m, "Reply: Unsent")
}

func TestLocalComparisonShowsReplacementAndDeletionInline(t *testing.T) {
	m := reviewedModel(t, "Café 世界 says hi.\r\n\r\nMiddle stays.\r\n\r\nLast paragraph goes.\r\n")
	markPass(t, m.target, "Ada")
	saveExternally(t, m, "Café 世界 says hello.\r\n\r\nMiddle stays.\r\n")
	cursor, threads := m.cursor, m.threads

	deliver(t, m, runes("O"))
	requireScreen(t, m, "Baseline: available", "Change 1/2", "› Change 1/2 · changed", "› Change 2/2 · removed · not in current source",
		"- Last paragraph goes.", "Sections before:", "Sections after:")
	if m.cursor != cursor || m.threads != threads || m.mark != nil {
		t.Fatal("opening the comparison moved the document view")
	}
	deliver(t, m, runes("n"))
	// The baseline and pass stay pinned while changes scroll beneath them.
	requireScreen(t, m, "Comparison · Change 2/2", "Baseline: available", "Pass: durable · doct round --as Ada")
	deliver(t, m, runes("t"))
	requireScreen(t, m, "Baseline: available")
	requireScreen(t, m, "Change 2/2", `Last paragraph goes.\r\n"`)
	deliver(t, m, runes("p"))
	requireScreen(t, m, `says hi.\r\n"`, `says hello.\r\n"`, `"\r\nLast paragraph goes.\r\n"`)
	deliver(t, m, runes("tn"))

	// Removed text never reaches the document rows or a selection.
	for _, row := range m.rows {
		if strings.Contains(layoutText(row), "Last") {
			t.Fatal("removed text entered the current view")
		}
		for _, c := range row.Cells {
			if c.End > len(m.view.Markdown) {
				t.Fatal("a cell maps outside the current source")
			}
		}
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.compare.shown || !strings.Contains(m.notice, "Change 2/2 · removed") {
		t.Fatalf("Enter did not go to the change: %q", m.notice)
	}
	deliver(t, m, runes("vhhhhcNear the removal"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	th := m.current()
	if th == nil || th.Anchor.Quote == "" || strings.Contains(th.Anchor.Quote, "Last") ||
		m.view.Markdown[th.Anchor.Start:th.Anchor.Start+len(th.Anchor.Quote)] != th.Anchor.Quote {
		t.Fatalf("selection near the removal did not target current bytes: %+v", th)
	}
	// Reopening inspects the new discussion, not the old change position.
	deliver(t, m, runes("O"))
	requireScreen(t, m, "Comparison · Change 1/2", "Discussion since the pass", `new thread "`+th.ID+`"`)
}

func TestComparisonOverDraftAtNarrowWidths(t *testing.T) {
	passHome(t)
	m := localModel(t, "Alpha one.\n\nKeep.\n\nOmega two.\n")
	deliver(t, m, runes("v$cQuestion"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	markPass(t, m.target, "Ada")
	saveExternally(t, m, "Alpha 1.\n\nKeep.\n\nOmega 2.\n")
	deliver(t, m, runes("rUnsent"))
	threads, active := m.threads, m.active

	deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
	deliver(t, m, runes("n"))
	requireScreen(t, m, "Change 2/2")
	for _, size := range [][2]int{{20, 10}, {6, 5}, {1, 4}} {
		deliver(t, m, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		requireFits(t, m)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 20, Height: 12})
	deliver(t, m, runes("t"))
	requireFits(t, m)
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	requireScreen(t, m, "Change 2/2")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.draft == nil || m.draft.Body != "Unsent" || m.threads != threads || m.active != active {
		t.Fatal("comparison lost the draft or focus")
	}
	deliver(t, m, runes("n!"))
	if m.draft.Body != "Unsentn!" || m.compare.shown {
		t.Fatalf("typing navigated the comparison instead of the draft: %q", m.draft.Body)
	}
	// F6 reopens over the draft at the same change.
	deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
	requireScreen(t, m, "Change 2/2")
}

func sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func connectedView(instance, markdown string) session.View {
	return session.View{Path: "plan.md", Instance: instance, DocumentID: "doc", Revision: sha(markdown), Markdown: markdown}
}

func connectedModel(t *testing.T, v session.View) *model {
	t.Helper()
	m := newModel(t.Context(), "http://127.0.0.1:7331", "Jo")
	m.streaming = true
	deliver(t, m, snapshotMsg{view: v})
	return m
}

func passFiles(t *testing.T, home, kind string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, "doct", kind))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestConnectedComparisonThreadIDBudget(t *testing.T) {
	m := connectedModel(t, connectedView("one", "Original"))
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 24})
	deliver(t, m, runes("OK"))
	v := connectedView("one", "Revised")
	var th session.Thread
	th.ID, th.Status = strings.Repeat("x", 16<<10), "resolved"
	for i := range 1024 {
		th.Messages = append(th.Messages, review.Message{ID: strconv.Itoa(i)})
	}
	v.Threads = []session.Thread{th}
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("u"))
	requireScreen(t, m, "Cannot inspect", "thread IDs", "doct summary")
	deliver(t, m, runes("K"))
	if m.live.pass.markdown != "Original" || len(m.compare.added)+len(m.compare.changed) != 0 {
		t.Fatal("over-budget discussion replaced the pass or returned partial results")
	}
	deliver(t, m, runes("X"))
	requireScreen(t, m, "Baseline: missing", "Revised")
}

func TestConnectedLivePassKeepSaveRestore(t *testing.T) {
	home := passHome(t)
	m := connectedModel(t, connectedView("one", "Alpha one.\n"))
	deliver(t, m, runes(":"))
	if strings.Contains(screenText(m), "Mark reviewed") {
		t.Fatal("connected session offered Mark reviewed")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("M"))
	if m.compare != nil || !strings.Contains(m.notice, "local only") {
		t.Fatal("connected session offered marking")
	}

	deliver(t, m, runes("O"))
	requireScreen(t, m, "Baseline: missing", "Pass: none · K keeps one for this session only", "Alpha one.")
	deliver(t, m, runes("S"))
	requireScreen(t, m, "Keep a pass first with K")
	deliver(t, m, runes("K"))
	requireScreen(t, m, "Baseline: available", "Pass: kept for this session only", "No source changes")

	deliver(t, m, snapshotMsg{view: connectedView("one", "Alpha 1.\n")})
	requireScreen(t, m, "Outdated", "No source changes")
	deliver(t, m, runes("u"))
	requireScreen(t, m, "Change 1/1 · changed")

	deliver(t, m, runes("S"))
	code := m.compare.saving.code
	requireScreen(t, m, "Save comparison pass?", "Pass code: "+code)
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Pass saved encrypted")
	if strings.Contains(screenText(m), code) || passFiles(t, home, "passes") != 1 || passFiles(t, home, "recovery") != 0 {
		t.Fatal("save echoed its code or wrote outside its own namespace")
	}
	deliver(t, m, runes("u"))
	requireScreen(t, m, "Pass: saved encrypted locally", "origin http://127.0.0.1:7331")
	if strings.Contains(screenText(m), "session only") {
		t.Fatal("saved pass presented as memory only")
	}
	deliver(t, m, runes("K"))
	requireScreen(t, m, "Pass: kept for this session only", "Earlier pass: saved encrypted locally")

	// A listener restart discards the pass and substitutes nothing.
	deliver(t, m, snapshotMsg{view: connectedView("two", "Alpha 1.\n")})
	requireScreen(t, m, "Baseline: missing")
	deliver(t, m, runes("R"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("A", 43)), Paste: true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	requireScreen(t, m, "Baseline: unavailable", "Cannot restore")

	deliver(t, m, runes("R"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(code), Paste: true})
	if strings.Contains(screenText(m), code) {
		t.Fatal("echoed the pass code")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	requireScreen(t, m, "Restore comparison pass?", "origin http://127.0.0.1:7331", "another listener", "not verified")
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Baseline: available", "Pass: restored", "Current images not verified", "Change 1/1")
	if strings.Contains(screenText(m), "session only") {
		t.Fatal("restored pass presented as memory only")
	}

	// A different reviewer, even by case, never sees the restored pass.
	m.author = "jo"
	deliver(t, m, runes("u"))
	requireScreen(t, m, "Baseline: missing")
	m.author = "Jo"
	deliver(t, m, runes("R"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(code), Paste: true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("y"))
	deliver(t, m, runes("X"))
	requireScreen(t, m, "Pass discarded", "Baseline: missing")
	if passFiles(t, home, "passes") != 0 {
		t.Fatal("discard left the saved pass")
	}
}

func TestLivePassRequiresDisplayedConfirmation(t *testing.T) {
	home := passHome(t)
	m := connectedModel(t, connectedView("one", "Alpha"))
	deliver(t, m, runes("OK"))
	read := &inputRead{frame: m.display.Load()}
	deliver(t, m, inputKey{runes("Sy"), read, read})
	if passFiles(t, home, "passes") != 0 || m.compare.saving == nil {
		t.Fatal("saved without showing the recovery code")
	}
	code := m.compare.saving.code
	requireScreen(t, m, "Pass code: "+code)
	deliver(t, m, inputKey{runes("y"), read, read})
	if passFiles(t, home, "passes") != 0 {
		t.Fatal("credited a key read before the save confirmation was displayed")
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 30, Height: 6})
	deliver(t, m, runes("G"))
	deliver(t, m, runes("y"))
	if passFiles(t, home, "passes") != 0 {
		t.Fatal("confirmed a clipped code and warning")
	}
	for range 12 {
		if strings.Contains(screenText(m), "y confirm") {
			break
		}
		deliver(t, m, tea.KeyMsg{Type: tea.KeySpace})
	}
	requireScreen(t, m, "y confirm")
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Pass saved encrypted")

	other := connectedModel(t, connectedView("one", "Beta"))
	deliver(t, other, runes("OR"))
	deliver(t, other, runes(code))
	read = &inputRead{frame: other.display.Load()}
	deliver(t, other, inputKey{tea.KeyMsg{Type: tea.KeyEnter}, read, read})
	deliver(t, other, inputKey{runes("y"), read, read})
	if other.live.pass != nil {
		t.Fatal("restored before the origin and time were displayed")
	}
	deliver(t, other, runes("y"))
	requireScreen(t, other, "Pass: restored")
}

func TestLivePassDiscardConflict(t *testing.T) {
	passHome(t)
	m := connectedModel(t, connectedView("one", "Alpha"))
	deliver(t, m, runes("OKS"))
	code := m.compare.saving.code
	deliver(t, m, runes("y"))
	other := connectedModel(t, connectedView("one", "Beta"))
	deliver(t, other, runes("OR"))
	deliver(t, other, runes(code))
	deliver(t, other, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, other, runes("y"))
	deliver(t, other, runes("KS"))
	requireScreen(t, other, "Pass saved encrypted")
	deliver(t, m, runes("X"))
	requireScreen(t, m, "not discarded", "changed")
	deliver(t, m, runes("u"))
	requireScreen(t, m, "saved copy changed or removed")
	deliver(t, m, runes("R"))
	deliver(t, m, runes(code))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("y"))
	if m.live.pass == nil || !m.live.pass.restored || m.live.pass.markdown != "Beta" {
		t.Fatal("discard did not preserve the other terminal's newer save")
	}
}

func TestProtectedReviewKeepsPassInMemoryOnly(t *testing.T) {
	home := passHome(t)
	m := actorModel(t, "commenter")
	deliver(t, m, runes("OK"))
	requireScreen(t, m, "Pass: kept for this session only")
	deliver(t, m, runes("SR"))
	if m.compare.confirm != "" || m.compare.entry != nil || passFiles(t, home, "passes") != 0 {
		t.Fatal("offered storage for a protected review")
	}
	deliver(t, m, runes("?"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
}

func TestComparisonLabelsLimitedSectionSide(t *testing.T) {
	long := "# Old\n" + strings.Repeat("\n", 4097)
	m := connectedModel(t, connectedView("one", long))
	deliver(t, m, runes("OK"))
	deliver(t, m, snapshotMsg{view: connectedView("one", "# New\n")})
	deliver(t, m, runes("ug"))
	requireScreen(t, m, "Sections before: not listed (outline limit)", "Sections after: # New")
	deliver(t, m, runes("K"))
	deliver(t, m, snapshotMsg{view: connectedView("one", long)})
	deliver(t, m, runes("ug"))
	requireScreen(t, m, "Sections before: # New", "Sections after: not listed (outline limit)")
}

func TestComparisonResolvedProposalOutcomes(t *testing.T) {
	passHome(t)
	m := discussion(t, "Question")
	enterField(t, m, "+Replacement")
	markPass(t, m.target, m.author)
	v := m.view
	v.Instance = "one"
	other := connectedModel(t, v)
	deliver(t, other, runes("OK"))

	enterField(t, m, "+Alternative")
	deliver(t, m, runes("pn"))
	deliver(t, m, runes("r"))
	deliver(t, m, runes("y"))
	deliver(t, m, runes("p"))
	deliver(t, m, runes("a"))
	deliver(t, m, runes("y"))
	deliver(t, m, runes("x"))
	th := m.current()
	if th.Status != "resolved" || m.view.Markdown != "Replacement" {
		t.Fatalf("did not decide and resolve: %s", screenText(m))
	}
	v = m.view
	v.Instance = "one"
	deliver(t, other, snapshotMsg{view: v})
	deliver(t, other, runes("u"))
	deliver(t, m, runes("O"))
	for _, client := range []*model{m, other} {
		deliver(t, client, tea.WindowSizeMsg{Width: 220, Height: 36})
		deliver(t, client, runes("G"))
		requireScreen(t, client, "No remaining work",
			`changed suggestion "`+th.Suggestions[0].ID+`" · applied at `+m.view.Revision,
			`new suggestion "`+th.Suggestions[1].ID+`" · rejected`)
	}
}

func TestReverseEvidenceStates(t *testing.T) {
	m := discussion(t, "Question")
	enterField(t, m, "+Correction")
	id := m.current().Messages[0].ID
	report := func() string {
		t.Helper()
		th := m.current()
		r, err := session.LocalApply(m.target, session.Action{
			Op: "address", ID: th.ID, MessageID: id, SuggestionID: th.Suggestions[0].ID, Author: "Sam",
			Revision: m.view.Revision, Guard: threadGuard(th), Body: "See proposal",
		})
		if err != nil {
			t.Fatal(err)
		}
		deliver(t, m, connectionMsg{true})
		return `"` + r.Thread.Messages[len(r.Thread.Messages)-1].ID + `"`
	}
	old := report()
	peerChange(t, m, "edit", id, "Corrected question")
	deliver(t, m, connectionMsg{true})
	fresh := report()
	check := func(first, second string) {
		t.Helper()
		for _, keys := range []string{"m", ">", ">p", "p", "S"} {
			deliver(t, m, runes(keys))
			requireScreen(t, m, old+" · "+first, fresh+" · "+second)
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		}
	}
	check("stale", "current")
	peerChange(t, m, "delete", id, "")
	deliver(t, m, connectionMsg{true})
	check("unavailable", "unavailable")
}

func TestEvidenceOutcomesAndReturn(t *testing.T) {
	rev := sha("Passage\n")
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var th session.Thread
	th.ID, th.Status, th.Author, th.CreatedAt = "t", "open", "Ada", created
	th.Anchor.Quote, th.OriginalQuote, th.Location.State = "Passage", "Passage", "detached"
	th.Messages = []review.Message{
		{ID: "m1", Author: "Ada", CreatedAt: created, Body: "Fix this"},
		{ID: "m2", Author: "bot", Agent: true, CreatedAt: created, Body: "Done", Address: &review.Address{MessageID: "m1", Revision: rev, SuggestionID: "s1"}},
	}
	th.Suggestions = []review.Suggestion{
		{ID: "s1", Status: "pending", Author: "bot"},
		{ID: "s2", Status: "accepted", AppliedRevision: rev, Author: "bot"},
		{ID: "s3", Status: "accepted", Author: "bot"},
		{ID: "s4", Status: "rejected", Author: "bot"},
	}
	th.AddressState = map[string]string{"m2": review.AddressCurrent}
	th.AddressedBy = map[string][]string{"m1": {"m2"}, "s1": {"m2"}}
	v := connectedView("one", "Passage\n")
	v.Threads = []session.Thread{th}
	m := connectedModel(t, v)
	deliver(t, m, tea.WindowSizeMsg{Width: 60, Height: 40})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	requireScreen(t, m, `Proposal "s2" · applied at`, `Proposal "s3" · accepted · result unknown`, "reported addressed · not verified")
	if strings.Contains(screenText(m), `Proposal "s1"`) {
		t.Fatal("the card lists pending proposals; they belong behind p")
	}

	deliver(t, m, runes(">"))
	requireScreen(t, m, "Evidence 1/6", "original comment")
	for _, want := range [][]string{
		{"reported addressed · not verified"},
		{"pending", `Reported addressed by "m2" · current`},
		{"applied at sha256:"},
		{"accepted · result unknown"},
		{"rejected"},
	} {
		deliver(t, m, runes("n"))
		requireScreen(t, m, want...)
	}
	deliver(t, m, runes("n"))  // back to the original comment
	deliver(t, m, runes("nn")) // the pending proposal
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	requireScreen(t, m, `Proposal "s1"`, "pending · stale", `Reported addressed by "m2" · current · not verified`)
	deliver(t, m, runes("<"))
	if m.panel != nil || !m.threads || m.current().ID != "t" || m.current().Status != "open" || m.task != "" {
		t.Fatal("did not return to the same open card without acting")
	}
	deliver(t, m, runes("O"))
	requireScreen(t, m, "Remaining work", `Thread "t"`, "pending_decision")
	deliver(t, m, runes("w"))
	if m.panel == nil || m.panel.activity != "Work" {
		t.Fatal("w did not list remaining work")
	}
}

func TestComparisonEndsWithReviewerOrReviewScope(t *testing.T) {
	m := presentView(t, connectedView("", "Alpha one.\n"))
	deliver(t, m, runes("OK"))
	requireScreen(t, m, "Baseline: available", "Images not compared")
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	// Changing the reviewer and back still ends the pass and its panel.
	m.changeReviewer("Kai")
	m.changeReviewer("Jo")
	if m.compare != nil || m.live != (liveState{}) {
		t.Fatal("kept a comparison across a reviewer change")
	}
	deliver(t, m, runes("O"))
	requireScreen(t, m, "Baseline: missing")

	// A document change discards the shown pass and its rendered sides at once.
	m = connectedModel(t, connectedView("one", "Alpha one.\n"))
	deliver(t, m, runes("OK"))
	v := m.view
	v.DocumentID, v.Markdown, v.Revision = "other", "Beta.\n", sha("Beta.\n")
	deliver(t, m, snapshotMsg{view: v})
	if c := m.compare; c == nil || !c.shown || c.before != "" || m.live.pass != nil {
		t.Fatal("kept the previous document's pass")
	}
	requireScreen(t, m, "Baseline: missing", "Beta.")
}

func TestLivePassSaveFailureKeepsMemoryOnly(t *testing.T) {
	config := passHome(t)
	locked := filepath.Join(config, "doct")
	if err := os.MkdirAll(locked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0700) })
	m := connectedModel(t, connectedView("one", "Alpha one.\n"))
	deliver(t, m, runes("OKS"))
	deliver(t, m, runes("y"))
	requireScreen(t, m, "Not saved · pass kept only in memory", "Baseline: available")
	if m.live.store != nil || passFiles(t, config, "passes") != 0 {
		t.Fatal("claimed or wrote a save")
	}
}
