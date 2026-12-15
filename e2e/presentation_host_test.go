//go:build linux || darwin

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func hostReview(t *testing.T, source string) (draft, *livePresentation) {
	t.Helper()
	d := sessionProject(t)
	d.edit(t, source)
	return d, startPresentation(t, d, "", "present", path)
}

func hostMCP(t *testing.T, d draft, p *livePresentation, role string, private ...string) *mcpClient {
	t.Helper()
	args := []string{"mcp", p.Path, "--review", p.ReviewID, "--as", "bot"}
	if role != "" {
		args = append(args, "--role", role)
	}
	in, next := d.streamChecked(t, func(s string) { exclude(t, s, private...) }, args...)
	c := &mcpClient{in: in, next: next}
	c.initialize(t)
	list := c.request(t, "tools/list", params{})
	var names []string
	for _, tool := range list.Result.Tools {
		names = append(names, tool.Name)
	}
	want := "changes feedback inbox link notifications outline read search section summary thread threads"
	if role == "commenter" || role == "editor" {
		want += " approve comment complete reply suggest"
	}
	if role == "editor" {
		want += " accept assign delete delete_thread edit reject reopen request resolve trash unassign undo unhighlight"
	}
	expected := strings.Fields(want)
	slices.Sort(names)
	slices.Sort(expected)
	if list.Error != nil || !slices.Equal(names, expected) {
		t.Fatalf("bound %q tools: got %v, want %v", role, names, expected)
	}
	return c
}

// Construct the expected event from the request and the IDs observed at the
// live review, independently of both feedback readers and their storage.
type hostEvent struct {
	Event        string        `json:"event"`
	ReviewID     string        `json:"review_id"`
	DocumentID   string        `json:"document_id"`
	SubmissionID string        `json:"submission_id"`
	Cursor       int           `json:"cursor"`
	Author       string        `json:"author"`
	Revision     string        `json:"revision"`
	Note         string        `json:"note,omitempty"`
	Comments     []hostComment `json:"comments"`
}

type hostComment struct {
	ThreadID     string `json:"thread_id"`
	MessageID    string `json:"message_id"`
	Body         string `json:"body"`
	Start        int    `json:"start"`
	End          int    `json:"end"`
	Quote        string `json:"quote"`
	SectionID    string `json:"section_id"`
	SectionStart int    `json:"section_start"`
	Heading      string `json:"heading"`
	Stale        bool   `json:"stale"`
}

func hostDelivery(t *testing.T, p *livePresentation, cursor int, id, note string, finish bool, comments ...presentationComment) hostEvent {
	t.Helper()
	r := p.submit(t, id, "Jo", note, finish, comments...)
	if r.Cursor != cursor {
		t.Fatalf("wrong receipt at cursor %d: %+v", cursor, r)
	}
	e := hostEvent{Event: "review.submitted", ReviewID: p.ReviewID, DocumentID: p.DocumentID,
		SubmissionID: id, Cursor: cursor, Author: "Jo", Revision: p.Revision, Note: note, Comments: make([]hostComment, len(comments))}
	if finish {
		e.Event = "review.finished"
	}
	if len(comments) == 0 {
		return e
	}
	view := p.snapshot(t)
	for i, c := range comments {
		n := slices.IndexFunc(view.Threads, func(th thread) bool { return th.ID == r.ThreadIDs[i] })
		if n < 0 || len(view.Threads[n].Messages) != 1 {
			t.Fatalf("missing submitted discussion %s", r.ThreadIDs[i])
		}
		th := view.Threads[n]
		th.attached(t, c.Start, c.Quote)
		m := th.Messages[0]
		if m.ID == "" || m.Author != e.Author || m.Body != c.Body {
			t.Fatalf("wrong submitted opener: %+v", m)
		}
		e.Comments[i] = hostComment{ThreadID: th.ID, MessageID: m.ID, Body: c.Body,
			Start: c.Start, End: c.Start + len(c.Quote), Quote: c.Quote, SectionID: "preamble"}
	}
	return e
}

