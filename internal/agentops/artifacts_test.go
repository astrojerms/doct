package agentops

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
)

func TestArtifactDiscoveryAndLiveGuards(t *testing.T) {
	path := draft(t, "# Café\r\n\r\n```go\r\nreturn nil\r\n```\r\n")
	url := serveDraft(t, path)
	inventory := execute(t, url, Request{Op: "artifacts"}).(ArtifactsResult)
	if inventory.Path != url || inventory.Instance == "" || inventory.DocumentID != "" || len(inventory.Artifacts) != 1 || inventory.Artifacts[0].Kind != "code" {
		t.Fatalf("unexpected live inventory: %+v", inventory)
	}
	whole := inventory.Artifacts[0]
	post := Request{Op: "comment", Target: whole.Target, Author: "jo", Body: "Which return?",
		Revision: inventory.Revision, ExpectedDocumentID: &inventory.DocumentID, Instance: inventory.Instance}
	for _, change := range []func(*Request){
		func(q *Request) { q.Instance = "" },
		func(q *Request) { q.Instance = "other" },
		func(q *Request) { q.ExpectedDocumentID = nil },
		func(q *Request) { q.Revision = "" },
		func(q *Request) { q.Revision = "old" },
		func(q *Request) { q.Quote = "return" },
		func(q *Request) { q.Start = &whole.Start },
		func(q *Request) { q.Op = "highlight" },
	} {
		q := post
		change(&q)
		if _, err := Execute(t.Context(), url, q); err == nil {
			t.Fatalf("accepted invalid target request: %+v", q)
		}
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discovery or rejected comment initialized a sidecar: %v", err)
	}
	opened := execute(t, url, post).(ReviewResult)
	if opened.DocumentID == "" || opened.Thread.Target != post.Target || opened.Thread.Anchor.Start != whole.Start || opened.Thread.Anchor.Revision != inventory.Revision {
		t.Fatalf("wrong selected construct or binding: %+v", opened)
	}
	if _, err := Execute(t.Context(), url, post); err == nil {
		t.Fatal("refreshed an explicit empty document guard after initialization")
	}
	if got := execute(t, path, Request{Op: "threads"}).(ReviewResult); len(got.Threads) != 1 || got.Threads[0].ID != opened.Thread.ID {
		t.Fatalf("wrong live result on disk: %+v", got)
	}
}

