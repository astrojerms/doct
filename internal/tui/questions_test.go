package tui

import (
	"crypto/rand"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func designQuestion(id, kind, fields string) string {
	return "~~~doct-question\nversion: 1\nid: " + id + "\nkind: " + kind + "\nprompt: Which plan?\n" + fields + "~~~  \n\n"
}

const planOptions = "option: a Same\noption: b Same\noption: c Last\n"

func planView(v session.View, text string) session.View {
	v.Path, v.Markdown = "plan.md", text
	v.Revision = (document.Snapshot{Markdown: []byte(text)}).Revision()
	i := question.Scan(v.Path, []byte(text))
	v.QuestionScan, v.Questions = i.QuestionScan, i.Questions
	return v
}

func TestQuestionNavigationAndIndependentSelection(t *testing.T) {
	source := strings.ReplaceAll("## Café\n\n"+designQuestion("first", "single", planOptions)+"## Café\n\n"+designQuestion("second", "single", planOptions), "\n", "\r\n")
	local := localModel(t, source)
	enterField(t, local, ":Questions")
	deliver(t, local, runes("na"))
	if screen := plainView(local.View()); !strings.Contains(screen, "second") || !strings.Contains(screen, "b · Same") || strings.Contains(screen, "a answer") || local.unsent() {
		t.Fatal(screen)
	}
	if _, err := os.Stat(local.target + ".doct.json"); !os.IsNotExist(err) {
		t.Fatal("inspection initialized a review")
	}
	m := presentView(t, local.view)
	q := &m.view.Questions[1]
	enterField(t, m, "Pn")
	for _, key := range []string{"t", "t"} {
		deliver(t, m, runes(key))
		offset := cell(m.rows, m.cursor).Start
		if offset < q.Start || offset >= q.End || m.mark != nil || m.unsent() {
			t.Fatalf("jump left the selected fence: %d, %s", offset, m.View())
		}
	}
	deliver(t, m, runes("P"))
	if !strings.Contains(m.View(), "Question 2/2") {
		t.Fatal("return lost second occurrence")
	}
	composeKeys(t, m, tea.KeyEnter)
	start := cell(m.rows, m.cursor).Start
	enterField(t, m, "v$cText here")
	enterField(t, m, "Yn")
	enterField(t, m, "Code here")
	items := m.batch.comments
	if len(items) != 2 || items[0].Start != start || !items[0].Target.IsZero() || !strings.HasPrefix(source[start:], items[0].Quote) ||
		items[1].Target.Kind != "artifact" || items[1].Target.Artifact.Kind != "code" || items[1].Start != q.Start || items[0].Answer != nil || items[1].Answer != nil {
		t.Fatalf("text and whole-code discussion confused with answers: %+v", items)
	}
}

func TestQuestionPaletteRevisesInPlaceAndRespectsFinish(t *testing.T) {
	source := designQuestion("one", "approve", "") + designQuestion("limit", "parameter", "type: integer\nmin: 0\nmax: 5\n")
	m := presentView(t, planView(session.View{DocumentID: "doc"}, source))
	enterField(t, m, ":parameter")
	enterField(t, m, "a0")
	deliver(t, m, runes("pa"))
	composeKeys(t, m, tea.KeyDown, tea.KeySpace, tea.KeyEnter, tea.KeyEsc)
	enterField(t, m, ":question limit")
	deliver(t, m, runes("a"))
	composeKeys(t, m, tea.KeyCtrlU)
	enterField(t, m, "4")
	if c := m.batch.comments; len(c) != 2 || c[0].Answer.QuestionID != "limit" || c[0].Answer.Value.Data != 4 || c[1].Answer.Value.Data != false {
		t.Fatal("revisiting by ID appended a duplicate or changed the other item")
	}
	deliver(t, m, runes("pa"))
	composeKeys(t, m, tea.KeyUp, tea.KeySpace)
	v := m.view
	finished := *v.Presentation
	finished.Finished = true
	v.Presentation = &finished
	deliver(t, m, snapshotMsg{view: v})
	composeKeys(t, m, tea.KeyEnter)
	if !m.editingAnswer() || m.batch.comments[1].Answer.Value.Data != false || !strings.Contains(m.View(), "cannot queue") {
		t.Fatal("peer finish discarded or queued an unfinished answer")
	}
	composeKeys(t, m, tea.KeyEsc)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	deliver(t, m, runes("a"))
	if m.editingAnswer() || strings.Contains(m.View(), "a answer") || !strings.Contains(m.View(), "No (false)") {
		t.Fatal("finished presentation accepted an answer or lost the earlier choice")
	}
}

func TestQuestionLossOfEligibilityKeepsPrivateInput(t *testing.T) {
	source := "Intro\n\n" + designQuestion("details", "clarify", "")
	for _, scan := range []string{"", question.Incomplete, question.Unsupported} {
		v := planView(session.View{DocumentID: "doc"}, source)
		m := presentView(t, v)
		deliver(t, m, runes("PaUnfinished"))
		v = m.view
		v.QuestionScan, v.Questions = scan, nil
		deliver(t, m, snapshotMsg{view: v})
		composeKeys(t, m, tea.KeyCtrlR, tea.KeyEnter)
		if !m.editingAnswer() || m.batch.answer.Text != "Unfinished" || !m.batch.answer.Stale || m.batch.prompt != "" || len(m.batch.comments) != 0 {
			t.Fatalf("lost or reused work without an inventory (%s)", scan)
		}
		composeKeys(t, m, tea.KeyCtrlC)
		if m.ctx.Err() != nil || !strings.Contains(m.View(), "Discard unsent") {
			t.Fatal("quit without warning for unsaved input")
		}
		other := presentView(t, v)
		deliver(t, other, runes("P"))
		if other.questions != nil || other.unsent() {
			t.Fatal("inferred a question from unverified source")
		}
		enterField(t, other, "gv$cOrdinary")
		if len(other.batch.comments) != 1 || other.batch.comments[0].Answer != nil {
			t.Fatal("an unavailable inventory disabled or converted a passage comment")
		}
	}
}

func TestQuestionFormsAndMixedPreview(t *testing.T) {
	privateHome(t)
	source := "Passage\n\n" + designQuestion("storage", "single", planOptions+"recommend: c\n") +
		designQuestion("tests", "multiple", planOptions) + designQuestion("priority", "rank", planOptions) +
		designQuestion("cutover", "approve", "recommend: yes\n") + designQuestion("tried", "checklist", planOptions) +
		designQuestion("attempts", "parameter", "type: integer\nmin: -1\nmax: 10\n") +
		designQuestion("name", "parameter", "type: text\n") + designQuestion("fallback", "clarify", "")
	host := localModel(t, source)
	enterField(t, host, "gv$cOriginal")
	m := presentView(t, host.view)
	m.persist = true
	m.bindProfile()
	enterField(t, m, "gv$cFirst")
	deliver(t, m, runes("Pa"))
	composeKeys(t, m, tea.KeyEnter)
	if len(m.batch.comments) != 1 || !strings.Contains(m.View(), "Choose one") || strings.Contains(m.View(), "[x]") {
		t.Fatal("accepted a recommendation or initial focus as a choice")
	}
	composeKeys(t, m, tea.KeyDown, tea.KeySpace, tea.KeyTab)
	enterField(t, m, "Reason")
	composeKeys(t, m, tea.KeyEsc)
	enterField(t, m, "rA reply")
	enterField(t, m, "Pna") // no multiple choice yet
	if !strings.Contains(m.View(), "at least one") || len(m.batch.comments) != 3 {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyDown, tea.KeyDown, tea.KeySpace, tea.KeyUp, tea.KeyUp, tea.KeySpace, tea.KeyEnter)
	enterField(t, m, "na-")
	enterField(t, m, "na") // suggested Yes is not an answer
	if !m.editingAnswer() || strings.Contains(m.View(), "[x]") {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyDown, tea.KeySpace, tea.KeyEnter)
	enterField(t, m, "na") // explicitly reviewed empty list
	enterField(t, m, "na-0")
	for _, s := range []string{"11", "+1", "0.0", "00", " 0", strings.Repeat("1", 100)} {
		composeKeys(t, m, tea.KeyCtrlU)
		enterField(t, m, s)
		if !strings.Contains(m.View(), "Invalid integer") || m.batch.answer.Text != s || len(m.batch.comments) != 7 {
			t.Fatalf("accepted or changed invalid integer %q", s)
		}
	}
	composeKeys(t, m, tea.KeyCtrlU)
	enterField(t, m, "0")
	name := strings.Repeat("é", 512)
	enterField(t, m, "na"+name+"x")
	if !strings.Contains(m.View(), "Invalid text") || m.batch.answer.Text != name+"x" {
		t.Fatal("truncated oversize parameter instead of keeping it editable")
	}
	composeKeys(t, m, tea.KeyBackspace, tea.KeyEnter)
	enterField(t, m, "na ")
	if !strings.Contains(m.View(), "Invalid text") {
		t.Fatal("blank clarification accepted")
	}
	composeKeys(t, m, tea.KeyCtrlU)
	deliver(t, m, runes("Keep q:Vsfy literal"))
	composeKeys(t, m, tea.KeyTab, tea.KeySpace, tea.KeyEnter)
	if !strings.Contains(m.View(), "Explanation cannot be blank") || !m.batch.answer.Explain {
		t.Fatal(m.View())
	}
	composeKeys(t, m, tea.KeyCtrlU, tea.KeyEnter)
	enterField(t, m, "VNImportant")
	deliver(t, m, runes("n"))
	if screen := plainView(m.View()); !strings.Contains(screen, "Choice: b · Same") || !strings.Contains(screen, "Reason") || !strings.Contains(screen, "permanent shared history") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("e"))
	composeKeys(t, m, tea.KeyTab, tea.KeyCtrlU, tea.KeyEnter)
	if !strings.Contains(m.View(), "Summary: Answer to `storage`") || m.batch.index != 1 {
		t.Fatal(m.View())
	}
	m.loadDrafts(nil)
	if len(m.saved) != 0 || m.keptCount() != 0 || len(m.current().Messages) != 1 {
		t.Fatal("private answers escaped into ordinary drafts or discussion")
	}
	if _, cmd := m.Update(runes("s")); cmd != nil || m.batch.pending != nil {
		t.Fatal("sent before preview was displayed")
	}
	flushProposal(t, m)
	if _, cmd := m.Update(runes("s")); cmd == nil || m.batch.pending == nil {
		t.Fatal(m.View())
	}
	r := m.batch.pending.request
	if len(r.Comments) != 9 || r.Comments[0].Body != "First" || r.Note != "Important" || len(r.Replies) != 1 || r.Replies[0].Index != 2 || r.Replies[0].Body != "A reply" {
		t.Fatal("lost mixed order or attribution")
	}
	for i, want := range []any{"b", []string{"a", "c"}, []string{"b", "a", "c"}, false, []string{}, 0, name, "Keep q:Vsfy literal"} {
		q, c := m.view.Questions[i], r.Comments[i+1]
		if c.Answer == nil || !reflect.DeepEqual(c.Answer.Value.Data, want) || c.Body != "" || c.Quote != q.Quote || c.Start != q.Start || c.Answer.Digest != q.Digest || !c.Target.IsZero() {
			t.Fatalf("lost typed choice or exact selection of %s", q.ID)
		}
	}
}

