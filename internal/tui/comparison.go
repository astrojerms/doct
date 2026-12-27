package tui

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// comparisonState is a separate, read-only panel. It never changes the
// document rows, cursor, selection, focus, draft or discussion. A local path
// compares the reviewer's durable pass; a connected session only its live pass.
type comparisonState struct {
	gen                   uint64
	shown, loading, local bool
	outdated, raw, full   bool
	index, top            int
	pinned                []string
	body                  comparisonBody
	anchors               []int
	err, problem          string
	before, after         string // after is the inspected current side
	afterRevision         string
	edits                 []revision.InlineEdit
	touched               revision.Touched
	images                []revision.ImageChange
	imagesLimited         bool
	baseline              revision.Baseline
	origin                []string
	added, changed        []revision.RecordChange
	work                  []session.WorkGroup
	round                 *revision.Round // local only: the mark guard's observation
	scope                 passBinding     // the reviewer and review this panel belongs to

	confirm     string // mark, save or restore
	dialogTop   int
	consoleCode string
	typed       int
	markAfter   bool
	marking     bool
	entry       *string // a pass code being typed, never echoed
	saving      *pendingSave
	candidate   *livePass
}

type roundMsg struct {
	gen    uint64
	round  revision.Round
	err    error
	resume bool
	top    int
}

type markedMsg struct {
	gen    uint64
	marked revision.Marked
	err    error
}

func (m *model) localPath() bool {
	return !m.remote && m.work == nil
}

// The panel can open over an unsent draft: its state stays in place and
// typing resumes in the editor once the panel closes.
func (m *model) canCompare() bool {
	return !m.inputBusy() && m.view.Revision != "" && len(m.rows) > 0 && m.panel == nil && m.picker == nil &&
		m.find.dialog == nil && m.targets == nil && !m.presence.open && !m.help && m.nav == nil &&
		m.savedOp == "" && (m.batch == nil || !m.batch.preview && m.batch.prompt == "" && m.batch.locked == "" && !m.batch.unavailable)
}

func (m *model) openCompare(mark bool) tea.Cmd {
	if mark && !m.localPath() {
		m.notice = "Mark reviewed is local only · O compare with a pass kept for this session"
		return nil
	}
	if c := m.compare; c != nil {
		c.shown = true
		if c.local {
			// The document watcher doesn't cover the private pass or history.
			c.markAfter = mark
			return m.inspect()
		}
		m.layoutCompare()
		return nil
	}
	if m.localPath() && !revision.ValidRoundHandle(m.author) {
		m.notice = "Set a reviewer handle with A to compare · letters, digits, _ . -"
		return nil
	}
	m.compare = &comparisonState{shown: true, local: m.localPath(), markAfter: mark, scope: m.passBinding()}
	return m.inspect()
}

// inspect starts a new observation. Only an explicit request recomputes.
func (m *model) inspect() tea.Cmd {
	c := m.compare
	m.compareGen++
	c.gen = m.compareGen
	var guard string
	if c.round != nil {
		guard = c.round.Guard
	}
	baseline, top := c.baseline, c.top
	c.loading, c.outdated, c.err, c.problem, c.confirm, c.round = true, false, "", "", "", nil
	c.before, c.after, c.afterRevision = "", "", ""
	c.edits, c.touched, c.images, c.imagesLimited = nil, revision.Touched{}, nil, false
	c.added, c.changed, c.work = nil, nil, nil
	if !c.local {
		m.connectedComparison()
		return nil
	}
	m.layoutCompare()
	gen := c.gen
	opts := revision.RoundOptions{Options: revision.Options{Path: m.target}, Handle: m.author, Images: m.images}
	return func() tea.Msg {
		r, err := revision.InspectRound(opts)
		// A ledger can still list the same entry IDs when the selected
		// payload fails verification. Check the baseline as well as the guard.
		resume := r.Guard == guard && r.Baseline == baseline
		return roundMsg{gen, r, err, resume, top}
	}
}

