package tui

import (
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func TestReviewFrameKeepsFocusAndConnection(t *testing.T) {
	m := localModel(t, "Lead sentence.")
	enterField(t, m, "vcQuestion about this")
	deliver(t, m, runes("g"))
	m.view.Path = strings.Repeat("設計/", 100) + "notes.md"
	tab := tea.KeyMsg{Type: tea.KeyTab}
	cycle := tea.KeyMsg{Type: tea.KeyCtrlL}
	check := func(mode, focus, switchTo string, doc, discussion bool) {
		t.Helper()
		screen := plainView(m.View())
		for _, cue := range []string{"notes.md", "local · rendered", mode + " · " + focus + " focus", "Tab " + switchTo, "Ctrl+L view"} {
			if !strings.Contains(screen, cue) {
				t.Fatalf("missing %q at %d columns:\n%s", cue, m.width, screen)
			}
		}
		if strings.Contains(screen, "Lead sentence.") != doc || strings.Contains(screen, "Question about this") != discussion {
			t.Fatalf("wrong pane visibility at %d columns:\n%s", m.width, screen)
		}
		if m.pageWidth < 68 || m.leftPad() < 2 || m.pageWidth+m.leftPad() >= m.docWidth {
			t.Fatalf("document squeezed: %d cells in %+v", m.pageWidth, m.geometry)
		}
		rows := strings.Split(screen, "\n")
		if len(rows) != m.height {
			t.Fatalf("frame has %d rows, want %d", len(rows), m.height)
		}
		for i, row := range rows {
			cells := uniseg.StringWidth(row)
			if cells > m.width || (i < 2 || i >= m.height-2) && cells != m.width {
				t.Fatalf("row %d at %d columns has width %d: %q", i, m.width, cells, row)
			}
		}
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 44})
	check("Review", "Document", "threads", true, true)
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	check("Review", "Document", "threads", true, false)
	deliver(t, m, tab)
	check("Review", "Threads", "document", false, true)
	deliver(t, m, cycle)
	check("Focus", "Threads", "document", false, true)
	deliver(t, m, cycle)
	check("Reader", "Document", "threads", true, false)
	deliver(t, m, cycle)
	deliver(t, m, tab)
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 44})
	check("Review", "Threads", "document", true, true)
}

func TestProtectedIdentitySurvivesBannerResize(t *testing.T) {
	m := actorModel(t, "commenter")
	const state = "connected · rendered"
	for _, name := range []string{"Jo", strings.Repeat("設計", 5)} {
		m.view.Actor.Name = name
		identity := "as " + name + " (commenter)"
		minWidth := uniseg.StringWidth(state + " " + identity)
		for width := minWidth - 1; width <= minWidth+12; width++ {
			deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 24})
			banner, _, _ := strings.Cut(plainView(m.View()), "\n")
			want := " " + identity
			if width < minWidth {
				want = "… (commenter)"
			}
			if !strings.Contains(banner, state) || !strings.Contains(banner, want) || uniseg.StringWidth(banner) != width {
				t.Errorf("at %d columns, want connection and %q in banner: %q", width, want, banner)
			}
		}
	}
}

func TestRoleAndActionsTakePriorityOverLongNames(t *testing.T) {
	m := actorModel(t, "reader")
	m.view.Path = strings.Repeat("設計/", 80) + "plan.md"
	m.view.Actor.Name = strings.Repeat("Alex", 40)
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	screen := plainView(m.View())
	for _, cue := range []string{"connected · rendered", "plan.md", "as Alex", "… (reader)", "Read-only", "Tab threads"} {
		if !strings.Contains(screen, cue) {
			t.Fatalf("missing %q in read-only view:\n%s", cue, screen)
		}
	}
	if strings.Contains(screen, "v select") || strings.Contains(screen, "r reply") {
		t.Fatalf("advertised write actions to a reader:\n%s", screen)
	}
}

