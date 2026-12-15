package tui

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/project"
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

func TestWorkspaceProtectedRevocationClearsNavigationAndDraft(t *testing.T) {
	w := &workspaceState{target: "https://localhost"}
	m := newModel(t.Context(), w.target, "local")
	m.work, m.persist = w, true
	m.launch = catalog.Target{Kind: "document", DocumentID: "private"}
	m.arrive(session.View{Instance: "login", DocumentID: "private", Path: "secret.md", Revision: "rev", Markdown: "text",
		Actor: &session.Actor{Name: "sam", Role: "commenter"}})
	deliver(t, m, runes("vcprivate draft"))
	if w.store != nil || m.store != nil || len(w.personal.Recent) != 1 || m.draft == nil {
		t.Fatal("protected session did not keep a volatile, scoped profile")
	}
	w.remember("#document?document=private", true, false)
	_, quit := m.Update(watchedView{err: session.ErrAccess})
	requireQuit(t, quit)
	if m.View() != "" || m.draft != nil || len(w.personal.Recent)+len(w.personal.Bookmarks) != 0 {
		t.Fatal("revoked session retained private state")
	}
}
