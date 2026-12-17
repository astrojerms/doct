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
	deliver(t, m, runes("J"))
	if !m.threads || m.find.message.id != second || m.threadPlace.message != second || m.unread(m.current()) || !strings.Contains(m.View(), "Corrected") || len(m.replies.pending) != 0 {
		t.Fatal("jump did not focus the current visible message")
	}
	refreshDiscussion(t, m, host)
	if len(m.replies.pending) != 0 {
		t.Fatal("replayed a visited alert")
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
