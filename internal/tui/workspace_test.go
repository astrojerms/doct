package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

func openWorkspaceView(t *testing.T, w *workspaceState, v session.View) *model {
	t.Helper()
	m := w.open("#document?document="+v.DocumentID, "")
	t.Cleanup(m.cancel)
	m.persist = true
	deliver(t, m, runes("R"))
	if m.panel != nil {
		t.Fatal("offered recovery before the first authorized snapshot")
	}
	deliver(t, m, watchedView{view: v})
	return m
}

func leaveWorkspaceView(t *testing.T, m *model, msg tea.Msg) {
	t.Helper()
	_, quit := m.Update(msg)
	requireQuit(t, quit)
	t.Cleanup(m.next.cancel)
	if m.next.nav == nil || m.next.keptCount() != 0 {
		t.Fatal("carried private text into the tree")
	}
}

func TestWorkspaceInterruptedEditor(t *testing.T) {
	for _, tc := range []struct {
		name, keys string
	}{
		{"edit", "mE Typed"},
		{"suggestion", "+Typed"},
		{"memory reply", "rTyped"},
		{"memory comment", "vcTyped"},
		{"stale checkpoint", "rTyped"},
		{"pending edit", "mE Typed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := testWorkspace(t, "http://localhost")
			v := discussion(t, "Prefill").view
			v.Instance = "live"
			m := openWorkspaceView(t, w, v)
			if strings.HasPrefix(tc.name, "memory") {
				m.store = nil
			}
			deliver(t, m, runes(tc.keys))
			if tc.name == "pending edit" {
				if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send == nil {
					t.Fatal("expected pending write")
				}
			}
			leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
			other := v
			other.DocumentID = "neighbor"
			m = openWorkspaceView(t, w, other)
			deliver(t, m, runes("R"))
			if !strings.Contains(m.View(), "No kept drafts") {
				t.Fatal(m.View())
			}
			leaveWorkspaceView(t, m, runes("W"))
			if tc.name == "stale checkpoint" {
				v.Revision += "x"
			}
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("R"))
			if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Typed") || strings.Contains(screen, "Prefill Typed") {
				t.Fatalf("missing typed-only recovery:\n%s", screen)
			}
			if tc.name == "pending edit" && !strings.Contains(m.View(), "Unconfirmed") {
				t.Fatal(m.View())
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil || m.draft != nil {
				t.Fatal("recovery restored or submitted a draft")
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			deliver(t, m, runes("mE"))
			if m.draft == nil || m.draft.Body != "Prefill" {
				t.Fatalf("interruption armed a later edit:\n%s", m.View())
			}
		})
	}
}

func TestWorkspaceNoInterruptedRecovery(t *testing.T) {
	for _, action := range []string{"abandon", "cancel", "prefill", "checkpoint", "protected", "revoke", "change author", "restart"} {
		t.Run(action, func(t *testing.T) {
			w := testWorkspace(t, "http://localhost")
			v := discussion(t, "Prefill").view
			v.Instance = "live"
			if action == "protected" {
				v.Actor = &session.Actor{Name: "sam", Role: "editor"}
			}
			m := openWorkspaceView(t, w, v)
			switch action {
			case "prefill":
				deliver(t, m, runes("mE"))
			case "checkpoint":
				deliver(t, m, runes("rSaved"))
			default:
				deliver(t, m, runes("mE Typed"))
			}
			switch action {
			case "abandon":
				leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
			case "revoke":
				_, quit := m.Update(watchedView{err: session.ErrAccess})
				requireQuit(t, quit)
			default:
				if action == "cancel" {
					deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				}
				leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
				if action == "change author" {
					w.author = "jo"
				}
				if action == "restart" {
					v.Instance = "replacement"
				}
			}
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("R"))
			if !strings.Contains(m.View(), "No kept drafts") {
				t.Fatal(m.View())
			}
			if action == "checkpoint" && (len(m.saved) != 1 || m.saved[0].Body != "Saved") {
				t.Fatal("lost ordinary checkpoint")
			}
		})
	}
}

func TestWorkspaceKeptEdit(t *testing.T) {
	for _, mode := range []string{"open", "protected"} {
		t.Run(mode, func(t *testing.T) {
			origin := "http://localhost"
			var actor *session.Actor
			if mode == "protected" {
				origin = "https://localhost"
				actor = &session.Actor{Name: "sam", Role: "editor"}
			}
			w := testWorkspace(t, origin)
			peer := discussion(t, "Superseded")
			v := peer.view
			v.Instance, v.Actor = "live", actor
			m := openWorkspaceView(t, w, v)
			deliver(t, m, runes("mE Private correction"))
			id := m.current().Messages[0].ID
			peerChange(t, peer, "edit", id, "Peer version")
			deliver(t, peer, connectionMsg{true})
			v.Threads = peer.view.Threads
			deliver(t, m, snapshotMsg{view: v})
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			deliver(t, m, esc)
			if !strings.Contains(m.View(), "Draft kept") {
				t.Fatal(m.View())
			}
			leaveWorkspaceView(t, m, runes("W"))
			other := v
			other.DocumentID = "neighbor"
			m = openWorkspaceView(t, w, other)
			deliver(t, m, runes("RmE"))
			if m.draft == nil || m.draft.Body != "Peer version" {
				t.Fatalf("correction followed reused message IDs:\n%s", m.View())
			}
			leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("R"))
			if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Private correction") || strings.Contains(screen, "Superseded") {
				t.Fatalf("wanted only the reviewer's correction:\n%s", screen)
			}
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send != nil || m.draft != nil {
				t.Fatal("read-only recovery submitted or restored the edit")
			}
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("mE"))
			c, _ := v.Control(id)
			if m.draft == nil || m.draft.Body != " Private correction" || m.draft.Guard != c.Guard {
				t.Fatalf("explicit retry did not use fresh controls and typed text:\n%s", m.View())
			}
			deliver(t, m, esc)
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("R"))
			if !strings.Contains(m.View(), "No kept drafts") {
				t.Fatalf("cancelled edit returned:\n%s", m.View())
			}
		})
	}
}

