package tui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
)

func refreshDiscussion(t *testing.T, m, host *model) {
	t.Helper()
	fresh, err := session.LocalView(host.target)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Instance, fresh.Presentation = m.view.Instance, m.view.Presentation
	deliver(t, m, snapshotMsg{view: fresh})
}

func TestPresentationMixedReplyOrdering(t *testing.T) {
	privateHome(t)
	host := discussion(t, "Question")
	m := presentView(t, host.view)
	m.persist, m.reader.Confirm = true, true
	m.bindProfile()
	id := m.current().ID
	deliver(t, m, runes("rPrivate"))
	composeKeys(t, m, tea.KeyCtrlJ, tea.KeyTab)
	enterField(t, m, "follow-up")
	enterField(t, m, "gv$cPassage comment")
	enterField(t, m, "rSecond")
	enterField(t, m, "VnNevidence")
	enterField(t, m, "ne!")
	m.loadDrafts(nil)
	if len(m.saved) != 0 || len(m.current().Messages) != 1 || !m.unsent() {
		t.Fatal("private reply escaped into discussion or ordinary checkpoints")
	}
	enterField(t, host, "rA different answer")
	refreshDiscussion(t, m, host)
	if !m.batch.comments[0].Stale || m.batch.comments[1].Stale || !m.batch.comments[2].Stale || m.batch.noteStale {
		t.Fatal("thread-only refresh did not isolate reply guards")
	}
	deliver(t, m, runes("r"))
	if !strings.Contains(flushProposal(t, m), "A different answer") {
		t.Fatal("inspection omitted current discussion")
	}
	enterField(t, host, "rChanged again")
	refreshDiscussion(t, m, host)
	deliver(t, m, runes("y"))
	if !m.batch.comments[2].Stale {
		t.Fatal("approved a guard fetched after inspection")
	}
	for _, i := range []int{2, 0} {
		deliver(t, m, runes("r"))
		flushProposal(t, m)
		deliver(t, m, runes("y"))
		if m.batch.comments[i].Stale {
			t.Fatal("thread inspection did not renew selected reply")
		}
		if i == 2 {
			flushProposal(t, m)
			deliver(t, m, runes("s"))
			if !strings.Contains(m.View(), "STALE #1") {
				t.Fatal("one inspection renewed both replies")
			}
			deliver(t, m, runes("n"))
		}
	}
	flushProposal(t, m)
	_, cmd := m.Update(runes("s"))
	if cmd == nil {
		t.Fatal(m.View())
	}
	s := m.batch.pending.request
	guard := threadGuard(m.current())
	if s.Note != "evidence" || !reflect.DeepEqual(s.Comments, []review.DraftComment{{Start: 0, Quote: "Passage", Body: "Passage comment"}}) ||
		!reflect.DeepEqual(s.Replies, []review.DraftReply{{Index: 0, ThreadID: id, Guard: guard, Body: "Private\nfollow-up"}, {Index: 2, ThreadID: id, Guard: guard, Body: "Second!"}}) {
		t.Fatalf("wrong submission after renewal: %+v", s)
	}
}

func TestPresentationReplyGuardDuringCompositionAndFinish(t *testing.T) {
	host := discussion(t, "Question")
	m := presentView(t, host.view)
	deliver(t, m, runes("rMy reply"))
	guard := m.draft.Guard
	enterField(t, host, "rChanged")
	refreshDiscussion(t, m, host)
	v := m.view
	p := *v.Presentation
	p.Finished, p.Cursor = true, 1
	v.Presentation = &p
	deliver(t, m, snapshotMsg{view: v})
	if !m.draft.stale || !strings.Contains(m.View(), "My reply") {
		t.Fatal("lost private composition or adopted changed guard")
	}
	composeKeys(t, m, tea.KeyEnter)
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	deliver(t, m, runes("s"))
	if m.batch.pending != nil || !m.batch.comments[0].Stale || m.batch.comments[0].Guard != guard || !strings.Contains(m.View(), "Review finished") {
		t.Fatal("peer finish converted or published unsent reply")
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("r"))
	if m.draft.Op != "reply" || m.draft.Body != "" || !strings.Contains(m.View(), "Immediate") {
		t.Fatal("new post-finish reply reused private work")
	}
}