func TestCompactReviewNoticeKeepsReviewControls(t *testing.T) {
	for _, tc := range []struct {
		name, role, action string
		discussion         bool
	}{
		{name: "document", action: "v select"},
		{name: "discussion", role: "commenter", action: "r reply", discussion: true},
		{name: "reader", role: "reader", action: "Read-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m *model
			if tc.role == "" {
				m = localModel(t, "Lead sentence.")
			} else {
				m = actorModel(t, tc.role)
			}
			deliver(t, m, tea.WindowSizeMsg{Width: 52, Height: 16})
			if tc.discussion {
				deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
			}
			const notice = "Review refreshed"
			m.notice = notice
			rows := strings.Split(plainView(m.View()), "\n")
			status, hint := rows[len(rows)-2], rows[len(rows)-1]
			if strings.TrimSpace(status) != notice {
				t.Fatalf("want status on its own row, got %q", status)
			}
			for _, cue := range []string{"q quit", "PgUp/PgDn page", "Tab pane", tc.action, "? help"} {
				if !strings.Contains(hint, cue) {
					t.Errorf("missing %q from shortcut row %q", cue, hint)
				}
			}
			if tc.role == "reader" && (strings.Contains(hint, "r reply") || strings.Contains(hint, "v select")) {
				t.Errorf("advertised write actions to a reader: %q", hint)
			}
		})
	}
}

func TestCompactReviewKeepsPagingAndQuitForTwoDigitThread(t *testing.T) {
	const source = "abcdefghij"
	m := localModel(t, source)
	for _, ch := range source {
		if _, err := session.LocalApply(m.target, session.Action{Op: "comment", Quote: string(ch), Author: "Ada", Body: "Question"}); err != nil {
			t.Fatal(err)
		}
	}
	deliver(t, m, connectionMsg{true})
	m.selectThread(9, messageFocus{})
	m.notice = ""
	requireScreen(t, m, "[10] Threads 10/10")

	tab := tea.KeyMsg{Type: tea.KeyTab}
	for _, size := range []tea.WindowSizeMsg{
		{Width: 52, Height: 16},
		{Width: 64, Height: 20},
		{Width: 80, Height: 24},
	} {
		deliver(t, m, size)
		check := func(focus, switchTo string) {
			t.Helper()
			rows := strings.Split(screenText(m), "\n")
			status, hint := rows[len(rows)-2], rows[len(rows)-1]
			if !strings.HasPrefix(status, "Focus: "+focus+" · [10]") || !strings.Contains(status, "PgUp/PgDn page") {
				t.Errorf("%d columns, %s: missing focus or paging in %q", size.Width, focus, status)
			}
			for _, cue := range []string{"Tab " + switchTo, "r reply", "? help", ": commands", "q quit"} {
				if !strings.Contains(hint, cue) {
					t.Errorf("%d columns, %s: missing %q in %q", size.Width, focus, cue, hint)
				}
			}
			if size.Width == 80 && !strings.Contains(hint, "Ctrl+L view") {
				t.Errorf("%d columns, %s: missing view shortcut in %q", size.Width, focus, hint)
			}
		}
		toThreads, toDocument := "threads", "document"
		if size.Width == 52 {
			toThreads, toDocument = "pane", "pane"
		}
		check("Document", toThreads)
		deliver(t, m, tab)
		check("Threads", toDocument)
		deliver(t, m, tab)
	}
}

func TestSelectionControlsFitBeforeOptionalKeys(t *testing.T) {
	m := actorModel(t, "commenter")
	deliver(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	deliver(t, m, runes("v"))
	if view := plainView(m.View()); !strings.Contains(view, "Selection") || !strings.Contains(view, "c comment") || strings.Contains(view, "r reply") {
		t.Fatal(view)
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 18, Height: 7})
	if view := plainView(m.View()); !strings.Contains(view, "Selection") || !strings.Contains(view, "Esc cancel") {
		t.Fatalf("no way out of the narrow selection:\n%s", view)
	}
}

