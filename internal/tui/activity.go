package tui

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"slices"
	"strconv"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

// Activity lists are derived from the current authorized snapshot. They do
// not mark discussions read. Only Enter moves focus and visits a thread.
type activityItem struct {
	thread, message, proposal string
	reason, request, outcome  string
	ranged                    bool // an address report linking an exact range
}

func (m *model) activityItems(kind string) []activityItem {
	var items []activityItem
	switch kind {
	case "Inbox":
		for i := range m.view.Threads {
			t := &m.view.Threads[i]
			if t.InInbox(m.reviewer()) {
				items = append(items, activityItem{thread: t.ID})
			}
		}
	case "Notifications":
		for _, group := range session.Notifications(m.view, m.reviewer()) {
			for _, n := range group.Items {
				items = append(items, activityItem{thread: group.ThreadID, message: n.MessageID, reason: n.Reason, request: n.RequestID, outcome: n.Outcome})
			}
		}
	case "Summary":
		for _, group := range session.Summary(m.view) {
			add := func(reason string, reviews []session.ReviewItem) {
				for _, r := range reviews {
					id := r.ResponseID
					if id == "" {
						id = r.RequestID
					}
					items = append(items, activityItem{thread: group.ThreadID, message: id, reason: reason, request: r.RequestID, outcome: r.Outcome})
				}
			}
			add("outstanding", group.Outstanding)
			add("complete", group.Completions)
			add("approve", group.Approvals)
			add("stale", group.Stale)
			for _, s := range group.Pending {
				items = append(items, activityItem{thread: group.ThreadID, proposal: s.SuggestionID, reason: "pending"})
			}
		}
	case "Work":
		items = workItems(m.view)
	case "Evidence":
		if t := m.current(); t != nil {
			items = evidenceItems(t)
		}
	}
	return items
}

func (m *model) openActivity(kind string) {
	if (kind == "Inbox" || kind == "Notifications") && !review.ValidHandle(m.reviewer()) {
		m.notice = "Use a valid reviewer handle for " + kind
		return
	}
	m.panel = &discussionPanel{activity: kind, items: m.activityItems(kind)}
	m.drawPanel()
}

func (m *model) drawActivity(add func(string)) {
	p := m.panel
	p.title = p.activity
	if len(p.items) == 0 {
		add("No entries")
		return
	}
	p.title += fmt.Sprintf(" %d/%d", p.index+1, len(p.items))
	item := p.items[p.index]
	t := &m.view.Threads[m.threadIndex(item.thread)]
	if p.activity == "Inbox" {
		if t.Assignee == m.reviewer() {
			add("Assigned to " + t.Assignee)
		}
		for i := range t.Messages {
			if t.Messages[i].Mentions(m.reviewer()) {
				add("mention @" + m.reviewer())
				break
			}
		}
	} else {
		reason := item.reason
		if item.outcome != "" && item.outcome != item.reason {
			reason += " · " + item.outcome
		}
		add(reason)
	}
	add(fmt.Sprintf("Thread %q · %s · %s", t.ID, t.Status, t.Location.State))
	if item.proposal != "" {
		s := &t.Suggestions[proposalIndex(t, item.proposal)]
		add(fmt.Sprintf("Proposal %q · %s", s.ID, m.targetState(t, s.Anchor.Revision, s.Anchor.Start, s.Anchor.Quote)))
		reverseReports(t, s.ID, add)
		add("Proposed by " + contributor(s.Author, s.Agent))
		add("Revision " + s.Anchor.Revision)
	}
	if item.message != "" {
		for i := range t.Messages {
			msg := &t.Messages[i]
			if msg.ID != item.message && msg.ID != item.request {
				continue
			}
			add(fmt.Sprintf("Message %q by %s", msg.ID, contributor(msg.Author, msg.Agent)))
			m.messageDetails(t, msg, add)
			p.lines = formatMessage(p.lines, msg, m.width, nil)
		}
	}
	if t.Target.IsZero() {
		p.lines = formatQuote(p.lines, "Passage: "+t.Anchor.Quote, m.width, nil)
	} else {
		m.panelTarget(t, add)
	}
}

func (m *model) threadIndex(id string) int {
	return slices.IndexFunc(m.view.Threads, func(t session.Thread) bool { return t.ID == id })
}

func proposalIndex(t *session.Thread, id string) int {
	return slices.IndexFunc(t.Suggestions, func(s review.Suggestion) bool { return s.ID == id })
}

func (m *model) openProposal(index int) {
	t := m.current()
	if t == nil || len(t.Suggestions) == 0 {
		m.notice = "No proposals on this thread"
		return
	}
	m.panel = &discussionPanel{activity: "Proposal", index: index, guard: threadGuard(t)}
	m.drawPanel()
}

