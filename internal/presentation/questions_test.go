//go:build darwin || linux

package presentation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestAnswerFeedbackReplay(t *testing.T) {
	const fence = "~~~doct-question\nversion: 1\nid: move\nkind: clarify\nprompt: Why?\n~~~"
	const source = "One\n\n" + fence + "\n"
	l := newFeedbackReview(t, source)
	q, err := question.Parse(fence)
	indexMust(t, err)
	a := &question.Answer{QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: "original-choice"}}
	parent, err := session.LocalApply(l.Path, session.Action{Op: "comment", Author: "Lee", Quote: "One", Body: "Earlier comment"})
	indexMust(t, err)
	receipt := sendFeedback(t, l, review.Submission{Note: "permanent", Comments: []review.DraftComment{
		{Start: 5, Quote: fence, Answer: a}, {Quote: "One", Body: "another comment"},
	}, Replies: []review.DraftReply{{Index: 1, ThreadID: parent.Thread.ID, Guard: parent.Thread.Controls[0].Guard, Body: "follow up"}}})
	first := pollFeedback(t, l, 0).Events[0]
	if len(first.Comments) != 2 || first.Comments[1].Answer != nil || first.Comments[1].CurrentRevision != "" ||
		len(first.Replies) != 1 || first.Replies[0].Index != 1 || first.Replies[0].MessageID != receipt.ReplyIDs[0] {
		t.Fatalf("mixed delivery lost order: %+v", first)
	}
	c := first.Comments[0]
	if c.Body != a.Summary() || !reflect.DeepEqual(c.Answer, a) || c.Stale || c.Quote != fence || c.Start != 5 || c.End != 5+len(fence) ||
		c.ThreadID != receipt.ThreadIDs[0] || c.CurrentRevision != receipt.Revision || c.Location.State != "attached" || *c.Location.Start != c.Start {
		t.Fatalf("incorrect answer evidence: %+v", c)
	}
	control := func(id string) review.Control {
		t.Helper()
		v, err := session.LocalView(l.Path)
		indexMust(t, err)
		c, ok := v.Control(id)
		if !ok {
			t.Fatalf("missing control for %s", id)
		}
		return c
	}
	manage := func(op, id, body string) {
		t.Helper()
		c := control(id)
		action := session.Action{Op: op, ID: id, Guard: c.Guard, Body: body}
		if op == "undo" {
			action.Undo = c.Undo
		}
		_, err := session.LocalApply(l.Path, action)
		indexMust(t, err)
	}
	sendFeedback(t, l, review.Submission{Replies: []review.DraftReply{{ThreadID: c.ThreadID, Guard: control(c.ThreadID).Guard, Body: "independent reply"}}})
	sendFeedback(t, l, review.Submission{Finish: true})
	indexMust(t, l.Close())
	saved, err := Promote(receipt.ReviewID, filepath.Join(os.Getenv("HOME"), "promoted"))
	indexMust(t, err)
	l, err = Resume(saved.ReviewID)
	indexMust(t, err)
	defer l.Close()
	var streamed []Event
	indexMust(t, l.StreamFeedback(t.Context(), func(e Event) error {
		streamed = append(streamed, e)
		return nil
	}))
	if len(streamed) != 3 || !reflect.DeepEqual(first, streamed[0]) || !reflect.DeepEqual(pollFeedback(t, l, 0).Events, streamed) {
		t.Fatal("stream did not retain the mixed submission across promotion and resume")
	}
	manage("edit", c.MessageID, "new wording")
	_, err = session.LocalApply(l.Path, session.Action{Op: "reattach", ID: c.ThreadID, Quote: "One"})
	indexMust(t, err)
	moved := pollFeedback(t, l, 0).Events[0].Comments[0]
	if !moved.Stale || moved.Body != "new wording" || moved.MessageID != c.MessageID || moved.Location.State != "attached" || *moved.Location.Start != 0 ||
		moved.Start != c.Start || moved.End != c.End || moved.Quote != fence || moved.CurrentRevision != receipt.Revision || !reflect.DeepEqual(moved.Answer, a) {
		t.Fatalf("same-revision reattachment rewrote an answer: %+v", moved)
	}
	indexMust(t, os.WriteFile(l.Path, []byte("new source"), 0600))
	changed := pollFeedback(t, l, 0).Events[0]
	if got := changed.Comments[0]; changed.Revision != receipt.Revision || got.CurrentRevision == receipt.Revision || got.Location.State != "detached" || !got.Stale || !reflect.DeepEqual(got.Answer, a) {
		t.Fatal("changed source supplied a substitute target")
	}
	manage("delete-thread", c.ThreadID, "")
	hidden := pollFeedback(t, l, 0)
	if len(hidden.Events[0].Comments) != 1 || hidden.Events[0].Replies[0].Index != 0 || len(hidden.Events[1].Replies) != 0 || hidden.Events[1].Comments == nil || hidden.Cursor != 3 {
		t.Fatal("hiding the discussion did not remove its opener and separate submitted reply")
	}
	manage("undo", c.ThreadID, "")
	if !reflect.DeepEqual(pollFeedback(t, l, 0).Events[0], changed) {
		t.Fatal("restoring the discussion did not preserve its submitted order")
	}
	manage("delete", c.MessageID, "")
	redacted := func() {
		t.Helper()
		p := pollFeedback(t, l, 0)
		data, err := json.Marshal(p)
		indexMust(t, err)
		e := p.Events[0]
		if !p.Finished || p.Cursor != 3 || e.Note != "permanent" || e.SubmissionID != first.SubmissionID || len(e.Comments) != 1 || e.Comments[0].ThreadID != receipt.ThreadIDs[1] ||
			len(e.Replies) != 1 || e.Replies[0].Index != 0 || len(p.Events[1].Replies) != 1 || p.Events[1].Replies[0].Body != "independent reply" ||
			strings.Contains(string(data), "original-choice") || strings.Contains(string(data), "new wording") || strings.Contains(string(data), `"answer"`) {
			t.Fatalf("withdrawal lost visible order or exposed an answer: %s", data)
		}
	}
	redacted()
	manage("undo", c.MessageID, "")
	if !reflect.DeepEqual(pollFeedback(t, l, 0).Events[0], changed) {
		t.Fatal("restoring a visible choice changed the original position or body")
	}
	manage("delete", c.MessageID, "")
	manage("purge", c.MessageID, "")
	redacted()
}
