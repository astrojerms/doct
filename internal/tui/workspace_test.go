package tui

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

func TestWorkspaceNavigatorRetainsIdentityNotRow(t *testing.T) {
	w := &workspaceState{initialized: true, actor: "sam"}
	m := w.open("", "")
	defer m.cancel()
	m.resize(40, 8)
	a := catalog.Entry{DocumentID: "A", Path: "plan/notes.md"}
	b := catalog.Entry{DocumentID: "B", Path: "report/notes.md"}
	m.populate(catalog.Result{Documents: []catalog.Entry{a, b}})
	deliver(t, m, runes("j"))
	m.populate(catalog.Result{Documents: []catalog.Entry{b}})
	if row := m.nav.selected(); row == nil || row.fragment != "#document?document=B" {
		t.Fatal(m.View())
	}
	m.populate(catalog.Result{Documents: []catalog.Entry{a}})
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || m.next != nil || strings.Contains(m.View(), b.Path) {
		t.Fatalf("missing selection left a neighbor armed: %s", m.View())
	}
	m.nav.mode = searchMode
	m.nav.index = 0
	m.populate(catalog.Result{Matches: []catalog.Match{{Path: a.Path, DocumentID: "A", Kind: "thread", ThreadID: "t",
		Snippet: "untrusted\x1b]52;c;bad\a\n> forged\u202e"}}})
	if screen := m.View(); !strings.Contains(screen, "untrusted") || strings.ContainsAny(screen, "\a\u202e") ||
		strings.Contains(screen, "\x1b]") || strings.Contains(screen, "\n> forged") {
		t.Fatalf("unsafe result screen: %q", screen)
	}
}

func TestWorkspacePassageRequiresExactCells(t *testing.T) {
	const text = "é go *go* e\u0301"
	v := session.View{DocumentID: "B", Path: "design/notes.md", Markdown: text,
		Revision: (document.Snapshot{Markdown: []byte(text)}).Revision()}
	for _, tc := range []struct {
		start, end int
		raw        bool
		failure    string
	}{{7, 9, false, ""}, {6, 10, true, ""}, {1, 3, false, "Invalid link"}, {11, 12, false, "Cannot display exact passage"}} {
		w := &workspaceState{initialized: true, author: "sam"}
		m := newModel(t.Context(), "", "sam")
		m.work = w
		m.launch = catalog.Target{Kind: "passage", DocumentID: "B", Revision: v.Revision, Start: tc.start, End: tc.end}
		m.arrive(v)
		if tc.failure != "" {
			if m.next == nil || m.next.notice != tc.failure || m.mark != nil || len(w.personal.Recent) != 0 {
				t.Fatalf("accepted unavailable range %+v: %s", tc, m.View())
			}
			m.next.cancel()
			continue
		}
		if m.raw != tc.raw || m.mark == nil {
			t.Fatalf("wrong display mode or no selection for %+v: %s", tc, m.View())
		}
		deliver(t, m, runes("c"))
		if d := m.draft; d == nil || *d.Start != tc.start || d.Quote != text[tc.start:tc.end] || *d.ExpectedDocumentID != "B" {
			t.Fatalf("wrong comment target: %+v", d)
		}
	}
}

func TestWorkspaceSharingRechecksVisibility(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires a supported workspace filesystem")
	}
	privateHome(t)
	peer := discussion(t, "opener", "withdrawn")
	root, err := filepath.EvalSymlinks(filepath.Dir(peer.target))
	if err != nil {
		t.Fatal(err)
	}
	if err := project.Init(root, []string{filepath.Base(peer.target)}); err != nil {
		t.Fatal(err)
	}
	client, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	w := &workspaceState{client: client, target: root, author: "sam"}
	defer w.close()
	message := peer.current().Messages[1].ID
	fragment, err := catalog.Link(peer.view, catalog.Target{Kind: "message", DocumentID: peer.view.DocumentID, MessageID: message})
	if err != nil {
		t.Fatal(err)
	}
	m := w.open(fragment, "")
	defer m.cancel()
	if m.bound == nil {
		t.Fatal(m.notice)
	}
	v, err := m.bound.Read(m.ctx)
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, m, watchedView{view: v})
	deliver(t, m, runes("m"))
	if m.panel == nil || m.panel.id != message {
		t.Fatalf("wrong message after link: %s", m.View())
	}
	_, check := m.Update(runes("b"))
	if check == nil {
		t.Fatal("bookmark skipped visibility check")
	}
	peerChange(t, peer, "delete", message, "")
	deliver(t, m, check())
	if len(w.personal.Bookmarks) != 0 || strings.Contains(m.View(), "withdrawn") || !strings.Contains(m.View(), "Unavailable") {
		t.Fatalf("retained withdrawn message: %s", m.View())
	}
}

