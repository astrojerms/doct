package tui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// Each marker contains only the visible message IDs at the last visit.
type threadVisits map[string]map[string]bool

// Profile state is separate from the live selection and from the lifetime of
// a Bubble Tea program (which ends during local editor handoff).
type continuity struct {
	store      *preferences.Terminal
	memoryOnly bool
	visits     threadVisits
	saved      []preferences.Draft
	picker     *draftPicker
	keptDrafts
}

// Work kept with Esc or rescued from an interrupted workspace editor.
// No live editor, action, guard or selection belongs to this collection.
type keptDrafts struct {
	edits  []savedEdit
	kept   []keptDraft // R: read-only text, then reselection candidates by thread.
	parked []keptDraft // Workspace handoffs still available through B alone.
}

type keptDraft struct {
	text    keptText
	record  preferences.Draft
	message bool // An ordinary comment or reply, not an edit or collaboration field.

	// Only the last draft kept with Esc for a target can supply a prefill.
	reselect bool
	thread   string // Empty for a new comment.
	typed    bool   // A typed comment must never prefill a text selection.
	start    int    // Label only; a new comment needs a fresh selection.
}

// Hand off only what the reviewer typed. A failed checkpoint can still
// have an older record's key and digest, even for a different selection.
func (m *model) keepDraft(d *draft) keptDraft {
	k := keptDraft{text: keptText{d.typedText(), d.unconfirmed || m.task != ""}, message: d.messageDraft()}
	// A claimed writer can be between its claim and publishing the
	// uncertainty marker. Its old unmarked checkpoint is not proof.
	if d.store != nil && d.store == m.store && !d.checkpointFailed && d.record.Unconfirmed == k.text.unconfirmed {
		k.record = keptRecord(d.record)
	}
	return k
}

// The checkpoint's digest still binds the entire saved record, including
// the selection. Do not hold its source text in memory across a handoff.
func keptRecord(d preferences.Draft) preferences.Draft {
	d.Start, d.Quote, d.Target = nil, "", artifact.Target{}
	return d
}

// No target, checkpoint, published message or permission to send.
type keptText struct {
	body        string
	unconfirmed bool
}

// Only a deliberate reselection or a newer prefill takes this slot. Never
// promote older text just because the newest version was retired.
func (m *model) takePrefill(thread string, typed bool) (keptDraft, bool) {
	for i := len(m.kept) - 1; i >= 0 && m.kept[i].reselect; i-- {
		if m.kept[i].thread == thread && m.kept[i].typed == typed {
			d := m.kept[i]
			m.kept = slices.Delete(m.kept, i, i+1)
			return d, true
		}
	}
	return keptDraft{}, false
}

func (m *model) addKept(d keptDraft) {
	// Preserve the recovery panel's order and current selection even
	// when a parked checkpoint becomes ineligible during a refresh.
	i := len(m.kept)
	for i > 0 && m.kept[i-1].reselect && (!d.reselect || m.kept[i-1].thread > d.thread) {
		i--
	}
	m.kept = slices.Insert(m.kept, i, d)
	if p := m.panel; p != nil && p.recovery && p.index >= len(m.edits)+i {
		p.index++
	}
}

func (m *model) keptCount() int {
	return len(m.edits) + len(m.kept)
}

type draftPicker struct {
	checking, restoring bool
	index, top          int
}