// Checkpoint keys are random; choose by identity even when the texts match.
func chooseWorkspaceDraft(t *testing.T, m *model, key, action string) {
	t.Helper()
	m.Update(runes("B"))
	deliver(t, m, snapshotMsg{view: m.view})
	for range m.saved {
		if m.saved[m.picker.index].Key == key {
			if action == "d" {
				deliver(t, m, runes("d"))
			} else {
				m.Update(runes("r"))
				deliver(t, m, snapshotMsg{view: m.view})
				if m.draft == nil || m.draft.record.Key != key {
					t.Fatal(m.View())
				}
			}
			return
		}
		deliver(t, m, runes("n"))
	}
	t.Fatalf("checkpoint unavailable:\n%s", m.View())
}

func TestWorkspaceKeptDraftCollision(t *testing.T) {
	for _, mode := range []string{"replies", "identical replies", "memory only", "comments"} {
		t.Run(mode, func(t *testing.T) {
			w := testWorkspace(t, "http://localhost")
			v := discussion(t, "Opening").view
			v.Instance = "live"
			compose := "r"
			first, second := "First idea", "Second thought"
			changed := v
			changed.Revision, changed.Markdown = "changed", "Changed passage"
			resolved := v
			resolved.Threads = []session.Thread{v.Threads[0]}
			resolved.Threads[0].Status = "resolved"
			if mode == "comments" {
				compose, resolved = "vc", changed
			}
			if mode == "identical replies" {
				second = first
			}
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			m := openWorkspaceView(t, w, v)
			deliver(t, m, runes(compose+first))
			a := m.draft.record.Key
			leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})

			m = openWorkspaceView(t, w, v)
			if mode == "memory only" {
				restore := blockWorkspaceStorage(t)
				deliver(t, m, runes(compose+second))
				restore()
			} else {
				deliver(t, m, runes(compose+second))
			}
			b := m.draft.record.Key
			deliver(t, m, snapshotMsg{view: resolved})
			deliver(t, m, esc)
			leaveWorkspaceView(t, m, runes("W"))

			// Alternate which checkpoint owns reselection. Neither is
			// restorable on the changed source; R must expose both once.
			keys := []string{a}
			if b != "" {
				keys = append(keys, b, a)
			}
			for i, key := range keys {
				m = openWorkspaceView(t, w, v)
				chooseWorkspaceDraft(t, m, key, "r")
				deliver(t, m, snapshotMsg{view: changed})
				deliver(t, m, esc)
				m.Update(runes("B"))
				deliver(t, m, snapshotMsg{view: changed})
				if !strings.Contains(m.View(), "No saved drafts") {
					t.Fatal(m.View())
				}
				current, displaced := first, second
				if i == 1 {
					current, displaced = second, first
				}
				deliver(t, m, runes("R"))
				if screen := m.View(); !strings.Contains(screen, "Kept draft 2/2") || !strings.Contains(screen, current) {
					t.Fatalf("lost or duplicated work after restore %d:\n%s", i+1, screen)
				}
				deliver(t, m, runes("p"))
				if screen := m.View(); !strings.Contains(screen, "Kept draft 1/2") || !strings.Contains(screen, displaced) {
					t.Fatalf("missing displaced draft:\n%s", screen)
				}
				leaveWorkspaceView(t, m, runes("W"))
			}

			m = openWorkspaceView(t, w, v)
			chooseWorkspaceDraft(t, m, a, "d")
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes(compose))
			if m.draft == nil || m.draft.Body != "" {
				t.Fatalf("discard exposed a hidden prefill:\n%s", m.View())
			}
			deliver(t, m, esc)
			deliver(t, m, runes("R"))
			if screen := m.View(); !strings.Contains(screen, "Kept draft 1/1") || !strings.Contains(screen, second) {
				t.Fatalf("discard retired the wrong work:\n%s", screen)
			}
			if b != "" {
				deliver(t, m, esc)
				chooseWorkspaceDraft(t, m, b, "r")
				deliver(t, m, esc)
				deliver(t, m, runes("R"))
				if !strings.Contains(m.View(), "No kept drafts") {
					t.Fatalf("cancelled checkpoint remained readable:\n%s", m.View())
				}
			}
		})
	}
}

func TestWorkspaceParkedReplyQuitChecksCheckpoint(t *testing.T) {
	for _, key := range []tea.KeyMsg{runes("q"), {Type: tea.KeyCtrlC}} {
		for _, checkpoint := range []string{"valid", "missing", "replaced", "resolved after arrival"} {
			t.Run(key.String()+"/"+checkpoint, func(t *testing.T) {
				m := workspaceReply(t, "http://localhost", nil)
				w, v, savedKey := m.work, m.view, m.draft.record.Key
				leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
				m = openWorkspaceView(t, w, v)

				if checkpoint == "missing" {
					peer := openWorkspaceView(t, w, v)
					chooseWorkspaceDraft(t, peer, savedKey, "d")
				}
				if _, read := m.Update(key); read == nil {
					t.Fatal("expected a fresh review check before quitting")
				}
				requireScreen(t, m, "Checking saved draft")
				if checkpoint == "replaced" {
					peer := openWorkspaceView(t, w, v)
					chooseWorkspaceDraft(t, peer, savedKey, "r")
					deliver(t, peer, runes(" elsewhere"))
				}
				if checkpoint == "resolved after arrival" {
					v.Threads = []session.Thread{v.Threads[0]}
					v.Threads[0].Status = "resolved"
				}
				_, cmd := m.Update(snapshotMsg{view: v})
				if checkpoint == "valid" {
					requireQuit(t, cmd)
					fresh := openWorkspaceView(t, w, v)
					chooseWorkspaceDraft(t, fresh, savedKey, "r")
					requireScreen(t, fresh, "Unsent")
					return
				}
				if cmd != nil || m.ctx.Err() != nil {
					t.Fatal("quit without the reviewer confirming draft loss")
				}
				requireScreen(t, m, draftQuitWarning, "Esc Cancel", "to discard")
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				deliver(t, m, runes("R"))
				requireScreen(t, m, "Kept draft 1/1", "Unsent", "read-only")
				if strings.Contains(screenText(m), "elsewhere") {
					t.Fatal("cancel showed the peer's replacement instead of this terminal's text")
				}
			})
		}
	}
}