func TestReadingColumnAndDensity(t *testing.T) {
	m := localModel(t, strings.Repeat("word ", 50)+"end\n\nNext paragraph")
	resize := func(w, h int) { deliver(t, m, tea.WindowSizeMsg{Width: w, Height: h}) }
	resize(180, 32)
	if !m.split || m.modeName() != "Review" || m.compact() {
		t.Fatalf("roomy review: %+v", m.geometry)
	}
	for _, width := range []int{0, 31} {
		m.reader.Width = width
		resize(180, 32)
		limit := width
		if width == 0 {
			limit = 80
		}
		used := 0
		for _, c := range m.rows[0].Cells {
			used += c.Width
		}
		if used > limit || used < limit-10 || m.leftPad() < 2 || m.leftPad()+used >= m.docWidth {
			t.Fatalf("width setting %d: used %d, pad %d, pane %d", width, used, m.leftPad(), m.docWidth)
		}
	}
	resize(44, 12)
	compactRows := len(m.rows)
	if !m.single || !m.compact() || m.docHeight != m.height-4 || m.docHeight != m.threadHeight {
		t.Fatalf("narrow review: %+v", m.geometry)
	}
	m.command("density:comfortable")
	if m.compact() || len(m.rows) <= compactRows {
		t.Fatal("comfortable did not restore paragraph spacing in a small window")
	}
	m.command("density:compact")
	resize(180, 32)
	if !m.compact() || len(m.rows) != compactRows {
		t.Fatal("explicit compact density changed at the same configured reading width")
	}
	m.command("density:automatic")
	if m.compact() || len(m.rows) <= compactRows {
		t.Fatal("automatic did not use the roomier layout")
	}
	resize(180, 9)
	if !m.compact() || len(m.rows) != compactRows {
		t.Fatal("height-only resize did not reflow the document")
	}
}

func TestReverseSelectionAcrossReadingViews(t *testing.T) {
	const source = "Café one database per worker; one database per worker."
	const phrase = "one database per worker"
	m := localModel(t, source)
	key := func(k tea.KeyType) { deliver(t, m, tea.KeyMsg{Type: k}) }
	resize := func(w int) { deliver(t, m, tea.WindowSizeMsg{Width: w, Height: 12}) }
	resize(24)
	deliver(t, m, runes("Ghv"+strings.Repeat("h", len(phrase)-1)))
	if m.mark == nil || m.mark.row == m.cursor.row {
		t.Fatal("expected a selection across a soft wrap")
	}
	check := func(view string, threads bool) {
		t.Helper()
		if m.modeName() != view || m.threads != threads || m.mark == nil || cell(m.rows, *m.mark).End != len(source)-1 || cell(m.rows, m.cursor).Start != 31 {
			t.Fatalf("expected %s, reverse selection of second phrase:\n%s", view, m.View())
		}
	}
	key(tea.KeyTab)
	check("Review", true)
	key(tea.KeyCtrlL)
	resize(146)
	check("Focus", true)
	if !m.single {
		t.Fatal("Focus split on widening")
	}
	key(tea.KeyTab)
	check("Reader", false)
	m.command("density:compact")
	m.command("theme:dark")
	resize(23)
	m.command("density:comfortable")
	check("Reader", false)
	key(tea.KeyCtrlL)
	resize(130)
	check("Review", false)
	if !m.split {
		t.Fatal("Review did not regain both panes")
	}
	deliver(t, m, runes("lhcWhy?"))
	key(tea.KeyEnter)
	if th := m.current(); th == nil || th.Anchor.Start != 31 || th.Anchor.Quote != phrase {
		t.Fatalf("saved the wrong occurrence: %+v", th)
	}
	resize(21)
	deliver(t, m, runes("g]"))
	if !m.threads || cell(m.rows, m.cursor).Start != 31 {
		t.Fatal("cycling did not follow the selected occurrence after reflow")
	}
}

func TestReflowKeepsTableAndRawEndpoints(t *testing.T) {
	for _, tc := range []struct {
		name, source, quote string
		raw                 bool
	}{
		{"table", "| Name | Description |\r\n| --- | --- |\r\n| A | longer |\r\n", "A | longer", false},
		{"raw", "# Before\r\n\t界e\u0301 *one*\r\nnext", "\t界e\u0301 *one*\r\nnext", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := localModel(t, tc.source)
			if tc.raw {
				deliver(t, m, runes("t"))
			}
			start := strings.Index(tc.source, tc.quote)
			if !m.selectBytes(start, start+len(tc.quote)) || m.raw != tc.raw {
				t.Fatal("could not select original endpoints in this view")
			}
			for _, w := range []int{14, 135, 20} {
				deliver(t, m, tea.WindowSizeMsg{Width: w, Height: 10})
				deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlL})
			}
			m.command("density:comfortable")
			deliver(t, m, runes("H"))
			if th := m.current(); th == nil || th.Anchor.Quote != tc.quote || th.Anchor.Start != start || m.raw != tc.raw {
				t.Fatalf("lost exact source through reflow: %+v", th)
			}
		})
	}
}

