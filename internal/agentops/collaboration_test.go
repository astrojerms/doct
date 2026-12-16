package agentops

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
)

func serveDraft(t *testing.T, path string) string {
	t.Helper()
	return serveTarget(t, path, server.Serve)
}

func serveTarget(t *testing.T, path string, serve func(context.Context, string, server.Config, func(string)) error) string {
	t.Helper()
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	ctx, cancel := context.WithCancel(t.Context())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, path, server.Config{Addr: "127.0.0.1:0"}, func(url string) { ready <- url })
	}()
	select {
	case url := <-ready:
		t.Cleanup(func() {
			cancel()
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
		return url
	case err := <-done:
		cancel()
		t.Fatal(err)
		return ""
	}
}

func TestSessionReviewHandoff(t *testing.T) {
	const section = "# Café\r\n\r\nEach worker owns a queue."
	path := draft(t, "intro\r\n"+section)
	url := serveDraft(t, path)
	outline := execute(t, url, Request{Op: "outline"}).(Outline)
	part := execute(t, url, Request{Op: "section", ID: outline.Sections[0].ID}).(Source)
	if outline.Path != url || part.Path != url || part.Markdown != section || part.Revision != outline.Revision {
		t.Fatalf("wrong session section: %+v", part)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source reads initialized a review: %v", err)
	}

	initial := execute(t, path, Request{Op: "highlight", Quote: "queue", Author: "jo"}).(ReviewResult)
	id, rev := initial.Thread.ID, initial.Revision
	assigned := execute(t, url, Request{Op: "assign", ID: id, Assignee: "sam", Guard: initial.Thread.Controls[0].Guard}).(ReviewResult)
	inbox := execute(t, url, Request{Op: "inbox", Author: "sam"}).(ReviewResult)
	if inbox.Path != url || len(inbox.Threads) != 1 || inbox.Threads[0].ID != id || inbox.Threads[0].Assignee != "sam" {
		t.Fatalf("missing assignment: %+v", inbox)
	}
	before := execute(t, url, Request{Op: "changes"}).(insight.Delta)
	question := Request{Op: "request", ID: id, Assignee: "sam", Author: "jo", Body: "Who owns writes?", Revision: rev, Guard: assigned.Thread.Controls[0].Guard}
	asked := execute(t, url, question).(ReviewResult)
	msg := asked.Thread.Messages[0]
	if msg.Request == nil || msg.Request.To != "sam" || msg.Request.Revision != rev || msg.Request.Quote != "queue" {
		t.Fatalf("missing request metadata: %+v", msg)
	}
	answer := Request{Op: "complete", ID: msg.ID, Body: "Only the worker writes.", Author: "sam", Revision: rev}
	execute(t, path, answer)
	delta := execute(t, url, Request{Op: "changes", Since: before.Cursor}).(insight.Delta)
	if delta.Path != url || delta.DocumentID != initial.DocumentID || delta.Revision != rev || len(delta.Sections) != 0 || len(delta.Threads) != 1 || len(delta.Threads[0].Messages) != 2 {
		t.Fatalf("wrong discussion delta: %+v", delta)
	}
	response := delta.Threads[0].Messages[1]
	if response.Response == nil || response.Response.RequestID != msg.ID || response.Response.Outcome != "complete" {
		t.Fatalf("missing evidence: %+v", response)
	}
	retry := execute(t, url, answer).(ReviewResult)
	after := execute(t, url, Request{Op: "changes", Since: delta.Cursor}).(insight.Delta)
	if len(retry.Thread.Messages) != 2 || retry.Thread.Messages[1].ID != response.ID || after.Cursor != delta.Cursor || len(after.Threads) != 0 {
		t.Fatalf("retry changed the review: %+v", retry)
	}
	answer.Op = "approve"
	if _, err := Execute(t.Context(), url, answer); err == nil {
		t.Fatal("turned a completion into an approval")
	}

	deletion := execute(t, url, Request{Op: "suggest", ID: id, Author: "sam", Replacement: ""}).(SuggestionResult)
	other := execute(t, path, Request{Op: "suggest", ID: id, Author: "lee", Replacement: "journal"}).(SuggestionResult)
	summary := execute(t, url, Request{Op: "summary"}).(SummaryResult)
	if summary.Path != url || summary.DocumentID != initial.DocumentID || len(summary.Summary) != 1 {
		t.Fatalf("wrong review summary: %+v", summary)
	}
	group := summary.Summary[0]
	if group.ThreadID != id || len(group.Completions) != 1 || group.Completions[0].ResponseID != response.ID || len(group.Pending) != 2 || group.Pending[0].SuggestionID != deletion.Suggestion.ID {
		t.Fatalf("lost review or pending edits: %+v", group)
	}
	guard := group.Pending[0].Guard
	execute(t, url, Request{Op: "unassign", ID: id})
	for _, target := range []string{path, url} {
		_, err := Execute(t.Context(), target, Request{Op: "reject", ID: deletion.Suggestion.ID, Revision: rev, Guard: guard})
		if !errors.Is(err, session.ErrStale) {
			t.Fatalf("%s: explicit stale guard not preserved: %v", target, err)
		}
	}
	receipt := execute(t, url, Request{Op: "reject", ID: deletion.Suggestion.ID}).(SuggestionResult)
	if receipt.Suggestion.ID != deletion.Suggestion.ID || receipt.Suggestion.Status != "rejected" || receipt.Diff != "- queue" {
		t.Fatalf("wrong proposal receipt: %+v", receipt)
	}
	current := execute(t, path, Request{Op: "thread", ID: id}).(ReviewResult)
	accept := Request{Op: "accept", ID: other.Suggestion.ID, Revision: rev, Guard: current.Thread.Controls[0].Guard}
	if _, err := Execute(t.Context(), url, accept); err == nil {
		t.Fatal("open session accepted a suggestion")
	}
	if src := execute(t, path, Request{Op: "read"}).(Source); src.Revision != rev {
		t.Fatal("review activity changed the source")
	}
	accepted := execute(t, path, accept).(SuggestionResult)
	if accepted.Suggestion.ID != other.Suggestion.ID || accepted.Suggestion.Status != "accepted" || accepted.Diff != other.Diff {
		t.Fatalf("wrong local acceptance receipt: %+v", accepted)
	}
	stale := execute(t, url, Request{Op: "summary"}).(SummaryResult).Summary[0]
	if len(stale.Stale) != 1 || stale.Stale[0].RequestID != msg.ID || len(stale.Completions) != 0 || len(stale.Pending) != 0 {
		t.Fatalf("retained current approval or pending proposal: %+v", stale)
	}
}

func TestCurrentNotificationsAndFixedIdentity(t *testing.T) {
	path := draft(t, "a passage")
	editor := review.Access{Name: "jo", Role: "editor", SourceWrite: true}
	commenter := review.Access{Name: "sam", Role: "commenter"}
	opened := execute(t, path, Request{Op: "comment", Quote: "passage", Body: "@sam check", Access: editor}).(ReviewResult)
	thread := opened.Thread
	feed := func() []session.ThreadNotifications {
		t.Helper()
		return execute(t, path, Request{Op: "notifications", Author: "sam", Access: commenter}).(NotificationsResult).Notifications
	}
	if n := feed(); len(n) != 1 || len(n[0].Items) != 1 || n[0].Items[0].Reason != "mention" {
		t.Fatalf("missing current mention: %+v", n)
	}
	execute(t, path, Request{Op: "edit", ID: thread.Messages[0].ID, Guard: thread.Controls[1].Guard, Body: "check", Access: editor})
	if n := feed(); n == nil || len(n) != 0 {
		t.Fatalf("retained mention after edit: %+v", n)
	}
	ask := Request{Op: "request", ID: thread.ID, Author: "other", Assignee: "sam", Body: "Correct?", Access: editor}
	asked := execute(t, path, ask).(ReviewResult)
	question := asked.Thread.Messages[1]
	if n := feed(); len(n) != 1 || len(n[0].Items) != 1 || n[0].Items[0].Reason != "request" || n[0].Items[0].RequestID != question.ID || question.Author != editor.Name {
		t.Fatalf("wrong request notification: %+v", n)
	}
	if inbox := execute(t, path, Request{Op: "inbox", Author: "sam", Access: commenter}).(ReviewResult); len(inbox.Threads) != 0 {
		t.Fatal("request alone created an inbox entry")
	}
	for _, op := range []string{"notifications", "inbox"} {
		if _, err := Execute(t.Context(), path, Request{Op: op, Author: "jo", Access: commenter}); !errors.Is(err, session.ErrDenied) {
			t.Errorf("%s switched the launch identity: %v", op, err)
		}
	}
	answer := Request{Op: "approve", ID: question.ID, Author: "other", Body: "Checked the range.", Access: commenter}
	if _, err := Execute(t.Context(), path, answer); err == nil {
		t.Fatal("approved without the reviewed revision")
	}
	answer.Revision = opened.Revision
	approved := execute(t, path, answer).(ReviewResult)
	response := approved.Thread.Messages[2]
	if response.Author != commenter.Name || response.Agent || response.Response == nil || response.Response.Outcome != "approve" {
		t.Fatalf("wrong local evidence attribution: %+v", response)
	}
	notifications := execute(t, path, Request{Op: "notifications", Author: "jo", Access: editor}).(NotificationsResult)
	if len(notifications.Notifications) != 1 || len(notifications.Notifications[0].Items) != 1 || notifications.Notifications[0].Items[0].MessageID != response.ID {
		t.Fatalf("wrong response routing: %+v", notifications)
	}
	execute(t, path, Request{Op: "delete-thread", ID: thread.ID, Guard: approved.Thread.Controls[0].Guard, Access: editor})
	if n := feed(); len(n) != 0 {
		t.Fatalf("hidden thread in notifications: %+v", n)
	}
	if s := execute(t, path, Request{Op: "summary", Access: commenter}).(SummaryResult); s.Summary == nil || len(s.Summary) != 0 {
		t.Fatalf("hidden thread in summary: %+v", s)
	}
}
