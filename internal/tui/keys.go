package tui

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

type draft struct {
	session.Action       // Empty Op means only the editor text remains.
	stale, unconfirmed   bool
	restored, confirming bool
	checkpointFailed     bool
	detachedMessage      bool
	store                *preferences.Terminal
	record               preferences.Draft
	editTarget
	tail          int // Bytes after the caret. Prefills start at the end.
	recipientView int // One-based start of the inspected handle; zero when closed.
	prefill       []sourceSpan
	original      [sha256.Size]byte
}

func (d *draft) messageDraft() bool {
	return d.Op == "comment" || d.Op == "reply" || d.detachedMessage
}

// Forget all targeting and checkpoint state once this review is gone.
// Preserve typing, not the original message supplied by a previous review.
func (d *draft) detach() {
	message, tail := d.messageDraft(), d.tail
	*d = draft{Action: session.Action{Body: d.typedText()}, stale: true, unconfirmed: d.unconfirmed, detachedMessage: message}
	if message {
		d.tail = tail // An ordinary comment or reply contains no inherited text.
	}
}

// Each terminal read owns one snapshot. Only the update loop touches stopped;
// the reader may already have queued more events from this or later reads.
type inputRead struct {
	frame   *proposalFrame
	stopped bool
}

type inputKey struct {
	tea.KeyMsg
	read, last *inputRead // Reads containing the first and last byte of the key.
}

func (m *model) keys(k tea.KeyMsg) tea.Cmd {
	read := m.console
	if read == nil {
		read = &inputRead{}
	} else if read.stopped && !m.quitPending && k.Type == tea.KeyEsc && !k.Alt && !k.Paste {
		read.stopped = false
		return nil // Resume without also cancelling a selection or closing a panel.
	}
	return m.inputKey(inputKey{k, read, read})
}

func (m *model) inputKey(event inputKey) tea.Cmd {
	// A delayed reply check must not steal focus from a subsequent action.
	m.replies.follow = replyAlert{}
	k := event.KeyMsg
	if m.quitPending {
		return m.quitDraftKey(k)
	}
	if k.Type == tea.KeyCtrlC && !k.Paste {
		return m.leaveReview()
	}
	// Presence has its own worker. A pending save or workspace link check
	// must not make renewal compulsory, even with the composer still open.
	if k.Type == tea.KeyF8 && !k.Alt && !k.Paste && !event.read.stopped && m.presence.stop != nil {
		if d := m.find.dialog; d != nil && d.mode == ":" {
			m.find.dialog = nil
		}
		m.presenceCommand("presence:leave")
		return nil
	}
	if b := m.batch; b != nil {
		if b.prompt != "" {
			return m.confirmReview(k)
		}
		if b.locked != "" || b.unavailable {
			if !k.Alt && !k.Paste && k.String() == "q" {
				return m.leaveReview()
			}
			return nil
		}
	}
	if event.read.stopped || k.Alt || k.Paste && k.Type != tea.KeyRunes {
		return nil
	}
	if d := m.draft; d != nil && d.recipientView > 0 {
		d.recipientKey(k.Type, m.width)
		return nil
	}
	// The comparison takes every key while shown. F6 also opens it over an
	// unsent draft, whose text and target stay exactly as they were.
	if c := m.compare; c != nil && c.shown {
		return m.compareKey(event)
	}
	if k.Type == tea.KeyF6 {
		if !m.canCompare() {
			m.notice = "Close this view first to compare"
			return nil
		}
		return m.openCompare(false)
	}
	if m.work != nil && k.Type == tea.KeyCtrlW && !k.Paste {
		return m.handoff("", "")
	}
	if m.inputBusy() {
		// A save or share check can finish before the next key arrives.
		if k.Type == tea.KeyRunes && !k.Paste && slices.ContainsFunc(k.Runes, m.textShortcut) {
			event.last.stopped = true
		}
		return nil
	}
	if m.picker != nil {
		return m.pickerKey(k)
	}
	if d := m.draft; d != nil && d.confirming {
		switch {
		case k.Type == tea.KeyEsc:
			d.confirming = false
		case !k.Paste && k.String() == "y" && !d.stale && !m.syncing:
			d.confirming = false
			return m.submitDraft(d)
		}
		return nil
	}
	if k.Type == tea.KeyRunes {
		// One terminal read can contain a whole sequence of commands followed
		// by the start of a message. Pasted text is never a command sequence.
		for i, r := range k.Runes {
			if c := m.compare; c != nil && c.shown {
				event.Runes = k.Runes[i:]
				return m.compareKey(event)
			}
			if m.draft != nil {
				m.insertText(string(k.Runes[i:]))
				return nil
			}
			if m.answerTyping() {
				m.editAnswerText(string(k.Runes[i:]))
				return nil
			}
			if p := m.targets; p != nil && p.region {
				p.typeRegion(string(k.Runes[i:]))
				return nil
			}
			if m.findTyping() {
				m.findText(string(k.Runes[i:]))
				return nil
			}
			if k.Paste {
				return nil
			}
			fromPreview := m.batch != nil && m.batch.preview && !m.help
			fromQuestion := m.questions != nil && !m.editingAnswer()
			cmd := m.command(string(r))
			if m.inputBusy() || m.replies.follow.message != "" {
				// A grouped shortcut can be blocked even when the check
				// coalesced with an existing refresh and returned no command.
				if slices.ContainsFunc(k.Runes[i+1:], m.textShortcut) {
					event.last.stopped = true
				}
				return cmd
			}
			if cmd != nil {
				return cmd
			}
			// A warning or recovery picker requires a separate keypress,
			// not a separate read. Esc may follow an ignored answer.
			if m.quitPending || m.picker != nil || m.panel != nil && m.panel.pending.Op != "" || m.batch != nil && m.batch.prompt != "" {
				return nil
			}
			if (fromPreview || fromQuestion) && r == 'r' {
				// Neither reselect nor visiting an answer starts a reply.
				continue
			}
			if m.refusedInput(r) {
				// A split shortcut also claims any text delivered alongside
				// its final byte. A subsequent independent read starts fresh.
				event.last.stopped = true
				return nil
			}
		}
		return nil
	}
	if m.draft != nil {
		return m.compose(k)
	}
	return m.command(k.String())
}

