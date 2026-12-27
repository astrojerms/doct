//go:build darwin || linux

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	docfile "github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const presentationText = "é word and word\r\n"

func publishedReview(t *testing.T) (*presentation.Lease, review.Receipt) {
	t.Helper()
	return publishedReviewSource(t, "", presentationText, "word")
}

func publishedReviewSource(t *testing.T, name, source, quote string) (*presentation.Lease, review.Receipt) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	var path string
	var input io.Reader = strings.NewReader(source)
	if name != "" {
		path, input = filepath.Join(dir, name), nil
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := presentation.Create(path, input, "Plan", "Presenter", path == "")
	if err != nil {
		t.Fatal(err)
	}
	var receipt review.Receipt
	err = l.Store.UpdateChecked(nil, func(doc docfile.Snapshot, f *review.File) (bool, error) {
		req := review.Submission{
			ReviewID: l.ReviewID, DocumentID: l.DocumentID, Instance: "live", Revision: doc.Revision(),
			SubmissionID: "question-ABCDEFG", Author: "Jo", Note: "cover note",
			Comments: []review.DraftComment{{Start: strings.LastIndex(source, quote), Quote: quote, Body: "Which word?"}},
		}
		var write bool
		receipt, write, err = f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		return write, err
	})
	if err != nil {
		l.Close()
		t.Fatal(err)
	}
	return l, receipt
}

func presentationConversation(t *testing.T, rec presentation.Record, role string, in io.Reader) []reply {
	t.Helper()
	var out bytes.Buffer
	if err := RunPresentation(t.Context(), rec.Path, "bot", role, rec.ReviewID, in, &out); err != nil {
		t.Fatal(err)
	}
	return decodeReplies(t, &out)
}