func TestWorkspaceQuitProtectsOffscreenReply(t *testing.T) {
	for _, entry := range []struct {
		key      tea.KeyMsg
		location string
	}{
		{runes("q"), "navigator"},
		{tea.KeyMsg{Type: tea.KeyCtrlC}, "navigator"},
		{runes("q"), "other document"},
		{tea.KeyMsg{Type: tea.KeyCtrlC}, "other document"},
	} {
		for _, scenario := range []string{"valid", "memory only", "missing", "replaced", "resolved", "changed revision", "unavailable", "failed", "revoked"} {
			t.Run(entry.key.String()+"/"+entry.location+"/"+scenario, func(t *testing.T) {
				var reads atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					reads.Add(1)
					if r.Method != http.MethodGet || r.URL.Path != "/d/A/api/document" {
						t.Errorf("exit read unrelated route %s %s", r.Method, r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
						return
					}
					status, revision := "open", "r"
					switch scenario {
					case "resolved":
						status = "resolved"
					case "changed revision":
						revision = "edited"
					case "unavailable":
						w.WriteHeader(http.StatusNotFound)
						return
					case "failed":
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					case "revoked":
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					writeQuitReplySnapshot(w, status, revision)
				}))
				defer server.Close()

				m := workspaceReply(t, server.URL, nil)
				w, view, store, record := m.work, m.view, m.store, m.draft.record
				if scenario == "memory only" {
					restore := blockWorkspaceStorage(t)
					deliver(t, m, runes(" only here"))
					restore()
				}
				leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
				m = m.next
				if entry.location == "other document" {
					other := view
					other.DocumentID, other.Path, other.Markdown = "B", "other.md", "Visible destination"
					m = openWorkspaceView(t, w, other)
				}
				// Exactly the minimum width for the full warning and code.
				deliver(t, m, tea.WindowSizeMsg{Width: len(draftQuitWarning), Height: 4})
				before := m.View()
				_, read := m.Update(entry.key)
				if reads.Load() != 0 || m.ctx.Err() != nil {
					t.Fatal("exit ran network I/O synchronously or quit without evidence")
				}
				// A peer can change the checkpoint after this terminal starts
				// exiting. Even an identical body saved again isn't ours.
				switch scenario {
				case "missing":
					if err := store.Discard(record); err != nil {
						t.Fatal(err)
					}
				case "replaced":
					if err := store.SaveDraft(&record); err != nil {
						t.Fatal(err)
					}
				}
				var next tea.Cmd
				if scenario == "memory only" {
					if read != nil {
						t.Fatal("read a document despite already knowing its draft is not recoverable")
					}
				} else {
					if read == nil {
						t.Fatal("did not schedule an offscreen scope check")
					}
					requireScreen(t, m, "Checking saved draft", "Esc Cancel")
					if _, again := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); again != nil {
						t.Fatal("repeated Ctrl+C restarted or bypassed the pending check")
					}
					_, next = m.Update(read())
					if reads.Load() != 1 {
						t.Fatal("did not check exactly the one draft's scope")
					}
				}

				switch scenario {
				case "valid":
					requireQuit(t, next)
					fresh := openWorkspaceView(t, w, view)
					chooseWorkspaceDraft(t, fresh, record.Key, "r")
					requireScreen(t, fresh, "Reply: Unsent")
					return
				case "revoked":
					requireQuit(t, next)
					if m.View() != "" || len(w.drafts) != 0 {
						t.Fatal("retained the review or private drafts after workspace revocation")
					}
					return
				}

				if next != nil || m.ctx.Err() != nil {
					t.Fatal("quit without verifying recovery or confirming draft loss")
				}
				requireScreen(t, m, offscreenDraftQuitWarning, "Esc Cancel", "to discard")
				if screen := screenText(m); strings.Contains(screen, "Unsent") || strings.Contains(screen, "plan.md") ||
					strings.Contains(screen, "Offscreen private source") {
					t.Fatal("exit check exposed another document")
				}
				oldCode := draftQuitCode(t, m.View())
				deliver(t, m, tea.WindowSizeMsg{Width: len(draftQuitWarning) - 1, Height: 4})
				requireScreen(t, m, "Enlarge to discard")
				deliver(t, m, runes(oldCode))
				if m.ctx.Err() != nil {
					t.Fatal("discarded work while the full warning did not fit")
				}
				deliver(t, m, tea.WindowSizeMsg{Width: len(draftQuitWarning), Height: 4})
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				if m.View() != before {
					t.Fatal("cancel did not return to the previous view")
				}
				if scenario == "unavailable" {
					_, read := m.Update(entry.key)
					if read == nil {
						t.Fatal("did not recheck the scope after Cancel")
					}
					deliver(t, m, read())
					requireQuit(t, answerDraftQuit(t, m))
				}
				if scenario == "memory only" || scenario == "missing" || scenario == "replaced" {
					fresh := openWorkspaceView(t, w, view)
					deliver(t, fresh, runes("R"))
					requireScreen(t, fresh, "Unsent", "read-only")
				}
			})
		}
	}
}