func TestQuestionLongRankAndPrivateCaret(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var options strings.Builder
	for i := range 32 {
		fmt.Fprintf(&options, "option: o%d %s end%d\n", i, strings.Repeat("界", 70), i)
	}
	source := designQuestion("order", "rank", options.String())
	m := presentView(t, planView(session.View{DocumentID: "doc"}, source))
	deliver(t, m, tea.WindowSizeMsg{Width: 127, Height: 44})
	deliver(t, m, runes("Pa"))
	shown := plainView(m.View())
	for range 3 {
		composeKeys(t, m, tea.KeyPgDown)
		shown += plainView(m.View())
	}
	for i := range 32 {
		if !strings.Contains(shown, fmt.Sprintf("end%d\n", i)) {
			t.Fatalf("paging cut off choice %d", i)
		}
	}
	deliver(t, m, runes(strings.Repeat("-", 31)))
	composeKeys(t, m, tea.KeyTab)
	deliver(t, m, runes("First"))
	composeKeys(t, m, tea.KeyCtrlJ)
	deliver(t, m, runes("left界"))
	composeKeys(t, m, tea.KeyLeft, tea.KeyCtrlL)
	deliver(t, m, runes("t"))
	composeKeys(t, m, tea.KeyTab)
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	composeKeys(t, m, tea.KeyTab, tea.KeyCtrlL)
	v := m.view
	p := *v.Presentation
	p.Cursor++
	v.Presentation = &p
	deliver(t, m, snapshotMsg{view: v})
	if !m.raw || !strings.Contains(plainView(m.View()), "left▏界") || !strings.Contains(m.View(), "32. o0") || !strings.Contains(m.View(), "end0") {
		t.Fatal(m.View())
	}
	const paste = "qVsftP\x03\x1b]0;bad\a\u202e\r\n"
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(paste), Paste: true})
	want := "First\nleft" + paste + "界"
	if m.batch.answer.Body != want || len(m.batch.comments) != 0 || m.ctx.Err() != nil || m.batch.prompt != "" {
		t.Fatal("a paste became a command or damaged the caret")
	}
	for row := range strings.SplitSeq(plainView(m.View()), "\n") {
		if uniseg.StringWidth(row) > 80 || strings.ContainsAny(row, "\x03\x07\u202e") || strings.Contains(row, "\x1b]") {
			t.Fatalf("unsafe or overflowing %q", row)
		}
	}
	composeKeys(t, m, tea.KeyEnter)
	deliver(t, m, runes("Ve-"))
	composeKeys(t, m, tea.KeyEsc)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	c := m.batch.comments[0]
	if !m.batch.preview || c.Body != want || c.Answer.Value.Data.([]string)[0] != "o1" || c.Answer.Value.Data.([]string)[31] != "o0" {
		t.Fatal("cancelling rank changes mutated the queued order or explanation")
	}
}