func TestPresentationMCPPollAndRoleCeilings(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	page, err := l.Feedback(t.Context(), 0, false)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(page)
	if err != nil || !bytes.Contains(want, []byte(batch.ThreadIDs[0])) {
		t.Fatalf("missing submission: %s, %v", want, err)
	}
	const direct = `{"jsonrpc":"2.0","id":0,"method":"tools/call","params":{"name":"feedback","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	for _, role := range []string{"", "commenter", "editor"} {
		lines := []string{direct, initialize, ready, list, invoke(3, "feedback", `{"after":1}`), invoke(4, "purge", `{}`), invoke(5, "finish", `{}`)}
		if role == "" {
			lines = append(lines, invoke(6, "reply", fmt.Sprintf(`{"id":%q,"body":"forbidden"}`, batch.ThreadIDs[0])))
		}
		if role != "editor" {
			lines = append(lines, invoke(7, "accept", `{"id":"proposal"}`), invoke(8, "delete", `{}`))
		}
		r := presentationConversation(t, l.Record, role, workspaceInput(lines...))
		if got := r[0].content(t, false); !bytes.Equal(got, want) {
			t.Fatalf("%q direct poll: %s, want %s", role, got, want)
		}
		var catalog struct{ Tools []tool }
		if err := json.Unmarshal(r[2].Result, &catalog); err != nil {
			t.Fatal(err)
		}
		tools := make(map[string]schema)
		for _, tool := range catalog.Tools {
			tools[tool.Name] = tool.Input
		}
		poll := tools["feedback"]
		after := poll.Properties["after"]
		if poll.Type != "object" || poll.AdditionalProperties || len(poll.Properties) != 1 || len(poll.Required) != 0 || after["type"] != "integer" || after["minimum"] != float64(0) ||
			(tools["reply"].Properties["guard"] != nil) != (role != "") || (tools["accept"].Type != "") != (role == "editor") || tools["purge"].Type != "" {
			t.Fatalf("wrong presentation catalog for %q: %s", role, r[2].Result)
		}
		var idle presentation.Page
		if err := json.Unmarshal(r[3].content(t, false), &idle); err != nil || idle.Cursor != 1 || idle.Finished || idle.Events == nil || len(idle.Events) != 0 {
			t.Fatalf("expected empty poll: %+v, %v", idle, err)
		}
		for _, denied := range r[4:] {
			denied.wantError(t, -32602)
		}
	}
	// Starting a presentation server must not mutate the shared schemas.
	v, err := session.LocalView(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	guarded := fmt.Sprintf(`{"id":%q,"body":"forbidden","guard":%q,"revision":%q}`, batch.ThreadIDs[0], v.Threads[0].Controls[0].Guard, batch.Revision)
	r := conversation(t, l.Path, "editor", initialize, ready, list, invoke(3, "feedback", `{}`), invoke(4, "reply", guarded))
	if bytes.Contains(r[1].Result, []byte(`"feedback"`)) {
		t.Fatal("ordinary file session advertised feedback")
	}
	r[2].wantError(t, -32602)
	r[3].content(t, true)
	root, a, _ := twoReviews(t)
	r = workspaceConversation(t, root, "editor", a.DocumentID, workspaceInput(initialize, ready, list, invoke(3, "feedback", `{}`)))
	if bytes.Contains(r[1].Result, []byte(`"feedback"`)) {
		t.Fatal("workspace advertised feedback")
	}
	r[2].wantError(t, -32602)
}

func TestPresentationMCPRejectOverridesAndReplayVisibleOnly(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	lines := []string{initialize, ready}
	for _, arg := range []string{
		`"after":null`, `"after":-1`, `"after":2`, `"after":0.5`, `"after":"0"`, `"after":true`, `"after":0,"after":1`,
		`"after":18446744073709551616`, `"After":0`, `"wait":true`, `"finish":true`, `"path":"other"`, `"review_id":"other"`,
		`"document_id":"other"`, `"author":"Jo"`, `"role":"editor"`, `"instance":"live"`, `"source_write":true`, `"unknown":0`,
		`"asset":"panel.svg"`, `"target":{}`, `"images":{}`,
	} {
		lines = append(lines, invoke(len(lines), "feedback", `{`+arg+`}`))
	}
	for _, extra := range []string{`"author":"Jo"`, `"document_id":"other"`, `"review_id":"other"`, `"path":"elsewhere"`} {
		lines = append(lines, invoke(len(lines), "reply", fmt.Sprintf(`{"id":%q,"body":"forbidden",%s}`, batch.ThreadIDs[0], extra)))
	}
	withdraw := func() {
		v, err := session.LocalView(l.Path)
		if err != nil || len(v.Threads) != 1 || len(v.Threads[0].Messages) != 1 {
			t.Fatalf("invalid calls mutated discussion: %+v, %v", v, err)
		}
		c := v.Threads[0].Controls[1]
		if _, err := session.LocalApply(l.Path, session.Action{Op: "delete", ID: c.ID, Guard: c.Guard}); err != nil {
			t.Fatal(err)
		}
	}
	r := presentationConversation(t, l.Record, "editor", io.MultiReader(workspaceInput(lines...), betweenCalls(withdraw), workspaceInput(invoke(90, "feedback", `{}`))))
	for _, denied := range r[1 : len(r)-1] {
		if bytes.Contains(denied.content(t, true), []byte("Which word?")) {
			t.Fatal("disclosed feedback on an invalid request")
		}
	}
	data := r[len(r)-1].content(t, false)
	if !bytes.Contains(data, []byte(`"comments":[]`)) || !bytes.Contains(data, []byte(batch.SubmissionID)) || !bytes.Contains(data, []byte("cover note")) || bytes.Contains(data, []byte("Which word?")) || bytes.Contains(data, []byte(batch.ThreadIDs[0])) {
		t.Fatalf("withdrawn opener leaked or batch lost: %s", data)
	}
}

func TestPresentationMCPThreadEvidence(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	const other = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	call := func(id string) string {
		return invoke(2, "thread", fmt.Sprintf(`{"id":%q}`, id))
	}
	inspect := func(id string, moved bool, submitted ...string) session.Thread {
		t.Helper()
		r := presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready, call(id)))
		data := r[1].content(t, false)
		var detail struct {
			Thread     session.Thread
			Reattached *bool    `json:"reattached"`
			Submitted  []string `json:"submitted_message_ids"`
		}
		if err := json.Unmarshal(data, &detail); err != nil || detail.Thread.ID != id ||
			detail.Reattached == nil || *detail.Reattached != moved ||
			detail.Submitted == nil || !slices.Equal(detail.Submitted, submitted) {
			t.Fatalf("wrong evidence for %s: %s, %v", id, data, err)
		}
		for _, private := range []string{other, "private note", "followup-ABCDEFG", `"history"`, `"digest"`} {
			if bytes.Contains(data, []byte(private)) {
				t.Fatalf("thread disclosed delivery or management records: %s", data)
			}
		}
		return detail.Thread
	}
	v, err := session.LocalView(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	inspect(batch.ThreadIDs[0], false, v.Threads[0].Messages[0].ID)

	// An ordinary discussion has no submitted opener or delivery range.
	first := strings.Index(presentationText, "word")
	post, err := session.LocalApply(l.Path, session.Action{Op: "comment", Start: &first, Quote: "word", Author: "Jo", Body: "First word"})
	if err != nil {
		t.Fatal(err)
	}
	id := post.Thread.ID
	inspect(id, false)
	submit := func(reviewID, body string) string {
		t.Helper()
		var receipt review.Receipt
		err := l.Store.UpdateChecked(nil, func(doc docfile.Snapshot, f *review.File) (bool, error) {
			thread, err := f.Find(id)
			if err != nil {
				return false, err
			}
			guard := f.Project(review.Access{}).ThreadGuard(thread)
			req := review.Submission{
				ReviewID: reviewID, DocumentID: l.DocumentID, Instance: "live", Revision: doc.Revision(),
				SubmissionID: "followup-ABCDEFG", Author: "bot", Note: "private note",
				Replies: []review.DraftReply{{ThreadID: id, Guard: guard, Body: body}},
			}
			var write bool
			receipt, write, err = f.Submit(doc, req, nil)
			return write, err
		})
		if err != nil {
			t.Fatal(err)
		}
		return receipt.ReplyIDs[0]
	}
	question := submit(l.ReviewID, "Which word?")
	lookalike := submit(other, "answer")
	last := strings.LastIndex(presentationText, "word")
	if _, err := session.LocalApply(l.Path, session.Action{Op: "reattach", ID: id, Start: &last, Quote: "word"}); err != nil {
		t.Fatal(err)
	}
	// A same-author, same-body immediate reply is not the submitted lookalike.
	answer := invoke(3, "reply", fmt.Sprintf(`{"id":%q,"body":"answer"}`, id))
	r := presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready, answer, invoke(4, "threads", `{}`)))
	ordinary := conversation(t, l.Path, "commenter", initialize, ready, call(id))
	for _, response := range []reply{r[1], r[2], ordinary[1]} {
		data := response.content(t, false)
		if bytes.Contains(data, []byte(`"reattached"`)) || bytes.Contains(data, []byte(`"submitted_message_ids"`)) {
			t.Fatalf("exposed evidence outside bound thread inspection: %s", data)
		}
	}
	thread := inspect(id, true, question, lookalike)
	if thread.Anchor.Start != last || thread.Location.State != "attached" || len(thread.Messages) != 4 {
		t.Fatalf("wrong placement or missing answer: %+v", thread)
	}
	if _, err := session.LocalApply(l.Path, session.Action{Op: "delete", ID: question, Guard: thread.Controls[2].Guard}); err != nil {
		t.Fatal(err)
	}
	thread = inspect(id, true, lookalike)
	if _, err := session.LocalApply(l.Path, session.Action{Op: "delete-thread", ID: id, Guard: thread.Controls[0].Guard}); err != nil {
		t.Fatal(err)
	}
	hidden := presentationConversation(t, l.Record, "editor", workspaceInput(initialize, ready, call(id)))
	data := hidden[1].content(t, true)
	if bytes.Contains(data, []byte(lookalike)) || bytes.Contains(data, []byte(`"reattached"`)) || bytes.Contains(data, []byte("First word")) {
		t.Fatalf("hidden discussion disclosed: %s", data)
	}
}

func TestPresentationMCPHTMLReplyUsesReviewedThread(t *testing.T) {
	const quote = "Café <em>word</em>."
	const source = "# Literal heading\r\n\r\n<p>" + quote + "</p>\r\n<p>" + quote + "</p>"
	l, batch := publishedReviewSource(t, "plan.HTML", source, quote)
	defer l.Close()
	id := batch.ThreadIDs[0]
	r := presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready,
		invoke(2, "outline", `{}`), invoke(3, "feedback", `{}`), invoke(4, "thread", fmt.Sprintf(`{"id":%q}`, id)),
		invoke(5, "changes", `{}`)))
	var outline agentops.Outline
	if err := json.Unmarshal(r[1].content(t, false), &outline); err != nil || outline.Revision != batch.Revision || len(outline.Sections) != 0 {
		t.Fatalf("HTML acquired a Markdown outline: %+v, %v", outline, err)
	}
	var page presentation.Page
	if err := json.Unmarshal(r[2].content(t, false), &page); err != nil || len(page.Events) != 1 || len(page.Events[0].Comments) != 1 {
		t.Fatalf("missing feedback: %+v, %v", page, err)
	}
	start, c := strings.LastIndex(source, quote), page.Events[0].Comments[0]
	if c.ThreadID != id || c.Start != start || c.End != start+len(quote) || c.Quote != quote || c.Heading != "" || c.Stale {
		t.Fatalf("wrong feedback occurrence: %+v", c)
	}
	var before insight.Delta
	if err := json.Unmarshal(r[4].content(t, false), &before); err != nil || before.Revision != batch.Revision ||
		len(before.Sections) != 1 || len(before.Threads) != 1 || before.Threads[0].ID != id {
		t.Fatalf("wrong HTML snapshot: %+v, %v", before, err)
	}
	region := before.Sections[0]
	if region.Heading != "" || region.Level != 0 || region.Start != 0 || region.End != len(source) || region.Markdown != source {
		t.Fatalf("HTML did not remain exact unheaded source: %+v", region)
	}
	thread := toolThread(t, r[3])
	guarded := fmt.Sprintf(`{"id":%q,"body":"That was intentional.","guard":%q,"revision":%q}`, id, thread.Controls[0].Guard, batch.Revision)
	r = presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready, invoke(2, "reply", guarded),
		invoke(3, "changes", fmt.Sprintf(`{"since":%q}`, before.Cursor))))
	thread = toolThread(t, r[1])
	if thread.ID != id || thread.Anchor.Start != start || thread.Anchor.Revision != batch.Revision ||
		len(thread.Messages) != 2 || thread.Messages[1].Author != "bot" || thread.Messages[1].Body != "That was intentional." {
		t.Fatalf("wrong guarded reply: %+v", thread)
	}
	var after insight.Delta
	if err := json.Unmarshal(r[2].content(t, false), &after); err != nil || after.Revision != before.Revision || after.Cursor == before.Cursor ||
		len(after.Sections)+len(after.RemovedSections)+len(after.RemovedThreads) != 0 ||
		len(after.Threads) != 1 || after.Threads[0].ID != id || len(after.Threads[0].Messages) != 2 ||
		after.Threads[0].Messages[1].ID != thread.Messages[1].ID || after.Threads[0].Messages[1].Body != "That was intentional." {
		t.Fatalf("wrong HTML discussion delta: %+v, %v", after, err)
	}
}

func TestPresentationMCPGuardedReply(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	id := batch.ThreadIDs[0]
	v, err := session.LocalView(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	initial := v.Threads[0].Controls[0].Guard
	replyTo := func(guard, revision string) string {
		return invoke(4, "reply", fmt.Sprintf(`{"id":%q,"body":"answer","guard":%q,"revision":%q}`, id, guard, revision))
	}
	first := strings.Index(presentationText, "word")
	moved, err := session.LocalApply(l.Path, session.Action{Op: "reattach", ID: id, Start: &first, Quote: "word"})
	if err != nil {
		t.Fatal(err)
	}
	guard := moved.Thread.Controls[0].Guard
	current := replyTo(guard, batch.Revision)
	missingRevision := invoke(2, "reply", fmt.Sprintf(`{"id":%q,"body":"answer","guard":%q}`, id, guard))
	r := presentationConversation(t, l.Record, "commenter", workspaceInput(initialize, ready, missingRevision,
		replyTo(initial, batch.Revision), replyTo(guard, "stale"), current, current, invoke(6, "feedback", `{"after":1}`)))
	for _, failed := range []reply{r[1], r[2], r[3], r[5]} {
		failed.content(t, true)
	}
	thread := toolThread(t, r[4])
	if len(thread.Messages) != 2 || thread.Messages[1].Author != "bot" || thread.Messages[1].Body != "answer" || thread.Controls[2].Manage || thread.Anchor.Start != first {
		t.Fatalf("wrong guarded reply: %+v", thread)
	}
	if !bytes.Contains(r[6].content(t, false), []byte(`"events":[]`)) {
		t.Fatal("reply generated feedback")
	}
}

func TestPresentationMCPAddressFollowsReply(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	v, err := session.LocalView(l.Path)
	if err != nil {
		t.Fatal(err)
	}
	th := &v.Threads[0]
	call := invoke(3, "address", fmt.Sprintf(`{"id":%q,"message":%q,"body":"Clarified which word.","revision":%q,"guard":%q}`,
		th.ID, th.Messages[0].ID, v.Revision, th.Controls[0].Guard))
	for _, role := range []string{"", "reader", "commenter", "editor"} {
		before, err := os.ReadFile(l.Path + ".doct.json")
		if err != nil {
			t.Fatal(err)
		}
		r := presentationConversation(t, l.Record, role, workspaceInput(initialize, ready, list, call))
		var catalog struct{ Tools []tool }
		if err := json.Unmarshal(r[1].Result, &catalog); err != nil {
			t.Fatal(err)
		}
		offered := map[string]bool{}
		for _, tool := range catalog.Tools {
			offered[tool.Name] = true
		}
		if offered["address"] != offered["reply"] || offered["address"] != (role == "commenter" || role == "editor") {
			t.Fatalf("%q: address offered %t, reply offered %t", role, offered["address"], offered["reply"])
		}
		if !offered["address"] {
			r[2].wantError(t, -32602)
			if after, _ := os.ReadFile(l.Path + ".doct.json"); !bytes.Equal(after, before) {
				t.Fatalf("%q: denied address changed the review", role)
			}
			continue
		}
		// Only the first permitted call can succeed: its guard is then stale.
		if role == "commenter" {
			got := toolThread(t, r[2])
			m := got.Messages[len(got.Messages)-1]
			if m.Author != "bot" || m.Address == nil || m.Address.MessageID != th.Messages[0].ID || got.Status != "open" {
				t.Fatalf("presentation address: %+v", got)
			}
		} else {
			r[2].content(t, true)
		}
	}
	if page, err := l.Feedback(t.Context(), 1, false); err != nil || len(page.Events) != 0 || batch.ThreadIDs[0] != th.ID {
		t.Fatalf("address generated presentation feedback: %+v, %v", page, err)
	}
}

func TestPresentationMCPRejectWrongLaunch(t *testing.T) {
	l, _ := publishedReview(t)
	defer l.Close()
	var managed bytes.Buffer
	if err := RunPresentation(t.Context(), l.Path, "bot", "reader", l.ReviewID, workspaceInput(initialize), &managed, "panel.svg"); err == nil || managed.Len() != 0 {
		t.Fatalf("accepted a grant for a managed presentation: %s, %v", &managed, err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	alias, copyPath := filepath.Join(dir, "alias.md"), filepath.Join(dir, "copy.md")
	if err := os.Symlink(l.Path, alias); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", ".doct.json"} {
		data, err := os.ReadFile(l.Path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(copyPath+suffix, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	jump := filepath.Join(filepath.Dir(l.Path), "jump")
	if err := os.Symlink(dir, jump); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, id, name, role string }{
		{jump + "/../" + filepath.Base(l.Path), l.ReviewID, "bot", "reader"},
		{copyPath, l.ReviewID, "bot", "reader"}, {alias, l.ReviewID, "bot", "editor"}, {"file://" + l.Path, l.ReviewID, "bot", "reader"},
		{"https://example.invalid", l.ReviewID, "bot", "reader"}, {l.Path, "", "bot", "reader"}, {l.Path, l.DocumentID, "bot", "reader"},
		{l.Path, l.ReviewID, "bad name", "reader"}, {l.Path, l.ReviewID, "bot", "proposer"},
	} {
		var out bytes.Buffer
		if err := RunPresentation(t.Context(), tc.path, tc.name, tc.role, tc.id, workspaceInput(initialize), &out); err == nil || out.Len() != 0 {
			t.Fatalf("accepted wrong presentation binding %+v: %s, %v", tc, &out, err)
		}
	}
}

func TestPresentationMCPDoesNotFollowPromotion(t *testing.T) {
	l, _ := publishedReview(t)
	old := l.Record
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var saved presentation.Record
	promote := func() {
		// A polling client must neither block a move nor silently follow it.
		saved, err = presentation.Promote(old.ReviewID, filepath.Join(parent, "saved"))
		if err != nil {
			t.Fatal(err)
		}
		// Leave a valid pair with the same document identity at the old path.
		// Checking just that directory and the sidecar would not detect it.
		for _, suffix := range []string{"", ".doct.json"} {
			data, err := os.ReadFile(saved.Path + suffix)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(old.Path+suffix, data, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	poll := invoke(2, "feedback", `{}`)
	r := presentationConversation(t, old, "commenter", io.MultiReader(
		workspaceInput(initialize, ready, poll), betweenCalls(promote),
		workspaceInput(list, poll, invoke(3, "read", `{}`), invoke(4, "comment", `{"quote":"and","body":"wrong binding"}`))))
	r[2].wantError(t, -32602)
	for _, denied := range r[3:] {
		denied.content(t, true)
	}
	reopened := presentationConversation(t, saved, "", workspaceInput(initialize, ready, poll))
	if !bytes.Equal(r[1].content(t, false), reopened[1].content(t, false)) {
		t.Fatal("promoted presentation lost the original submission")
	}
}

func TestPresentationMCPRejectReplacementAfterDiscovery(t *testing.T) {
	l, batch := publishedReview(t)
	defer l.Close()
	id := batch.ThreadIDs[0]
	newWord := "replacement"
	proposal, err := session.LocalApply(l.Path, session.Action{Op: "suggest", Author: "Jo", ID: id, Replacement: &newWord})
	if err != nil {
		t.Fatal(err)
	}
	// Same bytes and same thread and proposal IDs: even an exact acceptance
	// would succeed if dispatch fell back to the unbound path writer.
	other := review.NewFile()
	other.Threads = []review.Thread{proposal.Thread.Thread}
	other.Threads[0].Messages[0].Body = "private replacement"
	if err := other.Validate(); err != nil {
		t.Fatal(err)
	}
	replacement, err := json.Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	sidecar := l.Path + ".doct.json"
	swap := func() {
		if err := os.WriteFile(sidecar, replacement, 0600); err != nil {
			t.Fatal(err)
		}
	}
	const discover = `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`
	r := presentationConversation(t, l.Record, "editor", io.MultiReader(
		workspaceInput(initialize, ready, list, invoke(3, "read", `{}`)), betweenCalls(swap),
		workspaceInput(list, discover, invoke(4, "feedback", `{}`), invoke(5, "read", `{}`), invoke(6, "outline", `{}`),
			invoke(7, "thread", fmt.Sprintf(`{"id":%q}`, id)), invoke(8, "changes", `{}`), invoke(9, "search", `{"query":"private"}`),
			invoke(10, "reply", fmt.Sprintf(`{"id":%q,"body":"forbidden"}`, id)), invoke(11, "comment", `{"quote":"and","body":"forbidden"}`),
			invoke(12, "accept", fmt.Sprintf(`{"id":%q}`, proposal.Thread.Suggestions[0].ID)), invoke(13, "artifacts", `{}`))))
	var source agentops.Source
	if err := json.Unmarshal(r[2].content(t, false), &source); err != nil || source.Markdown != presentationText || source.DocumentID != batch.DocumentID || source.Path != l.Path {
		t.Fatalf("bad read before replacement: %+v, %v", source, err)
	}
	r[3].wantError(t, -32602)
	r[4].wantError(t, -32602)
	for _, denied := range r[5:] {
		data := denied.content(t, true)
		if bytes.Contains(data, []byte(other.DocumentID)) || bytes.Contains(data, []byte("private replacement")) || bytes.Contains(data, []byte(l.Path)) {
			t.Fatalf("disclosed unavailable review: %s", data)
		}
	}
	if after, err := os.ReadFile(sidecar); err != nil || !bytes.Equal(after, replacement) {
		t.Fatalf("replacement sidecar mutated: %s, %v", after, err)
	}
	if after, err := os.ReadFile(l.Path); err != nil || string(after) != presentationText {
		t.Fatalf("replacement source mutated: %q, %v", after, err)
	}
}