func writeQuitReplySnapshot(w http.ResponseWriter, status, revision string) {
	fmt.Fprintf(w, `{"document_id":"A","instance":"live","revision":%q,"path":"plan.md","markdown":"Offscreen private source","threads":[{"id":"t","status":%q,"location":{"state":"detached"}}]}`, revision, status)
}

func TestWorkspaceQuitChecksCurrentAfterParkedProof(t *testing.T) {
	for _, scenario := range []string{"valid", "resolved current", "parked discarded during current read", "parked replaced after proof", "current discarded after proof", "interrupted", "revoked after cancel"} {
		t.Run(scenario, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{}, 1)
			var currentReads, parkedReads atomic.Int32
			var resolved atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/d/A/api/document":
					if parkedReads.Add(1) == 1 {
						close(started)
					}
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
					writeQuitReplySnapshot(w, "open", "r")
				case r.Method == http.MethodGet && r.URL.Path == "/d/B/api/document":
					currentReads.Add(1)
					switch scenario {
					case "interrupted":
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					case "revoked after cancel":
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					status := "open"
					if resolved.Load() {
						status = "resolved"
					}
					fmt.Fprintf(w, `{"document_id":"B","instance":"live","revision":"r","path":"other.md","markdown":"Passage","threads":[{"id":"t","status":%q,"location":{"state":"detached"}}]}`, status)
				default:
					t.Errorf("exit read unrelated route %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			defer close(release)

			m := workspaceReply(t, server.URL, nil)
			w, view, parkedStore, parkedRecord := m.work, m.view, m.store, m.draft.record
			leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
			other := view
			other.DocumentID, other.Path = "B", "other.md"
			m = openWorkspaceView(t, w, other)
			deliver(t, m, runes("rCurrent reply"))
			_, parked := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if parked == nil {
				t.Fatal("did not schedule the parked draft check")
			}
			result := make(chan tea.Msg, 1)
			go func() { result <- parked() }()
			select {
			case <-started:
			case <-result:
				t.Fatal("did not read the parked document first")
			case <-time.After(2 * time.Second):
				t.Fatal("parked check did not start")
			}
			requireScreen(t, m, "Checking saved draft", "Esc Cancel")
			// Resolve B while A is held. The watch's own GET has not
			// delivered a notification by the time exit is decided.
			resolved.Store(scenario == "resolved current")
			release <- struct{}{}
			var current tea.Cmd
			select {
			case msg := <-result:
				_, current = m.Update(msg)
			case <-time.After(2 * time.Second):
				t.Fatal("parked read did not finish")
			}
			if current == nil || m.ctx.Err() != nil || currentReads.Load() != 0 {
				t.Fatal("did not defer the current check until after parked proof")
			}
			requireScreen(t, m, "Checking saved draft", "Esc Cancel")
			warning := draftQuitWarning
			if scenario == "parked discarded during current read" {
				warning = offscreenDraftQuitWarning
				if err := parkedStore.Discard(parkedRecord); err != nil {
					t.Fatal(err)
				}
			}
			snapshot := current()
			if currentReads.Load() != 1 || parkedReads.Load() != 1 {
				t.Fatal("expected one scoped snapshot per document")
			}
			switch scenario {
			case "parked replaced after proof":
				warning = offscreenDraftQuitWarning
				// Identical text, but a different checkpoint version.
				if err := parkedStore.SaveDraft(&parkedRecord); err != nil {
					t.Fatal(err)
				}
			case "current discarded after proof":
				if err := m.store.Discard(m.draft.record); err != nil {
					t.Fatal(err)
				}
			case "revoked after cancel":
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
				requireScreen(t, m, "Current reply")
			}
			_, quit := m.Update(snapshot)
			switch scenario {
			case "valid":
				requireQuit(t, quit)
				return
			case "revoked after cancel":
				requireQuit(t, quit)
				if m.View() != "" || m.fatal == nil || len(w.drafts) != 0 {
					t.Fatal("cancel suppressed workspace revocation")
				}
				return
			case "interrupted":
				// The normal reconnect timer may run, but cannot settle exit.
				if m.ctx.Err() != nil || m.next != nil {
					t.Fatal("lost the workspace on an interrupted final read")
				}
			default:
				if quit != nil || m.ctx.Err() != nil {
					t.Fatal("quit despite a missing or invalid checkpoint")
				}
			}
			requireScreen(t, m, warning, "Esc Cancel")
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			requireScreen(t, m, "Current reply")
			if screen := screenText(m); strings.Contains(screen, "Offscreen private source") || strings.Contains(screen, "Unsent") {
				t.Fatalf("the quit check displayed another document:\n%s", screen)
			}
			if warning == offscreenDraftQuitWarning {
				fresh := openWorkspaceView(t, w, view)
				deliver(t, fresh, runes("R"))
				requireScreen(t, fresh, "Unsent", "read-only")
			}
		})
	}
}