func (m *model) installRound(msg roundMsg) tea.Cmd {
	c := m.compare
	if c == nil || c.gen != msg.gen {
		return nil
	}
	c.loading = false
	if msg.err != nil {
		c.err, c.markAfter = msg.err.Error(), false
		m.layoutCompare()
		return nil
	}
	r := msg.round
	if !r.SameLocation() {
		m.dropComparison()
		return nil
	}
	c.round, c.baseline = &r, r.Baseline
	c.origin = []string{"Pass: durable · doct round --as " + r.Handle}
	c.after, c.afterRevision = string(r.Current.Markdown), r.Revision
	c.work, c.added, c.changed = r.Work, r.New, r.Changed
	if cmp := r.Comparison; cmp != nil && r.Baseline.State == "available" {
		c.before = string(cmp.Before.Markdown)
		c.edits, c.touched = cmp.Inline, cmp.Touched
		c.images, c.imagesLimited = cmp.ImageChanges, cmp.ImageChangesLimited
	}
	if !msg.resume {
		c.index, c.full = 0, false
	}
	m.layoutCompare()
	if msg.resume {
		c.top = min(msg.top, m.lastComparePage())
	}
	if c.markAfter {
		c.markAfter = false
		return m.startMark()
	}
	return nil
}

// A connected comparison holds nothing but the live pass and the snapshot
// already displayed. Nothing is requested from the listener.
func (m *model) connectedComparison() {
	c := m.compare
	c.loading, c.err = false, ""
	switch p := m.livePass(); {
	case p != nil:
		var err error
		c.added, c.changed, err = p.records.Classify(reviewThreads(m.view))
		if err != nil {
			c.err = err.Error()
			c.baseline, c.edits, c.afterRevision = revision.Baseline{}, nil, ""
			m.layoutCompare()
			return
		}
		c.baseline = revision.Baseline{State: "available", Revision: p.revision}
		c.before = p.markdown
		_, c.edits = revision.Changes([]byte(p.markdown), []byte(m.view.Markdown))
		if markdown.IsDocument(m.view.Path) {
			c.touched = revision.TouchedSections([]byte(p.markdown), []byte(m.view.Markdown), c.edits)
		}
		c.origin = m.live.labels()
	case m.live.failed:
		c.baseline = revision.Baseline{State: "unavailable", Reason: "restore failed · check code, reviewer and review"}
		c.origin = []string{"Pass: none for this session · nothing substituted"}
	default:
		c.baseline = revision.Baseline{State: "missing"}
		c.origin = []string{"Pass: none · K keeps one for this session only"}
	}
	if c.baseline.State != "available" {
		c.before, c.edits, c.touched = "", nil, revision.Touched{}
		c.added, c.changed = nil, nil
	}
	c.after, c.afterRevision = m.view.Markdown, m.view.Revision
	c.work = session.Work(m.view)
	c.index = min(c.index, max(0, len(c.edits)-1))
	m.layoutCompare()
}

// An identical view can belong to a copy of the directory. Drop the open
// panel even on an idle refresh. A closed local panel always reinspects.
func (m *model) checkComparisonLocation() {
	if c := m.compare; c != nil && c.shown && c.round != nil && !c.round.SameLocation() {
		m.dropComparison()
	}
}

// A refresh never recomputes an open comparison. It only says the shown
// current side is no longer today's. A changed scope discards everything.
func (m *model) refreshComparison(changed bool) {
	scope := m.passBinding()
	if m.compare != nil && m.compare.scope != scope || m.live != (liveState{}) && m.live.bound != scope {
		m.dropComparison()
		return
	}
	if c := m.compare; c != nil && (c.shown || !c.local) && changed && !c.outdated {
		c.outdated = true
		m.layoutCompare()
	}
}

// clearComparison forgets the panel, both rendered sides and any live pass
// or saved-pass handle, and ignores any inspection or mark still in flight.
func (m *model) clearComparison() {
	m.compare, m.live = nil, liveState{}
	m.compareGen++
}