func TestQuestionLiveActivityDuringPrivateAnswer(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var options strings.Builder
	for i := range 24 {
		fmt.Fprintf(&options, "option: o%d Plan %d\n", i, i)
	}
	host := localModel(t, "Passage\n\n"+designQuestion("order", "rank", options.String()))
	enterField(t, host, "gv$cEarlier question")
	m := presentView(t, host.view)
	enterField(t, m, "AAda")
	thread := m.current().ID
	post := func(body string) string {
		t.Helper()
		res, err := session.LocalApply(host.target, session.Action{Op: "reply", ID: thread, Author: "Kai", Body: body})
		if err != nil {
			t.Fatal(err)
		}
		messages := res.Thread.Messages
		return messages[len(messages)-1].ID
	}
	refresh := func(phase string) {
		t.Helper()
		fresh, err := session.LocalView(host.target)
		if err != nil {
			t.Fatal(err)
		}
		p := *m.view.Presentation
		p.Host = &session.HostActivity{Phase: phase}
		fresh.Instance, fresh.Presentation = m.view.Instance, &p
		deliver(t, m, snapshotMsg{view: fresh})
	}
	check := func(want ...string) {
		t.Helper()
		screen := plainView(m.View())
		for _, text := range want {
			if !strings.Contains(screen, text) {
				t.Errorf("missing %q:\n%s", text, screen)
			}
		}
		if strings.Count(screen, "\n") != m.height-1 {
			t.Fatalf("wrong screen height:\n%s", screen)
		}
		for row := range strings.SplitSeq(screen, "\n") {
			if uniseg.StringWidth(row) > m.width {
				t.Fatalf("overflow at %d columns: %q", m.width, row)
			}
		}
	}

	deliver(t, m, tea.WindowSizeMsg{Width: 40, Height: 14})
	deliver(t, m, runes("Pa---"))
	check("> 4. o0 · Plan 0")
	composeKeys(t, m, tea.KeyTab)
	deliver(t, m, runes("Why?"))
	composeKeys(t, m, tea.KeyLeft, tea.KeyPgDown)
	top, at := m.questions.top, m.cursor
	first := post("First reply")
	refresh("reviewing")
	check("1 new reply", "J after editing", "Host reviewing", "Why▏?", "Private answer", "Memory only")
	if top == 0 || m.questions.top != top || m.cursor != at || m.threads || !m.unread(m.current()) {
		t.Fatal("reply moved the question viewport or visited the thread")
	}
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	second := post("Second reply")
	refresh("responding")
	check("2 new replies", "J after editing", "Host responding", "4. o0 · Plan 0", "Why▏?")
	deliver(t, m, tea.WindowSizeMsg{Width: 19, Height: 9})
	check("2 replies J later", "Host responding", "Memory only", "Why▏?")
	deliver(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	deliver(t, m, runes("J"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("JVs"), Paste: true})
	check("WhyJJVs▏?")
	composeKeys(t, m, tea.KeyEnter)
	check("2 new replies", "J jump", "Host responding", "Queued privately")
	if _, cmd := m.Update(runes("J")); cmd == nil || m.questions == nil || !m.unread(m.current()) {
		t.Fatal("jump did not wait for a fresh snapshot")
	}
	// Editing again before the check completes cancels this jump.
	deliver(t, m, runes("a"))
	refresh("responding")
	if !m.editingAnswer() || !m.unread(m.current()) {
		t.Fatal("late jump interrupted a revision or marked the reply read")
	}
	deliver(t, m, runes("J"))
	composeKeys(t, m, tea.KeyTab)
	check("2 new replies", "J after editing", "WhyJJVs?▏")
	composeKeys(t, m, tea.KeyEsc)
	if _, cmd := m.Update(runes("J")); cmd == nil {
		t.Fatal("could not retry the cancelled jump")
	}
	peerChange(t, host, "delete", first, "")
	refresh("waiting")
	check("Reply no longer visible", "1 new reply", "J jump", "Host waiting")
	if _, cmd := m.Update(runes("J")); cmd == nil {
		t.Fatal("could not follow the remaining alert")
	}
	refresh("waiting")
	if m.questions != nil || !m.threads || m.find.message.id != second || !strings.Contains(m.View(), "Second reply") {
		t.Fatalf("jump did not reveal the intended message:\n%s", m.View())
	}
	if len(m.batch.comments) != 1 || m.batch.comments[0].Body != "WhyJJVs?" || m.batch.comments[0].Answer.Value.Data.([]string)[3] != "o0" || m.batch.pending != nil {
		t.Fatal("jump altered or sent the private answer")
	}
}

func TestQuestionReselectOnlyUnchangedEvidence(t *testing.T) {
	one := designQuestion("one", "checklist", planOptions)
	two := designQuestion("two", "parameter", "type: text\n")
	m := presentView(t, planView(session.View{DocumentID: "doc"}, one+two))
	enterField(t, m, "Pa")
	deliver(t, m, runes("naName"))
	save := func(source string) { deliver(t, m, snapshotMsg{view: planView(m.view, source)}) }
	save("Café\n\n" + one + two)
	composeKeys(t, m, tea.KeyEnter, tea.KeyCtrlR)
	if !strings.Contains(flushProposal(t, m), "Same question two") || !m.batch.comments[0].Stale {
		t.Fatal(m.View())
	}
	save("More\n\n" + one + two)
	deliver(t, m, runes("y"))
	if m.batch.answer == nil || !m.batch.answer.Stale || m.batch.answer.Text != "Namey" {
		t.Fatal("confirmation renewed unseen revision")
	}
	composeKeys(t, m, tea.KeyCtrlR)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	composeKeys(t, m, tea.KeyEnter)
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	deliver(t, m, runes("s"))
	if !strings.Contains(m.View(), "STALE #1") || m.batch.comments[1].Stale || m.batch.comments[1].Answer.Value.Data != "Namey" {
		t.Fatal("one reselect renewed the batch or dropped unfinished input")
	}
	deliver(t, m, runes("r"))
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if m.batch.comments[0].Stale || m.batch.comments[0].Start != len("More\n\n") || m.batch.comments[0].Revision != m.view.Revision {
		t.Fatal("did not reselect the identical fence on the inspected revision")
	}
	for _, changed := range []string{one + two + one, strings.Replace(one+two, "Same", "Changed", 1), two} {
		save(changed)
		deliver(t, m, runes("r"))
		if m.batch.prompt != "" || !strings.Contains(m.View(), "STALE") || !m.batch.comments[0].Stale {
			t.Fatal("offered to carry a choice onto a different or unverifiable target")
		}
	}
	deliver(t, m, runes("d"))
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if len(m.batch.comments) != 1 || !m.batch.comments[0].Stale || m.batch.comments[0].Answer.QuestionID != "two" {
		t.Fatal("removed or renewed the wrong stale item")
	}
}

func submittedQuestion(t *testing.T, text, body string, values ...any) *model {
	t.Helper()
	m := localModel(t, text)
	q := m.view.Questions[0]
	doc := document.Snapshot{Path: m.target, Markdown: []byte(text)}
	err := review.Update(doc, func(f *review.File) error {
		for _, value := range values {
			a := &question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: value}}
			r := review.Submission{ReviewID: rand.Text(), DocumentID: f.DocumentID, Revision: m.view.Revision, Instance: "instance", SubmissionID: rand.Text(), Author: "Jo",
				Comments: []review.DraftComment{{Start: q.Start, Quote: q.Quote, Answer: a, Body: body}}}
			if _, _, err := f.Submit(doc, r, func(int) (string, int) { return "preamble", 0 }); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	deliver(t, m, connectionMsg{true})
	return m
}

func TestQuestionDiscussionFollowsOriginalAnswer(t *testing.T) {
	text := "Intro\n\n" + designQuestion("storage", "single", "option: a Old label\noption: b Other\n")
	m := submittedQuestion(t, text, "Original", "a", "b")
	refresh := func() { deliver(t, m, connectionMsg{true}) }
	first, second := m.view.Threads[0], m.view.Threads[1]
	apply := func(a session.Action) {
		t.Helper()
		if _, err := session.LocalApply(m.target, a); err != nil {
			t.Fatal(err)
		}
		refresh()
	}
	apply(session.Action{Op: "edit", ID: first.Messages[0].ID, Guard: first.Controls[1].Guard, Body: "Now I say b"})
	apply(session.Action{Op: "reply", ID: first.ID, Author: "Agent", Body: "Follow-up on a"})
	apply(session.Action{Op: "resolve", ID: second.ID})
	m.reader.HideResolved = true
	deliver(t, m, runes("P"))
	if screen := plainView(m.View()); !strings.Contains(screen, "Current answers: 2") || !strings.Contains(screen, "Choice: a · Old label") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("]r"))
	if m.current().ID != second.ID || !m.threads || !strings.Contains(plainView(m.View()), "Choice: b · Other") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("P[r"))
	if m.current().ID != first.ID || m.find.message.id != first.Messages[0].ID {
		t.Fatal("selected another reviewer with the same name")
	}
	deliver(t, m, runes("G"))
	if !strings.Contains(plainView(m.View()), "Follow-up on a") {
		t.Fatal(m.View())
	}
	if err := os.WriteFile(m.target, []byte(strings.Replace(text, "Old label", "New label", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	refresh()
	apply(session.Action{Op: "reattach", ID: first.ID, Quote: "Intro"})
	deliver(t, m, runes("m"))
	if screen := plainView(m.View()); !strings.Contains(screen, "Choice: a · Old label") || !strings.Contains(screen, "STALE") || !strings.Contains(screen, "Discussion now: bytes [0,5)") {
		t.Fatal(screen)
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("P"))
	if !strings.Contains(m.View(), "Unanswered on this revision") || strings.Contains(m.View(), "Choice: a · New label") {
		t.Fatal("stale answer counted as current or adopted a new label")
	}
	apply(session.Action{Op: "delete", ID: first.Messages[0].ID, Guard: m.view.Threads[0].Controls[1].Guard})
	deliver(t, m, runes("r"))
	if m.questions == nil || !slices.Equal(m.questions.results, []int{1}) || strings.Contains(m.View(), "Old label") || strings.Contains(m.View(), "Follow-up on a") {
		t.Fatal("withdrawn answer remained visible, moved to a reply or jumped to a neighbor")
	}
}

func TestQuestionReplyInspection(t *testing.T) {
	fence := designQuestion("release", "approve", "recommend: yes\n")
	fence = strings.Replace(fence, "Which plan?", strings.Repeat("Plan ", 160)+"ready?", 1)
	host := submittedQuestion(t, "Intro notes\n\n"+strings.ReplaceAll(fence, "\n", "\r\n"), "Not yet", false)
	enterField(t, host, "rStill reviewing")
	q, rev := host.view.Questions[0], host.view.Revision
	thread := host.current()
	opener := thread.Messages[0].ID
	m := presentView(t, host.view)
	enterField(t, m, "rWhy?")
	deliver(t, m, runes("V"))
	peerChange(t, host, "edit", opener, "Approved")
	refreshDiscussion(t, m, host)
	deliver(t, m, runes("r"))
	if screen := flushProposal(t, m); !strings.Contains(screen, "No (false)") {
		t.Errorf("missing rejection after body edit:\n%s", screen)
	}

	// A reattachment changes the guard without changing the document.
	if _, err := session.LocalApply(host.target, session.Action{Op: "reattach", ID: thread.ID, Quote: "Intro"}); err != nil {
		t.Fatal(err)
	}
	refreshDiscussion(t, m, host)
	deliver(t, m, runes("y"))
	if !m.batch.comments[0].Stale || m.batch.prompt != "" {
		t.Fatal("renewed a reply after the discussion moved during inspection")
	}
	deliver(t, m, runes("r"))
	flushProposal(t, m)
	if err := os.WriteFile(host.target, []byte("New Intro notes\n"), 0600); err != nil {
		t.Fatal(err)
	}
	refreshDiscussion(t, m, host)
	deliver(t, m, runes("y"))
	if !m.batch.comments[0].Stale || m.batch.prompt != "" {
		t.Fatal("renewed a reply after the source changed during inspection")
	}

	deliver(t, m, runes("r"))
	m.resize(40, 8)
	flushProposal(t, m)
	deliver(t, m, runes("G"))
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if !m.batch.comments[0].Stale || m.batch.prompt != "inspect" {
		t.Fatalf("expected inspection to stay open with unseen evidence:\n%s", m.View())
	}
	deliver(t, m, runes("g"))
	var seen strings.Builder
	for shown := 0; ; {
		rows := strings.Split(flushProposal(t, m), "\n")
		top := m.batch.dialog.top
		for _, row := range rows[1+shown-top : m.height-1] {
			seen.WriteString(row)
		}
		if strings.Contains(rows[m.height-1], "y confirm") {
			break
		}
		shown = top + m.height - 2
		composeKeys(t, m, tea.KeySpace)
		if m.batch.dialog.top <= top {
			t.Fatal("inspection could not advance")
		}
	}
	for _, want := range []string{
		`Current bytes [4,9) · "Intro"`, "Answer · release · approve · STALE", "No (false)",
		fmt.Sprintf("Reviewed bytes [%d,%d) · %s", q.Start, q.End, rev),
		fmt.Sprintf("Original question: %q", q.Quote), `"Jo": "Approved"`, `"Why?"`, "Current revision " + m.view.Revision,
	} {
		if !strings.Contains(seen.String(), want) {
			t.Errorf("inspection missing %q", want)
		}
	}
	deliver(t, m, runes("y"))
	if c := m.batch.comments[0]; c.Stale || c.Guard != threadGuard(m.current()) || c.Revision != m.view.Revision {
		t.Fatal("did not renew against the inspected placement")
	}

	m.resize(128, 28)
	deliver(t, m, runes("r"))
	flushProposal(t, m)
	peerChange(t, host, "delete", opener, "")
	refreshDiscussion(t, m, host)
	deliver(t, m, runes("y"))
	if !m.batch.comments[0].Stale || m.batch.prompt != "" {
		t.Fatal("withdrawal left an inspected reply ready to send")
	}
	deliver(t, m, runes("r"))
	if screen := flushProposal(t, m); !strings.Contains(screen, `"Why?"`) || !strings.Contains(screen, "Still reviewing") ||
		strings.Contains(screen, "No (false)") || strings.Contains(screen, "Approved") || strings.Contains(screen, "release") {
		t.Fatalf("inspection retained withdrawn evidence or lost the private reply:\n%s", screen)
	}
}

func TestQuestionSummaryDoesNotOfferWorkspaceLink(t *testing.T) {
	const ref = "#document?document=B"
	host := submittedQuestion(t, designQuestion("plan", "clarify", ""), "", "Read "+ref+" now")
	enterField(t, host, "rSee "+ref+" instead")
	v := host.view
	v.Instance = "live"
	m := openWorkspaceView(t, testWorkspace(t, "http://localhost"), v)
	deliver(t, m, runes("mF"))
	if d := m.find.dialog; d == nil || d.text != "" {
		t.Fatalf("literal answer text offered as a workspace link:\n%s", m.View())
	}
	composeKeys(t, m, tea.KeyEsc)
	deliver(t, m, runes("nF"))
	if d := m.find.dialog; d == nil || d.text != ref {
		t.Fatalf("authored reply lost its workspace link:\n%s", m.View())
	}
}