func TestWorkspaceQuitWaitsForCurrentInvalidation(t *testing.T) {
	for _, scenario := range []string{"resolved", "refresh before proof", "unchanged", "parked replaced", "current discarded", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			var currentReads, parkedReads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/d/A/api/document":
					parkedReads.Add(1)
					writeQuitReplySnapshot(w, "open", "r")
				case r.Method == http.MethodGet && r.URL.Path == "/d/B/api/document":
					status := "open"
					if currentReads.Add(1) > 1 && (scenario == "resolved" || scenario == "refresh before proof") {
						status = "resolved"
					}
					fmt.Fprintf(w, `{"document_id":"B","instance":"live","revision":"r","path":"other.md","markdown":"Passage","threads":[{"id":"t","status":%q,"location":{"state":"detached"}}]}`, status)
				default:
					t.Errorf("exit read unrelated route %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()

			m := workspaceReply(t, server.URL, nil)
			w, other, parkedStore, parkedRecord := m.work, m.view, m.store, m.draft.record
			leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
			other.DocumentID, other.Path = "B", "other.md"
			m = openWorkspaceView(t, w, other)
			deliver(t, m, runes("rCurrent reply"))
			_, parked := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
			if parked == nil {
				t.Fatal("missing offscreen check")
			}

			// Invalidate B while A is pending. The first B read predates
			// the peer resolution, regardless of when it reaches Update.
			_, refresh := m.Update(watchedView{view: other})
			if refresh == nil {
				t.Fatal("missing refresh after invalidation")
			}
			first, second := refresh(), parked()
			if scenario != "refresh before proof" {
				first, second = second, first
			}
			if _, cmd := m.Update(first); cmd != nil || m.ctx.Err() != nil {
				t.Fatal("finished exit using the invalidated current snapshot")
			}
			_, current := m.Update(second)
			if current == nil || m.ctx.Err() != nil {
				t.Fatal("accepted a current read that predated parked proof")
			}
			requireScreen(t, m, "Checking saved draft", "Esc Cancel")
			warning := draftQuitWarning
			switch scenario {
			case "parked replaced":
				warning = offscreenDraftQuitWarning
				if err := parkedStore.SaveDraft(&parkedRecord); err != nil {
					t.Fatal(err)
				}
			case "current discarded":
				if err := m.store.Discard(m.draft.record); err != nil {
					t.Fatal(err)
				}
			case "cancel":
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			}
			_, quit := m.Update(current())
			if currentReads.Load() != 2 || parkedReads.Load() != 1 {
				t.Fatal("expected only the two scoped proofs and the scheduled refresh")
			}
			if scenario == "unchanged" {
				requireQuit(t, quit)
				return
			}
			if quit != nil || m.ctx.Err() != nil {
				t.Fatal("quit after cancellation or loss of recovery")
			}
			if scenario != "cancel" {
				requireScreen(t, m, warning, "Esc Cancel")
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			}
			requireScreen(t, m, "Current reply")
		})
	}
}

func TestWorkspaceQuitBeforeArrival(t *testing.T) {
	for _, scenario := range []string{"open", "resolved", "stale passage", "revoked after cancel"} {
		t.Run(scenario, func(t *testing.T) {
			var reads atomic.Int32
			var resolved atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == "/d/A/api/document":
					reads.Add(1)
					if scenario == "revoked after cancel" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					status := "open"
					if resolved.Load() {
						status = "resolved"
					}
					writeQuitReplySnapshot(w, status, "r")
				case r.Method == http.MethodGet && r.URL.Path == "/api/workspace" && scenario == "resolved":
					fmt.Fprint(w, `{"instance":"live","documents":[{"document_id":"A","revision":"r","path":"plan.md"}],"matches":[]}`)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			m := workspaceReply(t, server.URL, nil)
			view := m.view
			leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
			fragment, key := "#document?document=A", tea.KeyMsg{Type: tea.KeyCtrlC}
			if scenario == "stale passage" {
				rev := (document.Snapshot{Markdown: []byte("Original")}).Revision()
				var err error
				fragment, err = (catalog.Target{Kind: "passage", DocumentID: "B", Revision: rev, End: 1}).Fragment()
				if err != nil {
					t.Fatal(err)
				}
				view.DocumentID, view.Markdown = "B", "Changed"
				key = runes("q")
			}
			launch := m.work.open(fragment, "")
			t.Cleanup(launch.cancel)
			leaveWorkspaceView(t, launch, key)
			tree := launch.next
			// The old watch may have queued its first result before Quit
			// took effect. It must not adopt a draft or launch another tree.
			lateWatch := func() {
				t.Helper()
				if _, cmd := launch.Update(watchedView{view: view}); cmd != nil || launch.next != tree {
					t.Fatal("retired launch redirected the pending exit")
				}
			}
			if scenario == "stale passage" {
				lateWatch()
			}
			read := tree.Init()
			if read == nil {
				t.Fatal("navigator did not check the parked reply")
			}
			requireScreen(t, tree, "Checking saved draft", "Esc Cancel")
			// A peer can resolve the thread after the launch snapshot but
			// before the navigator reads the parked scope.
			resolved.Store(scenario == "resolved")
			proof := read()
			if reads.Load() != 1 {
				t.Fatal("expected exactly one fresh read of the parked document")
			}
			esc := tea.KeyMsg{Type: tea.KeyEsc}
			if scenario == "revoked after cancel" {
				tree.Update(esc)
				requireScreen(t, tree, "Workspace")
			}
			_, quit := tree.Update(proof)
			if scenario != "stale passage" {
				lateWatch()
			}
			switch scenario {
			case "revoked after cancel":
				requireQuit(t, quit)
				if tree.View() != "" || tree.fatal == nil || len(m.work.drafts) != 0 {
					t.Fatal("cancel suppressed workspace revocation")
				}
			case "resolved":
				if quit != nil || tree.ctx.Err() != nil {
					t.Fatal("quit despite the resolved reply target")
				}
				requireScreen(t, tree, offscreenDraftQuitWarning, "Esc Cancel")
				_, query := tree.Update(esc)
				if query == nil {
					t.Fatal("cancel did not start browsing the workspace")
				}
				tree.Update(query())
				requireScreen(t, tree, "Workspace", "plan.md")
				_, open := tree.Update(tea.KeyMsg{Type: tea.KeyEnter})
				requireQuit(t, open)
				reopened := tree.next
				t.Cleanup(reopened.cancel)
				reopened.persist = true
				view.Threads[0].Status = "resolved"
				deliver(t, reopened, watchedView{view: view})
				deliver(t, reopened, runes("R"))
				requireScreen(t, reopened, "Kept draft 1/1", "Unsent", "read-only")
			default:
				requireQuit(t, quit)
			}
		})
	}
}