// Text explicitly kept with Esc belongs to this reviewer, while the
// ability to reselect a target belongs only to the original review.
func (m *model) switchProfile(sameSession bool) {
	p := m.panel
	reading := p != nil && p.recovery
	if !sameSession {
		m.kept = nil
	} else {
		for i := range m.kept {
			m.kept[i] = keptDraft{text: m.kept[i].text, message: m.kept[i].message}
		}
		// Preserve an open R panel's order and selected text. If a
		// deletion-only edit has no typed text left, don't show a neighbor.
		selected := -1
		if reading {
			selected = p.index
		}
		if len(m.edits) > 0 {
			text := make([]keptDraft, 0, m.keptCount())
			for i, edit := range m.edits {
				if body := edit.body; body != "" {
					text = append(text, keptDraft{text: keptText{body, edit.unconfirmed}})
				} else if i == selected {
					m.panel, reading = nil, false
				} else if i < selected {
					p.index--
				}
			}
			m.kept = append(text, m.kept...)
		}
	}
	m.noticeHint = ""
	if m.picker != nil {
		m.notice = "Review changed · B drafts"
	} else if len(m.kept) > 0 && !reading {
		m.notice, m.noticeHint = "Review changed", "Draft kept · R read-only"
	}
	kept := m.kept
	m.bindProfile()
	m.kept = kept
	if reading {
		if len(m.kept) == 0 {
			m.panel = nil
		} else {
			m.drawPanel()
		}
	}
}

func (m *model) bindProfile() {
	if m.work != nil && m.view.Actor != nil {
		m.continuity = continuity{visits: m.work.visitsFor(m.view.DocumentID)}
		return
	}
	m.continuity = continuity{visits: make(threadVisits)}
	if !m.persist || m.view.Actor != nil {
		return
	}
	var err error
	if m.work != nil {
		m.store, err = preferences.OpenWorkspace(m.target, m.view.Instance, m.view.DocumentID, m.author)
	} else {
		m.store, err = preferences.OpenTerminal(m.target, m.view.Instance, m.view.DocumentID, m.author)
	}
	if err != nil {
		m.memoryOnly = true
		return
	}
	m.loadDrafts(m.visits)
}

// A path with a symlink component can start naming another file, including
// while an external editor owns the terminal. Equal bytes and IDs are not
// permission to keep using the old file's private work.
func (m *model) fileChanged() bool {
	if m.work != nil || m.remote || m.store == nil {
		return false
	}
	current, err := preferences.OpenTerminal(m.target, "", m.view.DocumentID, m.author)
	return err != nil || *current != *m.store
}

func (m *model) loadDrafts(visits threadVisits) {
	if m.store == nil {
		return
	}
	drafts, err := m.store.Load(visits)
	if err != nil {
		m.memoryOnly = true
	}
	m.saved = drafts
}

func (m *model) unread(t *session.Thread) bool {
	seen := m.visits[t.ID]
	if seen == nil {
		return true // Even a highlight with no messages can be visited.
	}
	for i := range t.Messages {
		msg := &t.Messages[i]
		if !msg.Deleted && !seen[msg.ID] {
			return true
		}
	}
	return false
}

func (m *model) visit(t *session.Thread) {
	if t == nil || !m.unread(t) {
		return
	}
	seen := make(map[string]bool, len(t.Messages))
	for i := range t.Messages {
		msg := &t.Messages[i]
		if !msg.Deleted {
			seen[msg.ID] = true
		}
	}
	m.visits[t.ID] = seen
	if m.store != nil && m.store.Visit(t.ID, seen) != nil {
		m.memoryOnly = true
	}
}

// Checkpoint each input event, before a signal, handoff or lost response
// can end the program. Never serialize an edit prefill or authenticated data.
func (m *model) checkpoint(d *draft) bool {
	if d.store == nil {
		return false
	}
	if d.Body == "" {
		m.discard(d.store, d.record)
		d.record = preferences.Draft{}
		return true
	}
	d.record.Revision, d.record.Thread, d.record.Target = d.Revision, d.ID, d.Target
	d.record.Start, d.record.Quote, d.record.Body = d.Start, d.Quote, d.Body
	d.record.Unconfirmed = d.unconfirmed
	d.checkpointFailed = d.store.SaveDraft(&d.record) != nil
	if d.checkpointFailed {
		m.memoryOnly = true
		return false
	}
	return true
}

func (m *model) activeQuitDraft() *draft {
	if d := m.draft; d != nil && d.messageDraft() && d.Body != "" {
		return d
	}
	return nil
}

func (m *model) hasActiveQuitCheckpoint(d *draft) bool {
	return !d.checkpointFailed && d.record.Key != "" && d.record.Body == d.Body &&
		d.store != nil && m.store != nil && *d.store == *m.store
}

