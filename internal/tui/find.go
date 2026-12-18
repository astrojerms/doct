package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/astrojerms/doct/internal/finder"
)

// Keep the session view intact: controls, drafts and placements use indices
// into that snapshot. Only indices and byte ranges are specific to a search.
type findState struct {
	filter                finder.Filter
	matcher               finder.Matcher
	anyStatus, unreadOnly bool
	indices               []int
	source                []finder.Span
	atSource              int // one-based, or zero when not on a source result
	message               messageFocus
	location              string
	lost, showMatch       bool
	dialog                *findDialog
	jump                  *span // transient read-only range, never a selection
	evidence              *evidenceOrigin
}

// Only search hits depend on the matcher. Activity and answer actions
// select a particular message in the current thread, even without a query.
type messageFocus struct {
	id     string
	search bool
}

func (m *model) findStatus() string {
	if m.reader.HideResolved && !m.find.anyStatus && m.find.filter.Status == "" {
		return "open"
	}
	return m.find.filter.Status
}

func (m *model) findSummary() string {
	f := &m.find
	var parts []string
	if f.filter.Query != "" {
		parts = append(parts, "/"+f.filter.Query)
	}
	if f.filter.Author != "" {
		parts = append(parts, "by "+f.filter.Author)
	}
	if f.filter.Assignee != "" {
		parts = append(parts, "for "+f.filter.Assignee)
	}
	if status := m.findStatus(); status != "" {
		parts = append(parts, status)
	}
	if f.unreadOnly {
		parts = append(parts, "unread")
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("%d matches · C clear · %s", len(f.source)+len(f.indices), strings.Join(parts, " · "))
}

func (m *model) findThreads() {
	f := &m.find
	filter := f.filter
	filter.Status = m.findStatus()
	f.matcher = finder.New(filter)
	f.indices = f.indices[:0]
	for i := range m.view.Threads {
		t := &m.view.Threads[i]
		if f.matcher.Matches(t) && (!f.unreadOnly || m.unread(t)) {
			f.indices = append(f.indices, i)
		}
	}
}

func (m *model) findSource() {
	f := &m.find
	f.atSource, f.source = 0, nil
	// A display preference hides resolved threads, not document text. An
	// explicit status constraint, like an author, requests threads only.
	if f.filter.Query != "" && !f.unreadOnly && f.filter.Author == "" && f.filter.Assignee == "" && f.filter.Status == "" {
		f.source = finder.Source(m.view.Markdown, f.filter.Query)
	}
}

// Reconcile before reflow. Never use the previous row number as a fallback
// when the selected target disappears, including on later refreshes.
func (m *model) refreshFind(id string, switched, changed bool) {
	f := &m.find
	if f.jump != nil && (changed || switched) {
		f.jump, m.noticeHint = nil, ""
		m.notice = "Source changed · range no longer shown"
	}
	if f.evidence != nil {
		if f.evidence.thread != id {
			f.evidence = nil
		} else if changed {
			f.evidence.offset = -1
		}
	}
	if switched {
		open := f.dialog != nil
		// Unlike first load, a switch must resolve the exact retained ID
		// below or wait for a fresh choice.
		*f = findState{lost: id == ""}
		if f.lost {
			m.notice = "Review replaced · [ ] choose again"
		}
		if open {
			// Swallow continued typing until Esc; it is not a command stream.
			f.dialog = &findDialog{stale: true}
		}
	} else if m.savedID != "" && m.savedID != id {
		// Creating or restoring another thread changes focus. A write to
		// this thread is just a refresh of the selected message by ID.
		id = m.savedID
		f.message, f.showMatch = messageFocus{}, false
	}
	if changed {
		if f.atSource > 0 {
			m.notice = "Source changed · n to search again"
			f.showMatch = false
		}
		m.findSource()
	}
	m.findThreads()
	m.active = -1
	if id == "" {
		if !f.lost && len(f.indices) > 0 {
			m.active = f.indices[0]
		}
	} else {
		for i := range m.view.Threads {
			if m.view.Threads[i].ID == id {
				m.active = i
				break
			}
		}
		t := m.current()
		switch {
		case t == nil:
			m.notice = "Thread disappeared · [ ] choose again"
		case !f.matcher.Matches(t):
			m.notice = "Thread no longer matches · [ ] choose again"
			if m.draft == nil && m.panel == nil {
				m.active = -1
			}
		case f.message.search:
			// A different message may now match earlier in the thread.
			found := false
			for i := range f.matcher.Messages(t) {
				if t.Messages[i].ID == f.message.id {
					found = true
					break
				}
			}
			if !found {
				// Losing a search match doesn't select a different message.
				f.message.search, f.showMatch = false, false
				m.notice = "Message no longer matches · n to continue"
			}
		}
		if t != nil && !f.message.search && f.message.id != "" && messageIndex(t, f.message.id) < 0 {
			// Keep the ID so m cannot fall back to the first message.
			m.threadPlace = discussionPlace{}
			m.notice = "Message disappeared · [ ] choose again"
		}
		f.lost = m.active < 0
		if f.lost {
			f.message, f.showMatch = messageFocus{}, false
		}
	}
	t := m.current()
	if t != nil {
		if id != "" && f.location != "" && f.location != t.Location.State && m.draft == nil && m.panel == nil && m.savedOp == "" {
			m.notice = "Thread is " + t.Location.State
			m.threadPlace = discussionPlace{}
		}
		f.location = t.Location.State
	}
	if f.showMatch {
		// The result count or position can change without any change to
		// the selected identity. A pinned, read discussion has no ordinal.
		total := len(f.source) + len(f.indices)
		if f.atSource != 0 {
			m.describeMatch(f.atSource-1, total)
		} else if i, found := slices.BinarySearch(f.indices, m.active); found {
			m.describeMatch(len(f.source)+i, total)
		} else {
			f.showMatch = false
			m.notice = "Read · " + f.location + " · " + m.findSummary()
		}
	}
	if d := f.dialog; d != nil && !d.leaveOnly {
		switch d.mode {
		case "o":
			d.stale = d.stale || changed
		case ":":
			// A command such as Resolve must not become Reopen on Enter.
			d.stale = d.stale || changed || f.lost || t != nil && (t.Status != d.status || threadGuard(t) != d.guard)
		}
	}
}

// Clearing search and display constraints isn't a choice of message. Keep
// the selection (or the need to choose again) independent of the result set.
func (f *findState) clearFilters() {
	f.filter = finder.Filter{}
	f.anyStatus, f.unreadOnly = false, false
	f.source, f.atSource = nil, 0
	f.message.search, f.showMatch = false, false
}

func (m *model) showDraftThread(index int) {
	if index == m.active {
		m.find.clearFilters()
	} else {
		m.find = findState{}
	}
	m.findThreads()
	m.active, m.threads = index, true
	m.find.location = m.current().Location.State
	m.project()
	m.cycle(0)
}

func (m *model) visitCurrent() {
	t := m.current()
	if t == nil {
		return
	}
	m.visit(t)
	if m.find.unreadOnly {
		// The visited discussion stays open. It is no longer a candidate
		// for next/previous until a new message arrives.
		idx := m.find.indices
		if i, ok := slices.BinarySearch(idx, m.active); ok {
			m.find.indices = slices.Delete(idx, i, i+1)
		}
	}
}

func (m *model) selectThread(index int, message messageFocus) {
	f := &m.find
	f.evidence = nil
	f.lost, f.atSource, f.message = false, 0, message
	m.active = index
	f.location = m.current().Location.State
	m.visitCurrent()
	if f.unreadOnly {
		m.project() // Drop the previous pinned discussion's highlight.
	}
}

// Source results precede discussion results. After acknowledging an unread
// hit, the insertion point is already the next discussion, not the old row.
func (m *model) nextIndex(delta, sources int) int {
	f := &m.find
	i := f.atSource - 1
	if sources == 0 || i < 0 {
		at, found := slices.BinarySearch(f.indices, m.active)
		i = sources + at
		if !found && delta > 0 {
			i--
		}
	}
	n := sources + len(f.indices)
	return (i + delta + n) % n
}

func (m *model) findCommand(key string) {
	f := &m.find
	switch key {
	case "o":
		m.openOutline()
	case "/":
		f.dialog = &findDialog{mode: key, label: "Search", text: f.filter.Query}
	case "f":
		f.dialog = &findDialog{mode: key, label: "Author", text: f.filter.Author}
	case "a":
		f.dialog = &findDialog{mode: key, label: "Assignee", text: f.filter.Assignee}
	case "s":
		switch m.findStatus() {
		case "":
			f.filter.Status = "open"
		case "open":
			f.filter.Status = "resolved"
		case "resolved":
			f.filter.Status = ""
		}
		f.anyStatus = f.filter.Status == ""
		m.applyFilters("Status: " + orAny(f.filter.Status))
	case "w":
		f.unreadOnly = !f.unreadOnly
		state := "off"
		if f.unreadOnly {
			state = "on"
		}
		m.applyFilters("Unread: " + state)
	case "C":
		f.clearFilters()
		m.applyFilters("Filters cleared")
	case "z":
		start, _ := slices.BinarySearch(f.indices, m.active)
		for step := range f.indices {
			i := f.indices[(start+step)%len(f.indices)]
			if m.unread(&m.view.Threads[i]) {
				m.selectThread(i, messageFocus{})
				m.threads = true
				m.cycle(0)
				m.latestDiscussion()
				m.notice = "Unread · " + m.current().Location.State
				return
			}
		}
		m.notice = "No unread discussions"
	case "n", "N":
		delta := 1
		if key == "N" {
			delta = -1
		}
		m.stepMatch(delta)
	}
}

func orAny(value string) string {
	if value == "" {
		return "any"
	}
	return value
}

func (m *model) applyFilters(label string) {
	f := &m.find
	f.message.search = false
	m.findThreads()
	m.findSource()
	if _, found := slices.BinarySearch(f.indices, m.active); !found {
		m.active, m.threadPlace = -1, discussionPlace{}
		if f.message.id != "" {
			// Hiding a selected message must not arm the first message of
			// a neighbor, or of this thread if the filter is cleared later.
			f.lost, f.message = true, messageFocus{}
		}
		if !f.lost && len(f.indices) > 0 {
			m.active = f.indices[0]
		}
	}
	if t := m.current(); t != nil {
		f.location = t.Location.State
	}
	m.project()
	m.wrapDiscussion()
	n := len(f.source) + len(f.indices)
	m.notice = fmt.Sprintf("%s · %d matches", label, n)
	if n == 0 {
		m.notice = label + " · No matches"
	}
}

func (m *model) stepMatch(delta int) {
	f := &m.find
	n := len(f.source) + len(f.indices)
	if n == 0 {
		m.notice = "No matches"
		return
	}
	i := 0
	if delta != 0 {
		i = m.nextIndex(delta, len(f.source))
	}
	if i < len(f.source) {
		hit := f.source[i]
		f.atSource, f.message.search = i+1, false
		m.seekSource(hit.Start, hit.End, false)
	} else {
		index := f.indices[i-len(f.source)]
		t := &m.view.Threads[index]
		var message messageFocus
		if j := f.matcher.FirstMessage(t); j >= 0 {
			message = messageFocus{id: t.Messages[j].ID, search: true}
		} else if delta == 0 && index == m.active {
			// An automatic jump to a matching quote, unlike explicit
			// thread navigation, didn't select a different message.
			message = f.message
		}
		m.selectThread(index, message)
		m.threads = true
		m.cycle(0)
	}
	f.showMatch = true
	m.describeMatch(i, n)
	m.noticeHint = "n/N next/prev · C clear · : commands"
}

func (m *model) describeMatch(i, n int) {
	f := &m.find
	prefix := fmt.Sprintf("Match %d/%d · ", i+1, n)
	if i < len(f.source) {
		hit := f.source[i]
		m.notice = prefix + fmt.Sprintf("bytes [%d,%d)", hit.Start, hit.End)
		return
	}
	t := m.current()
	m.notice = prefix + t.Location.State
	if t.Unhighlighted {
		m.notice += " · highlight removed"
	}
	if f.message.search {
		m.notice += fmt.Sprintf(" · message %d", messageIndex(t, f.message.id)+1)
	}
}

// The picker and draft recovery already have an authorized typed target.
// Keep it on its drawing without treating the drawing as a literal hit.
func (m *model) seekTarget(start, end int) {
	if b, ok := m.mediaAt(start); ok && end <= b.end {
		if p, found := m.atByte(start); !found || cell(m.rows, p).Start >= end {
			m.threads = false
			m.goTo(point{row: b.first})
			return
		}
	}
	m.seekSource(start, end, true)
}

func (m *model) rawLine(offset int) point {
	return point{row: sort.Search(len(m.rows), func(i int) bool { return m.rows[i].origin > offset }) - 1}
}

// A jump is not a selection. Show an insertion between the adjacent source
// bytes in the footer, including at EOF where there is no cell to paint.
func (m *model) showRange(start, end int) {
	m.find.jump = nil
	m.seekSource(start, end, false)
	m.find.jump = &span{start, end}
	m.rangeHint(start, end)
}

func (m *model) rangeHint(start, end int) {
	m.noticeHint = ""
	source := m.view.Markdown
	if start == end {
		m.noticeHint = fmt.Sprintf("%+q▏%+q", source[max(0, start-8):start], source[start:min(len(source), start+8)])
	} else if m.raw && !m.visibleSource(m.cursor, start, end) {
		// Controls, newlines and part of a grapheme have no exact cell
		// even in raw mode. Quote a bounded prefix without terminal escapes.
		m.noticeHint = fmt.Sprintf("%+q", source[start:min(end, start+32)])
		if end-start > 32 {
			m.noticeHint += "…"
		}
	}
	if m.find.evidence != nil {
		if m.noticeHint != "" {
			m.noticeHint += " · "
		}
		m.noticeHint += "< back to original quote"
	}
}

// A rendered heading may begin after its ATX marker. A literal search,
// however, must never skip hidden source syntax to the next visible word.
func (m *model) seekSource(start, end int, heading bool) {
	p, ok := m.sourcePoint(start, end, heading)
	if !ok {
		m.raw = true
		m.reflow()
		m.wrapDiscussion()
		p, _ = m.sourcePoint(start, end, heading)
	}
	m.threads = false
	m.goTo(p)
}

func (m *model) sourcePoint(start, end int, heading bool) (point, bool) {
	p, ok := m.atByte(start)
	if !m.raw {
		return p, ok && cell(m.rows, p).Start < end && (heading || m.visibleSource(p, start, end))
	}
	if !ok || cell(m.rows, p).Start > start {
		// A newline or a control may have no cursor stop. Show its raw
		// source row without manufacturing a mapped selection endpoint.
		p = m.rawLine(start)
		if start == len(m.view.Markdown) {
			p.col = max(0, len(m.rows[p.row].Cells)-1)
		}
	}
	return p, true
}

// A visible start alone does not guarantee that the rest of a literal hit
// (for example, a link destination) survived Markdown rendering.
func (m *model) visibleSource(p point, start, end int) bool {
	for ; p.row < len(m.rows); p.row++ {
		for _, ch := range m.rows[p.row].Cells[p.col:] {
			if ch.Start == generatedPrefix {
				continue
			}
			if ch.Start != start || ch.End > end {
				return false
			}
			if ch.End == end {
				return true
			}
			start = ch.End
		}
		p.col = 0
	}
	return false
}