// Compare the entire wire object, including empty arrays, false flags and
// absence of private recovery data. Object key order and spacing don't matter.
func checkHostJSON(t *testing.T, text string, want any) {
	t.Helper()
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decode[params](t, text), decode[params](t, string(b))) {
		t.Fatalf("feedback: got %s, want %s", text, b)
	}
}

func hostPoll(t *testing.T, d draft, p *livePresentation, c *mcpClient, after int, finished bool, events ...hostEvent) params {
	t.Helper()
	args := []string{"feedback", p.ReviewID, "--json"}
	input := params{}
	if after != 0 {
		args = append(args, "--after", strconv.Itoa(after))
		input["after"] = after
	}
	if events == nil {
		events = []hostEvent{}
	}
	want := params{"review_id": p.ReviewID, "document_id": p.DocumentID, "cursor": after + len(events), "finished": finished, "events": events}
	checkHostJSON(t, d.ok(t, args...), want)
	checkHostJSON(t, c.call(t, "feedback", input), want)
	return want
}

type hostWait struct {
	cmd       *exec.Cmd
	out, diag bytes.Buffer
}

func waitFeedback(t *testing.T, p *livePresentation, after int, timeout string) *hostWait {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	args := []string{"feedback", p.ReviewID, "--after", strconv.Itoa(after), "--wait", "--json"}
	if timeout != "" {
		args = append(args, "--timeout", timeout)
	}
	w := &hostWait{cmd: exec.CommandContext(ctx, binary, args...)}
	w.cmd.Stdout, w.cmd.Stderr = &w.out, &w.diag
	if err := w.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if w.cmd.ProcessState == nil {
			cancel()
			w.cmd.Wait()
		}
	})
	// A one-shot wait has no ready line. On Linux observe the bound directory
	// before interrupting or changing the review, not a guessed startup delay.
	if runtime.GOOS == "linux" && timeout == "" {
		bound, err := os.Stat(filepath.Dir(p.Path))
		if err != nil {
			t.Fatal(err)
		}
		dir := "/proc/" + strconv.Itoa(w.cmd.Process.Pid) + "/fd"
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if target, err := os.Stat(filepath.Join(dir, entry.Name())); err == nil && os.SameFile(target, bound) {
					return w
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("feedback wait did not open the bound directory")
			case <-tick.C:
			}
		}
	}
	return w
}

func (w *hostWait) result(t *testing.T, code int) string {
	t.Helper()
	err := w.cmd.Wait()
	if w.cmd.ProcessState.ExitCode() != code || code == 0 && w.diag.Len() != 0 || code != 0 && (w.out.Len() != 0 || w.diag.Len() == 0) {
		t.Fatalf("feedback wait: want exit %d, got %v, stdout %q, stderr %q", code, err, w.out.String(), w.diag.String())
	}
	if code != 0 {
		return w.diag.String()
	}
	return w.out.String()
}

