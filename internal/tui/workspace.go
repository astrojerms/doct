package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

// RunWorkspace gives each destination a new input reader, program, callback
// queue and immutable binding. Only the scoped client and personal state
// outlive a switch. An old save can finish, but cannot update the new program.
func RunWorkspace(target, author, link string, out io.Writer) error {
	client, err := workspace.Open(target)
	if err != nil {
		return err
	}
	w := &workspaceState{client: client, target: target, author: author}
	defer w.close()
	return run(w.open(link, ""), out)
}

type workspaceState struct {
	client *workspace.Client
	// Program shutdown cancels commands without joining them. Do not close
	// descriptors still in use by a local writer or a watch callback.
	inflight sync.RWMutex
	cleanups sync.WaitGroup

	target, author string
	actor          string
	initialized    bool
	store          *preferences.Terminal
	personal       preferences.Navigation
	visits         map[string]threadVisits // Protected only, keyed by authorized review ID.
	drafts         map[draftScope]keptDrafts
}

// The client pins the login and the workspace fixes the display author.
// Also match the full document-specific actor, including any agent role.
type draftScope struct {
	document, instance, author string
	actor                      session.Actor
}

func (m *model) draftScope() draftScope {
	s := draftScope{document: m.view.DocumentID, instance: m.view.Instance, author: m.author}
	if m.view.Actor != nil {
		s.actor = *m.view.Actor
	}
	return s
}

func (w *workspaceState) close() {
	w.inflight.Lock()
	w.clearPersonal()
	w.client.Close()
	w.inflight.Unlock()
	w.cleanups.Wait()
}

// Register and start the exact discard while accepting the receipt. The
// retiring program may never run its command, so only delivery depends on it.
func (w *workspaceState) startCleanup(discard tea.Cmd) tea.Cmd {
	result := make(chan tea.Msg, 1)
	w.cleanups.Go(func() { result <- discard() })
	return func() tea.Msg { return <-result }
}

type offscreenDraftScope struct {
	scope draftScope
	draftQuitProof
}

// Only checkpoint evidence comes back to Update, never an offscreen view.
type offscreenDraftResult struct {
	check   *draftQuitCheck
	current draftQuitProof
	parked  []offscreenDraftScope
	err     error
}

