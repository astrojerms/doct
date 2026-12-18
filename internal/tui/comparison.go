package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// comparisonState is a separate, read-only panel. It never changes the
// document rows, cursor, selection, focus, draft or discussion. A local path
// compares the reviewer's durable pass; a connected session only its live pass.
type comparisonState struct {
	gen                    uint64
	shown, loading, local  bool
	outdated, raw, full    bool
	index, top             int
	pinned, lines          []string
	anchors                []int
	err, problem           string
	before, after, current string // after is the inspected current side
	afterRevision          string
	edits                  []revision.InlineEdit
	touched                revision.Touched
	images                 []revision.ImageChange
	imagesLimited          bool
	baseline               revision.Baseline
	origin                 []string
	added, changed         []revision.RecordChange
	work                   []session.WorkGroup
	round                  *revision.Round // local only: the mark guard's observation
	scope                  passBinding     // the reviewer and review this panel belongs to

	confirm   string // mark, save or restore
	markAfter bool
	marking   bool
	entry     *string // a pass code being typed, never echoed
	saving    *pendingSave
	candidate *livePass
}

type roundMsg struct {
	gen   uint64
	round revision.Round
	err   error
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
	return m.view.Revision != "" && len(m.rows) > 0 && m.panel == nil && m.picker == nil &&
		m.find.dialog == nil && m.targets == nil && !m.presence.open && !m.help && m.nav == nil &&
		m.savedOp == "" && (m.batch == nil || !m.batch.preview && m.batch.prompt == "" && m.batch.locked == "")
}