func TestFeedbackConversation(t *testing.T) {
	const quote = "Café **one**\r\nworker"
	const heading = "## Storage\r\n\r\n"
	const part = heading + quote + ".\r\n\r\n"
	d, p := hostReview(t, "Intro\r\n\r\n"+part+part)
	reader := hostMCP(t, d, p, "")
	hostPoll(t, d, p, reader, 0, false)
	w := waitFeedback(t, p, 0, "")
	// Preview order is deliberately the reverse of source order.
	first := hostDelivery(t, p, 1, "review-questions-01", "Compare both.", false,
		presentationComment{Start: strings.LastIndex(d.source, quote), Quote: quote, Body: "Which worker?"},
		presentationComment{Start: strings.Index(d.source, quote), Quote: quote, Body: "Why only one?"})
	sections := decode[struct{ Sections []section }](t, d.ok(t, "outline", path, "--json")).Sections
	if len(sections) != 2 || sections[0].ID == sections[1].ID {
		t.Fatalf("indistinguishable sections: %+v", sections)
	}
	for i := range first.Comments {
		c := &first.Comments[i]
		c.SectionID, c.SectionStart, c.Heading = sections[1-i].ID, c.Start-len(heading), "Storage"
	}
	page := hostPoll(t, d, p, reader, 0, false, first)
	checkHostJSON(t, w.result(t, 0), page)
	checkHostJSON(t, waitFeedback(t, p, 0, "2s").result(t, 0), page)

	// Keep a waiter open through agent activity and a real editor save.
	w = waitFeedback(t, p, 1, "")
	bot := hostMCP(t, d, p, "commenter")
	editor := hostMCP(t, d, p, "editor")
	id, other := first.Comments[0].ThreadID, first.Comments[1].ThreadID
	reader.denied(t, "reply", params{"id": id, "body": "not allowed"})
	bot.call(t, "reply", params{"id": id, "body": "The assigned worker.", "revision": p.Revision})
	d.ok(t, "reply", path, other, "--body", "One per database.", "--author", "Ada", "--revision", p.Revision)
	const replacement = "Café **one** primary worker"
	guard := d.detail(t, p.URL, id).control(t, id).Guard
	s := decode[proposal](t, bot.call(t, "suggest", params{"id": id, "replacement": replacement, "revision": p.Revision, "guard": guard})).Suggestion
	live := d.detail(t, p.URL, id)
	if len(live.Messages) != 2 || live.Messages[1].Author != "bot" || live.Messages[1].Body != "The assigned worker." ||
		s.ID == "" || s.Author != "bot" || s.Anchor.Start != first.Comments[0].Start || s.Anchor.Quote != quote || s.Anchor.Revision != p.Revision ||
		s.Status != "pending" || s.Replacement != replacement || !slices.Equal(live.Suggestions, []suggestion{s}) {
		t.Fatalf("wrong live conversation: %+v", live)
	}
	if ms := d.detail(t, p.URL, other).Messages; len(ms) != 2 || ms[1].Author != "Ada" || ms[1].Body != "One per database." {
		t.Fatalf("missing CLI reply: %+v", ms)
	}
	decision := params{"id": s.ID, "revision": p.Revision, "guard": live.control(t, id).Guard}
	bot.denied(t, "accept", decision)
	editor.denied(t, "accept", params{"id": s.ID, "revision": p.Revision, "guard": guard}) // before the proposal
	d.reject(t, "accept", p.URL, s.ID, "--revision", p.Revision, "--guard", live.control(t, id).Guard)
	d.check(t, true)
	hostPoll(t, d, p, bot, 1, false)
	editor.call(t, "accept", decision)
	view := p.snapshot(t)
	if view.Markdown != d.source[:s.Anchor.Start]+replacement+d.source[s.Anchor.Start+len(quote):] || view.Revision == p.Revision || view.Presentation.Cursor != 1 {
		t.Fatalf("wrong authorized revision: %+v", view)
	}
	bot.denied(t, "reply", params{"id": id, "revision": p.Revision, "body": "stale"})
	for i := range first.Comments {
		first.Comments[i].Stale, first.Comments[i].Heading = true, ""
	}
	hostPoll(t, d, p, editor, 0, false, first)
	p.Revision = view.Revision
	second := hostDelivery(t, p, 2, "review-questions-02", "", false,
		presentationComment{Start: strings.Index(view.Markdown, "primary"), Quote: "primary", Body: "How is it elected?"})
	second.Comments[0].SectionID = sections[1].ID
	second.Comments[0].SectionStart, second.Comments[0].Heading = strings.LastIndex(view.Markdown, heading), "Storage"
	p.kill(t)
	checkHostJSON(t, w.result(t, 0), hostPoll(t, d, p, reader, 1, false, second))

	// A stream replays from zero; a disconnected consumer can instead resume
	// at its processed position, even after two batches and immediate finish.
	oldInstance := p.Instance
	p = startPresentation(t, d, "", "resume", first.ReviewID, "--wait")
	p.Instance = p.snapshot(t).Instance
	if p.Instance == "" || p.Instance == oldInstance {
		t.Fatal("resume did not establish a new live binding")
	}
	checkHostJSON(t, string(p.line(t)), first)
	checkHostJSON(t, string(p.line(t)), second)
	third := hostDelivery(t, p, 3, "review-followup-03", "One last note.", false)
	finish := hostDelivery(t, p, 4, "review-finished-04", "", true)
	checkHostJSON(t, string(p.line(t)), third)
	checkHostJSON(t, string(p.line(t)), finish)
	p.wait(t)
	resumed := hostMCP(t, d, p, "reader")
	hostPoll(t, d, p, resumed, 1, true, second, third, finish)
	end := hostPoll(t, d, p, resumed, 4, true)
	checkHostJSON(t, waitFeedback(t, p, 4, "2s").result(t, 0), end)
	hostPoll(t, d, p, resumed, 0, true, first, second, third, finish)
	final := d.detail(t, path, id)
	s.Status = "accepted"
	if !slices.Equal(final.Messages, live.Messages) || !slices.Equal(final.Suggestions, []suggestion{s}) {
		t.Fatalf("lost or repeated a response on replay: %+v", final)
	}
}