func (m *model) inputBusy() bool {
	return m.task != "" || m.share != nil
}

// After a text-entry shortcut the rest of this read is input, never commands.
// The next iteration delivers it to the editor; if entry failed, discard it.
func (m *model) refusedInput(key rune) bool {
	if m.nav != nil || m.draft != nil || m.find.dialog != nil || m.targets != nil || m.help || m.presence.open {
		return false
	}
	if m.questions != nil {
		return key == 'a' && !m.editingAnswer()
	}
	if m.batch != nil && m.batch.preview {
		return key == 'N' || key == 'e' || key == 'u'
	}
	if p := m.panel; p != nil {
		// Only the message picker takes edit or evidence input. In particular
		// a read-only draft viewer must still process scrolling keys.
		if p.stale || p.activity != "" || p.link != "" || p.detached != nil || p.recovery || p.trash {
			return false
		}
		return key == 'c' || key == 'a' || key == 'E'
	}
	return m.textShortcut(key)
}

// Include the message picker: edit and evidence entry start with m.
func (m *model) textShortcut(key rune) bool {
	switch key {
	case 'N', 'e', 'u':
		return m.batch != nil && m.batch.preview
	case 'F':
		return m.work != nil
	case 'E':
		return m.panel != nil && m.panel.id != ""
	case 'm', ':', 'c', 'r', 'A', '=', 'Q', '+', '/', 'f', 'a', 'Y':
		return true
	}
	return false
}

func (m *model) scrollDraft(key string) {
	m.focusDiscussion()
	m.scrollDiscussion(key)
}

