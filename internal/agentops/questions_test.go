package agentops

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestQuestionsLiveInventory(t *testing.T) {
	const source = "~~~doct-question\nversion: 1\nid: retries\nkind: parameter\nprompt: How many?\ntype: integer\nmin: 0\nmax: 5\nrecommend: 0\n~~~"
	path := draft(t, source)
	live := serveDraft(t, path)
	local := execute(t, path, Request{Op: "questions"}).(QuestionsResult)
	remote := execute(t, live, Request{Op: "questions"}).(QuestionsResult)
	if remote.Path != live || remote.Instance == "" || remote.DocumentID != "" || remote.QuestionScan != question.Complete || len(remote.Questions) != 1 ||
		remote.Questions[0].Recommend.Data != 0 || remote.Questions[0].Answered || remote.Answers == nil || len(remote.Answers) != 0 {
		t.Fatalf("wrong live inventory: %+v", remote)
	}
	remote.Path, remote.Instance = path, ""
	if !reflect.DeepEqual(local, remote) {
		t.Fatal("local and live question evidence differs")
	}
	if _, err := os.Stat(path + ".doct.json"); !os.IsNotExist(err) {
		t.Fatalf("discovery created a review: %v", err)
	}
}

func TestQuestionsAggregateLimits(t *testing.T) {
	// Each answer has 31 selected IDs plus the opener itself, so 1,024
	// visible openers reach the record limit without exceeding it.
	var source strings.Builder
	source.WriteString("~~~doct-question\nversion: 1\nid: batch\nkind: checklist\nprompt: Verified?\n")
	var ids []string
	var idBytes int
	for i := range 32 {
		id := fmt.Sprintf("item%d", i)
		ids = append(ids, id)
		if i < 31 {
			idBytes += len(id)
		}
		fmt.Fprintf(&source, "option: %s Item\n", id)
	}
	source.WriteString("~~~")
	q, err := question.Parse(source.String())
	if err != nil {
		t.Fatal(err)
	}
	v := session.View{QuestionScan: question.Complete, Questions: []question.Question{q}, Revision: "current"}
	remaining := 16 << 20
	for i := range 1024 {
		id, mid := fmt.Sprintf("thread-%d", i), fmt.Sprintf("message-%d", i)
		a := &question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: ids[:31]}}
		m := review.Message{ID: mid, Author: "Jo", Body: "checked", Answer: a}
		remaining -= len(id+mid+m.Author+m.Body+q.Quote+q.ID+q.Digest+q.Kind) + idBytes
		v.Threads = append(v.Threads, session.Thread{
			Thread:          review.Thread{ID: id, OriginalQuote: q.Quote, Messages: []review.Message{m}},
			AnswerSelection: &session.AnswerSelection{Revision: v.Revision, End: q.End},
		})
	}
	// One copied string in a repeated chunk keeps the allocation small;
	// count UTF-8 bytes, not rune count or the JSON escapes for '<'.
	chunk := strings.Repeat("é<", remaining/(3*len(v.Threads)))
	body := "checked" + chunk
	for i := range v.Threads {
		v.Threads[i].Messages[0].Body = body
		remaining -= len(chunk)
	}
	first := &v.Threads[0].Messages[0]
	first.Body += strings.Repeat("x", remaining)
	if result, err := questions(v); err != nil || len(result.Answers) != 1024 || !result.Questions[0].Answered {
		t.Fatalf("rejected a result at the exact limits: %v", err)
	}
	checkRejected := func() {
		t.Helper()
		if result, err := questions(v); err == nil || result.Answers != nil || result.Questions != nil || strings.Contains(err.Error(), q.ID) {
			t.Fatal("oversized result was truncated or exposed")
		}
	}
	first.Body += "x"
	checkRejected()
	first.Body = "checked"
	first.Answer.Value.Data = ids
	checkRejected()
}