func TestFeedbackModeration(t *testing.T) {
	d, p := hostReview(t, "First and second.")
	reader := hostMCP(t, d, p, "")
	original := []presentationComment{
		{Start: 0, Quote: "First", Body: "Superseded"},
		{Start: 10, Quote: "second", Body: "Hidden"},
	}
	e := hostDelivery(t, p, 1, "review-moderation", "Shared note\x1b[2J", false, original...)
	hostPoll(t, d, p, reader, 0, false, e)
	a, b := e.Comments[0], e.Comments[1]
	d.ok(t, "reply", path, a.ThreadID, "--body", "Not an opener")
	control := func(c hostComment, target string) control {
		return d.detail(t, path, c.ThreadID).control(t, target)
	}
	d.ok(t, "edit", path, a.MessageID, "--body", "Corrected", "--guard", control(a, a.MessageID).Guard)
	a.Body = "Corrected"
	e.Comments[0] = a
	hostPoll(t, d, p, reader, 0, false, e)
	d.ok(t, "delete", path, a.MessageID, "--guard", control(a, a.MessageID).Guard)
	e.Comments = []hostComment{b}
	hostPoll(t, d, p, reader, 0, false, e)
	d.ok(t, "delete-thread", path, b.ThreadID, "--guard", control(b, b.ThreadID).Guard)
	e.Comments = []hostComment{}
	hostPoll(t, d, p, reader, 0, false, e)
	text := d.ok(t, "feedback", p.ReviewID)
	contains(t, text, "Shared note")
	exclude(t, text, "\x1b", "Superseded", "Corrected", "Not an opener", "Hidden", a.ThreadID, b.ThreadID)
	d.undo(t, path, d.json(t, "trash", path, "--json").recovery(t, b.ThreadID))
	e.Comments = []hostComment{b}
	hostPoll(t, d, p, reader, 0, false, e)
	d.ok(t, "delete-thread", path, b.ThreadID, "--guard", control(b, b.ThreadID).Guard)
	guard := d.previewPurge(t, b.ThreadID, "thread", "Hidden")
	d.ok(t, "purge", path, b.ThreadID, "--confirm", guard)
	// Reconciling a lost receipt must not recreate even a purged opener.
	before := d.contents(t, path+".doct.json")
	r := p.submit(t, e.SubmissionID, e.Author, e.Note, false, original...)
	if r.Cursor != 1 || !slices.Equal(r.ThreadIDs, []string{a.ThreadID, b.ThreadID}) || d.contents(t, path+".doct.json") != before {
		t.Fatal("replaying the original submission changed moderated history")
	}
	e.Comments = []hostComment{}
	hostPoll(t, d, p, reader, 0, false, e)
	d.check(t, true)
}

func TestFeedbackOriginalPlacement(t *testing.T) {
	d, p := hostReview(t, "one and one")
	editor := hostMCP(t, d, p, "editor")
	e := hostDelivery(t, p, 1, "review-placement", "", false, presentationComment{Start: 8, Quote: "one", Body: "Which?"})
	id := e.Comments[0].ThreadID
	guard := d.detail(t, path, id).control(t, id).Guard
	proposal := decode[proposal](t, editor.call(t, "suggest", params{"id": id, "replacement": "two", "guard": guard})).Suggestion
	d.ok(t, "reattach", path, id, "--quote", "one", "--start", "0")
	d.detail(t, path, id).attached(t, 0, "one")
	e.Comments[0].Stale = true
	hostPoll(t, d, p, editor, 0, false, e)
	editor.denied(t, "accept", params{"id": proposal.ID, "revision": e.Revision})
	d.check(t, true)
	for _, change := range []struct{ source, state string }{{"one and one again", "ambiguous"}, {"different", "detached"}} {
		d.edit(t, change.source)
		d.detail(t, p.URL, id).unplaced(t, change.state)
		hostPoll(t, d, p, editor, 0, false, e)
		editor.denied(t, "suggest", params{"id": id, "replacement": "two"})
		d.check(t, true)
	}
}