func (m *model) drawProposal(add func(string)) {
	// Opening, switching and reflowing all start a new inspection, even
	// when the same proposal ID or terminal dimensions return.
	m.inspection++
	p, t := m.panel, m.current()
	s := &t.Suggestions[p.index]
	a := s.Anchor
	p.code, p.typed = "", 0
	p.id = s.ID
	if p.pending.Op == "" {
		p.title = fmt.Sprintf("Proposal %d/%d", p.index+1, len(t.Suggestions))
	}
	add(outcomeLabel(s.Status, s.AppliedRevision) + " · " + m.targetState(t, a.Revision, a.Start, a.Quote))
	add(fmt.Sprintf("Proposal %q", s.ID))
	reverseReports(t, s.ID, add)
	add("Proposed by " + contributor(s.Author, s.Agent))
	add(fmt.Sprintf("Thread %q · %s", t.ID, t.Status))
	add(fmt.Sprintf("bytes [%d,%d)", a.Start, a.Start+len(a.Quote)))
	add("Revision " + a.Revision)
	// Quote before wrapping: even a control, CRLF, zero-width mark, literal
	// backslash or trailing space must be distinguishable in a one-cell pane.
	add("- " + strconv.QuoteToASCII(a.Quote))
	if s.Replacement == "" {
		add(`+ "" (deletion)`)
	} else {
		add("+ " + strconv.QuoteToASCII(s.Replacement))
	}
	if s.Status == "pending" && !m.allowed("accept") {
		if m.work != nil {
			add("Ask an authorized editor to open this workspace review and inspect this proposal ID with p before deciding.")
		} else {
			add("Ask a local editor to open the original file with doct tui and inspect this proposal ID with p before deciding.")
		}
	}
}

func (m *model) decisionDisplayed() bool {
	return m.keyFrame != nil && m.keyFrame.inspection == m.inspection &&
		m.keyFrame.confirm && m.display.fits(m.width, m.height) && !m.display.failed.Load()
}

// Bubble Tea dispatches native keys individually even for one console read.
// Require the unpredictable answer printed for this decision. A wrong or
// premature key consumes the attempt; only Esc can leave the expired prompt.
func (m *model) consoleDecision(k tea.KeyMsg) tea.Cmd {
	p := m.panel
	if !m.consolePrompt() || !m.decisionDisplayed() ||
		k.Alt || k.Paste || k.Type != tea.KeyRunes || len(k.Runes) != 1 || k.Runes[0] != rune(p.code[p.typed]) {
		p.code = ""
		return nil
	}
	p.typed++
	if p.typed < len(p.code) {
		return nil
	}
	p.code = ""
	return m.submit(p.pending)
}

func (m *model) activityKey(key string) tea.Cmd {
	p := m.panel
	if p.pending.Op != "" {
		if m.console == nil && key == "y" && m.decisionDisplayed() {
			return m.submit(p.pending)
		}
		p.top = scroll(key, p.top, m.lastPanelPage())
		return nil
	}
	proposal := p.activity == "Proposal"
	if key == "<" && (proposal || p.activity == "Evidence") {
		m.backToQuote()
		return nil
	}
	n := len(p.items)
	if proposal {
		n = len(m.current().Suggestions)
	}
	if n == 0 {
		return nil
	}
	switch key {
	case "n", "right", "p", "left":
		delta := 1
		if key == "p" || key == "left" {
			delta = -1
		}
		p.index, p.top = (p.index+n+delta)%n, 0
		m.drawPanel()
	case "enter", "ctrl+j":
		m.panel = nil
		if proposal {
			m.threads = true
			m.visitCurrent()
			m.cycle(0)
			return nil
		}
		item := p.items[p.index]
		if item.ranged {
			m.followRange(item)
			return nil
		}
		m.find = findState{message: messageFocus{id: item.message}, anyStatus: true}
		m.findThreads()
		m.active, m.threads = m.threadIndex(item.thread), true
		m.find.location = m.current().Location.State
		m.project()
		m.cycle(0)
		m.visitCurrent()
		if item.proposal != "" {
			m.openProposal(proposalIndex(m.current(), item.proposal))
		}
	case ">":
		if proposal {
			s := &m.current().Suggestions[p.index]
			if m.appliedHere(s) {
				start := s.Anchor.Start
				end := start + len(s.Replacement)
				m.followEvidence(start, end)
				m.notice = fmt.Sprintf("Applied change · bytes [%d,%d)", start, end)
			}
		}
	case "a", "r":
		if proposal {
			m.decideProposal(key)
		}
	case " ", "space", "pgdown":
		if shown := m.keyFrame.prefix(m.inspection); proposal && p.top > shown {
			p.top = shown // Resume at the first unread line after G.
		} else {
			p.top = min(m.lastPanelPage(), p.top+max(0, m.height-4))
		}
	default:
		p.top = scroll(key, p.top, m.lastPanelPage())
	}
	return nil
}