func TestArtifactQuestionFollowsMeaningNotMatchingText(t *testing.T) {
	const original = "```mermaid\nflowchart LR\n%% id: tasks\nA[Run]\nB[Run]\nA --> B\n```\n"
	path := draft(t, original)
	inventory := execute(t, path, Request{Op: "artifacts"}).(ArtifactsResult)
	if len(inventory.Artifacts) != 1 {
		t.Fatalf("unexpected inventory: %+v", inventory)
	}
	var node artifact.Target
	for _, member := range inventory.Artifacts[0].Elements {
		if member.Kind == "node" && strings.Contains(original[member.Start:member.End], "B[Run]") {
			node = member.Target
		}
	}
	if node.IsZero() {
		t.Fatal("missing second Run node")
	}
	q := Request{Op: "comment", Target: node, Revision: inventory.Revision, ExpectedDocumentID: &inventory.DocumentID,
		Body: "Which worker?", Access: review.Access{Name: "jo", Role: "commenter"}}
	opened := execute(t, path, q).(ReviewResult).Thread
	if opened.Author != "jo" || opened.Target != node || !strings.Contains(opened.Anchor.Quote, "B[Run]") {
		t.Fatalf("selected the wrong Run: %+v", opened)
	}
	for _, invalid := range []Request{
		{Op: "suggest", ID: opened.ID, Author: "sam", Replacement: "new"},
		{Op: "request", ID: opened.ID, Assignee: "sam", Author: "jo", Body: "Review?"},
		{Op: "reattach", ID: opened.ID, Quote: "A[Run]"},
	} {
		if _, err := Execute(t.Context(), path, invalid); err == nil {
			t.Fatalf("applied %s to a semantic discussion", invalid.Op)
		}
	}
	const moved = "# Café\n\n```mermaid\nflowchart TD\n%% id: tasks\nB[Dispatch]\nA[Run]\nA --> B\n```\n"
	if err := os.WriteFile(path, []byte(moved), 0600); err != nil {
		t.Fatal(err)
	}
	current := execute(t, path, Request{Op: "thread", ID: opened.ID}).(ReviewResult)
	loc := current.Thread.Location
	if current.Revision == inventory.Revision || current.Thread.Anchor != opened.Anchor || current.Thread.Target != node ||
		loc.State != "attached" || loc.Start == nil || loc.End == nil || moved[*loc.Start:*loc.End] != current.Thread.CurrentQuote || !strings.Contains(current.Thread.CurrentQuote, "B[Dispatch]") {
		t.Fatalf("lost original or current statement: %+v", current.Thread)
	}
	// The original statement now exists only in an unrelated drawing.
	if err := os.WriteFile(path, []byte(strings.Replace(original, "tasks", "other", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	hits := execute(t, path, Request{Op: "search", Query: "B[Run]"}).(finder.Result)
	if len(hits.Source) != 1 || len(hits.Threads) != 1 || hits.Threads[0].Target != node || hits.Threads[0].CurrentQuote != "" {
		t.Fatalf("failed to distinguish source and discussion: %+v", hits)
	}
	loc = hits.Threads[0].Location
	if loc.State != "detached" || loc.Reason == "" || loc.Start != nil || loc.End != nil {
		t.Fatalf("used text offset for a missing node: %+v", loc)
	}
	answer := execute(t, path, Request{Op: "reply", ID: opened.ID, Author: "sam", Body: "The second worker."}).(ReviewResult).Thread
	if answer.ID != opened.ID || answer.Anchor != opened.Anchor || answer.Target != node || answer.Location.State != "detached" || len(answer.Messages) != 2 || answer.Messages[1].Author != "sam" {
		t.Fatalf("reply changed discussion: %+v", answer)
	}
}

const wireframe = `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`

func regionComment(t *testing.T, path string) Request {
	t.Helper()
	image, err := asset.Decode([]byte(wireframe))
	if err != nil {
		t.Fatal(err)
	}
	images := asset.Set{"wire.svg": image, "private.svg": image}
	v := execute(t, path, Request{Op: "artifacts", Images: images}).(ArtifactsResult)
	data, err := json.Marshal(v)
	if err != nil || len(v.Artifacts) != 1 || v.Artifacts[0].Image.Path != "wire.svg" || bytes.Contains(data, []byte("private.svg")) || bytes.Contains(data, []byte("data:image")) {
		t.Fatalf("unexpected image evidence: %s, %v", data, err)
	}
	e := v.Artifacts[0]
	target := artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image,
		Rect: artifact.Rect{X: 5000, Y: 0, Width: 5000, Height: 5000}}
	return Request{Op: "comment", Target: target, Author: "jo", Body: "@sam is this icon visible?", Images: images,
		Revision: v.Revision, ExpectedDocumentID: &v.DocumentID}
}

func TestRegionGrantLossAndHiddenChanges(t *testing.T) {
	path := draft(t, "![diagram](wire.svg)\n")
	post := regionComment(t, path)
	unverified := post
	unverified.Images = nil
	if _, err := Execute(t.Context(), path, unverified); err == nil {
		t.Fatal("saved evidence became an image grant")
	}
	created := execute(t, path, post).(ReviewResult).Thread
	reader := review.Access{Name: "sam", Role: "reader"}
	before := execute(t, path, Request{Op: "changes", Access: reader, Images: post.Images}).(insight.Delta)
	if len(before.Threads) != 1 || before.Threads[0].Target != post.Target || before.Threads[0].Location.State != "attached" {
		t.Fatalf("lost granted region: %+v", before.Threads)
	}
	after := execute(t, path, Request{Op: "changes", Access: reader, Since: before.Cursor}).(insight.Delta)
	if len(after.Sections) != 0 || after.Revision != before.Revision || len(after.Threads) != 1 || after.Threads[0].ID != created.ID ||
		after.Threads[0].Target != post.Target || after.Threads[0].Location.State != "detached" || after.Threads[0].Location.Reason == "" || after.Threads[0].Location.Start != nil {
		t.Fatalf("missing evidence loss at unchanged revision: %+v", after)
	}
	execute(t, path, Request{Op: "delete-thread", ID: created.ID, Guard: created.Controls[0].Guard})
	removed := execute(t, path, Request{Op: "changes", Access: reader, Since: after.Cursor}).(insight.Delta)
	if len(removed.RemovedThreads) != 1 || removed.RemovedThreads[0] != created.ID || len(removed.Threads) != 0 {
		t.Fatalf("missing hidden discussion removal: %+v", removed)
	}
	for _, result := range []any{
		removed,
		execute(t, path, Request{Op: "search", Query: "icon", Images: post.Images}),
		execute(t, path, Request{Op: "inbox", Author: "sam"}),
		execute(t, path, Request{Op: "trash"}),
	} {
		data, err := json.Marshal(result)
		if err != nil || bytes.Contains(data, []byte(post.Target.Image.SHA256)) || bytes.Contains(data, []byte("icon")) || bytes.Contains(data, []byte(`"target"`)) {
			t.Fatalf("exposed hidden selection: %s, %v", data, err)
		}
	}
}