// dropComparison runs on any change of reviewer, listener, access, document
// or presentation, even one that is later undone. A connected panel that was
// showing reopens with no pass; a local one must be inspected again.
func (m *model) dropComparison() {
	c := m.compare
	m.clearComparison()
	if c == nil || !c.shown {
		return
	}
	if c.local {
		m.notice = "Comparison closed · reviewer or review changed · O to inspect again"
		return
	}
	m.compare = &comparisonState{shown: true, scope: m.passBinding()}
	m.connectedComparison()
}

func shortRevision(r string) string {
	if d, ok := strings.CutPrefix(r, "sha256:"); ok && len(d) > 12 {
		return "sha256:" + d[:12]
	}
	return r
}

func sectionNames(sections []insight.Section) string {
	names := make([]string, len(sections))
	for i, s := range sections {
		if s.ID == "preamble" {
			names[i] = "preamble"
		} else {
			names[i] = fmt.Sprintf("%s %s @%d", strings.Repeat("#", s.Level), s.Heading, s.Start)
		}
	}
	return strings.Join(names, " · ")
}

// The baseline, pass origin and outdated state stay pinned above the
// scrolled changes, so no change is ever read without them.
func (m *model) compareHeader() (pinned, rest []string) {
	c := m.compare
	var lines []string
	add := func(s string) { lines = wrap(lines, s, m.width) }
	switch {
	case c.loading:
		add("Inspecting…")
		return lines, nil
	case c.err != "":
		add("Cannot inspect · " + c.err)
		add("u try again · Esc back")
		return lines, nil
	}
	if c.outdated {
		lines = wrapStyled(lines, accentStyle, "Outdated · u to recompute · the file or discussion changed", m.width)
	}
	b := "Baseline: " + c.baseline.State
	if c.baseline.Reason != "" {
		b += " · " + c.baseline.Reason
	}
	add(b)
	for _, o := range c.origin {
		add(o)
	}
	pinned, lines = lines, nil
	if c.baseline.State != "available" {
		add("Full current document " + shortRevision(c.afterRevision) + " · all remaining work below")
		return pinned, lines
	}
	add(fmt.Sprintf("Before: pass %s · After: current %s", shortRevision(c.baseline.Revision), shortRevision(c.afterRevision)))
	add(fmt.Sprintf("%d source changes · %d new · %d changed discussion records", len(c.edits), len(c.added), len(c.changed)))
	if c.touched.BeforeLimited {
		add("Sections before: not listed (outline limit)")
	} else if len(c.touched.Before) != 0 {
		add("Sections before: " + sectionNames(c.touched.Before))
	}
	if c.touched.AfterLimited {
		add("Sections after: not listed (outline limit)")
	} else if len(c.touched.After) != 0 {
		add("Sections after: " + sectionNames(c.touched.After))
	}
	for _, img := range c.images {
		if img.Change != "unchanged" {
			add(fmt.Sprintf("Image %s · %s", img.Path, img.Change))
		}
	}
	if c.imagesLimited {
		add("Image comparison limited · not every image was compared")
	}
	if c.full {
		add("Full current document · F back to changes")
	}
	return pinned, lines
}

// A save changes only the pinned pass label. Reflow the header without
// rendering the document again or jumping away from the inspected text.
func (m *model) layoutCompareHeader() int {
	c := m.compare
	var head []string
	c.pinned, head = m.compareHeader()
	if n := m.pinnedRows(); n < len(c.pinned) {
		head = append(c.pinned[n:], head...)
	}
	if !c.loading && c.err == "" {
		head = append(head, "")
	}
	delta := len(head) - len(c.body.head)
	c.body.head = head
	for i := range c.anchors {
		c.anchors[i] += delta
	}
	return delta
}

func discussionChange(kind string, r revision.RecordChange) string {
	outcome := ""
	if r.Kind == "suggestion" {
		outcome = " · " + outcomeLabel(r.Status, r.AppliedRevision)
	}
	return fmt.Sprintf("%s %s %q%s · thread %q", kind, r.Kind, r.ID, outcome, r.ThreadID)
}