func (m *model) leaveOrdinaryReview() tea.Cmd {
	m.quitPending = true
	if m.draftPost != nil {
		if m.releaseFencedDraftPost() {
			return m.afterDraftPost(true)
		}
		return nil // A started write or its accepted receipt still needs to settle.
	}
	return m.checkDraftQuit()
}

type draftQuitProof struct {
	store   *preferences.Terminal
	records []preferences.Draft // Exact versions, without copies of the selections.
}

func (p draftQuitProof) matches(saved []preferences.Draft, eligible func(preferences.Draft) bool) bool {
	for _, record := range p.records {
		if !slices.ContainsFunc(saved, func(d preferences.Draft) bool {
			return keptRecord(d) == record && (eligible == nil || eligible(d))
		}) {
			return false
		}
	}
	return true
}

type draftQuitCheck struct {
	draftQuitProof                       // The current review, pinned across its fresh snapshot.
	cancel         context.CancelFunc    // Stops the offscreen check on Escape.
	verified       []offscreenDraftScope // Nil until offscreen checks finish, possibly empty after arrival.
}

func (m *model) checkDraftQuit() tea.Cmd {
	if p := m.panel; p != nil && p.detached != nil && p.detached.body != "" {
		m.warnDraftQuit()
		return nil
	}
	var records []preferences.Draft
	if d := m.activeQuitDraft(); d != nil {
		if !m.hasActiveQuitCheckpoint(d) {
			m.warnDraftQuit()
			return nil
		}
		records = append(records, keptRecord(d.record))
	}
	for _, drafts := range [2][]keptDraft{m.kept, m.parked} {
		for _, kept := range drafts {
			if !kept.message {
				continue
			}
			if kept.record.Key == "" || kept.record.Body != kept.text.body {
				m.warnDraftQuit()
				return nil
			}
			records = append(records, kept.record)
		}
	}
	if len(records) == 0 {
		return m.checkParkedDraftQuit(draftQuitProof{})
	}
	if !m.streaming || m.refreshErr != nil || m.task != "" || m.store == nil || m.fileChanged() {
		m.warnDraftQuit()
		return nil
	}
	// Even without an invalidation, a peer may have changed a target.
	// refresh marks any in-flight read dirty, so only a later read can
	// finish the check. While it runs, input cannot change or post drafts.
	m.quitChecking = &draftQuitCheck{draftQuitProof: draftQuitProof{m.store, records}}
	return m.refresh()
}

func (m *model) finishDraftQuit() tea.Cmd {
	check := m.quitChecking
	// A peer can discard or replace a checkpoint while another snapshot
	// is pending. Recheck all captured versions at the exit decision.
	for _, entry := range check.verified {
		saved, err := entry.store.Load(nil)
		if err != nil || !entry.matches(saved, nil) {
			m.warnOffscreenDraftQuit()
			return nil
		}
	}
	if check.store != nil && !m.currentDraftsRecoverable(check.draftQuitProof) {
		m.warnDraftQuit()
		return nil
	}
	if check.verified == nil {
		return m.checkParkedDraftQuit(check.draftQuitProof)
	}
	m.closeDraftQuit()
	return m.quit()
}

func (m *model) currentDraftsRecoverable(proof draftQuitProof) bool {
	if !m.streaming || m.refreshErr != nil || m.store == nil || *proof.store != *m.store || m.fileChanged() {
		return false
	}
	saved, err := proof.store.Load(nil)
	// Promote copies whose recovery B can no longer verify so cancelling
	// leaves their text available in R without changing an open picker.
	m.recoverParkedFrom(saved)
	// A stale editor must not send, but an exact checkpoint can still be
	// restored if its target (for example, a reopened thread) is current.
	return err == nil && proof.matches(saved, m.eligible)
}

func (m *model) checkParkedDraftQuit(current draftQuitProof) tea.Cmd {
	if cmd, missing := m.checkOffscreenDrafts(current); missing {
		m.warnOffscreenDraftQuit()
		return nil
	} else if cmd != nil {
		return cmd
	}
	m.closeDraftQuit()
	return m.quit()
}