func (d *draft) recipientKey(key tea.KeyType, width int) {
	last := d.recipientLast(width) + 1
	switch key {
	case tea.KeyEsc:
		d.recipientView = 0
	case tea.KeyLeft:
		d.recipientView = max(1, d.recipientView-1)
	case tea.KeyRight:
		d.recipientView += min(1, last-d.recipientView)
	case tea.KeyHome:
		d.recipientView = 1
	case tea.KeyEnd:
		d.recipientView = last
	case tea.KeyPgUp:
		d.recipientView = max(1, d.recipientView-width)
	case tea.KeyPgDown:
		d.recipientView += min(width, last-d.recipientView)
	}
}

func (m *model) compose(k tea.KeyMsg) tea.Cmd {
	d := m.draft
	switch k.Type {
	case tea.KeyCtrlT:
		if d.recipientOverflow(m.width) {
			d.recipientView = 1
		}
	case tea.KeyCtrlK:
		if m.privateEditor() {
			m.protectReview()
		}
	case tea.KeyTab, tea.KeyCtrlL:
		if m.privateEditor() {
			m.batch.preview = false
		}
		m.readingCommand(k.String())
		return nil
	case tea.KeyPgUp, tea.KeyPgDown:
		if m.multiline() {
			_, width, limit := m.composerSize(m.composerPrompt(nil))
			d.changePage(width, pageStep(limit), k.Type == tea.KeyPgDown)
		}
		return nil
	case tea.KeyUp, tea.KeyDown, tea.KeyHome, tea.KeyEnd:
		if b := m.batch; b != nil && b.preview {
			b.top = scroll(k.String(), b.top, max(0, len(b.lines)-m.reviewHeight()))
		} else {
			m.scrollDraft(k.String())
		}
		return nil
	case tea.KeyEsc:
		if m.privateEditor() {
			m.cancelPrivate()
			return nil
		}
		m.notice = "Cancelled"
		if d.Op == "" {
			m.draft = nil
			if d.Body != "" {
				m.notice = ""
				m.panel = &discussionPanel{detached: &keptText{d.Body, d.unconfirmed}}
				m.drawPanel()
			}
			return nil
		}
		if d.Op == "edit" {
			if d.stale || d.unconfirmed {
				m.keepEdit(d)
			}
			m.draft = nil
			return nil
		}
		if d.Collaboration() {
			// Never restore evidence or replacement text as an ordinary reply.
			if (d.stale || d.unconfirmed) && d.Body != "" {
				m.addKept(m.keepDraft(d))
				m.notice = "Draft kept · R read-only"
			}
			m.draft = nil
			return nil
		}
		if d.unconfirmed {
			m.threads = true
			m.notice = "[ ] check · G latest · Check review before retry"
		}
		if (d.stale || d.unconfirmed) && d.Body != "" {
			// Only an explicit reselection within the same review can reuse
			// the live editor text. Never put it on an adjacent reply.
			kept := "Draft kept · R read-only"
			saved := m.keepDraft(d)
			if *d.ExpectedDocumentID == m.view.DocumentID {
				// Displace only the prefill. The previous version remains
				// readable, even if it never made it to disk.
				saved.typed = !d.Target.IsZero()
				if old, ok := m.takePrefill(d.ID, saved.typed); ok {
					m.addKept(keptDraft{text: old.text, record: old.record, message: old.message})
				}
				saved.reselect, saved.thread = true, d.ID
				if saved.typed {
					kept = "Draft kept · Y to select again · R read-only"
				} else if d.Op == "comment" {
					saved.start = *d.Start
					kept = "Draft kept · v then c to select again · R read-only"
				} else if replyIndex(m.view, d.ID) >= 0 {
					kept = "Draft kept · r on same thread · R read-only"
				}
			}
			m.addKept(saved)
			if d.unconfirmed {
				m.noticeHint = kept
			} else {
				m.notice = kept
			}
		} else {
			m.discard(d.store, d.record)
		}
		m.mark, m.draft = nil, nil
		return nil
	case tea.KeyEnter:
		if m.privateEditor() {
			m.queuePrivate()
			return nil
		}
		if d.Op == "reviewer" {
			m.changeReviewer(d.Body)
			return nil
		}
		if d.stale || d.unconfirmed {
			return nil
		}
		if d.Op == "author" {
			m.saveAuthor(d.Body)
			return nil
		}
		if d.Collaboration() {
			if m.syncing {
				return nil
			}
			return m.enterCollaboration(d)
		}
		if strings.TrimSpace(d.Body) == "" {
			m.notice = "Message cannot be blank"
			return nil
		}
		if m.reader.Confirm && (d.Op == "comment" || d.Op == "reply") {
			d.confirming = true
			return nil
		}
		return m.submit(d.Action)
	default:
		before := len(d.Body)
		if editField(d, k.String(), m.multiline()) && (len(d.Body) != before || k.Type == tea.KeyCtrlU) {
			m.checkpointInput(d)
		}
	}
	return nil
}