func (m *model) layoutCompare() {
	c := m.compare
	if c == nil {
		return
	}
	if c.confirm != "" {
		m.beginCompareDialog(c.confirm)
	}
	c.anchors = nil
	if c.loading || c.err != "" {
		c.body, c.top = comparisonBody{}, 0
		m.layoutCompareHeader()
		return
	}
	var body comparisonBody
	switch {
	case c.baseline.State == "available" && !c.full && len(c.edits) == 0:
		body.lines = []string{"No source changes since the pass"}
	case c.baseline.State == "available" && !c.full && (c.raw || !markdown.IsDocument(m.view.Path)):
		body = rawComparison(c.before, c.after, c.edits, m.width)
	case c.baseline.State == "available" && !c.full:
		body = renderComparison(c.before, c.after, c.edits, m.width)
	default:
		for _, row := range layoutPage(m.view.Path, c.after, m.width, c.raw, true, nil) {
			body.lines = append(body.lines, paintCells(row.Cells, cellStyle))
		}
	}
	var tail []string
	if c.baseline.State == "available" && len(c.added)+len(c.changed) != 0 {
		tail = append(tail, "")
		tail = wrapStyled(tail, title, "Discussion since the pass", m.width)
		for _, r := range c.added {
			tail = wrap(tail, discussionChange("new", r), m.width)
		}
		for _, r := range c.changed {
			tail = wrap(tail, discussionChange("changed", r), m.width)
		}
	}
	tail = append(tail, "")
	tail = wrapStyled(tail, title, "Remaining work · w to open", m.width)
	if len(c.work) == 0 {
		tail = wrap(tail, "No remaining work", m.width)
	}
	for _, g := range c.work {
		tail = wrap(tail, fmt.Sprintf("Thread %q · %s · %s", g.ThreadID, g.Status, g.Placement), m.width)
		for _, w := range g.Items {
			text := "  " + w.Kind
			for _, part := range []struct{ name, id string }{{"message", w.MessageID}, {"report", w.AddressID}, {"proposal", w.SuggestionID}} {
				if part.id != "" {
					text += fmt.Sprintf(" · %s %q", part.name, part.id)
				}
			}
			if w.Reason != "" {
				text += " · " + w.Reason
			}
			tail = wrap(tail, text, m.width)
		}
		for _, d := range g.Decided {
			text := fmt.Sprintf("  decided · proposal %q · %s", d.SuggestionID, outcomeLabel(d.Status, d.AppliedRevision))
			tail = wrap(tail, text, m.width)
		}
	}
	c.body, c.anchors = body.withMargins(nil, tail), body.anchors
	m.layoutCompareHeader()
	// Inspection bounds the selected edit. Full view has no change anchors.
	if len(c.anchors) != 0 {
		c.top = c.anchors[c.index]
	}
	c.top = min(c.top, m.lastComparePage())
}

// At most half of a short panel is pinned; the rest always scrolls.
func (m *model) pinnedRows() int {
	return min(len(m.compare.pinned), max(0, m.height-4)/2)
}

func (m *model) compareHeight() int { return max(0, m.height-4-m.pinnedRows()) }

func (m *model) lastComparePage() int {
	return max(0, m.compare.body.len()-m.compareHeight())
}

func (m *model) compareTitle() string {
	c := m.compare
	switch {
	case c.confirm == "mark":
		return "Mark reviewed?"
	case c.confirm == "save":
		return "Save comparison pass?"
	case c.confirm == "restore":
		return "Restore comparison pass?"
	case c.entry != nil:
		return "Restore comparison pass"
	}
	t := "Comparison"
	if len(c.anchors) != 0 && !c.full {
		t += fmt.Sprintf(" · Change %d/%d", c.index+1, len(c.anchors))
	}
	return t
}