func (m *model) decideProposal(key string) {
	p, t := m.panel, m.current()
	s := &t.Suggestions[p.index]
	op, title := "reject", "Reject proposal?"
	if key == "a" {
		op, title = "accept", "Accept proposal?"
	}
	a, ok := m.collaborationAction(op)
	if !ok {
		return
	}
	switch {
	case a.Guard != p.guard:
		p.stale = true
	case s.Status != "pending":
		m.notice = "Proposal already decided"
	case op == "accept" && !review.MatchesTarget(m.view.Revision, t.Location, t.Anchor.Quote, s.Anchor.Revision, s.Anchor.Start, s.Anchor.Quote):
		m.notice = "Cannot accept stale proposal"
	case m.keyFrame.prefix(m.inspection) < len(p.lines) || !m.display.fits(m.width, m.height) || m.display.failed.Load():
		m.notice = "Read the entire diff first"
	case m.console != nil && !m.confirmationFits():
		m.notice = "Enlarge terminal"
	default:
		if m.console != nil {
			n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
			if err != nil {
				m.notice = "Cannot generate confirmation code"
				return
			}
			p.code = fmt.Sprintf("%06d", n)
		}
		a.ID = s.ID
		p.pending, p.title, p.top = a, title, 0
	}
}

// Never substitute a neighboring item. Lists may refresh in place, but the
// inspected proposal and its confirmation share a single frozen guard.
func (m *model) refreshActivity(switched bool) {
	p := m.panel
	if switched || p.stale {
		p.stale = true
		return
	}
	if p.activity == "Proposal" {
		t := m.current()
		p.stale = t == nil || p.guard == "" || p.guard != threadGuard(t) ||
			p.index >= len(t.Suggestions) || t.Suggestions[p.index].ID != p.id
		return
	}
	items := m.activityItems(p.activity)
	if len(p.items) > 0 {
		item := p.items[p.index]
		p.index = slices.IndexFunc(items, func(other activityItem) bool {
			if p.activity == "Summary" || p.activity == "Work" || p.activity == "Evidence" {
				return other.thread == item.thread && other.message == item.message && other.proposal == item.proposal
			}
			return other.thread == item.thread && other.message == item.message && other.reason == item.reason
		})
		if p.index < 0 {
			p.stale = true
			return
		}
	}
	p.items = items
	m.drawPanel()
}

// The footer can temporarily replace the decision warning with other status.
func (m *model) consolePrompt() bool {
	return m.panel.code != "" && !m.panel.stale && !m.console.stopped &&
		!m.syncing && m.notice == "" && m.task == ""
}

func (m *model) confirmationFits() bool {
	return m.height > 4 && m.width >= 25 // Title, source warning and y/Esc hint.
}

func (m *model) activityFooter() (string, string) {
	p := m.panel
	status := "Esc close · n/p switch · j/k scroll"
	if p.activity != "Proposal" {
		hint := "Enter thread · Space next page"
		if len(p.items) == 0 {
			hint = "Esc close"
		} else if p.items[p.index].proposal != "" {
			hint = "Enter proposal · Space next page"
		} else if p.items[p.index].ranged {
			hint = "Enter linked range · Space next page"
		}
		return status, hint
	}
	if m.display.failed.Load() {
		return "Display failed · reopen review", "Esc cancel"
	}
	if p.pending.Op != "" {
		if !m.confirmationFits() {
			return "Enlarge terminal", "Esc cancel"
		}
		warning := "Reject · source unchanged"
		if p.pending.Op == "accept" {
			warning = "Accept · write source"
		}
		if m.console != nil {
			if p.code == "" {
				return "Confirmation expired", "Esc cancel · reopen"
			}
			if !m.consolePrompt() {
				return warning, "Esc cancel"
			}
			return warning, "Type " + p.code + " · Esc cancel"
		}
		return warning, "y confirm · Esc cancel"
	}
	// Advertise actions on the frame completing the diff. They only become
	// available once that frame actually reaches the terminal.
	shown := m.display.Load().prefix(m.inspection)
	if shown < len(p.lines) && (p.top > shown || p.top+max(0, m.height-4) < len(p.lines)) {
		return status, "Space next page · Enter thread"
	}
	s := &m.current().Suggestions[p.index]
	if m.appliedHere(s) {
		return status, "> applied change · Enter thread"
	}
	if s.Status != "pending" || !m.allowed("reject") || p.guard == "" {
		return status, "Enter thread"
	}
	if m.console != nil && !m.confirmationFits() {
		return "Enlarge terminal", "Esc cancel"
	}
	if m.allowed("accept") && review.MatchesTarget(m.view.Revision, m.current().Location, m.current().Anchor.Quote, s.Anchor.Revision, s.Anchor.Start, s.Anchor.Quote) {
		return status, "a Accept · r Reject · Enter thread"
	}
	return status, "r Reject · Enter thread"
}