func editField(d *draft, key string, multiline bool) bool {
	switch key {
	case " ", "space":
		d.replace(d.caret(), d.caret(), " ")
	case "ctrl+j":
		if !multiline {
			return false
		}
		d.replace(d.caret(), d.caret(), "\n")
	case "ctrl+u":
		d.Body, d.tail, d.prefill = "", 0, nil
	case "backspace", "ctrl+h":
		if at := d.caret(); at > 0 {
			d.replace(d.previous(), at, "")
		}
	case "left":
		d.tail = len(d.Body) - d.previous()
	case "right":
		d.right()
	case "ctrl+p", "ctrl+n":
		d.changeLine(key == "ctrl+n")
	default:
		return false
	}
	return true
}

func (m *model) checkpointInput(d *draft) {
	if m.privateEditor() {
		m.batch.recovery.changed()
		return
	}
	if d.Op != "comment" || d.store == m.store {
		m.checkpoint(d)
		return
	}
	// A different profile can only receive subsequent input from an
	// ordinary live comment that adopted the first review ID in install.
	if d.stale || d.restored || d.unconfirmed {
		return
	}
	store, record := d.store, d.record
	d.store, d.record = m.store, preferences.Draft{}
	if m.checkpoint(d) || d.Body == "" {
		m.discard(store, record)
	}
}

func (m *model) readOnly() bool {
	return !m.allowed("comment")
}

func (m *model) canResolve() bool {
	return m.allowed("resolve")
}