func TestPresentationReplyAlertIdentityAndFocus(t *testing.T) {
	host := discussion(t, "Question", "Old answer")
	m := presentView(t, host.view)
	enterField(t, m, "AAda")
	id := m.current().ID
	if len(m.replies.pending) != 0 {
		t.Fatal("announced initial history")
	}
	deliver(t, m, runes("gv$cKeep typing"))
	composeKeys(t, m, tea.KeyLeft)
	at, mark, caret := m.cursor, *m.mark, m.draft.caret()
	deliver(t, m, connectionMsg{false})
	post := func(author, body string) string {
		t.Helper()
		res, err := session.LocalApply(host.target, session.Action{Op: "reply", ID: id, Author: author, Body: body})
		if err != nil {
			t.Fatal(err)
		}
		messages := res.Thread.Messages
		return messages[len(messages)-1].ID
	}
	first := post("Kai", "One")
	post("Ada", "Mine")
	second := post("Kim", "Two")
	m.streaming = true
	refreshDiscussion(t, m, host)
	if !strings.Contains(m.View(), "2 new replies") || m.cursor != at || m.mark == nil || *m.mark != mark || m.threads || m.draft.caret() != caret || m.draft.Body != "Keep typing" || !m.unread(m.current()) {
		t.Fatal("alerts moved focus, marked the thread read or missed reconnect replies")
	}
	peerChange(t, host, "edit", second, "Corrected")
	refreshDiscussion(t, m, host)
	if len(m.replies.pending) != 2 {
		t.Fatal("edit produced a duplicate alert")
	}
	peerChange(t, host, "delete", first, "")
	refreshDiscussion(t, m, host)
	if !strings.Contains(m.View(), "1 new reply") {
		t.Fatal("withdrawn reply retained")
	}
	composeKeys(t, m, tea.KeyEnter)
	if _, read := m.Update(runes("J")); read == nil || m.threads || !m.unread(m.current()) {
		t.Fatal("jump visited the cached reply without requesting a fresh snapshot")
	}
	refreshDiscussion(t, m, host)
	if !m.threads || m.find.message.id != second || m.threadPlace.message != second || m.unread(m.current()) || !strings.Contains(m.View(), "Corrected") || len(m.replies.pending) != 0 {
		t.Fatal("jump did not focus the current visible message")
	}
	refreshDiscussion(t, m, host)
	if len(m.replies.pending) != 0 {
		t.Fatal("replayed a visited alert")
	}
}

