//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func TestAddressAndWorkThroughTools(t *testing.T) {
	path := document(t)
	th := toolThread(t, conversation(t, path, "commenter", initialize, ready, invoke(1, "comment", `{"quote":"aaa","body":"Why?"}`))[1])
	id := fmt.Sprintf(`"id":%q`, th.ID)
	r := conversation(t, path, "commenter", initialize, ready, invoke(1, "suggest", `{`+id+`,"replacement":"bbb"}`), invoke(2, "thread", `{`+id+`}`))
	var inspected struct {
		Revision string
		Thread   session.Thread
	}
	if err := json.Unmarshal(r[2].content(t, false), &inspected); err != nil {
		t.Fatal(err)
	}
	th = inspected.Thread
	comment, proposal := th.Messages[0].ID, th.Suggestions[0].ID
	evidence := fmt.Sprintf(`%s,"message":%q,"body":"Proposed bbb.","revision":%q,"guard":%q`, id, comment, inspected.Revision, th.Controls[0].Guard)

	conversation(t, path, "reader", initialize, ready, invoke(1, "address", `{`+evidence+`}`))[1].wantError(t, -32602)
	before, err := os.ReadFile(path + ".doct.json")
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{initialize, ready}
	for _, args := range []string{
		fmt.Sprintf(`%s,"message":%q,"body":"x","revision":%q`, id, comment, inspected.Revision),
		fmt.Sprintf(`%s,"message":%q,"body":"x","guard":%q`, id, comment, th.Controls[0].Guard),
		evidence + `,"suggestion":"` + proposal + `","start":0,"end":1`,
		evidence + `,"start":0`,
		evidence + `,"author":"lee"`,
		evidence + `,"message":"` + proposal + `"`,
	} {
		lines = append(lines, invoke(len(lines), "address", `{`+args+`}`))
	}
	for _, failed := range conversation(t, path, "commenter", lines...)[1:] {
		failed.content(t, true)
	}
	if after, err := os.ReadFile(path + ".doct.json"); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("rejected address changed the review: %v", err)
	}

	r = conversation(t, path, "commenter", initialize, ready,
		invoke(1, "address", `{`+evidence+`,"suggestion":"`+proposal+`"}`), invoke(2, "summary", `{}`),
		invoke(3, "resolve", `{`+id+`}`), invoke(4, "accept", fmt.Sprintf(`{"id":%q}`, proposal)))
	th = toolThread(t, r[1])
	m := th.Messages[len(th.Messages)-1]
	if m.Author != "bot" || m.Address == nil || m.Address.MessageID != comment || m.Address.SuggestionID != proposal ||
		th.AddressState[m.ID] != review.AddressCurrent || !reflect.DeepEqual(th.AddressedBy[proposal], []string{m.ID}) {
		t.Fatalf("address result: %+v", th)
	}
	var summary struct {
		Summary []session.ReviewSummary
		Work    []session.WorkGroup
	}
	if err := json.Unmarshal(r[2].content(t, false), &summary); err != nil || len(summary.Summary) != 1 || len(summary.Work) != 1 {
		t.Fatalf("summary: %s, %v", r[2].Result, err)
	}
	if kinds := summary.Work[0].Kinds; !reflect.DeepEqual(kinds, []string{session.WorkAwaitingVerification, session.WorkPendingDecision}) {
		t.Fatalf("addressed feedback left work or was verified: %+v", summary.Work)
	}
	// Address grants neither resolution nor decision.
	r[3].wantError(t, -32602)
	r[4].wantError(t, -32602)
	if got, _ := os.ReadFile(path); string(got) != "éaaa\r\n" {
		t.Fatalf("source changed: %q", got)
	}
}