func (m *model) command(key string) tea.Cmd {
	if m.questions != nil {
		return m.questionKey(key)
	}
	if m.targets != nil {
		m.targetKey(key)
		return nil
	}
	if m.find.dialog != nil {
		return m.findKey(key)
	}
	if m.nav != nil {
		return m.navCommand(key)
	}
	if key == "W" && m.work != nil {
		return m.handoff("", "")
	}
	if key == "q" {
		return m.leaveReview()
	}
	if m.presence.open {
		m.presenceKey(key)
		return nil
	}
	if m.savedOp != "" {
		// A successful write is awaiting its first fresh snapshot. The
		// only command available here cancels independent participation.
		if key == ":" && m.presence.stop != nil {
			m.openCommands()
		}
		return nil
	}
	if m.panel != nil {
		m.notice = ""
		return m.panelKey(key)
	}
	if key == "?" || m.help && key == "esc" {
		m.help, m.helpTop = !m.help, 0
		return nil
	}
	if m.help {
		m.helpTop = scroll(key, m.helpTop, max(0, len(m.helpLines())-max(0, m.height-4)))
		return nil
	}
	if b := m.batch; b != nil {
		if b.preview {
			return m.reviewKey(key)
		}
		if key == "V" || key == "esc" && b.reselect {
			if m.mark != nil && key == "V" {
				m.notice = "Esc to cancel selection first"
				return nil
			}
			if !b.reselect && b.index != 0 {
				b.index = 0
				b.recovery.changed()
			}
			if b.pending == nil {
				b.problem = ""
			}
			m.mark, m.notice, m.noticeHint = nil, "", ""
			m.drawReview(true)
			return nil
		}
		if b.reselect && key == "H" {
			m.notice = "Reselect with c or Y · Esc cancel"
			return nil
		}
		if key == "J" && m.mark == nil {
			return m.jumpReply()
		}
		if key == "A" && m.mark == nil {
			if m.unsent() || b.recovery.store != nil {
				m.notice = "Unsent work · V to review before changing reviewer"
				return nil
			}
			m.draft, m.notice = &draft{Action: session.Action{Op: "reviewer"}}, ""
			return nil
		}
	}
	if m.readingCommand(key) {
		return nil
	}
	if key == "R" && m.mark == nil {
		m.notice, m.noticeHint = "", ""
		if n := m.keptCount(); n == 0 {
			m.notice = "No kept drafts"
		} else {
			m.panel = &discussionPanel{recovery: true, index: n - 1}
			m.pick(0)
		}
		return nil
	}
	if len(m.rows) == 0 {
		return nil
	}
	m.notice, m.noticeHint, m.find.jump = "", "", nil
	switch key {
	case ":":
		m.openCommands()
		return nil
	case "presence:join", "presence:list", "presence:leave":
		m.presenceCommand(key)
		return nil
	}
	m.find.showMatch = false
	if m.work != nil {
		switch key {
		case "F":
			m.promptLink("")
			return nil
		case "L", "b":
			return m.shareTarget(key, "")
		case "A":
			m.notice = "Workspace reviewer is fixed at launch"
			return nil
		}
	}
	switch key {
	case "v", "c", "H", "r", "x":
		if m.readOnly() && !(m.work != nil && key == "v") {
			m.notice = "Read-only · reader access"
			return nil
		}
		if key == "H" && !m.allowed("highlight") {
			m.notice = "Not permitted to highlight"
			return nil
		}
		if key == "x" && !m.canResolve() {
			m.notice = "Only editors can resolve or reopen threads"
			return nil
		}
	}
	switch key {
	case "O", "M", ">", "<":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			return nil
		}
		switch key {
		case ">":
			m.openEvidence()
		case "<":
			m.backToQuote()
		default:
			return m.openCompare(key == "M")
		}
	case "P":
		m.openQuestions()
	case "Y":
		m.openTargets()
	case "/", "o", "f", "a", "s", "w", "C", "z", "n", "N", "B":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			break
		}
		if key == "B" {
			if m.readOnly() {
				m.notice = "Read-only · reader access"
				break
			}
			return m.recoverDraft()
		}
		m.findCommand(key)
	case "i", "I", "S", "p", "=", "-", "Q", "+":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			break
		}
		switch key {
		case "i":
			m.openActivity("Inbox")
		case "I":
			m.openActivity("Notifications")
		case "S":
			m.openActivity("Summary")
		case "p":
			m.openProposal(0)
		case "=":
			return m.collaborate("assign")
		case "-":
			return m.collaborate("unassign")
		case "Q":
			return m.collaborate("request")
		case "+":
			return m.collaborate("suggest")
		}
	case "m", "T", "U", "D", "u", "A":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			break
		}
		m.manage(key)
	case "esc":
		m.mark, m.threads = nil, false
	case "t":
		m.toggleRaw()
	case "v":
		m.threads = false
		if cell(m.rows, m.cursor).Start < 0 {
			m.notice = "Select mapped text, or press t for raw source"
			break
		}
		start := m.cursor
		m.mark = &start
	case "c", "H":
		if m.mark == nil {
			m.notice = "Use v to select a passage first"
			break
		}
		start, end, err := m.rows.Range(m.mark.row, m.mark.col, m.cursor.row, m.cursor.col)
		if err != nil {
			m.notice = err.Error()
			break
		}
		if key == "c" && m.batch != nil {
			m.privateSelection(start, m.view.Markdown[start:end])
			return nil
		}
		a := m.action("comment")
		a.Start, a.Quote = &start, m.view.Markdown[start:end]
		if key == "H" {
			a.Op = "highlight"
			return m.submit(a)
		}
		m.beginDraft(a)
	case "[", "]", "r", "x":
		if m.mark != nil {
			m.notice = "Esc to cancel selection first"
			break
		}
		t := m.current()
		switch {
		case key == "[":
			m.cycle(-1)
		case key == "]":
			m.cycle(1)
		case t == nil:
			m.notice = "No thread selected · [ ] choose"
		case key == "r":
			if t.Status != "open" {
				m.notice = "Thread resolved"
				if m.canResolve() {
					m.notice += "; x to reopen"
				}
				break
			}
			if m.batch != nil && !m.view.Presentation.Finished {
				m.privateReply(t)
				return nil
			}
			a := m.action("reply")
			a.ID = t.ID
			m.beginDraft(a)
		case key == "x":
			a := m.action("resolve")
			if t.Status == "resolved" {
				a.Op = "reopen"
			}
			a.ID, a.Author = t.ID, ""
			return m.submit(a)
		}
	case "e":
		return m.edit()
	default:
		if m.threads {
			m.scrollDiscussion(key)
		} else {
			m.move(key)
		}
	}
	return nil
}

