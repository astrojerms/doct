// Package tui provides keyboard-driven document and workspace review.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

// Run owns the terminal until the user quits, yielding it to a local editor
// only between programs. ExecProcess replaces the input reader without closing
// it; a normal shutdown closes it and restores the terminal before the handoff.
func Run(target, author string, out io.Writer, images asset.Set) error {
	m := newModel(context.Background(), target, author)
	m.images = images
	return run(m, out)
}

func run(m *model, out io.Writer) error {
	defer func() { m.finishRun() }()
	file, ok := out.(*os.File)
	if !ok || !term.IsTerminal(file.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("tui requires a terminal for input and output")
	}
	// Keep the shell's modes across every takeover, including a crashed
	// editor or a partial console setup. Windows has separate console modes.
	input, err := term.GetState(os.Stdin.Fd())
	if err != nil {
		return fmt.Errorf("save terminal input: %w", err)
	}
	output, err := term.GetState(file.Fd())
	if err != nil {
		return fmt.Errorf("save terminal output: %w", err)
	}
	restore := func() error {
		if err := errors.Join(term.Restore(os.Stdin.Fd(), input), term.Restore(file.Fd(), output)); err != nil {
			return fmt.Errorf("restore terminal modes: %w", err)
		}
		return nil
	}

	reader, err := preferences.Load()
	if err != nil {
		return err
	}
	in := &terminalInput{File: os.Stdin, model: m}
	m.reader, m.persist = reader, true
	for {
		m.display.File = file
		m.display.size = func() (int, int, error) { return term.GetSize(file.Fd()) }
		opts := []tea.ProgramOption{tea.WithOutput(&m.display), tea.WithAltScreen(), in.option()}
		if m.work != nil {
			opts = append(opts, tea.WithReportFocus())
		}
		p := tea.NewProgram(m, opts...)
		m.send = p.Send
		_, err := p.Run()
		m.cancel() // Also stop the watcher if Bubble Tea exited on its own.
		if done := m.presence.done; done != nil {
			// The program no longer accepts input. Finish the bounded leave
			// before closing the workspace or handing off to another document.
			<-done
		}
		if err != nil {
			// Bubble Tea starts the renderer before Init, then creates the
			// input reader. Reader setup errors bypass shutdown. Release stops
			// the renderer and undoes paste, cursor and alternate-screen modes.
			// Before Init it would block on an unstarted renderer; killed
			// programs have already shut down and closed their reader.
			if m.rendererStarted && !errors.Is(err, tea.ErrProgramKilled) {
				err = errors.Join(err, p.ReleaseTerminal())
			}
			return errors.Join(err, restore())
		}
		if m.next != nil {
			// The workspace binding is fresh; the reading session isn't.
			m.next.reader, m.next.persist = m.reader, m.persist
			m.next.geometry = panes(m.width, m.height, m.solo)
			m.next.threads = m.solo && m.threads
			m = m.next
			in = in.handoff(m)
			continue
		}
		if m.fatal != nil || m.editor == nil {
			return m.fatal
		}
		if err := m.runEditorInTerminal(file, restore); err != nil {
			m.cancel()
			return err
		}
		// An external editor owned stdin and may have consumed any continuation.
		in = &terminalInput{File: os.Stdin, model: m}
	}
}

// Only the final program joins accepted receipts, after giving up the
// terminal. Queued or fenced submissions never belong to this group.
func (m *model) finishRun() {
	m.cancel()
	if m.work != nil {
		m.work.close()
	}
	if m.cleanups != nil {
		m.cleanups.Wait()
	}
}

func (m *model) runEditorInTerminal(out *os.File, restore func() error) error {
	// Ctrl+C in cooked mode goes to the whole foreground process group.
	// Let the editor handle it without terminating the review as well.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	m.runEditor(out)
	if err := restore(); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		m.resume = out
	}
	return nil
}

func (m *model) runEditor(out io.Writer) {
	cmd := m.editor
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
	m.notice = "Editor closed"
	if err := cmd.Run(); err != nil {
		m.notice = "Editor failed: " + err.Error()
	}
	// Keep the review, not the old program's pending reads or callbacks.
	// Init will subscribe again and request a fresh snapshot even on failure.
	m.programState = newProgramState(context.Background())
}