func TestWorkspaceQuitBeforeArrivalWithoutDrafts(t *testing.T) {
	w := testWorkspace(t, "http://localhost")
	launch := w.open("#document?document=A", "")
	leaveWorkspaceView(t, launch, runes("q"))
	requireQuit(t, launch.next.Init())
}

func TestWorkspaceQuitCancelStopsScopedRead(t *testing.T) {
	started := make(chan struct{})
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reads.Add(1) == 1 {
			close(started)
			<-r.Context().Done()
			return
		}
		writeQuitReplySnapshot(w, "open", "r")
	}))
	defer server.Close()
	m := workspaceReply(t, server.URL, nil)
	leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
	tree := m.next
	defer tree.cancel()
	ctrlC, esc := tea.KeyMsg{Type: tea.KeyCtrlC}, tea.KeyMsg{Type: tea.KeyEsc}
	before := tree.View()
	_, read := tree.Update(ctrlC)
	if read == nil {
		t.Fatal("expected an offscreen read")
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- read() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("scoped read did not start")
	}
	deliver(t, tree, esc)
	if tree.View() != before {
		t.Fatal("Escape did not immediately restore the navigator")
	}
	_, latest := tree.Update(ctrlC)
	if latest == nil {
		t.Fatal("new exit did not start a new check")
	}
	select {
	case old := <-done:
		if _, cmd := tree.Update(old); cmd != nil {
			t.Fatal("cancelled check acted on the new exit")
		}
		requireScreen(t, tree, "Checking saved draft")
	case <-time.After(2 * time.Second):
		t.Fatal("Escape did not cancel the offscreen request")
	}
	_, quit := tree.Update(latest())
	requireQuit(t, quit)
}

func TestWorkspaceUnavailableHandoffContinuesOffscreenQuit(t *testing.T) {
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/d/A/api/document" {
			t.Errorf("resuming exit read unrelated route %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		writeQuitReplySnapshot(w, "open", "r")
	}))
	defer server.Close()
	m := workspaceReply(t, server.URL, nil)
	w, other := m.work, m.view
	leaveWorkspaceView(t, m, tea.KeyMsg{Type: tea.KeyCtrlW})
	other.DocumentID, other.Path = "B", "other.md"
	m = openWorkspaceView(t, w, other)
	if _, read := m.Update(runes("q")); read == nil {
		t.Fatal("did not start checking the parked reply")
	}
	leaveWorkspaceView(t, m, stoppedMsg{err: catalog.ErrUnavailable})
	tree := m.next
	read := tree.Init()
	if read == nil {
		t.Fatal("exit check was lost when the unrelated document closed")
	}
	requireScreen(t, tree, "Checking saved draft", "Esc Cancel")
	_, quit := tree.Update(read())
	requireQuit(t, quit)
	if reads.Load() != 1 {
		t.Fatal("resuming exit did not check just the parked reply scope")
	}
}

func TestWorkspaceUnavailableHandoffKeepsFencedReplyUnsent(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	w, view, key := m.work, m.view, m.draft.record.Key
	if _, write := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); write == nil {
		t.Fatal("expected a queued reply")
	}
	if _, proof := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); proof == nil {
		t.Fatal("fenced reply should start a fresh check before exit")
	}
	leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
	requireScreen(t, m.next, offscreenDraftQuitWarning, "Esc Cancel")
	fresh := openWorkspaceView(t, w, view)
	chooseWorkspaceDraft(t, fresh, key, "r")
	if screen := screenText(fresh); !strings.Contains(screen, "Reply: Unsent") || strings.Contains(screen, "Unconfirmed") {
		t.Fatalf("reopened a definitely unsent reply as uncertain:\n%s", screen)
	}
}

func TestWorkspaceHandoffDoesNotTrustUnmarkedCheckpointAfterClaim(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	if _, write := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); write == nil {
		t.Fatal("expected an ordinary post")
	}
	// Pause the writer after claiming but before it publishes the marker.
	m.draftPost.Store(draftPostStarted)
	leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
	tree := m.next
	if _, cmd := tree.Update(runes("q")); cmd != nil {
		t.Fatal("treated the old unmarked checkpoint as proof of recovery")
	}
	requireScreen(t, tree, offscreenDraftQuitWarning, "Esc Cancel")
}

func TestWorkspaceQuitWarnsAfterDocumentBecomesUnavailable(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	if _, read := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); read == nil {
		t.Fatal("expected a fresh target check for the saved reply")
	}
	leaveWorkspaceView(t, m, snapshotMsg{err: catalog.ErrUnavailable})
	tree := m.next
	requireScreen(t, tree, offscreenDraftQuitWarning, "Esc Cancel")
	deliver(t, tree, tea.KeyMsg{Type: tea.KeyEsc})
	requireScreen(t, tree, "Unavailable")
	fresh := openWorkspaceView(t, m.work, m.view)
	chooseWorkspaceDraft(t, fresh, m.draft.record.Key, "r")
	requireScreen(t, fresh, "Reply: Unsent")
}