func (m *model) toggleRaw() {
	fromDrawing := m.rows[m.cursor.row].drawing
	m.raw = !m.raw
	m.reflow()
	m.wrapDiscussion()
	if m.questions == nil && m.threads && m.current() != nil && m.mark == nil && m.highlights.targets[m.active].row >= 0 {
		m.followThread()
	} else if m.rows[m.cursor.row].drawing {
		m.goTo(m.cursor)
	}
	if fromDrawing && m.raw {
		// Don't strand the opening fence at the bottom of the pane.
		m.top = max(0, m.cursor.row-2)
		m.follow()
	}
}

func (m *model) action(op string) session.Action {
	return session.Action{Op: op, Author: m.author, Revision: m.view.Revision, Instance: m.view.Instance}
}

func (m *model) beginDraft(a session.Action) {
	document := m.view.DocumentID
	a.ExpectedDocumentID = &document
	m.draft = &draft{Action: a, store: m.store}
	if old, ok := m.takePrefill(a.ID, !a.Target.IsZero()); ok {
		m.draft.Body, m.draft.record = old.text.body, old.record
		m.checkpoint(m.draft)
	}
	if m.single && a.Op == "reply" {
		m.threads = true
	}
}

func (m *model) editorLine() (int, bool) {
	var offset int
	if m.threads {
		t := m.current()
		if t == nil || t.Location.State != "attached" {
			return 0, false
		}
		offset = *t.Location.Start
	} else {
		p := m.cursor
		if m.mark != nil && m.mark.before(p) {
			p = *m.mark
		}
		var ok bool
		offset, ok = m.rows.EditorOffset(p.row, p.col)
		if !ok {
			if m.mark != nil || m.rows[p.row].media.end == 0 {
				return 0, false
			}
			offset = m.readingOffset()
		}
	}
	return 1 + strings.Count(m.view.Markdown[:offset], "\n"), true
}

func (m *model) edit() tea.Cmd {
	if m.work != nil {
		m.notice = "Editor unavailable in workspace"
		return nil
	}
	if m.remote {
		m.notice = "Editor is local only"
		return nil
	}
	line, ok := m.editorLine()
	if !ok {
		switch {
		case m.threads:
			m.notice = "No attached passage; Tab to document"
		case markdown.IsDocument(m.view.Path):
			m.notice = "No source line; try t for raw Markdown"
		default:
			m.notice = "No source line; try t for raw HTML"
		}
		return nil
	}
	cmd, err := editorCommand(os.Getenv("EDITOR"), m.target, line)
	if err != nil {
		m.notice = "Editor failed: " + err.Error()
		return nil
	}
	m.task, m.editor = "editor", cmd
	return m.quit()
}

func editorCommand(editor, target string, line int) (*exec.Cmd, error) {
	args := strings.Fields(editor)
	if len(args) == 0 {
		return nil, errors.New("set EDITOR to an executable")
	}
	// Do not pass the path through a shell or reinterpret a leading + as a
	// command. Preserve path components (including .. across symlinks).
	if !filepath.IsAbs(target) {
		dir, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		target = dir + string(filepath.Separator) + target
	}
	cmd := exec.Command(args[0], append(args[1:], fmt.Sprintf("+%d", line), target)...)
	if os.Getenv("DOCT_TOKEN") != "" {
		cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			return strings.EqualFold(key, "DOCT_TOKEN")
		})
	}
	return cmd, nil
}
