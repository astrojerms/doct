//go:build darwin || linux

package insight_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestWatchAnswerStalenessAndWithdrawal(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	const quote = "~~~doct-question\nversion: 1\nid: recover\nkind: clarify\nprompt: How?\n~~~"
	const source = quote + "\n\nThe following paragraph stays unchanged throughout this review.\n"
	q, err := question.Parse(quote)
	if err != nil {
		t.Fatal(err)
	}
	l, err := presentation.Create("", strings.NewReader(source), "Plan", "Presenter", true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	const choice = "sensitive choice"
	err = l.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
		_, write, err := f.Submit(doc, review.Submission{
			ReviewID: l.ReviewID, DocumentID: l.DocumentID, Revision: doc.Revision(), Author: "Jo", Instance: "live", SubmissionID: "answer-submission",
			Comments: []review.DraftComment{{Quote: quote, Body: "visible body", Answer: &question.Answer{
				QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: choice},
			}}},
		}, func(int) (string, int) { return "preamble", 0 })
		return write, err
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() session.View {
		t.Helper()
		v, err := session.LocalView(l.Path)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := snapshot()
	initial := changes(t, v, "")
	thread := initial.Threads[0]
	if thread.AnswerSelection == nil || thread.AnswerSelection.Stale || thread.Messages[0].Answer.Value.Data != choice {
		t.Fatal("initial changes omitted a current answer")
	}
	work, err := json.Marshal(session.Work(v))
	if err != nil || !bytes.Contains(work, []byte(thread.Messages[0].ID)) || bytes.Contains(work, []byte(choice)) {
		t.Fatal("remaining work copied or lost a decision")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(initial.Cursor, "v1."))
	if err != nil || bytes.Contains(payload, []byte(choice)) || bytes.Contains(payload, []byte("visible body")) {
		t.Fatal("portable cursor disclosed discussion contents")
	}
	// Only the revision changed. The thread remains attached to the exact
	// same range with the same controls and discussion content.
	if err := os.WriteFile(l.Path, []byte(source+"Elsewhere.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var stale insight.Delta
	err = insight.Watch(ctx, l.Path, initial.Cursor, func(d insight.Delta) error {
		stale = d
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || len(stale.Threads) != 1 || !stale.Threads[0].AnswerSelection.Stale {
		t.Fatalf("watch missed a stale answer: %+v, %v", stale, err)
	}
	thread.AnswerSelection.Stale = true
	if !reflect.DeepEqual(stale.Threads[0], thread) {
		t.Fatal("unrelated source edit changed more than answer staleness")
	}
	if err := os.WriteFile(l.Path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	restored := changes(t, snapshot(), stale.Cursor)
	if len(restored.Threads) != 1 || restored.Threads[0].AnswerSelection.Stale || restored.Cursor != initial.Cursor {
		t.Fatal("restoring exact source did not refresh the answer")
	}
	c := thread.Controls[1]
	if _, err := session.LocalApply(l.Path, session.Action{Op: "delete", ID: c.ID, Guard: c.Guard}); err != nil {
		t.Fatal(err)
	}
	withdrawn := changes(t, snapshot(), restored.Cursor)
	data, err := json.Marshal(withdrawn)
	if err != nil || len(withdrawn.Threads) != 1 || !withdrawn.Threads[0].Messages[0].Deleted || bytes.Contains(data, []byte(choice)) ||
		bytes.Contains(data, []byte(`"answer_selection"`)) || bytes.Contains(data, []byte(`"answer"`)) {
		t.Fatal("withdrawal did not redact the decision and its evidence")
	}
}