type programState struct {
	ctx                                context.Context
	cancel                             context.CancelFunc
	send                               func(tea.Msg)
	editor                             *exec.Cmd
	resume                             *os.File
	rendererStarted                    bool
	fatal, refreshErr                  error
	streaming, loading, dirty, syncing bool
	obsolete                           bool
	task                               string
}

func newProgramState(parent context.Context) programState {
	ctx, cancel := context.WithCancel(parent)
	return programState{ctx: ctx, cancel: cancel, syncing: true}
}

type model struct {
	programState
	work                *workspaceState
	nav                 *navigator
	bound               *workspace.Document
	launch              catalog.Target
	share               *shareRequest
	next                *model
	cleanups            *sync.WaitGroup // Shared across programs in this terminal run.
	display             terminalDisplay
	keyFrame            *proposalFrame
	console             *inputRead
	inspection          uint64
	target, author      string
	remote, fixedAuthor bool
	view                session.View
	images              asset.Set
	hidePreviews        bool
	thumbnails          thumbnailCache
	targets             *targetPicker
	questions           *questionPanel
	savedID, savedOp    string
	notice, noticeHint  string

	reader  preferences.Reader
	persist bool
	continuity
	find findState
	geometry
	rows               Rows
	pageWidth          int
	pageCompact        bool
	cursor             point
	mark               *point
	top, column        int
	raw, threads, help bool
	helpTop            int
	highlights         projections
	active, threadTop  int
	discussion         []string
	discussionScroll
	draft                *draft
	draftPost            *atomic.Uint32 // Shared with the submit command.
	quitPending          bool
	quitChecking         *draftQuitCheck
	quitOffscreenWarning bool
	quitDraftCode        consoleConfirmation
	quitCodeSeed         int
	quitCodesIssued      int
	panel                *discussionPanel
	batch                *privateReview
	replies              replyAlerts
	presence             presenceState

	compare    *comparisonState
	compareGen uint64
	live       liveState
}

func newModel(ctx context.Context, target, author string) *model {
	return &model{programState: newProgramState(ctx),
		target: target, author: author, fixedAuthor: author != "", remote: session.Remote(target),
		geometry: panes(80, 24, false)}
}

type connectionMsg struct{ online bool }
type stoppedMsg struct{ err error }
type retryMsg struct{ watch bool }
type snapshotMsg struct {
	view session.View
	err  error
}
type draftCheckpoint struct {
	store  interface{ Discard(preferences.Draft) error }
	record preferences.Draft
}

type appliedMsg struct {
	result     session.Result
	err        error
	post       *atomic.Uint32
	checkpoint *draftCheckpoint // Exact replacement written before the attempted post.
	unsent     bool             // The write did not start; nil error means it was fenced.
	markerErr  bool
}

type postDiscardedMsg struct {
	post   *atomic.Uint32
	record preferences.Draft
	err    error
}

// Start the exact discard at acceptance. The retiring program may never
// execute its command, so only result delivery can depend on it.
func (m *model) discardPostedDraft(post *atomic.Uint32, checkpoint *draftCheckpoint) tea.Cmd {
	if m.cleanups == nil {
		m.cleanups = new(sync.WaitGroup)
	}
	result := make(chan postDiscardedMsg, 1)
	m.cleanups.Go(func() {
		result <- postDiscardedMsg{post, checkpoint.record, checkpoint.store.Discard(checkpoint.record)}
	})
	return func() tea.Msg { return <-result }
}

const (
	draftPostQueued uint32 = iota
	draftPostFenced
	draftPostStarted
)

// A queued write can be fenced, but a started write must keep its receipt
// uncertain until the worker reports back.
func (m *model) fenceDraftPost() bool {
	post := m.draftPost
	return post != nil && (post.CompareAndSwap(draftPostQueued, draftPostFenced) || post.Load() == draftPostFenced)
}

// A fenced write can no longer take ownership of its checkpoint or post.
// Explicit exit can check recovery immediately, without waiting for its worker.
func (m *model) releaseFencedDraftPost() bool {
	if !m.fenceDraftPost() {
		return false
	}
	m.draftPost, m.task = nil, ""
	return true
}

func (m *model) revokeDraftPost() {
	if m.draftPost != nil {
		m.fenceDraftPost()
		m.draftPost, m.task = nil, ""
	}
}