func TestFeedbackIdleAndFinish(t *testing.T) {
	d, p := hostReview(t, "Draft")
	reader := hostMCP(t, d, p, "")
	before := d.contents(t, path+".doct.json")
	for _, after := range []string{"-1", "1", "1.5", "NaN", "18446744073709551616"} {
		d.reject(t, "feedback", p.ReviewID, "--json", "--after", after)
	}
	d.reject(t, "feedback", p.ReviewID, "--json", "--timeout", "1ms")
	d.reject(t, "feedback", p.ReviewID, "--json", "--wait", "--timeout", "-1s")
	contains(t, waitFeedback(t, p, 0, "50ms").result(t, 124), "timed out")
	if runtime.GOOS == "linux" {
		w := waitFeedback(t, p, 0, "")
		if err := w.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		contains(t, w.result(t, 130), "cancel")
	}
	hostPoll(t, d, p, reader, 0, false)
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("idle or invalid reads modified the review")
	}
	other := startPresentation(t, d, "", "present", path)
	w := waitFeedback(t, p, 0, "")
	// Even an identical operation ID belongs to one presentation only.
	hostDelivery(t, other, 1, "review-finish-id", "Other task", false)
	hostPoll(t, d, p, reader, 0, false)
	finish := hostDelivery(t, p, 1, "review-finish-id", "", true)
	checkHostJSON(t, w.result(t, 0), hostPoll(t, d, p, reader, 0, true, finish))
	if view := other.snapshot(t); view.Presentation.Finished || view.Presentation.Cursor != 1 || len(view.Threads) != 0 {
		t.Fatalf("finish leaked to another presentation: %+v", view)
	}
	d.check(t, true)
}

func TestFeedbackFixedBinding(t *testing.T) {
	d, p := hostReview(t, "Same bytes")
	e := hostDelivery(t, p, 1, "review-original-01", "", false, presentationComment{Start: 0, Quote: "Same", Body: "OriginalOnly"})
	id := e.Comments[0].ThreadID
	const review = path + ".doct.json"
	before := d.contents(t, review)
	other := draft{dir: localProjectDir(t)}
	other.edit(t, d.source)
	other.writeFixture(t, review, before)
	alias := filepath.Join(other.dir, "alias.md")
	if err := os.Symlink(p.Path, alias); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{filepath.Join(other.dir, path), alias, p.URL} {
		d.reject(t, "mcp", target, "--as", "bot", "--review", p.ReviewID)
	}
	d.mcp(t, "bot", "editor").denied(t, "feedback", params{})
	c := hostMCP(t, d, p, "editor", "ForeignOnly", "OriginalOnly")
	hostPoll(t, d, p, c, 1, false)
	for _, args := range []params{
		{"after": -1}, {"after": 2}, {"after": 0.5}, {"after": "0"}, {"after": nil},
		{"wait": true}, {"timeout": "1s"}, {"author": "Jo"}, {"role": "reader"}, {"as": "Jo"},
		{"path": p.Path}, {"review_id": p.ReviewID}, {"document_id": p.DocumentID}, {"finish": true}, {"unknown": true},
	} {
		c.denied(t, "feedback", args)
	}
	c.denied(t, "reply", params{"id": id, "body": "spoofed", "author": "Jo"})
	c.denied(t, "reply", params{"id": id, "body": "redirected", "path": filepath.Join(other.dir, path)})
	for _, op := range []string{"submit", "finish", "archive", "promote", "cleanup", "purge"} {
		c.denied(t, op, params{})
	}
	if d.contents(t, review) != before || other.contents(t, review) != before {
		t.Fatal("a denied launch or call changed a review")
	}

	// Reuse both the revision and the thread ID in a different, valid review.
	// A launched process must not simply re-open whatever is at the old path.
	if err := os.Remove(filepath.Join(other.dir, review)); err != nil {
		t.Fatal(err)
	}
	foreign := other.json(t, "comment", path, "--quote", "Same", "--body", "ForeignOnly", "--json")
	replacement := strings.ReplaceAll(other.contents(t, review), foreign.Thread.ID, id)
	w := waitFeedback(t, p, 1, "")
	d.writeFixture(t, review, replacement)
	exclude(t, w.result(t, 1), "OriginalOnly", "ForeignOnly", "timed out", "cancel")
	if th := d.detail(t, path, id); th.Messages[0].Body != "ForeignOnly" {
		t.Fatal("substitute did not reuse the thread ID")
	}
	exclude(t, d.reject(t, "feedback", p.ReviewID, "--json"), "ForeignOnly", "OriginalOnly")
	d.reject(t, "mcp", p.Path, "--as", "bot", "--review", p.ReviewID)
	if list := c.request(t, "tools/list", params{}); list.Error == nil || len(list.Result.Tools) != 0 {
		t.Fatal("discovery retained a substituted binding")
	}
	c.denied(t, "feedback", params{})
	c.denied(t, "read", params{})
	c.denied(t, "thread", params{"id": id})
	c.denied(t, "reply", params{"id": id, "body": "wrong target", "revision": e.Revision})
	c.denied(t, "suggest", params{"id": id, "replacement": "Other", "revision": e.Revision})
	if d.contents(t, review) != replacement {
		t.Fatal("a bound tool modified the substitute")
	}
	d.check(t, true)
}

