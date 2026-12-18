package session

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func TestProjectionOpaqueEvidenceIDs(t *testing.T) {
	req := reviewRequest()
	const maps = `"address_state":{"7-A/β":"current","7-a/β":"stale","host":"unavailable"},"addressed_by":{"presentation":["7-A/β","7-a/β"]}`
	const prefix = `{"path":"x.md","revision":"`
	for _, presentation := range []bool{false, true} {
		wire := prefix + req.Revision + `","markdown":"é\r\né","instance":"live","document_id":"A","threads":[{` + maps + `}]`
		if presentation {
			wire += `,"presentation":{"review_id":"` + req.ReviewID + `","title":"Plan","author":"Jo","cursor":0,"finished":false}`
		}
		wire += `}`
		decode := func(data string) (View, error) {
			var v View
			var err error
			if presentation {
				err = json.Unmarshal([]byte(data), &openDocument{out: &v})
			} else {
				err = json.Unmarshal([]byte(data), &workspaceResponse{out: &v})
			}
			return v, err
		}
		v, err := decode(wire)
		if err != nil {
			t.Errorf("presentation=%v: %v", presentation, err)
			continue
		}
		th := &v.Threads[0]
		if th.AddressState["7-A/β"] != "current" || th.AddressState["7-a/β"] != "stale" || th.AddressedBy["presentation"][1] != "7-a/β" {
			t.Fatalf("changed opaque IDs: %v %v", th.AddressState, th.AddressedBy)
		}
		for _, bad := range []string{
			`"Address_state":{"A":"current"}`, `"address_state":{"A":"current","\u0041":"stale"}`,
			`"addressed_by":{"A":null}`, `"address_state":{" ":"current"}`, `"addressed_by":{"B":[null]}`,
			`"addressed_by":{"B":["\ud800"]}`, `"messages":[{"ID":"A"}]`, `"unknown":true`,
		} {
			if _, err := decode(strings.Replace(wire, maps, bad, 1)); err == nil {
				t.Errorf("accepted %s", bad)
			}
		}
	}
}

func TestProjectionRebuildsOnlyUnambiguousEvidence(t *testing.T) {
	v := View{Revision: reviewRequest().Revision, Threads: []Thread{{Thread: review.Thread{
		ID: "thread", Status: "open", Messages: []review.Message{{ID: "7-Ab", Author: "Lee", Body: "Why?"}},
		Suggestions: []review.Suggestion{{ID: "7-ab", Status: "pending"}},
	}}}}
	th := &v.Threads[0]
	var f review.File
	report, err := f.Address(&th.Thread, "Jo", false, "Checked", "7-Ab", v.Revision, review.AddressLink{SuggestionID: "7-ab"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	th.AddressState = map[string]string{report.ID: review.AddressStale}
	th.AddressedBy = map[string][]string{"wrong": {report.ID}}
	if _, err := (remoteSession{}).checkProjection(&v); err != nil {
		t.Fatal(err)
	}
	if th.AddressState[report.ID] != review.AddressCurrent || len(th.AddressedBy) != 2 ||
		th.AddressedBy["7-Ab"][0] != report.ID || th.AddressedBy["7-ab"][0] != report.ID {
		t.Fatal("trusted the listener's evidence maps instead of deriving the links")
	}
	th.Suggestions = append(th.Suggestions, th.Suggestions[0])
	if _, err := (remoteSession{}).checkProjection(&v); err == nil {
		t.Fatal("expanded a report under duplicate proposals")
	}
	th.Suggestions = th.Suggestions[:1]
	th.Messages = append(th.Messages, th.Messages[0])
	if _, err := (remoteSession{}).checkProjection(&v); err == nil {
		t.Fatal("expanded a report under duplicate feedback")
	}
}

func TestSharedProjectionCapacity(t *testing.T) {
	for _, tc := range []struct{ threads, messages int }{{15000, 0}, {1, 25000}} {
		v := View{Markdown: "a", Path: "doc.md", DocumentID: "A", Instance: "live", Threads: make([]Thread, tc.threads)}
		v.Revision = (document.Snapshot{Markdown: []byte(v.Markdown)}).Revision()
		created := time.Unix(1, 0).UTC()
		for i := range v.Threads {
			th := &v.Threads[i]
			th.Thread = review.Thread{ID: "T" + strconv.Itoa(i), Author: "Lee", Status: "open", CreatedAt: created,
				Anchor: anchor.Anchor{Quote: "a", Revision: v.Revision}, OriginalQuote: "a", Messages: make([]review.Message, tc.messages)}
			th.Location = th.Anchor.Locate([]byte(v.Markdown), v.Revision)
			th.Controls = make([]review.Control, tc.messages+1)
			th.Controls[0] = review.Control{ID: th.ID, Guard: "checked"}
			for j := range th.Messages {
				id := "M" + strconv.Itoa(j)
				th.Messages[j] = review.Message{ID: id, Author: "Lee", CreatedAt: created, Body: "Check"}
				th.Controls[j+1] = review.Control{ID: id, Guard: "checked"}
			}
		}
		v.Work = Work(v)
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var out View
		if err := (workspaceResponse{out: &out}).UnmarshalJSON(data); err != nil {
			t.Errorf("%d threads, %d messages: %v", tc.threads, tc.messages, err)
		} else if len(out.Work) != tc.threads || len(out.Work[0].Items) != max(1, tc.messages) {
			t.Fatal("lost work in a large shared review")
		}
	}
}

func TestSharedProjectionRejectsAmplifiedArrays(t *testing.T) {
	for _, data := range []string{
		`{"threads":[` + strings.Repeat(`{},`, review.MaxSharedRecords) + `{}]}`,
		`{"work":[` + strings.Repeat(`{},`, review.MaxSharedRecords) + `{}]}`,
		`{"threads":[{"messages":[` + strings.Repeat(`{},`, review.MaxSharedRecords-1) + `{}]}]}`,
		`{"threads":[{"addressed_by":{"A":[` + strings.Repeat(`"B",`, 4*review.MaxSharedRecords) + `"B"]}}]}`,
	} {
		var out View
		if err := (workspaceResponse{out: &out}).UnmarshalJSON([]byte(data)); err == nil || out.Threads != nil || out.Work != nil {
			t.Fatal("expanded an oversized record array into a typed projection")
		}
	}
}