func (m *model) Init() tea.Cmd {
	m.rendererStarted = true
	if out := m.resume; out != nil {
		// Termios doesn't restore emulator modes. Bubble Tea has now entered
		// the alternate screen and enabled bracketed paste, but hasn't started
		// reading yet. Replace kitty's flags on this screen only, without
		// pushing or popping the shell's keyboard stack.
		const resetInput = "\x1b[>4;0m\x1b[=0u" + // xterm modifyOtherKeys, kitty
			"\x1b[?1l\x1b>" + // normal cursor keys and numeric keypad
			"\x1b[?9;1000;1001;1002;1003;1004;1006l" // mouse and focus reports
		m.resume = nil
		if _, err := out.WriteString(resetInput); err != nil {
			m.fatal = fmt.Errorf("restore terminal input after editing: %w", err)
			return m.quit()
		}
	}
	if m.nav != nil {
		return m.initNavigator()
	}
	if m.bound != nil {
		return m.watchDocument()
	}
	ctx, target, send := m.ctx, m.target, m.send
	return func() tea.Msg {
		return stoppedMsg{session.WatchConnection(ctx, target,
			func() { send(connectionMsg{true}) },
			func() { send(connectionMsg{false}) })}
	}
}

func (m *model) quit() tea.Cmd {
	// Bubble Tea runs Quit asynchronously. Close dispatch now, before any
	// queued input or callbacks can start more work in this program.
	m.fenceDraftPost()
	m.cancel()
	m.presence.end()
	return tea.Quit
}

func (m *model) fail(err error) tea.Cmd {
	m.revokeDraftPost()
	m.fatal, m.batch = err, nil
	if m.work != nil {
		m.work.clearPersonal()
		m.nav, m.share, m.launch = nil, nil, catalog.Target{}
	}
	m.draft, m.panel, m.targets, m.questions = nil, nil, nil, nil
	m.clearComparison()
	m.continuity, m.find = continuity{}, findState{}
	m.view, m.rows, m.discussion, m.mark = session.View{}, nil, nil, nil
	m.discussionScroll = discussionScroll{}
	return m.quit()
}