func (m *model) finishOffscreenDraftQuit(msg offscreenDraftResult) tea.Cmd {
	// This client is shared with the visible review. Losing workspace
	// authority still requires revocation if Escape preceded the result.
	if errors.Is(msg.err, session.ErrAccess) {
		return m.unavailable(msg.err)
	}
	if m.quitChecking != msg.check {
		return nil
	}
	if msg.err != nil {
		m.warnOffscreenDraftQuit()
		return nil
	}
	// Ctrl+C can precede the first watch snapshot. If arrive has since
	// adopted a parked scope, its installed view now decides eligibility.
	// Keep the exact versions and the completed checks for all other scopes.
	if msg.current.store == nil && m.view.DocumentID != "" {
		scope := m.draftScope()
		for i := range msg.parked {
			if msg.parked[i].scope == scope {
				msg.current = msg.parked[i].draftQuitProof
				msg.parked = slices.Delete(msg.parked, i, i+1)
				break
			}
		}
	}
	// A watch notification invalidates the current view as soon as refresh
	// schedules a read, even before the command runs. Resume on the last
	// coalesced snapshot without reading the parked documents again.
	msg.check.draftQuitProof, msg.check.verified = msg.current, msg.parked
	if msg.current.store != nil && m.streaming && m.loading {
		return nil
	}
	return m.finishDraftQuit()
}

func (m *model) clearDraftQuitCheck() {
	if check := m.quitChecking; check != nil && check.cancel != nil {
		check.cancel()
	}
	m.quitChecking = nil
}

func (m *model) warnDraftQuit() {
	m.clearDraftQuitCheck()
	m.quitOffscreenWarning = false
	m.resetDraftQuitCode()
}

func (m *model) warnOffscreenDraftQuit() {
	m.warnDraftQuit()
	m.quitOffscreenWarning = true
}

func (m *model) resetDraftQuitCode() {
	m.quitDraftCode = consoleConfirmation{}
	if !m.draftQuitFits() || m.quitCodesIssued == confirmationCodes {
		return
	}
	if m.quitCodesIssued == 0 {
		code := newConsoleConfirmation().code
		if code == "" {
			return
		}
		m.quitCodeSeed, _ = strconv.Atoi(code)
	}
	// Don't let input for a retired prompt answer a later one, even if
	// the terminal returns to the same size.
	code := (m.quitCodeSeed + m.quitCodesIssued) % confirmationCodes
	m.quitCodesIssued++
	m.quitDraftCode.code = fmt.Sprintf("%06d", code)
}

func (m *model) closeDraftQuit() {
	m.clearDraftQuitCheck()
	m.quitPending, m.quitOffscreenWarning = false, false
	m.quitDraftCode = consoleConfirmation{}
	m.inspection++
}

func (m *model) quitDraftKey(k tea.KeyMsg) tea.Cmd {
	if k.Alt || k.Paste {
		return nil
	}
	if k.Type == tea.KeyEsc {
		m.closeDraftQuit()
		if m.nav != nil && m.nav.generation == 0 && m.rendererStarted {
			return m.query()
		}
		return nil
	}
	if m.draftPost != nil || m.quitChecking != nil || k.Type == tea.KeyCtrlC || !m.draftQuitFits() ||
		m.display.size != nil && !m.display.fits(m.width, m.height) {
		return nil
	}
	// The prompt-specific answer is the proof of intent, not a renderer
	// receipt that might be recorded after a key was already read.
	if k.Type != tea.KeyRunes {
		m.quitDraftCode = consoleConfirmation{}
		return nil
	}
	if m.quitDraftCode.acceptRunes(k.Runes) {
		// Do not touch saved drafts: an earlier checkpoint may still
		// belong to this reviewer or have been changed by another TUI.
		return m.quit()
	}
	return nil
}