func TestFeedbackPermissionLoss(t *testing.T) {
	d := sessionProject(t)
	p := startPresentation(t, d, "Private", "present")
	hostDelivery(t, p, 1, "review-permission", "PrivateNote", false)
	reader := hostMCP(t, d, p, "", "PrivateNote")
	w := waitFeedback(t, p, 1, "")
	// A managed review must remain private, even for a privileged test user
	// that can bypass ordinary file read permissions.
	if err := os.Chmod(filepath.Dir(p.Path), 0710); err != nil {
		t.Fatal(err)
	}
	exclude(t, w.result(t, 1), "PrivateNote", "timed out", "cancel")
	exclude(t, d.reject(t, "feedback", p.ReviewID, "--json"), "PrivateNote")
	reader.denied(t, "feedback", params{})
}

func TestFeedbackUnboundClients(t *testing.T) {
	t.Run("workspace", func(t *testing.T) {
		isolatePresentation(t)
		w := newLocalProject(t)
		p := startPresentation(t, w.draft, "", "present", localDesign)
		hostDelivery(t, p, 1, "workspace-review", "SubmissionOnly", false)
		c := w.tools(t, w.design, "editor", "SubmissionOnly")
		if _, ok := workspaceToolIDs(t, c)["feedback"]; ok {
			t.Fatal("workspace advertised presentation feedback")
		}
		c.denied(t, "feedback", params{"document_id": w.design})
		w.reject(t, "workspace", ".", "mcp", "--as", "bot", "--allow", w.design, "--review", p.ReviewID)
	})
	t.Run("HTTPS agent", func(t *testing.T) {
		requireTestTrust(t)
		isolatePresentation(t)
		s := newAccess(t)
		dir, err := filepath.EvalSymlinks(s.dir)
		if err != nil {
			t.Fatal(err)
		}
		s.dir = dir
		p := startPresentation(t, s.draft, "", "present", path)
		hostDelivery(t, p, 1, "protected-review", "SubmissionOnly", false)
		s.enableAgents(t, p.DocumentID)
		s.start(t, "127.0.0.1")
		c := s.remoteMCP(t, s.bot, "bot", "proposer")
		remoteTools(t, c, "proposer")
		c.denied(t, "feedback", params{})
		s.cli(t, s.bot, false, "mcp", s.base, "--as", "bot", "--review", p.ReviewID)
	})
}