func (m *model) Update(msg tea.Msg) (_ tea.Model, cmd tea.Cmd) {
	if m.ctx.Err() != nil {
		if m.batch == nil || m.batch.locked == "" {
			return m, nil
		}
		switch msg.(type) {
		case inputKey, tea.KeyMsg, tea.WindowSizeMsg:
		default:
			return m, nil
		}
	}
	if result, ok := msg.(offscreenDraftResult); ok {
		return m, m.finishOffscreenDraftQuit(result)
	}
	if m.nav != nil {
		return m, m.navigate(msg)
	}
	if update, ok := msg.(presenceMsg); ok {
		return m, m.receivePresence(update)
	}
	// A key, a recovery or a live change can open, resize or close the editor.
	defer m.fitComposer()
	defer func() {
		if b := m.batch; b != nil && b.recovery.dirty && !b.recovery.scheduled && m.ctx.Err() == nil {
			b.recovery.scheduled = true
			cmd = tea.Batch(cmd, func() tea.Msg { return checkpointReviewMsg{b} })
		}
	}()
	switch msg := msg.(type) {
	case checkpointReviewMsg:
		if b := m.batch; b == msg.batch {
			b.recovery.scheduled = false
			if b.recovery.dirty {
				m.saveReview()
			}
		}
	case tea.FocusMsg:
		if m.bound != nil && m.streaming {
			return m, m.refresh()
		}
	case watchedView:
		if errors.Is(msg.err, workspace.ErrDisconnected) {
			// The same watcher reconnects. A read started on the previous
			// connection cannot re-enable writes, even if it arrives later.
			m.disconnect()
			return m, nil
		}
		if msg.err != nil {
			return m, m.unavailable(msg.err)
		}
		if m.view.Revision == "" {
			return m, m.arrive(msg.view)
		}
		if m.changedAuthority(msg.view) {
			return m, m.unavailable(session.ErrAccess)
		}
		// A notification can predate an in-flight write. Coalesce it
		// with any pending refresh, never install it over a receipt.
		m.streaming = true
		return m, m.refresh()
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case inputKey:
		m.keyFrame = msg.read.frame
		return m, m.inputKey(msg)
	case tea.KeyMsg:
		m.keyFrame = m.display.Load()
		// Native console events can predate the frame loaded at dispatch.
		// Treat the entire answer as input, never as a series of commands.
		if p := m.panel; !m.quitPending && m.console != nil && p != nil && p.activity == "Proposal" && p.pending.Op != "" &&
			m.task == "" && !m.console.stopped && msg.Type != tea.KeyCtrlC && msg.Type != tea.KeyEsc {
			return m, m.consoleDecision(msg)
		}
		return m, m.keys(msg)
	case connectionMsg:
		if !msg.online {
			m.replies.follow = replyAlert{}
			m.disconnect()
			break
		}
		m.streaming = true
		return m, m.refresh()
	case stoppedMsg:
		m.streaming, m.obsolete = false, m.loading
		m.suspendReview(msg.err)
		return m, m.retry(msg.err)
	case retryMsg:
		if msg.watch {
			return m, m.Init()
		}
		if m.refreshErr != nil && m.streaming && !m.loading {
			return m, m.refresh()
		}
	case snapshotMsg:
		// Even an otherwise obsolete read can report a revoked credential.
		if msg.err != nil && m.bound != nil && !errors.Is(msg.err, session.ErrSnapshotInterrupted) {
			return m, m.unavailable(msg.err)
		}
		if errors.Is(msg.err, session.ErrAccess) {
			return m, m.lockReview(msg.err)
		}
		if msg.err == nil && m.changedAuthority(msg.view) {
			if m.bound != nil {
				return m, m.unavailable(session.ErrAccess)
			}
			return m, m.lockReview(errors.New("session identity or role changed; reconnect to continue"))
		}
		m.suspendReview(msg.err)
		obsolete := m.obsolete
		m.loading, m.obsolete = false, false
		if !m.streaming || m.task != "" {
			break // the next connection or task completion will request a snapshot
		}
		if obsolete {
			return m, m.refresh() // this read predates the write, edit or reconnect
		}
		if msg.err != nil {
			m.checkComparisonLocation()
			return m, m.retry(msg.err)
		}
		if m.view.Revision == "" && msg.view.Actor == nil && !m.fixedAuthor {
			author, err := preferences.Author()
			if err != nil {
				return m, m.fail(err)
			}
			m.useDefault(author)
		}
		// A newer invalidation during reconnect still needs a fresh read.
		m.refreshErr = nil
		m.syncing = m.bound != nil && m.syncing && m.dirty
		if m.batch != nil {
			m.batch.unavailable = false
		}
		m.install(msg.view)
		if m.dirty {
			return m, m.refresh()
		}
		if m.quitChecking != nil && m.quitChecking.store != nil {
			if cmd := m.finishDraftQuit(); cmd != nil {
				return m, cmd
			}
		}
		if m.replies.follow.message != "" {
			m.finishReplyJump()
		}
		m.finishRecovery()
		if m.batch != nil && m.batch.prompt == "checking" {
			m.finishUnlock()
		}
		if m.share != nil {
			m.finishShare()
		}
	case deliveryMsg:
		return m, m.delivered(msg)
	case roundMsg:
		return m, m.installRound(msg)
	case markedMsg:
		return m, m.finishMark(msg)
	case appliedMsg:
		// A stale preflight still speaks for this live credential, but
		// its other results must not settle a subsequent action.
		if errors.Is(msg.err, session.ErrAccess) {
			if m.bound != nil {
				return m, m.unavailable(msg.err)
			}
			return m, m.lockReview(msg.err)
		}
		if msg.post != m.draftPost {
			return m, nil
		}
		checkpoint := msg.checkpoint
		if d := m.draft; d != nil && checkpoint != nil {
			d.record, d.checkpointFailed = checkpoint.record, false
			if msg.err != nil {
				d.unconfirmed = true
			}
		}
		settlingExit := m.quitPending && m.draftPost != nil
		if m.bound != nil && errors.Is(msg.err, catalog.ErrUnavailable) {
			if msg.unsent {
				m.task = ""
			}
			return m, m.unavailable(msg.err)
		}
		switch {
		case msg.markerErr:
			m.draft.checkpointFailed = true
			if errors.Is(msg.err, preferences.ErrDraftChanged) {
				m.notice = "Draft changed · B drafts"
			} else {
				m.memoryOnly = true
				m.notice = "Could not mark saved draft for sending"
			}
		case msg.err != nil:
			m.suspendReview(msg.err)
			if errors.Is(msg.err, session.ErrStale) || errors.Is(msg.err, session.ErrDenied) || m.panel != nil {
				m.invalidate()
			} else if !msg.unsent && m.draft != nil {
				// A second Enter could duplicate a write that actually succeeded.
				m.draft.unconfirmed = true
			}
			m.notice = "Check review before retry"
			if m.bound == nil {
				m.notice += ": " + msg.err.Error()
			} else if errors.Is(msg.err, session.ErrStale) {
				m.notice += ": stale action"
			} else if errors.Is(msg.err, session.ErrDenied) {
				m.notice += ": not permitted"
			}
		case !msg.unsent:
			m.savedOp = m.task
			if msg.result.Thread != nil {
				m.savedID = msg.result.Thread.ID
			}
			m.mark, m.draft, m.panel = nil, nil, nil
			if checkpoint != nil {
				return m, m.discardPostedDraft(msg.post, checkpoint)
			}
		}
		m.draftPost, m.task = nil, ""
		return m, m.afterDraftPost(settlingExit)
	case postDiscardedMsg:
		if msg.post != m.draftPost {
			return m, nil
		}
		m.finishDiscard(msg.record, msg.err)
		m.draftPost, m.task = nil, ""
		return m, m.afterDraftPost(m.quitPending)
	}
	return m, nil
}