func TestLayoutDoesNotVisitOrRetargetDraft(t *testing.T) {
	m := localModel(t, "First\n\nLast")
	enterField(t, m, "vcOpening")
	id := m.current().ID
	key := func(k tea.KeyType) { deliver(t, m, tea.KeyMsg{Type: k}) }
	for _, cmd := range []string{"view:focus", "theme:light", "density:compact", "view:reader", "view:review"} {
		m.command(cmd)
	}
	deliver(t, m, runes("v"))
	key(tea.KeyTab)
	key(tea.KeyTab)
	key(tea.KeyEsc)
	if !m.unread(m.current()) {
		t.Fatal("layout or looking around during a selection marked the discussion read")
	}
	deliver(t, m, runes("rPart one"))
	height := m.docHeight
	key(tea.KeyCtrlJ)
	deliver(t, m, runes("Part two"))
	if m.docHeight >= height || m.docHeight != m.threadHeight || m.docHeight+m.composerExtra() != height {
		t.Fatalf("editor overlaps the panes: %+v", m.geometry)
	}
	for _, view := range []string{"Focus", "Reader", "Review"} {
		key(tea.KeyCtrlL)
		if m.modeName() != view {
			t.Fatalf("expected %s during composition, got %s", view, m.modeName())
		}
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 36, Height: 13})
	key(tea.KeyTab)
	key(tea.KeyTab)
	if !m.unread(m.current()) {
		t.Fatal("view controls during composition marked the thread read")
	}
	if _, err := session.LocalApply(m.target, session.Action{Op: "reply", ID: id, Author: "Sam", Body: "New reply"}); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	if m.threads || !m.single || m.draft == nil || m.draft.ID != id || m.draft.Body != "Part one\nPart two" || m.draft.stale {
		t.Fatalf("refresh changed focus or draft:\n%s", m.View())
	}
	key(tea.KeyTab)
	if !m.threads || !m.unread(m.current()) || strings.Count(m.View(), "New reply") != 1 {
		t.Fatalf("did not reveal exactly one unread reply:\n%s", m.View())
	}
	key(tea.KeyEsc)
	if m.docHeight != m.height-4 || m.threadHeight != m.docHeight {
		t.Fatal("cancel did not release editor rows")
	}
	key(tea.KeyEsc)
	key(tea.KeyTab)
	if !m.threads || m.unread(m.current()) {
		t.Fatal("a deliberate discussion visit in normal mode should still acknowledge the thread")
	}
}

func TestMessageAndPassageFollowAcrossCollapsedReview(t *testing.T) {
	m := localModel(t, strings.Repeat("Intro\n\n", 25)+"Passage")
	deliver(t, m, runes("G"))
	enterField(t, m, "vc"+strings.Repeat("Earlier message. ", 80))
	enterField(t, m, "rUnique reply")
	enterField(t, m, "r"+strings.Repeat("Later message. ", 90))
	id := m.current().Messages[1].ID
	m.command("view:reader")
	enterField(t, m, "/Unique")
	if m.modeName() != "Focus" {
		t.Fatal("jump left a matching discussion hidden in Reader")
	}
	m.command("view:review")
	for _, w := range []int{124, 32, 160, 37} {
		deliver(t, m, tea.WindowSizeMsg{Width: w, Height: 10})
		if !m.threads || m.find.message.id != id || !strings.Contains(m.View(), "Unique reply") {
			t.Fatalf("width %d lost later reply:\n%s", w, m.View())
		}
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	deliver(t, m, tea.WindowSizeMsg{Width: 124, Height: 16})
	if !m.split || m.threads || m.find.message.id != id || m.cursor.row < m.top || m.cursor.row >= m.top+m.docHeight || cell(m.rows, m.cursor).Text != "e" {
		t.Fatalf("failed to restore the passage and discussion:\n%s", m.View())
	}
	m.command("view:focus")
	enterField(t, m, "C/Passage")
	if m.modeName() != "Reader" || cell(m.rows, m.cursor).Text != "P" {
		t.Fatalf("source match remained hidden:\n%s", m.View())
	}
}