func (m *model) checkOffscreenDrafts(current draftQuitProof) (cmd tea.Cmd, missing bool) {
	w := m.work
	if w == nil {
		return nil, false
	}
	var pending []offscreenDraftScope
	for scope, drafts := range w.drafts {
		var records []preferences.Draft
		for _, list := range [2][]keptDraft{drafts.kept, drafts.parked} {
			for _, d := range list {
				if !d.message {
					continue
				}
				// Protected work has no disk profile. Do not attempt a
				// document read when we already know B cannot restore it.
				if d.record.Key == "" || d.record.Body != d.text.body ||
					scope.document == "" || scope.actor != (session.Actor{}) || scope.author == "" || scope.author != w.author {
					return nil, true
				}
				records = append(records, d.record)
			}
		}
		if len(records) != 0 {
			pending = append(pending, offscreenDraftScope{scope, draftQuitProof{records: records}})
		}
	}
	if len(pending) == 0 {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(m.ctx, 5*time.Second)
	check := &draftQuitCheck{cancel: cancel}
	m.quitChecking = check
	target := w.target
	return w.request(m.ctx, func() tea.Msg {
		defer cancel()
		err := verifyOffscreenDrafts(ctx, w.client, target, pending)
		return offscreenDraftResult{check, current, pending, err}
	}), false
}

func verifyOffscreenDrafts(ctx context.Context, client *workspace.Client, target string, pending []offscreenDraftScope) error {
	for i := range pending {
		entry := &pending[i]
		if err := ctx.Err(); err != nil {
			return err
		}
		scope := entry.scope
		doc, err := client.Bind(scope.document)
		if err != nil {
			return err
		}
		view, err := doc.Read(ctx)
		if err != nil {
			// On a local binding ErrAccess can come from cancellation
			// or a replaced document ID, not a revoked workspace login.
			if !doc.Remote() && errors.Is(err, session.ErrAccess) {
				return catalog.ErrUnavailable
			}
			return err
		}
		if view.DocumentID != scope.document || view.Instance != scope.instance || view.Actor != nil || view.Presentation != nil {
			return catalog.ErrUnavailable
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		store, err := preferences.OpenWorkspace(target, scope.instance, scope.document, scope.author)
		if err != nil {
			return err
		}
		saved, err := store.Load(nil)
		if err != nil {
			return err
		}
		if !entry.matches(saved, func(d preferences.Draft) bool { return draftTargetCurrent(view, false, d) }) {
			return preferences.ErrDraftChanged
		}
		entry.store = store
	}
	return ctx.Err()
}

func (drafts keptDrafts) hasMessageDrafts() bool {
	message := func(d keptDraft) bool { return d.message }
	return slices.ContainsFunc(drafts.kept, message) || slices.ContainsFunc(drafts.parked, message)
}

func (w *workspaceState) clearPersonal() {
	for _, visits := range w.visits {
		clear(visits)
	}
	w.visits, w.personal, w.actor = nil, preferences.Navigation{}, ""
	w.drafts = nil
}

// The client pins the login across programs. Only attach markers after
// authorizing this document, and retain at most one workspace's reviews.
func (w *workspaceState) visitsFor(id string) threadVisits {
	if visits := w.visits[id]; visits != nil {
		return visits
	}
	visits := make(threadVisits)
	if w.visits == nil {
		w.visits = make(map[string]threadVisits)
	}
	if len(w.visits) < project.MaxDocuments {
		w.visits[id] = visits
	}
	return visits
}

func (w *workspaceState) request(ctx context.Context, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		w.inflight.RLock()
		defer w.inflight.RUnlock()
		if ctx.Err() != nil {
			return nil
		}
		return cmd()
	}
}

func (w *workspaceState) profile(instance string, actor *session.Actor) error {
	if w.initialized {
		return nil // The client pins live instance and identity across bindings.
	}
	w.initialized = true
	if actor != nil {
		w.actor, w.author = actor.Name, ""
		return nil // No protected profile ever touches disk.
	}
	if w.author == "" {
		name, err := preferences.Author()
		if err != nil {
			return err
		}
		if name == "" {
			name = "local"
		}
		w.author = name
	}
	if len(w.author) > catalog.MaxFieldBytes {
		return errors.New("workspace author exceeds 4096 bytes")
	}
	store, err := preferences.OpenWorkspace(w.target, instance, "", w.author)
	if err == nil {
		if n, err := store.Navigation(); err == nil {
			w.personal, w.store = n, store
		}
	}
	return nil
}

func (w *workspaceState) remember(fragment string, bookmark, remove bool) {
	if w.store != nil {
		if n, err := w.store.ChangeNavigation(fragment, bookmark, remove); err == nil {
			w.personal = n
			return
		}
		w.store = nil
	}
	w.personal.Change(fragment, bookmark, remove)
}

func (w *workspaceState) open(fragment, notice string) *model {
	m := newModel(context.Background(), w.target, w.author)
	m.work = w
	if fragment != "" {
		t, err := catalog.Parse(fragment)
		if err != nil {
			notice = "Invalid link"
		} else if doc, err := w.client.Bind(t.DocumentID); err == nil {
			m.bound, m.launch = doc, t
			return m
		} else {
			notice = "Unavailable"
		}
	}
	m.nav, m.notice = &navigator{mode: treeMode}, notice
	return m
}

func (m *model) handoff(fragment, notice string) tea.Cmd {
	return m.leaveDocument(fragment, notice, false)
}

func (m *model) leaveDocument(fragment, notice string, interrupted bool) tea.Cmd {
	// Retiring this program drops late worker results. A worker still
	// waiting to post must not claim the write after its draft is parked.
	if m.fenceDraftPost() {
		m.task = ""
	}
	// Ctrl-W parks local/open comments and replies only. On document
	// loss also rescue typed text from editors without checkpoints.
	if d := m.draft; d != nil && m.view.Actor == nil && (interrupted || d.Op == "comment" || d.Op == "reply") {
		if kept := m.keepDraft(d); kept.text.body != "" {
			m.parked = append(m.parked, kept)
		}
	}
	hasMessageDrafts := m.keptDrafts.hasMessageDrafts()
	if m.keptCount() != 0 || len(m.parked) != 0 {
		if m.work.drafts == nil {
			m.work.drafts = make(map[draftScope]keptDrafts)
		}
		m.work.drafts[m.draftScope()] = m.keptDrafts
		m.keptDrafts = keptDrafts{}
	}
	m.next = m.work.open(fragment, notice)
	if interrupted && m.quitPending {
		// Do not retain the unavailable view. If it owned a draft, this
		// failure already disproves recovery; otherwise continue checking
		// the other parked scopes from the navigator.
		m.next.quitPending = true
		if hasMessageDrafts || m.quitOffscreenWarning {
			m.next.warnOffscreenDraftQuit()
		}
	}
	return m.quit()
}

func (m *model) unavailable(err error) tea.Cmd {
	if errors.Is(err, session.ErrAccess) {
		return m.fail(errors.New("Workspace access lost"))
	}
	if m.bound != nil {
		id := m.bound.DocumentID()
		clear(m.work.visits[id])
		delete(m.work.visits, id)
	}
	return m.leaveDocument("", "Unavailable", true)
}

type watchedView struct {
	view session.View
	err  error
}

func (m *model) watchDocument() tea.Cmd {
	ctx, doc, send := m.ctx, m.bound, m.send
	return m.work.request(ctx, func() tea.Msg {
		err := doc.Watch(ctx, func(v session.View, err error) {
			send(watchedView{v, err})
		})
		return stoppedMsg{err}
	})
}

// Resolve against the first authorized watch snapshot, not a query row or a
// stored label. There is no default thread or approximate range on failure.
func (m *model) arrive(v session.View) tea.Cmd {
	t, err := catalog.Resolve(v, m.launch)
	if err != nil {
		// A missing target in an authorized view isn't loss of the review.
		if errors.Is(err, catalog.ErrInvalidLink) {
			return m.handoff("", "Invalid link")
		}
		if errors.Is(err, session.ErrStale) {
			return m.handoff("", "Stale passage")
		}
		return m.handoff("", "Unavailable")
	}
	if err := m.work.profile(v.Instance, v.Actor); err != nil {
		return m.fail(err)
	}
	m.launch = catalog.Target{}
	m.author = m.work.author
	m.streaming, m.syncing = true, false
	m.find.anyStatus = t.ThreadID != ""
	m.install(v)
	switch t.Kind {
	case "thread", "message":
		m.selectThread(m.threadIndex(t.ThreadID), messageFocus{id: t.MessageID})
		m.threads = true
		m.cycle(0)
		m.notice = "Thread #" + t.ThreadID
		if t.Kind == "message" {
			m.notice = "Message #" + t.MessageID
		}
	case "passage":
		if !m.selectBytes(t.Start, t.End) {
			return m.handoff("", "Cannot display exact passage")
		}
		m.notice = fmt.Sprintf("Passage bytes [%d,%d)", t.Start, t.End)
	}
	ref, _ := (catalog.Target{Kind: "document", DocumentID: v.DocumentID}).Fragment()
	m.work.remember(ref, false, false)
	// Move, don't copy: consuming or discarding a draft must retire it
	// even if another switch immediately follows.
	scope := m.draftScope()
	m.keptDrafts = m.work.drafts[scope]
	delete(m.work.drafts, scope)
	m.recoverParked()
	return nil
}

func (m *model) followLink(text string) tea.Cmd {
	if text == "" {
		m.notice = "Invalid link"
		return nil
	}
	return m.handoff(text, "")
}

func (m *model) promptLink(body string) {
	d := &findDialog{mode: "F", label: "Follow link"}
	// Deliberately offer just standalone fragments, never URL suffixes or
	// executable Markdown. The reviewer can edit or paste before Enter.
	for word := range strings.FieldsSeq(body) {
		if strings.HasPrefix(word, "#") {
			if _, err := catalog.Parse(word); err == nil {
				d.text = word
				break
			}
		}
	}
	m.find.dialog = d
}

type shareRequest struct {
	target   catalog.Target
	bookmark bool
}

func (m *model) shareTarget(key, message string) tea.Cmd {
	if m.syncing {
		return nil
	}
	t := catalog.Target{Kind: "document", DocumentID: m.view.DocumentID}
	switch {
	case message != "":
		t.Kind, t.ThreadID, t.MessageID = "message", m.current().ID, message
	case m.mark != nil:
		start, end, err := m.rows.Range(m.mark.row, m.mark.col, m.cursor.row, m.cursor.col)
		if err != nil {
			m.notice = err.Error()
			return nil
		}
		t.Kind, t.Revision, t.Start, t.End = "passage", m.view.Revision, start, end
	case m.threads:
		if m.current() == nil {
			m.notice = "No thread selected"
			return nil
		}
		t.Kind, t.ThreadID = "thread", m.current().ID
	}
	m.share = &shareRequest{target: t, bookmark: key == "b"}
	return m.refresh()
}

func (m *model) finishShare() {
	s := m.share
	m.share = nil
	fragment, err := catalog.Link(m.view, s.target)
	if err != nil {
		m.notice = "Unavailable link"
		if errors.Is(err, session.ErrStale) {
			m.notice = "Stale passage"
		}
		return
	}
	if s.bookmark {
		m.work.remember(fragment, true, false)
		m.notice = "Bookmarked " + s.target.Kind
		return
	}
	if m.panel == nil {
		m.panel = &discussionPanel{}
	}
	m.panel.link, m.panel.top = fragment, 0
	m.drawPanel()
}