func TestWorkspaceKeptReplyVersions(t *testing.T) {
	m := workspaceReply(t, "http://localhost", nil)
	w, v, peer := m.work, m.view, m.draft.record
	changed := v
	changed.Revision, changed.Markdown = "new", "Changed passage"
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, snapshotMsg{view: changed})
	deliver(t, m, esc)

	// Another terminal resaves identical text under the same key.
	if err := m.store.SaveDraft(&peer); err != nil {
		t.Fatal(err)
	}
	deliver(t, m, snapshotMsg{view: v})
	chooseWorkspaceDraft(t, m, peer.Key, "r")
	deliver(t, m, snapshotMsg{view: changed})
	deliver(t, m, esc)
	leaveWorkspaceView(t, m, runes("W"))
	m = openWorkspaceView(t, w, v)
	chooseWorkspaceDraft(t, m, peer.Key, "d")
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "Kept draft 1/1") || !strings.Contains(screen, "Unsent") {
		t.Fatalf("discard lost the earlier version:\n%s", screen)
	}
	deliver(t, m, esc)
	deliver(t, m, runes("r"))
	if m.draft == nil || m.draft.Body != "" {
		t.Fatalf("earlier version became a prefill:\n%s", m.View())
	}
}

func TestWorkspaceParkedReplyBecomesIneligible(t *testing.T) {
	for _, mode := range []string{"switch", "interrupted", "memory only", "discard"} {
		t.Run(mode, func(t *testing.T) {
			m := workspaceReply(t, "http://localhost", nil)
			w, v, key := m.work, m.view, m.draft.record.Key
			var leave tea.Msg = tea.KeyMsg{Type: tea.KeyCtrlW}
			if mode == "interrupted" {
				leave = watchedView{err: catalog.ErrUnavailable}
			}
			if mode == "memory only" {
				restore := blockWorkspaceStorage(t)
				deliver(t, m, runes(" changed"))
				restore()
			}
			leaveWorkspaceView(t, m, leave)
			m = openWorkspaceView(t, w, v)
			if mode != "memory only" {
				deliver(t, m, runes("R"))
				if !strings.Contains(m.View(), "No kept drafts") {
					t.Fatalf("eligible checkpoint duplicated in R:\n%s", m.View())
				}
				if mode == "discard" {
					chooseWorkspaceDraft(t, m, key, "d")
				}
			}
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, w, v)
			v.Threads = nil
			deliver(t, m, snapshotMsg{view: v})
			deliver(t, m, runes("R"))
			if mode == "discard" {
				if !strings.Contains(m.View(), "No kept drafts") {
					t.Fatalf("discarded reply returned:\n%s", m.View())
				}
				return
			}
			want := "Unsent"
			if mode == "memory only" {
				want += " changed"
			}
			if screen := m.View(); !strings.Contains(screen, "Kept draft 1/1") || !strings.Contains(screen, want) {
				t.Fatalf("lost parked reply:\n%s", screen)
			}
		})
	}
}

func TestWorkspaceKeptReplyCheckpoint(t *testing.T) {
	for _, action := range []string{"discard", "cancel", "post"} {
		t.Run(action, func(t *testing.T) {
			m := workspaceReply(t, "http://localhost", nil)
			w, v := m.work, m.view
			resolved := v
			resolved.Threads = nil
			deliver(t, m, snapshotMsg{view: resolved})
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, w, v)
			deliver(t, m, runes("R"))
			if !strings.Contains(m.View(), "Unsent") {
				t.Fatal(m.View())
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			retireWorkspaceReply(t, m, action)
		})
	}
}

func retireWorkspaceReply(t *testing.T, m *model, action string) {
	t.Helper()
	w, v := m.work, m.view
	m.Update(runes("B"))
	deliver(t, m, snapshotMsg{view: v})
	if !strings.Contains(m.View(), "Saved draft 1/1") || !strings.Contains(m.View(), "Unsent") {
		t.Fatal(m.View())
	}
	if action == "discard" {
		deliver(t, m, runes("d"))
	} else {
		m.Update(runes("r"))
		deliver(t, m, snapshotMsg{view: v})
		if m.draft == nil || m.draft.Body != "Unsent" {
			t.Fatal(m.View())
		}
		if action == "cancel" {
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
		} else {
			if _, send := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); send == nil {
				t.Fatal("expected submission")
			}
			store, record := m.draft.store, m.draft.record
			if marked, err := store.MarkDraftSending(&record, func() bool { return true }); !marked || err != nil {
				t.Fatalf("mark submitted checkpoint: marked=%t err=%v", marked, err)
			}
			m.draftPost.Store(draftPostStarted)
			_, cleanup := m.Update(appliedMsg{post: m.draftPost, checkpoint: &draftCheckpoint{store: store, record: record}})
			if cleanup == nil {
				t.Fatal("accepted submission did not settle its checkpoint")
			}
			m.Update(cleanup())
			deliver(t, m, snapshotMsg{view: v})
		}
	}
	deliver(t, m, runes("R"))
	if !strings.Contains(m.View(), "No kept drafts") {
		t.Errorf("retired copy still readable:\n%s", m.View())
	}
	leaveWorkspaceView(t, m, runes("W"))
	m = openWorkspaceView(t, w, v)
	deliver(t, m, runes("R"))
	if !strings.Contains(m.View(), "No kept drafts") || len(m.saved) != 0 {
		t.Fatalf("retired reply returned:\n%s", m.View())
	}
}