func (m *model) afterDraftPost(settlingExit bool) tea.Cmd {
	if settlingExit {
		if m.batch != nil {
			m.closeDraftQuit()
			if cmd := m.leaveReview(); cmd != nil {
				return cmd
			}
		} else if cmd := m.checkDraftQuit(); cmd != nil || m.quitChecking != nil {
			return cmd
		}
	}
	return m.refresh()
}

func (m *model) changedAuthority(v session.View) bool {
	return m.view.Revision != "" && (differentPresentation(m.view, v) || !reflect.DeepEqual(m.view.Actor, v.Actor) ||
		(m.bound != nil || m.view.Actor != nil) && m.view.Instance != v.Instance ||
		m.bound != nil && m.view.DocumentID != v.DocumentID)
}

func (m *model) disconnect() {
	m.streaming, m.syncing, m.obsolete = false, true, m.loading
	m.presence.disconnect()
	if m.quitChecking != nil && m.quitChecking.store != nil {
		m.warnDraftQuit()
	}
}

func (m *model) retry(err error) tea.Cmd {
	m.replies.follow = replyAlert{}
	if m.bound != nil && (m.view.Revision == "" || !errors.Is(err, session.ErrSnapshotInterrupted)) {
		return m.unavailable(err)
	}
	if m.view.Revision == "" || errors.Is(err, session.ErrAccess) {
		return m.lockReview(err)
	}
	if m.quitChecking != nil && m.quitChecking.store != nil {
		m.warnDraftQuit()
	}
	m.refreshErr, m.syncing = err, true
	m.presence.disconnect()
	retry := retryMsg{watch: !m.streaming}
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return retry })
}

// Treat notifications as invalidations, not as individual changes. Serialize
// reads, coalescing notifications during a request.
func (m *model) refresh() tea.Cmd {
	if !m.streaming {
		return nil
	}
	if m.loading || m.task != "" {
		m.dirty = true
		return nil
	}
	m.loading, m.dirty = true, false
	ctx, target, remote, images := m.ctx, m.target, m.remote, m.images
	if doc := m.bound; doc != nil {
		return m.work.request(ctx, func() tea.Msg {
			v, err := doc.Read(ctx)
			return snapshotMsg{v, err}
		})
	}
	return func() tea.Msg {
		v, err := session.ReadWithAssets(ctx, target, images)
		if err == nil && remote && v.Instance == "" {
			err = errors.New("session document has no server instance")
		}
		return snapshotMsg{v, err}
	}
}