func (m *model) compareScreen() string {
	c := m.compare
	lines := []string{m.banner(), heading(m.compareTitle(), m.width, true, false)}
	var status, hint string
	if c.confirm != "" || c.entry != nil {
		body := m.compareDialog()
		top := 0
		if c.confirm != "" {
			top = c.dialogTop
		}
		end := min(len(body), top+max(0, m.height-4))
		lines = append(lines, body[top:end]...)
		lines[0], status, hint = m.comparePrompt(lines[0], top, end, len(body))
	} else {
		lines = append(lines, c.pinned[:m.pinnedRows()]...)
		lines = c.body.appendRows(lines, c.top, min(c.body.len(), c.top+m.compareHeight()))
		status, hint = m.compareFooter()
	}
	if c.outdated && m.pinnedRows() == 0 {
		hint = "Outdated · Esc back"
	}
	for len(lines) < m.height-2 {
		lines = append(lines, "")
	}
	lines = append(lines, surface(statusStyle, line(status, m.width), m.width), surface(hintStyle, line(hint, m.width), m.width))
	return strings.Join(lines[len(lines)-m.height:], "\n")
}

func (m *model) compareDialog() []string {
	c := m.compare
	var lines []string
	add := func(s string) { lines = wrap(lines, s, m.width) }
	switch {
	case c.confirm == "mark" && c.outdated:
		add("Outdated · the file or discussion changed")
	case c.confirm == "mark":
		add("As " + c.round.Handle)
		add("Revision " + c.afterRevision)
		add(fmt.Sprintf("%d visible discussion records · %d threads with remaining work", c.round.VisibleRecords, len(c.work)))
		add("Records this source, its images and discussion state as your personal pass. Nothing is resolved, approved or shared.")
	case c.confirm == "save":
		add("Pass code: " + c.saving.code)
		add("Keep this code separately. It is shown only now and restores this pass on this profile.")
		add("Saves the pass Markdown, revision and discussion fingerprints, encrypted. No images, guards, messages or drafts.")
	case c.confirm == "restore":
		p := c.candidate
		add("Saved " + c.saving.timestamp() + " on origin " + c.saving.origin)
		if p.otherListener {
			add("Saved on another listener · confirm before use")
		}
		add("Revision " + p.revision)
		add("Current images not verified against the pass")
	case c.entry != nil:
		add("Pass code: " + strings.Repeat("•", min(len(*c.entry), 43)))
		add("Type or paste the code shown when the pass was saved")
	}
	if c.problem != "" {
		add(c.problem)
	}
	return lines
}

func (m *model) comparePrompt(banner string, top, end, total int) (string, string, string) {
	c := m.compare
	switch {
	case c.marking:
		return banner, "Marking…", ""
	case c.entry != nil:
		return banner, c.problem, "Enter restore · Ctrl+U clear · Esc cancel"
	case c.confirm == "mark" && c.outdated:
		return banner, "Outdated · inspect again before marking", "Esc back"
	case m.display.failed.Load():
		return banner, "Display failed · reopen review", "Esc cancel"
	case m.width < 25 || m.height < 6:
		return banner, "", "Need 25×6 · Esc cancel"
	case m.console != nil && c.consoleCode == "":
		return banner, "Confirmation expired", "Esc cancel"
	}
	// Only a completed, contiguous inspection can confirm. The reader
	// captures this receipt before dispatching any keys.
	confirm, hint := 0, "Space next · Esc cancel"
	if end == total && top <= m.display.Load().prefix(m.inspection) {
		confirm, hint = 1, "y confirm · Esc cancel"
		if m.console != nil {
			hint = "Type " + c.consoleCode + " · Esc cancel"
		}
	}
	return fmt.Sprintf(frameFormat, m.inspection, m.width, m.height, top, end, confirm) + banner, "", hint
}