func interruptedWorkspaceReply(t *testing.T) (*model, session.View) {
	t.Helper()
	m := workspaceReply(t, "http://localhost", nil)
	w, v := m.work, m.view
	leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
	resolved := v
	resolved.Threads = []session.Thread{v.Threads[0]}
	resolved.Threads[0].Status = "resolved"
	m = openWorkspaceView(t, w, resolved)
	deliver(t, m, runes("R"))
	if screen := m.View(); !strings.Contains(screen, "read-only") || !strings.Contains(screen, "Unsent") {
		t.Fatalf("interrupted reply not available to copy:\n%s", screen)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	return m, v
}

func TestWorkspaceInterruptedReplyCheckpoint(t *testing.T) {
	for _, action := range []string{"discard", "cancel", "post"} {
		t.Run(action, func(t *testing.T) {
			m, reopened := interruptedWorkspaceReply(t)
			if action != "discard" {
				leaveWorkspaceView(t, m, runes("W"))
				m = openWorkspaceView(t, m.work, m.view)
			}
			deliver(t, m, snapshotMsg{view: reopened})
			retireWorkspaceReply(t, m, action)
		})
	}
}

func TestWorkspaceInterruptedReplyIdentity(t *testing.T) {
	for _, change := range []string{"other key", "newer text", "same text again", "failed send", "revoked"} {
		t.Run(change, func(t *testing.T) {
			m, reopened := interruptedWorkspaceReply(t)
			if change == "revoked" {
				leaveWorkspaceView(t, m, runes("W"))
				_, quit := m.next.Update(queryResult{err: session.ErrAccess})
				requireQuit(t, quit)
				m = openWorkspaceView(t, m.work, m.view)
				deliver(t, m, runes("R"))
				if !strings.Contains(m.View(), "No kept drafts") {
					t.Fatalf("revocation retained interrupted text:\n%s", m.View())
				}
				return
			}
			deliver(t, m, snapshotMsg{view: reopened})
			switch change {
			case "other key":
				// Same reviewer, target, generation and text, but independent work.
				deliver(t, m, runes("rUnsent"))
				if !strings.Contains(m.View(), "Reply: Unsent") {
					t.Fatal(m.View())
				}
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			case "newer text", "same text again":
				// Another terminal edited this checkpoint during the interruption.
				peer := m.saved[0]
				peer.Body += " elsewhere"
				if err := m.store.SaveDraft(&peer); err != nil {
					t.Fatal(err)
				}
				if change == "same text again" {
					peer.Body = "Unsent"
					if err := m.store.SaveDraft(&peer); err != nil {
						t.Fatal(err)
					}
				}
				m.Update(runes("B"))
				deliver(t, m, snapshotMsg{view: reopened})
				deliver(t, m, runes("d"))
				if !strings.Contains(m.View(), "Draft discarded") {
					t.Fatal(m.View())
				}
			case "failed send":
				m.Update(runes("B"))
				deliver(t, m, snapshotMsg{view: reopened})
				m.Update(runes("r"))
				deliver(t, m, snapshotMsg{view: reopened})
				m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				m.Update(appliedMsg{post: m.draftPost, err: session.ErrSnapshotInterrupted})
				deliver(t, m, snapshotMsg{view: reopened})
				deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
			}
			leaveWorkspaceView(t, m, runes("W"))
			m = openWorkspaceView(t, m.work, reopened)
			deliver(t, m, runes("R"))
			if screen := m.View(); !strings.Contains(screen, "Kept draft 1/1") || !strings.Contains(screen, "Unsent") ||
				strings.Contains(screen, "elsewhere") || change == "failed send" && !strings.Contains(screen, "Unconfirmed") {
				t.Fatalf("wanted exactly the interrupted work:\n%s", screen)
			}
		})
	}
}

func TestWorkspaceKeptWorkAfterDocumentLoss(t *testing.T) {
	w := testWorkspace(t, "https://localhost")
	v := discussion(t, "Visible").view
	v.Actor, v.Instance = &session.Actor{Name: "sam", Role: "editor"}, "login"
	m := openWorkspaceView(t, w, v)
	esc := tea.KeyMsg{Type: tea.KeyEsc}
	for _, keys := range []string{"mE correction", "+Proposal", "vcQuestion"} {
		deliver(t, m, runes(keys))
		v.Revision += "x"
		deliver(t, m, snapshotMsg{view: v})
		deliver(t, m, esc)
	}
	leaveWorkspaceView(t, m, watchedView{err: catalog.ErrUnavailable})
	for _, change := range []string{"instance", "reviewer", "role"} {
		other := v
		actor := *v.Actor
		other.Actor = &actor
		switch change {
		case "instance":
			other.Instance = "replacement"
		case "reviewer":
			actor.Name = "jo"
		case "role":
			actor.Role = "reader"
		}
		m = openWorkspaceView(t, w, other)
		deliver(t, m, runes("R"))
		if !strings.Contains(m.View(), "No kept drafts") {
			t.Fatalf("recovered private drafts under a different %s:\n%s", change, m.View())
		}
		leaveWorkspaceView(t, m, runes("W"))
	}
	m = openWorkspaceView(t, w, v)
	for _, step := range []struct{ keys, text string }{{"R", "Question"}, {"p", "Proposal"}, {"p", "Visible correction"}} {
		deliver(t, m, runes(step.keys))
		if !strings.Contains(m.View(), step.text) {
			t.Fatalf("missing %q after reauthorization:\n%s", step.text, m.View())
		}
	}
	v.Threads = nil
	deliver(t, m, snapshotMsg{view: v})
	if screen := m.View(); strings.Contains(screen, "Visible") || !strings.Contains(screen, "correction") {
		t.Fatalf("read-only viewer retained hidden prefill or lost typed text:\n%s", screen)
	}
	leaveWorkspaceView(t, m, runes("W"))
	_, quit := m.next.Update(queryResult{err: session.ErrAccess})
	requireQuit(t, quit)
	m = openWorkspaceView(t, w, v)
	deliver(t, m, runes("R"))
	if !strings.Contains(m.View(), "No kept drafts") {
		t.Fatalf("revocation retained protected drafts:\n%s", m.View())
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