func (m *model) discard(store *preferences.Terminal, record preferences.Draft) {
	if store == nil || record.Key == "" {
		return
	}
	m.finishDiscard(record, store.Discard(record))
}

func (m *model) finishDiscard(record preferences.Draft, err error) {
	if err != nil {
		if err == preferences.ErrDraftChanged {
			m.notice = "Draft changed · B drafts"
			return
		}
		m.memoryOnly = true
		m.notice = "Could not clear saved draft"
		return
	}
	m.saved = slices.DeleteFunc(m.saved, func(d preferences.Draft) bool { return d.Key == record.Key })
	m.retireKept(record)
}

// Discard removes the checkpoint; restore transfers it to the live editor.
// Remove only that exact version from either recovery path.
func (m *model) retireKept(record preferences.Draft) {
	record = keptRecord(record)
	matches := func(d keptDraft) bool { return d.record == record }
	m.kept = slices.DeleteFunc(m.kept, matches)
	m.parked = slices.DeleteFunc(m.parked, matches)
}

func (m *model) hasKeptCheckpoint(d keptDraft, saved []preferences.Draft) bool {
	return slices.ContainsFunc(saved, func(record preferences.Draft) bool {
		return keptRecord(record) == d.record && m.eligible(record)
	})
}

func (m *model) recoverParked() {
	m.recoverParkedFrom(m.saved)
}

// Defer to B only while it can restore this exact checkpoint. Eligibility
// can change after arrival, including when a different draft is active.
func (m *model) recoverParkedFrom(saved []preferences.Draft) {
	n := len(m.parked)
	m.parked = slices.DeleteFunc(m.parked, func(d keptDraft) bool {
		if m.hasKeptCheckpoint(d, saved) {
			return false
		}
		m.addKept(d)
		return true
	})
	if len(m.parked) != n {
		m.noticeHint = "Draft kept · R read-only"
		if m.panel != nil && m.panel.recovery {
			m.drawPanel()
		}
	}
}

// Data on disk is evidence, never an action. Reconstruct only a comment or
// reply from a verified target, exact range or visible open thread.
func (m *model) eligible(d preferences.Draft) bool {
	return !m.readOnly() && draftTargetCurrent(m.view, m.batch != nil, d)
}

func draftTargetCurrent(v session.View, presentation bool, d preferences.Draft) bool {
	if d.Revision != v.Revision {
		return false
	}
	if !d.Target.IsZero() {
		_, _, ok := artifact.Lookup(v.Artifacts, d.Target)
		return ok && !presentation && d.Thread == "" && d.Start == nil && d.Quote == ""
	}
	if d.Thread != "" {
		return (!presentation || v.Presentation.Finished) && d.Start == nil && d.Quote == "" && replyIndex(v, d.Thread) >= 0
	}
	return !presentation && d.Start != nil && *d.Start >= 0 && *d.Start < len(v.Markdown) && d.Quote != "" &&
		strings.HasPrefix(v.Markdown[*d.Start:], d.Quote)
}

func replyIndex(v session.View, id string) int {
	for i := range v.Threads {
		t := &v.Threads[i]
		if t.ID == id && t.Status == "open" {
			return i
		}
	}
	return -1
}

// B and restore both take a new snapshot, even if the stream hasn't yet
// delivered an invalidation. An already in-flight read cannot satisfy it.
func (m *model) recoverDraft() tea.Cmd {
	if m.syncing || m.readOnly() || m.mark != nil {
		return nil
	}
	m.notice, m.noticeHint = "", ""
	m.picker = &draftPicker{checking: true}
	return m.refresh()
}

func (m *model) finishRecovery() {
	p := m.picker
	if p == nil || !p.checking {
		return
	}
	var selected preferences.Draft
	if p.restoring {
		selected = m.saved[p.index]
	}
	m.loadDrafts(nil)
	m.saved = slices.DeleteFunc(m.saved, func(d preferences.Draft) bool { return !m.eligible(d) })
	m.recoverParked()
	if len(m.saved) == 0 {
		m.picker, m.notice = nil, "No saved drafts"
		return
	}
	if !p.restoring {
		p.checking = false
		return
	}
	m.picker = nil
	if !slices.ContainsFunc(m.saved, func(d preferences.Draft) bool { return reflect.DeepEqual(d, selected) }) {
		m.notice = "Draft changed · B drafts"
		return
	}
	m.restoreDraft(selected)
}