func (m *model) openCompare(mark bool) tea.Cmd {
	if mark && !m.localPath() {
		m.notice = "Mark reviewed is local only · O compare with a pass kept for this session"
		return nil
	}
	if c := m.compare; c != nil {
		c.shown = true
		m.layoutCompare()
		if mark {
			return m.startMark()
		}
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
	c.loading, c.outdated, c.err, c.problem, c.confirm, c.round = true, false, "", "", "", nil
	c.before, c.after, c.current, c.afterRevision = "", "", "", ""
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
		return roundMsg{gen, r, err}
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
	c.round, c.baseline = &r, r.Baseline
	c.origin = []string{"Pass: durable · doct round --as " + r.Handle}
	c.current, c.after, c.afterRevision = string(r.Current.Markdown), string(r.Current.Markdown), r.Revision
	c.work, c.added, c.changed = r.Work, r.New, r.Changed
	if cmp := r.Comparison; cmp != nil && r.Baseline.State == "available" {
		c.before, c.after = string(cmp.Before.Markdown), string(cmp.After.Markdown)
		c.edits, c.touched = cmp.Inline, cmp.Touched
		c.images, c.imagesLimited = cmp.ImageChanges, cmp.ImageChangesLimited
	}
	c.index = min(c.index, max(0, len(c.edits)-1))
	m.layoutCompare()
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
	c.loading = false
	c.current, c.after, c.afterRevision = m.view.Markdown, m.view.Markdown, m.view.Revision
	c.work = session.Work(m.view)
	switch p := m.livePass(); {
	case p != nil:
		c.baseline = revision.Baseline{State: "available", Revision: p.revision}
		c.before = p.markdown
		_, c.edits = revision.Changes([]byte(p.markdown), []byte(m.view.Markdown))
		c.touched = revision.TouchedSections([]byte(p.markdown), []byte(m.view.Markdown), c.edits)
		c.added, c.changed = p.records.Classify(reviewThreads(m.view))
		c.origin = p.labels()
	case m.live.failed:
		c.baseline = revision.Baseline{State: "unavailable", Reason: "restore failed · check code, reviewer and review"}
		c.origin = []string{"Pass: none for this session · nothing substituted"}
	default:
		c.baseline = revision.Baseline{State: "missing"}
		c.origin = []string{"Pass: none · K keeps one for this session only"}
	}
	c.index = min(c.index, max(0, len(c.edits)-1))
	m.layoutCompare()
}

// A refresh never recomputes an open comparison. It only says the shown
// current side is no longer today's. A changed scope discards everything.
func (m *model) refreshComparison(changed bool) {
	scope := m.passBinding()
	if m.compare != nil && m.compare.scope != scope || m.live != (liveState{}) && m.live.bound != scope {
		m.dropComparison()
		return
	}
	if c := m.compare; c != nil && changed && !c.outdated {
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
	b := "Baseline: " + c.baseline.State
	if c.baseline.Reason != "" {
		b += " · " + c.baseline.Reason
	}
	add(b)
	for _, o := range c.origin {
		add(o)
	}
	if c.outdated {
		lines = wrapStyled(lines, accentStyle, "Outdated · the file or discussion changed · u to recompute", m.width)
	}
	pinned, lines = lines, nil
	if c.baseline.State != "available" {
		add("Full current document " + shortRevision(c.afterRevision) + " · all remaining work below")
		return pinned, lines
	}
	add(fmt.Sprintf("Before: pass %s · After: current %s", shortRevision(c.baseline.Revision), shortRevision(c.afterRevision)))
	add(fmt.Sprintf("%d source changes · %d new · %d changed discussion records", len(c.edits), len(c.added), len(c.changed)))
	if len(c.touched.Before) != 0 {
		add("Sections before: " + sectionNames(c.touched.Before))
	}
	if len(c.touched.After) != 0 {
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

func (m *model) layoutCompare() {
	c := m.compare
	if c == nil {
		return
	}
	var head []string
	c.pinned, head = m.compareHeader()
	c.lines, c.anchors = append(head, ""), nil
	if c.loading || c.err != "" {
		c.top = 0
		return
	}
	var body comparisonBody
	switch {
	case c.baseline.State == "available" && !c.full && len(c.edits) == 0:
		body.lines = []string{"No source changes since the pass"}
	case c.baseline.State == "available" && !c.full && c.raw:
		body = rawComparison(c.before, c.after, c.edits, m.width)
	case c.baseline.State == "available" && !c.full:
		body = renderComparison(c.before, c.after, c.edits, m.width)
	default:
		for _, row := range Layout(c.current, m.width, c.raw) {
			body.lines = append(body.lines, paintCells(row.Cells, cellStyle))
		}
	}
	for _, a := range body.anchors {
		c.anchors = append(c.anchors, a+len(c.lines))
	}
	c.lines = append(c.lines, body.lines...)
	if c.baseline.State == "available" && len(c.added)+len(c.changed) != 0 {
		c.lines = append(c.lines, "")
		c.lines = wrapStyled(c.lines, title, "Discussion since the pass", m.width)
		for _, r := range c.added {
			c.lines = wrap(c.lines, fmt.Sprintf("new %s %q · thread %q", r.Kind, r.ID, r.ThreadID), m.width)
		}
		for _, r := range c.changed {
			c.lines = wrap(c.lines, fmt.Sprintf("changed %s %q · thread %q", r.Kind, r.ID, r.ThreadID), m.width)
		}
	}
	c.lines = append(c.lines, "")
	c.lines = wrapStyled(c.lines, title, "Remaining work · w to open", m.width)
	if len(c.work) == 0 {
		c.lines = wrap(c.lines, "No remaining work", m.width)
	}
	for _, g := range c.work {
		c.lines = wrap(c.lines, fmt.Sprintf("Thread %q · %s · %s", g.ThreadID, g.Status, g.Placement), m.width)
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
			c.lines = wrap(c.lines, text, m.width)
		}
		for _, d := range g.Decided {
			text := fmt.Sprintf("  decided · proposal %q · ", d.SuggestionID)
			switch d.Result {
			case "applied":
				text += "applied at " + d.AppliedRevision
			case "unknown":
				text += "accepted · result unknown"
			default:
				text += d.Status
			}
			c.lines = wrap(c.lines, text, m.width)
		}
	}
	c.index = min(c.index, max(0, len(c.anchors)-1))
	if len(c.anchors) != 0 && !c.full {
		c.top = c.anchors[c.index]
	}
	c.top = min(c.top, m.lastComparePage())
}

// At most half of a short panel is pinned; the rest always scrolls.
func (m *model) pinnedRows() int {
	return min(len(m.compare.pinned), (m.height-4+1)/2)
}

func (m *model) compareHeight() int { return max(0, m.height-4-m.pinnedRows()) }

func (m *model) lastComparePage() int {
	return max(0, len(m.compare.lines)-m.compareHeight())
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
	body := c.lines
	top, height := c.top, m.compareHeight()
	if c.confirm != "" || c.entry != nil {
		body, top, height = m.compareDialog(), 0, max(0, m.height-4)
	} else {
		lines = append(lines, c.pinned[:m.pinnedRows()]...)
	}
	end := min(len(body), top+height)
	lines = append(lines, body[min(top, end):end]...)
	status, hint := m.compareFooter()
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
	case c.confirm == "mark":
		add("As " + m.author)
		add("Revision " + c.afterRevision)
		add(fmt.Sprintf("%d visible discussion records · %d threads with remaining work", m.visibleRecords(), len(c.work)))
		add("Records this source, its images and discussion state as your personal pass. Nothing is resolved, approved or shared.")
	case c.confirm == "save":
		add("Pass code: " + c.saving.code)
		add("Keep this code separately. It is shown only now and restores this pass on this profile.")
		add("Saves the pass Markdown, revision and discussion fingerprints, encrypted. No images, guards, messages or drafts.")
	case c.confirm == "restore":
		p := c.candidate
		add("Saved " + p.savedAt.UTC().Format("2006-01-02T15:04:05Z") + " on origin " + p.savedOrigin)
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

func (m *model) compareFooter() (string, string) {
	c := m.compare
	status := m.notice
	switch {
	case c.marking:
		return "Marking…", ""
	case c.confirm != "":
		if status == "" {
			status = c.problem
		}
		return status, "y confirm · Esc cancel"
	case c.entry != nil:
		return status, "Enter restore · Ctrl+U clear · Esc cancel"
	}
	if status == "" {
		status = c.problem
	}
	if status == "" {
		status = "n/p change · t raw · F full · Enter go to · Esc back"
	}
	hint := "u recompute · w work · j/k scroll"
	if c.local {
		hint = "M mark reviewed · " + hint
	} else {
		hint = "K keep · S save · R restore · X discard · " + hint
	}
	return status, hint
}

func (m *model) visibleRecords() int {
	return revision.RecordFingerprints(reviewThreads(m.view)).Len()
}

func (m *model) compareKey(k tea.KeyMsg) tea.Cmd {
	c := m.compare
	if c.marking {
		return nil
	}
	if c.entry != nil {
		return m.passCodeKey(k)
	}
	if k.Paste {
		return nil
	}
	if k.Type == tea.KeyRunes {
		for _, r := range k.Runes {
			if cmd := m.compareCommand(string(r)); cmd != nil || m.compare == nil || !c.shown || c.entry != nil {
				return cmd
			}
		}
		return nil
	}
	return m.compareCommand(k.String())
}

func (m *model) compareCommand(key string) tea.Cmd {
	c := m.compare
	m.notice = ""
	if c.confirm != "" {
		switch key {
		case "esc":
			if c.confirm == "mark" {
				m.notice = "Cancelled · nothing recorded"
			}
			c.confirm, c.saving, c.candidate, c.problem = "", nil, nil, ""
		case "y":
			return m.confirmCompare()
		}
		return nil
	}
	c.problem = ""
	switch key {
	case "esc", "O", "f6":
		c.shown = false
	case "q":
		return m.leaveReview()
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
	n := len(m.view.Markdown)
	if n == 0 {
		m.threads = false
		m.goTo(point{})
		return
	}
	start := min(e.After.Start, n-1)
	m.seekSource(start, max(e.After.End, start+1), true)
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
		c.confirm = "mark"
	}
	return nil
}

func (m *model) confirmCompare() tea.Cmd {
	c := m.compare
	switch c.confirm {
	case "mark":
		if c.outdated || c.round == nil {
			c.confirm = ""
			m.notice = "Outdated · u to inspect the new state before marking"
			return nil
		}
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
	c.marking, c.confirm = false, ""
	switch {
	case msg.err == nil:
		m.notice = "Marked reviewed · entry " + msg.marked.Entry.ID
		return m.inspect()
	case errors.Is(msg.err, revision.ErrStaleGuard):
		c.outdated = true
		c.problem = "Mark refused · the file, images or discussion changed · u to inspect the new state"
	case errors.Is(msg.err, revision.ErrMarkInterrupted):
		c.outdated = true
		c.problem = "Mark did not complete · previous pass still applies · u to inspect again"
	default:
		c.problem = "Mark refused · " + msg.err.Error()
	}
	m.layoutCompare()
	return nil
}