func (m *model) compareFooter() (string, string) {
	c := m.compare
	if m.console != nil && m.console.stopped {
		return m.notice, "Esc to resume · Text entry blocked · Ctrl+C quit"
	}
	status := m.notice
	if status == "" {
		status = c.problem
	}
	hint := "u recompute · w work · j/k scroll"
	if m.draft != nil || m.mark != nil || m.questions != nil {
		hint = "u recompute · j/k scroll"
		if status == "" {
			status = "n/p change · t raw · F full · Esc back to draft or selection"
		}
	} else if status == "" {
		status = "n/p change · t raw · F full · Enter go to · Esc back"
	}
	switch {
	case c.local:
		hint = "M mark reviewed · " + hint
	case m.canSavePass():
		hint = "K keep · S save · R restore · X discard · " + hint
	default:
		hint = "K keep · X discard · " + hint
	}
	return status, hint
}

// Opening or reflowing a prompt invalidates all earlier display receipts.
func (m *model) beginCompareDialog(kind string) {
	c := m.compare
	m.inspection++
	c.confirm, c.dialogTop = kind, 0
	if m.console != nil {
		// Native keys don't carry read boundaries. As for proposal
		// decisions, require the answer printed for this prompt.
		c.consoleCode, c.typed = "", 0
		if n, err := rand.Int(rand.Reader, big.NewInt(1_000_000)); err == nil {
			c.consoleCode = fmt.Sprintf("%06d", n)
		}
	}
}

func (m *model) compareKey(event inputKey) tea.Cmd {
	c, k := m.compare, event.KeyMsg
	if c.marking {
		return nil
	}
	if c.entry != nil {
		return m.passCodeKey(k)
	}
	if k.Paste {
		return nil
	}
	if c.confirm != "" {
		return m.compareDialogKey(k.String())
	}
	if k.Type == tea.KeyRunes {
		for i, r := range k.Runes {
			cmd := m.compareCommand(string(r))
			if r == 'R' {
				// Restore claims the rest of this read as code, not
				// commands, even when the code field couldn't open.
				if c.entry == nil {
					event.last.stopped = true
				} else if i+1 < len(k.Runes) {
					k.Runes = k.Runes[i+1:]
					return m.passCodeKey(k)
				}
				return nil
			}
			if cmd != nil || m.quitPending || m.compare == nil || !c.shown || c.confirm != "" {
				return cmd
			}
		}
		return nil
	}
	return m.compareCommand(k.String())
}

func (m *model) compareDialogKey(key string) tea.Cmd {
	c := m.compare
	m.notice = ""
	switch {
	case key == "esc":
		if c.confirm == "mark" {
			m.notice = "Cancelled · nothing recorded"
		}
		c.confirm, c.saving, c.candidate, c.problem = "", nil, nil, ""
	case key == "y":
		if c.confirm == "mark" && c.outdated {
			c.confirm = ""
			m.notice = "Outdated · u to inspect the new state before marking"
		} else if m.console == nil && m.decisionDisplayed() {
			return m.confirmCompare()
		}
	case m.console != nil && len(key) == 1 && key[0] >= '0' && key[0] <= '9':
		if !m.decisionDisplayed() || c.consoleCode == "" || key[0] != c.consoleCode[c.typed] {
			c.consoleCode = ""
			return nil
		}
		c.typed++
		if c.typed == len(c.consoleCode) {
			return m.confirmCompare()
		}
	default:
		last := max(0, len(m.compareDialog())-max(0, m.height-4))
		if key == " " || key == "space" || key == "pgdown" {
			c.dialogTop = min(last, m.keyFrame.prefix(m.inspection))
		} else {
			c.dialogTop = scroll(key, c.dialogTop, last)
		}
	}
	return nil
}