func TestWorkspaceNavigatorBusy(t *testing.T) {
	for _, origin := range []string{"local", "https://localhost"} {
		t.Run(origin, func(t *testing.T) {
			w := &workspaceState{initialized: true, target: origin, author: "sam"}
			m := w.open("", "")
			defer m.cancel()
			a := catalog.Entry{DocumentID: "A", Path: "plan.md"}
			b := catalog.Entry{DocumentID: "B", Path: "report.md"}
			m.populate(catalog.Result{Documents: []catalog.Entry{a, b}})
			deliver(t, m, runes("jl"))
			for range 2 {
				_, tick := m.Update(queryResult{generation: m.nav.generation, err: session.ErrSnapshotInterrupted})
				if screen := m.View(); tick == nil || m.fatal != nil || strings.Contains(screen, b.Path) ||
					strings.Contains(screen, "No readable") || !strings.Contains(screen, "retrying") {
					t.Fatalf("treated contention as a missing review or retained stale details:\n%s", screen)
				}
				if _, open := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); open != nil {
					t.Fatal("could open an unvalidated row")
				}
				if _, query := m.Update(queryTick(m.nav.generation)); query == nil {
					t.Fatal("no retry after contention")
				}
			}
			b.Path = "current.md"
			m.Update(queryResult{generation: m.nav.generation, result: catalog.Result{Documents: []catalog.Entry{b, a}}})
			if selected := m.nav.selected(); selected == nil || selected.label != b.Path {
				t.Fatalf("lost selection or selected a neighbor after recovery:\n%s", m.View())
			}
			_, quit := m.Update(queryResult{generation: m.nav.generation, err: session.ErrDenied})
			requireQuit(t, quit)
			if m.View() != "" {
				t.Fatal("still displaying results after losing access")
			}
		})
	}
}

func TestWorkspaceProtectedVisits(t *testing.T) {
	w := testWorkspace(t, "https://localhost")
	var thread session.Thread
	thread.ID, thread.Status, thread.Location.State = "t", "open", "detached"
	thread.Messages = []review.Message{{ID: "first", Body: "Question"}}
	open := func(m *model) *model {
		t.Helper()
		t.Cleanup(m.cancel)
		m.persist = true
		deliver(t, m, watchedView{view: session.View{DocumentID: m.bound.DocumentID(), Instance: "live", Revision: "r",
			Path: "plan.md", Markdown: "Passage", Actor: &session.Actor{Name: "sam", Role: "commenter"}, Threads: []session.Thread{thread}}})
		if m.store != nil || w.store != nil {
			t.Fatal("protected review opened a persistent profile")
		}
		return m
	}
	reopen := func(m *model, doc string) *model {
		t.Helper()
		_, quit := m.Update(runes("W"))
		requireQuit(t, quit)
		tree := m.next
		tree.populate(catalog.Result{Documents: []catalog.Entry{{DocumentID: doc, Path: "plan.md"}}})
		_, quit = tree.Update(tea.KeyMsg{Type: tea.KeyEnter})
		requireQuit(t, quit)
		return open(tree.next)
	}
	m := open(w.open("#document?document=A", ""))
	if !m.unread(m.current()) {
		t.Fatal("initial rendering acknowledged a discussion")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = reopen(m, "B")
	if !m.unread(m.current()) {
		t.Fatal("shared a visit across reviews with identical thread and message IDs")
	}
	m = reopen(m, "A")
	deliver(t, m, runes("z"))
	if !strings.Contains(m.View(), "No unread discussions") {
		t.Fatalf("reopening lost an explicit Tab visit:\n%s", m.View())
	}
	m = reopen(m, "B")
	if !m.unread(m.current()) {
		t.Fatal("leaving the document acknowledged a passive rendering")
	}
	_, quit := m.Update(runes("W"))
	requireQuit(t, quit)
	tree := m.next
	tree.nav.mode = searchMode
	tree.populate(catalog.Result{Matches: []catalog.Match{{DocumentID: "B", Path: "plan.md", Kind: "message",
		ThreadID: "t", MessageID: "first", Fragment: "#message?document=B&thread=t&id=first"}}})
	_, quit = tree.Update(tea.KeyMsg{Type: tea.KeyEnter})
	requireQuit(t, quit)
	m = reopen(open(tree.next), "B")
	if m.unread(m.current()) {
		t.Fatal("opening a matching message did not acknowledge the discussion")
	}
	thread.Messages = append(thread.Messages, review.Message{ID: "new", Body: "More"})
	m = reopen(m, "B")
	if !m.unread(m.current()) {
		t.Fatal("old visit acknowledged a new reply")
	}
	_, quit = m.Update(stoppedMsg{err: catalog.ErrUnavailable})
	requireQuit(t, quit)
	m.next.cancel()
	if len(w.visits["B"]) != 0 || len(w.visits["A"]) == 0 {
		t.Fatal("loss of one binding must clear only that review's markers")
	}
}

func TestWorkspaceProtectedRevocationClearsNavigationAndDraft(t *testing.T) {
	w := &workspaceState{target: "https://localhost"}
	m := newModel(t.Context(), w.target, "local")
	m.work, m.persist = w, true
	m.launch = catalog.Target{Kind: "document", DocumentID: "private"}
	var thread session.Thread
	thread.ID, thread.Status, thread.Location.State = "t", "open", "detached"
	m.arrive(session.View{Instance: "login", DocumentID: "private", Path: "secret.md", Revision: "rev", Markdown: "text",
		Actor: &session.Actor{Name: "sam", Role: "commenter"}, Threads: []session.Thread{thread}})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	deliver(t, m, runes("vcprivate draft"))
	if w.store != nil || m.store != nil || len(w.personal.Recent) != 1 || m.draft == nil || m.unread(m.current()) {
		t.Fatal("protected session did not keep a volatile, scoped profile")
	}
	w.remember("#document?document=private", true, false)
	_, quit := m.Update(watchedView{err: session.ErrAccess})
	requireQuit(t, quit)
	if m.View() != "" || m.draft != nil || len(w.personal.Recent)+len(w.personal.Bookmarks)+len(w.visits) != 0 {
		t.Fatal("revoked session retained private state")
	}
}