func TestPresentationReplyJumpDuringRefresh(t *testing.T) {
	for _, mode := range []string{"corrected", "withdrawn", "preview", "typing", "reviewer", "listener"} {
		t.Run(mode, func(t *testing.T) {
			host := discussion(t, "Reading here")
			reading := host.current().ID
			enterField(t, host, "gv$cQuestion")
			thread := host.current().ID
			m := presentView(t, host.view)
			enterField(t, m, "AAda")
			if m.current().ID != reading {
				deliver(t, m, runes("]"))
			}
			preview := mode == "preview" || mode == "listener"
			if preview {
				enterField(t, m, "VNKeep this note")
			}
			post := func(body string) replyAlert {
				t.Helper()
				res, err := session.LocalApply(host.target, session.Action{Op: "reply", ID: thread, Author: "Kai", Body: body})
				if err != nil {
					t.Fatal(err)
				}
				messages := res.Thread.Messages
				return replyAlert{thread, messages[len(messages)-1].ID}
			}
			first, other := post("Old text"), post("Another reply")
			refreshDiscussion(t, m, host)
			at := m.cursor
			checkReading := func() {
				t.Helper()
				if m.current().ID != reading || m.cursor != at || m.find.message.id != "" || m.batch.preview != preview ||
					!m.unread(&m.view.Threads[m.threadIndex(thread)]) || strings.Contains(m.View(), "Old text") {
					t.Fatalf("jump moved focus, exposed cached text or marked the target read:\n%s", m.View())
				}
			}

			// Hold an ordinary invalidation's snapshot across J. Even its
			// successful response predates the requested visibility check.
			_, read := m.Update(connectionMsg{true})
			delayed := snapshotMsg{view: m.view}
			if read == nil {
				t.Fatal("invalidation did not start a read")
			}
			switch mode {
			case "corrected":
				peerChange(t, host, "edit", first.message, "Corrected text")
			case "withdrawn", "preview":
				peerChange(t, host, "delete", first.message, "")
			}
			if _, cmd := m.Update(runes("J")); cmd != nil || !reflect.DeepEqual(m.replies.pending, []replyAlert{first, other}) {
				t.Fatal("jump consumed or bypassed the outstanding read")
			}
			checkReading()
			if _, next := m.Update(delayed); next == nil {
				t.Fatal("jump accepted a snapshot requested before J")
			}
			checkReading()

			switch mode {
			case "typing":
				deliver(t, m, runes("rKeep typing"))
				composeKeys(t, m, tea.KeyLeft)
			case "reviewer":
				enterField(t, m, "AKai")
			case "listener":
				replacement := m.view
				replacement.Instance = "replacement"
				deliver(t, m, snapshotMsg{view: replacement})
				if m.batch.locked == "" || m.find.message.id != "" || m.current().ID != reading || strings.Contains(m.View(), "Keep this note") {
					t.Fatal("followed a matching ID under a replacement listener")
				}
				return
			}
			refreshDiscussion(t, m, host)
			switch mode {
			case "corrected":
				if !m.threads || m.current().ID != thread || m.find.message.id != first.message || m.threadPlace.message != first.message ||
					m.unread(m.current()) || !strings.Contains(m.View(), "Corrected text") || strings.Contains(m.View(), "Old text") {
					t.Fatalf("did not visit the exact corrected reply:\n%s", m.View())
				}
			case "typing":
				if m.current().ID != reading || m.draft == nil || m.draft.ID != reading || m.draft.Body != "Keep typing" || m.draft.tail != 1 ||
					len(m.replies.pending) != 2 || !m.unread(&m.view.Threads[m.threadIndex(thread)]) {
					t.Fatal("late jump displaced a new composition or consumed the alert")
				}
				return
			case "reviewer":
				if m.author != "Kai" || len(m.replies.pending) != 0 || m.current().ID != reading || m.find.message.id != "" {
					t.Fatal("late jump followed another reviewer's alert")
				}
				return
			default:
				checkReading()
				if preview && !strings.Contains(m.View(), "Keep this note") {
					t.Fatal("withdrawal closed or lost the private preview")
				}
			}
			if !reflect.DeepEqual(m.replies.pending, []replyAlert{other}) {
				t.Fatal("jump redirected to or consumed the other pending reply")
			}
		})
	}
}

func TestPresentationHostEvidence(t *testing.T) {
	m := presentationModel(t)
	m.resize(112, 24)
	p := m.view.Presentation
	const reminder = "Check my doct review"
	check := func(label string, manual bool) {
		t.Helper()
		s := plainView(m.View())
		if !strings.Contains(s, label) || strings.Contains(s, reminder) != manual {
			t.Fatalf("wrong next turn for %q: %s", label, s)
		}
	}
	check("Manual", true)
	p.Host = &session.HostActivity{Phase: "disconnected"}
	check("Host disconnected", true)
	p.Host.Phase = "waiting"
	check("Host waiting", false)
	p.Cursor = 2
	check("Awaiting pickup", false)
	p.Host.Phase, p.Host.Cursor = "reviewing", 1
	check("Host reviewing · cursor 1 · Awaiting pickup: 2", false)
	p.Host.Phase, p.Finished = "responding", true
	check("Host responding · cursor 1", false)
	check("Review finished", false)
	deliver(t, m, connectionMsg{false})
	check("Reconnecting", false)
	if strings.Contains(m.View(), "Host responding") {
		t.Fatal("stale activity remained live")
	}
}