func (m *model) compareCommand(key string) tea.Cmd {
	c := m.compare
	if key == "q" {
		return m.leaveReview()
	}
	m.notice, c.problem = "", ""
	if (key == "enter" || key == "w") && (m.draft != nil || m.mark != nil || m.questions != nil) {
		m.notice = "Esc back · finish the draft or selection before navigating"
		return nil
	}
	switch key {
	case "esc", "O", "f6":
		c.shown, c.markAfter = false, false
	case "n", "right", "p", "left":
		if n := len(c.anchors); n != 0 && !c.full {
			delta := 1
			if key == "p" || key == "left" {
				delta = -1
			}
			c.index = (c.index + n + delta) % n
			c.top = min(c.anchors[c.index], m.lastComparePage())
		}
	case "t":
		c.raw = !c.raw
		m.layoutCompare()
	case "F":
		c.full = !c.full
		c.top = 0
		m.layoutCompare()
	case "u":
		return m.inspect()
	case "enter":
		m.goToChange()
	case "w":
		c.shown = false
		m.openActivity("Work")
	case "M":
		return m.startMark()
	case "K", "S", "R", "X":
		m.livePassKey(key)
	case " ", "space", "pgdown":
		c.top = min(m.lastComparePage(), c.top+max(1, m.compareHeight()))
	case "pgup":
		c.top = max(0, c.top-max(1, m.compareHeight()))
	default:
		c.top = scroll(key, c.top, m.lastComparePage())
	}
	return nil
}

func (m *model) goToChange() {
	c := m.compare
	switch {
	case c.baseline.State != "available" || len(c.edits) == 0 || c.full:
		m.notice = "No change selected"
		return
	case c.outdated || c.afterRevision != m.view.Revision:
		m.notice = "Outdated · u to recompute before going to the document"
		return
	}
	e := c.edits[c.index]
	c.shown = false
	m.showRange(e.After.Start, e.After.End)
	m.notice = fmt.Sprintf("Change %d/%d · %s · bytes [%d,%d) · O back to comparison", c.index+1, len(c.edits), e.Kind, e.After.Start, e.After.End)
}

func (m *model) startMark() tea.Cmd {
	c := m.compare
	switch {
	case !c.local:
		m.notice = "Mark reviewed is local only"
	case c.loading:
		c.markAfter = true
	case c.round == nil:
		m.notice = "Nothing inspected · u to inspect again"
	case c.outdated || c.afterRevision != m.view.Revision:
		m.notice = "Outdated · u to inspect the new state before marking"
	default:
		m.beginCompareDialog("mark")
	}
	return nil
}

func (m *model) confirmCompare() tea.Cmd {
	c := m.compare
	switch c.confirm {
	case "mark":
		c.marking = true
		gen, guard := c.gen, c.round.Guard
		opts := revision.RoundOptions{Options: revision.Options{Path: m.target}, Handle: m.author, Images: m.images}
		return func() tea.Msg {
			mk, err := revision.MarkReviewed(opts, guard)
			return markedMsg{gen, mk, err}
		}
	case "save":
		m.savePass()
	case "restore":
		m.adoptPass()
	}
	return nil
}

func (m *model) finishMark(msg markedMsg) tea.Cmd {
	c := m.compare
	if c == nil || c.gen != msg.gen {
		return nil
	}
	if !c.round.SameLocation() {
		m.dropComparison()
		return nil
	}
	c.marking, c.confirm = false, ""
	switch {
	case msg.err == nil:
		m.notice = "Marked reviewed · entry " + msg.marked.Entry.ID
		return m.inspect()
	case errors.Is(msg.err, revision.ErrImagesChanged):
		c.problem = "Mark refused · " + revision.ErrImagesChanged.Error()
	case errors.Is(msg.err, revision.ErrStaleGuard):
		c.outdated = true
		c.problem = "Mark refused · the file, images or discussion changed · u to inspect the new state"
	case errors.Is(msg.err, revision.ErrMarkUncertain):
		c.outdated = true
		c.problem = "Mark durability uncertain · u to inspect again"
	case errors.Is(msg.err, revision.ErrMarkInterrupted):
		c.outdated = true
		c.problem = "Mark did not complete · previous pass still applies · u to inspect again"
	default:
		c.problem = "Mark refused · " + msg.err.Error()
	}
	m.layoutCompare()
	return nil
}