func (m *model) submit(a session.Action) tea.Cmd {
	if m.syncing {
		// The footer already reflects the live connection and refresh state.
		return nil
	}
	if a.ExpectedDocumentID != nil && m.fileChanged() {
		m.invalidate()
		return m.refresh()
	}
	var post *atomic.Uint32
	var store *preferences.Terminal
	var record preferences.Draft
	if d := m.draft; d != nil && (a.Op == "comment" || a.Op == "reply") {
		post = new(atomic.Uint32)
		m.draftPost = post
		if d.store != nil && d.record.Key != "" {
			// Bind the pending body and guards to the saved key and digest,
			// even if the most recent edit could not update that checkpoint.
			store, record = d.store, d.record
			record.Revision, record.Thread, record.Target = a.Revision, a.ID, a.Target
			record.Start, record.Quote, record.Body = a.Start, a.Quote, a.Body
		}
	}
	m.task, m.syncing, m.obsolete = a.Op, true, m.loading
	ctx, target, displayed, images := m.ctx, m.target, m.view, m.images
	var preflight tea.Cmd
	var apply tea.Cmd = func() tea.Msg {
		result, err := session.ApplyWithAssets(ctx, target, a, images)
		return appliedMsg{result: result, err: err, post: post}
	}
	if doc := m.bound; doc != nil {
		apply = m.work.request(ctx, func() tea.Msg {
			result, err := doc.Apply(ctx, displayed, a)
			return appliedMsg{result: result, err: err, post: post}
		})
		if post != nil {
			preflight = m.work.request(ctx, func() tea.Msg {
				v, err := doc.Read(ctx)
				return postPreflight(displayed, v, a, err)
			})
		}
	} else if a.ExpectedDocumentID != nil {
		preflight = func() tea.Msg {
			v, err := session.ReadWithAssets(ctx, target, images)
			return postPreflight(displayed, v, a, err)
		}
	}
	return func() tea.Msg {
		skipped := appliedMsg{post: post, unsent: true}
		if ctx.Err() != nil || post != nil && post.Load() == draftPostFenced {
			return skipped
		}
		if preflight != nil {
			receipt, ok := preflight().(appliedMsg)
			if !ok {
				return skipped
			}
			// An already-running preflight can report revocation even
			// after the user has fenced the actual write.
			if receipt.err != nil {
				receipt.post = post
				return receipt
			}
		}
		if post != nil {
			claim := func() bool {
				return ctx.Err() == nil && post.CompareAndSwap(draftPostQueued, draftPostStarted)
			}
			if store != nil {
				if post.Load() == draftPostFenced || ctx.Err() != nil {
					return skipped
				}
				receipt := draftCheckpoint{store, record}
				marked, err := store.MarkDraftSending(&receipt.record, claim)
				if err != nil {
					return appliedMsg{err: err, post: post, unsent: true, markerErr: true}
				}
				if !marked {
					return skipped
				}
				msg, ok := apply().(appliedMsg)
				if !ok {
					return nil // The workspace program was already cancelled.
				}
				msg.checkpoint = &receipt
				return msg
			}
			if !claim() {
				return skipped
			}
		}
		return apply()
	}
}

// Recheck the live target without refreshing the guards sent to the writer.
// A bound document is re-read only through its existing scoped client.
func postPreflight(displayed, live session.View, a session.Action, err error) appliedMsg {
	if err == nil && (differentPresentation(displayed, live) || !reflect.DeepEqual(displayed.Actor, live.Actor) ||
		displayed.Actor != nil && live.Instance != a.Instance) {
		err = session.ErrAccess
	}
	if err == nil && (live.Instance != a.Instance || a.ExpectedDocumentID != nil && live.DocumentID != *a.ExpectedDocumentID ||
		live.Revision != a.Revision || a.Op == "reply" && replyIndex(live, a.ID) < 0) {
		err = session.ErrStale
	}
	return appliedMsg{err: err, unsent: true}
}

func (m *model) invalidate() {
	if m.panel != nil && (m.panel.pending.Op != "" || m.panel.activity == "Proposal") {
		m.panel.stale = true
	}
	if m.draft != nil && m.draft.Op != "author" && m.draft.Op != "reviewer" && !m.privateEditor() {
		// Losing the target doesn't resolve an earlier write failure.
		m.draft.markStale()
	} else if m.mark != nil {
		m.notice = "Selection stale; use v to select again"
	}
	m.mark = nil
}