func (m *model) restoreDraft(d preferences.Draft) {
	var a session.Action
	if d.Thread != "" {
		m.showDraftThread(replyIndex(m.view, d.Thread))
		a = m.action("reply")
		a.ID = d.Thread
	} else if !d.Target.IsZero() {
		// Eligibility was rechecked after the review and profile refresh.
		start, end, _ := artifact.Lookup(m.view.Artifacts, d.Target)
		m.seekTarget(start, end)
		a = m.action("comment")
		a.Target = d.Target
	} else {
		// The saved endpoints may have been selected in raw mode. Never
		// round a boundary onto a nearby visible glyph.
		if !m.selectBytes(*d.Start, *d.Start+len(d.Quote)) {
			m.notice = "Cannot display exact selection · B drafts"
			return
		}
		a = m.action("comment")
		a.Start, a.Quote = d.Start, d.Quote
	}
	document := m.view.DocumentID
	a.Body, a.ExpectedDocumentID = d.Body, &document
	// A different checkpoint can have the same thread (or no thread).
	m.retireKept(d)
	m.draft = &draft{Action: a, store: m.store, record: d, restored: true, unconfirmed: d.Unconfirmed}
	if d.Unconfirmed {
		m.notice = "Check review before retry"
	}
}

func (m *model) selectBytes(start, end int) bool {
	for {
		first, ok := m.atByte(start)
		last, found := m.atByte(end - 1)
		if ok && found && cell(m.rows, first).Start == start && cell(m.rows, last).End == end {
			m.mark, m.cursor, m.threads = &first, last, false
			m.trackColumn()
			m.follow()
			return true
		}
		if m.raw {
			return false
		}
		m.raw = true
		m.reflow()
		m.wrapDiscussion()
	}
}

func (m *model) pickerKey(k tea.KeyMsg) tea.Cmd {
	p := m.picker
	if k.Paste {
		return nil
	}
	if k.Type == tea.KeyEsc {
		m.picker = nil
		return nil
	}
	if p.checking || m.syncing {
		return nil
	}
	switch key := k.String(); key {
	case "n", "p":
		delta := 1
		if key == "p" {
			delta = -1
		}
		p.index, p.top = (p.index+delta+len(m.saved))%len(m.saved), 0
	case "d":
		m.picker, m.notice = nil, "Draft discarded"
		m.discard(m.store, m.saved[p.index])
	case "r":
		p.checking, p.restoring = true, true
		return m.refresh()
	default:
		p.top = scroll(key, p.top, max(0, len(m.pickerLines())-max(0, m.height-4)))
	}
	return nil
}

func (m *model) pickerLines() []string {
	d := m.saved[m.picker.index]
	var lines []string
	if d.Unconfirmed {
		lines = wrap(lines, "Unconfirmed · check review before retry", m.width)
	}
	if d.Thread != "" {
		lines = wrap(lines, "Reply to #"+d.Thread, m.width)
	} else if !d.Target.IsZero() {
		for _, detail := range targetDetails(d.Target) {
			lines = wrap(lines, detail, m.width)
		}
	} else {
		lines = wrap(lines, fmt.Sprintf("Comment at byte %d: “%s”", *d.Start, d.Quote), m.width)
	}
	return wrap(lines, d.Body, m.width)
}

func (m *model) pickerView() []string {
	p := m.picker
	if p.checking {
		return []string{"Checking drafts…"}
	}
	lines := m.pickerLines()
	limit := max(0, m.height-4)
	top := min(p.top, max(0, len(lines)-limit))
	header := fmt.Sprintf("Saved draft %d/%d", p.index+1, len(m.saved))
	return append([]string{line(header, m.width)}, lines[top:min(len(lines), top+limit)]...)
}