func (m *model) install(v session.View) {
	v.HTML = "" // Layout works from the authoritative Markdown in both modes.
	old := m.view
	if old.Actor == nil && v.Actor != nil {
		m.author = "" // Authenticated actions never carry a local display name.
		m.helpTop = 0 // The available commands depend on the authenticated role.
	}
	replaced := m.fileChanged()
	m.checkComparisonLocation()
	if m.savedOp == "" && !replaced && reflect.DeepEqual(old, v) {
		return // An idle heartbeat need not rebuild projections or discussion rows.
	}
	changed := old.Revision != v.Revision || old.Markdown != v.Markdown
	restarted := old.Revision != "" && old.Instance != v.Instance
	switched := replaced || restarted || old.DocumentID != "" && old.DocumentID != v.DocumentID
	initialized := old.DocumentID == "" && v.DocumentID != "" && old.Revision != ""
	if switched || initialized {
		m.presence.end()
	}
	if m.targets != nil && (changed || switched || initialized || !reflect.DeepEqual(old.Artifacts, v.Artifacts)) {
		// Do not interpret a pending Enter against a replacement inventory.
		m.targets = &targetPicker{stale: true}
	}
	if changed || switched {
		m.invalidate()
	} else if d := m.draft; initialized && d != nil && d.Op == "comment" {
		// Only an ongoing text selection can adopt the first ID. A typed
		// selection keeps even the original, uninitialized review guard.
		if d.stale || d.restored || d.unconfirmed || !d.Target.IsZero() {
			d.markStale()
		} else {
			id := v.DocumentID
			d.ExpectedDocumentID = &id
		}
	}
	if d := m.draft; d != nil && !m.privateEditor() && !d.stale && !d.Target.IsZero() {
		if _, _, ok := artifact.Lookup(v.Artifacts, d.Target); !ok {
			d.markStale()
		}
	}
	// An open server restart can keep the same discussion by ID, but not
	// a message selection or a target from a different local profile.
	sameReview := !replaced && old.DocumentID == v.DocumentID
	id, messages := "", 0
	follow := false
	if t := m.current(); t != nil && (!switched || sameReview && m.find.message.id == "") {
		id, messages = t.ID, len(t.Messages)
		follow = changed && !switched && !t.Target.IsZero() && m.mark == nil && m.draft == nil &&
			(m.threads || m.cursor == m.highlights.targets[m.active])
	}
	m.view = v
	if m.questions != nil {
		m.refreshQuestions(changed || switched || initialized)
	}
	m.refreshComparison(!reflect.DeepEqual(old, v))
	if v.Presentation != nil {
		m.trackReplies()
		if m.batch == nil {
			m.batch = &privateReview{}
		} else {
			m.refreshReview(old, changed)
		}
	}
	if switched || initialized || old.Revision == "" {
		if d := m.draft; switched && d != nil && d.Op != "author" {
			// An open server restart on the same review still permits
			// explicit reselection. A different review never does, even
			// if its thread and message IDs match or the old ID returns.
			d.store = nil
			if !sameReview {
				d.detach()
			}
		}
		m.switchProfile(old.Revision != "" && !replaced && old.Instance == v.Instance)
	} else if m.picker != nil && !m.picker.checking && slices.ContainsFunc(m.saved, func(d preferences.Draft) bool { return !m.eligible(d) }) {
		m.picker, m.notice = nil, "Draft stale · B drafts"
	}
	m.refreshFind(id, switched, changed)
	if changed || len(m.rows) == 0 {
		m.reflow()
	} else {
		m.project()
	}
	t := m.current()
	if t == nil || t.ID != id || switched || m.savedID != "" && m.find.message.id == "" {
		m.threadPlace = discussionPlace{}
	}
	m.wrapDiscussion()
	if follow && t != nil && t.ID == id && m.highlights.targets[m.active].row >= 0 {
		m.followThread()
	}
	m.refreshManagement(switched)
	m.recoverParked()
	if d := m.draft; d != nil && d.Op == "reply" {
		if t == nil || t.ID != d.ID || t.Status != "open" {
			d.markStale()
		} else if !d.stale && len(t.Messages) > messages {
			// Reveal new replies without opening a pane the writer hid.
			m.latestDiscussion()
		}
	}
	if m.savedOp == "reply" && !switched {
		m.latestDiscussion()
	}
	if m.savedOp != "" {
		m.notice = "Saved " + m.savedOp
		m.savedID, m.savedOp = "", ""
	}
}
