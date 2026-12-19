package review

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/document"
)

const slotChecklist = "```doct-question\nversion: 1\nid: checked\nkind: checklist\nprompt: Verified?\noption: a A\noption: b B\n```"

func submittedSlots(t *testing.T) (File, document.Snapshot) {
	t.Helper()
	f := NewFile()
	doc, req := batchVote(f.DocumentID)
	const prefix = batchApproval + "\r\n\r\n"
	doc.Markdown = []byte(prefix + slotChecklist)
	req.Revision = doc.Revision()
	req.Comments = append(req.Comments, batchAnswer(len(prefix), slotChecklist, "checked", "checklist", []string{"a", "b"}))
	if _, _, err := f.Submit(doc, req, preambleSection); err != nil {
		t.Fatal(err)
	}
	return reloadDiscussion(t, f), doc
}

func TestAnswerSlotIdentity(t *testing.T) {
	f, doc := submittedSlots(t)
	if err := f.ValidateSource(doc.Path, doc.Markdown); err != nil {
		t.Fatal(err)
	}
	ledger, err := json.Marshal(f.Deliveries)
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, ledger, "doct-question", "Verified?", "Answer to", "cutover", `"answer"`, `"target_digest"`)
	for i := range f.Threads {
		th := &f.Threads[i]
		if err := th.ValidateAnswer(); err != nil {
			t.Fatal(err)
		}
		view, err := json.Marshal(th)
		if err != nil {
			t.Fatal(err)
		}
		requireAbsent(t, view, "answer_digest", "answer_selection")
		if err := f.Reattach(th, modelSelection(t, "elsewhere")); err != nil {
			t.Fatal(err)
		}
	}
	f = reloadDiscussion(t, f)
	slots := f.AnswerSlots()
	for i, th := range f.Threads {
		slot := slots[th.ID]
		if !slot.Valid(th.OriginalQuote) || slot.Revision != doc.Revision() || slot.Start != f.Deliveries[0].Items[i].Start ||
			string(doc.Markdown[slot.Start:slot.Start+len(th.OriginalQuote)]) != th.OriginalQuote {
			t.Fatal("reattachment replaced the reviewed occurrence")
		}
	}
	for name, change := range map[string]func(*File, *Delivery, *DeliveryItem){
		"older version": func(f *File, _ *Delivery, _ *DeliveryItem) { f.Version = 7 },
		"no delivery":   func(f *File, _ *Delivery, _ *DeliveryItem) { f.Deliveries = nil },
		"no digest":     func(_ *File, _ *Delivery, item *DeliveryItem) { item.AnswerDigest = "" },
		"digest on artifact": func(_ *File, _ *Delivery, item *DeliveryItem) {
			item.TargetDigest = item.AnswerDigest
		},
		"unknown opener": func(f *File, _ *Delivery, item *DeliveryItem) {
			item.MessageID = strings.Repeat("Z", 26)
			f.Threads[0].Messages[0].ID = item.MessageID
		},
		"protected": func(f *File, _ *Delivery, item *DeliveryItem) {
			f.ensureHistory(item.MessageID).Owner = digest([]byte("protected"))
		},
		"rewritten answer": func(f *File, _ *Delivery, _ *DeliveryItem) {
			f.Threads[0].Messages[0].Answer.Value.Data = true
		},
		"missing answer": func(f *File, _ *Delivery, _ *DeliveryItem) {
			f.Threads[0].Messages[0].Answer = nil
		},
		"rewritten question": func(f *File, _ *Delivery, _ *DeliveryItem) {
			f.Threads[0].OriginalQuote = slotChecklist
		},
		"another presentation": func(_ *File, d *Delivery, _ *DeliveryItem) { d.ReviewID = storageOther },
		"another attempt":      func(_ *File, d *Delivery, _ *DeliveryItem) { d.SubmissionID = storageSend },
		"another digest":       func(_ *File, d *Delivery, _ *DeliveryItem) { d.Digest = digest([]byte("other")) },
		"another revision":     func(_ *File, d *Delivery, _ *DeliveryItem) { d.Revision = digest([]byte("other")) },
		"another occurrence":   func(_ *File, _ *Delivery, item *DeliveryItem) { item.Start++ },
		"swap slots": func(f *File, d *Delivery, _ *DeliveryItem) {
			d.Items[0], d.Items[1] = d.Items[1], d.Items[0]
			f.Threads[0], f.Threads[1] = f.Threads[1], f.Threads[0]
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			d := &bad.Deliveries[0]
			change(&bad, d, &d.Items[0])
			if bad.Validate() == nil {
				t.Fatal("accepted inconsistent answer evidence")
			}
		})
	}
}

func TestAnswerSlotOpenerOnly(t *testing.T) {
	f, _ := submittedSlots(t)
	th := &f.Threads[0]
	if err := th.Reply(th.Author, "not an opener"); err != nil {
		t.Fatal(err)
	}
	th.Messages[1].Answer = th.Messages[0].Answer
	if th.ValidateAnswer() == nil || f.Validate() == nil {
		t.Fatal("accepted an answer on a projected or stored reply")
	}
	th.Messages[1].Answer = nil
	m := &th.Messages[0]
	m.Agent = true
	if th.ValidateAnswer() == nil || f.Validate() == nil {
		t.Fatal("accepted an agent answer")
	}
	m.Agent = false
	m.Request = &ReviewRequest{To: "Sam", Revision: th.Anchor.Revision, Quote: th.OriginalQuote}
	if th.ValidateAnswer() == nil || f.Validate() == nil {
		t.Fatal("accepted a named review request as a design answer")
	}
}

func TestAnswerSlotProjectionRequiresBoundOpener(t *testing.T) {
	f, _ := submittedSlots(t)
	for name, change := range map[string]func(*Thread){
		"stripped answer":  func(th *Thread) { th.Messages[0].Answer = nil },
		"different parent": func(th *Thread) { th.ID = f.Threads[1].ID },
		"different slot": func(th *Thread) {
			id := th.Messages[0].ID
			th.Messages[0].ID = id[:len(id)-1] + "!"
		},
		"malformed anchor": func(th *Thread) { th.Anchor.Revision = "changed" },
	} {
		t.Run(name, func(t *testing.T) {
			copy := reloadDiscussion(t, f)
			th := &copy.Threads[0]
			change(th)
			if th.ValidateAnswer() == nil {
				t.Fatal("projected an unbound answer")
			}
		})
	}
}

func TestAnswerSlotOriginalDefinition(t *testing.T) {
	f, _ := submittedSlots(t)
	// Recompute the binding. Even an internally consistent fingerprint does
	// not establish that the choice is legal under this particular question.
	for _, value := range [][]string{{"b", "a"}, {"unknown"}} {
		bad := reloadDiscussion(t, f)
		th := &bad.Threads[1]
		choice := th.Messages[0].Answer
		choice.Value.Data = value
		bad.Deliveries[0].bindAnswer(1, th, choice)
		if bad.Validate() == nil || th.ValidateAnswer() == nil {
			t.Fatal("accepted an invalid choice against the original fence")
		}
	}
	bad := reloadDiscussion(t, f)
	th := &bad.Threads[1]
	th.OriginalQuote, th.Anchor.Quote = batchApproval, batchApproval
	bad.Deliveries[0].bindAnswer(1, th, bad.Threads[0].Messages[0].Answer)
	if bad.Validate() == nil {
		t.Fatal("accepted two answers to one question at different starts in a submission")
	}
	bad = reloadDiscussion(t, f)
	th = &bad.Threads[0]
	th.CreatedAt = th.CreatedAt.Add(time.Second)
	th.Messages[0].CreatedAt = th.CreatedAt
	if bad.Validate() == nil {
		t.Fatal("accepted a changed creation time on both opener and thread")
	}
}

func TestAnswerSlotOriginalSource(t *testing.T) {
	f, doc := submittedSlots(t)
	for name, extra := range map[string]string{
		"duplicate claim": "\n\n~~~doct-question\nID: CUTOVER\n~~~",
		"shifted range":   "\n",
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			source := document.Snapshot{Path: doc.Path, Markdown: []byte(string(doc.Markdown) + extra)}
			if name == "shifted range" {
				source.Markdown = []byte(extra + string(doc.Markdown))
			}
			if err := bad.ValidateSource(doc.Path, source.Markdown); err != nil {
				t.Fatalf("a later revision invalidated historical feedback: %v", err)
			}
			// Claim these were the reviewed bytes. The fence in isolation is
			// valid; only the complete inventory disproves the occurrence.
			d := &bad.Deliveries[0]
			d.Revision = source.Revision()
			for i := range bad.Threads {
				th := &bad.Threads[i]
				th.Anchor.Revision = d.Revision
				d.bindAnswer(i, th, th.Messages[0].Answer)
			}
			check := func() {
				t.Helper()
				if err := bad.Validate(); err != nil {
					t.Fatal(err)
				}
				if err := bad.ValidateSource(source.Path, source.Markdown); err == nil || strings.Contains(err.Error(), "cutover") {
					t.Fatalf("accepted or disclosed invalid original occurrence: %v", err)
				}
				if err := bad.ValidateSource("page.html", source.Markdown); err != nil {
					t.Fatalf("unsupported source contradicted old evidence: %v", err)
				}
			}
			check()
			th := &bad.Threads[0]
			mergeAction(t, &bad, "delete", th.Messages[0].ID, "")
			check()
			mergeAction(t, &bad, "delete-thread", th.ID, "")
			check()
			bad = bad.SharingCopy()
			check()
		})
	}
}

func TestAnswerSlotRetainedPayloads(t *testing.T) {
	f, _ := submittedSlots(t)
	for _, withdraw := range []bool{false, true} {
		bad := reloadDiscussion(t, f)
		m := &bad.Threads[1].Messages[0]
		mergeAction(t, &bad, "edit", m.ID, "updated")
		if withdraw {
			mergeAction(t, &bad, "delete", m.ID, "")
		}
		bad = reloadDiscussion(t, bad)
		// Forge a coherent history chain with a different legal prior value.
		h := bad.ensureHistory(m.ID)
		steps := h.Steps
		h.Steps = nil
		steps[0].Prior.Answer.Value.Data = []string{"b"}
		steps[0].Before = msgDigest(*steps[0].Prior)
		for _, s := range steps {
			bad.record(h, s)
		}
		if bad.Validate() == nil {
			t.Fatal("an explanation edit changed a retained choice")
		}
	}
	th := &f.Threads[1]
	mergeAction(t, &f, "delete-thread", th.ID, "")
	f = reloadDiscussion(t, f)
	h := f.ensureHistory(th.ID)
	h.Saved.Messages[0].Answer.Value.Data = []string{}
	s := h.last()
	s.Snapshot = stateDigest(h.Saved)
	h.Steps = nil
	f.record(h, s)
	if f.Validate() == nil {
		t.Fatal("accepted a substituted hidden answer under a fresh snapshot digest")
	}
}

func TestAnswerSlotPurgedBinding(t *testing.T) {
	for _, target := range []string{"message", "thread"} {
		t.Run(target, func(t *testing.T) {
			f, doc := submittedSlots(t)
			th := &f.Threads[1]
			mergeAction(t, &f, "delete", th.Messages[0].ID, "")
			if target == "thread" {
				mergeAction(t, &f, "delete-thread", th.ID, "")
			}
			f = reloadDiscussion(t, f.SharingCopy())
			if err := f.ValidateSource(doc.Path, doc.Markdown); err != nil {
				t.Fatal(err)
			}
			for name, change := range map[string]func(*Delivery){
				"dropped last slot": func(d *Delivery) { d.Items = d.Items[:1] },
				"removed binding":   func(d *Delivery) { d.Items[1].AnswerDigest = "" },
				"swapped binding":   func(d *Delivery) { d.Items[1].AnswerDigest = d.Items[0].AnswerDigest },
				"moved selection":   func(d *Delivery) { d.Items[1].Start++ },
			} {
				bad := reloadDiscussion(t, f)
				change(&bad.Deliveries[0])
				if bad.Validate() == nil {
					t.Fatalf("purge made the slot unverifiable: %s", name)
				}
			}
		})
	}
}

func TestAnswerSlotJSONAndRecordBudget(t *testing.T) {
	f, _ := submittedSlots(t)
	th := &f.Threads[1]
	mergeAction(t, &f, "edit", th.Messages[0].ID, "edited")
	mergeAction(t, &f, "delete-thread", th.ID, "")
	f = reloadDiscussion(t, f)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	// Two threads, two messages, one delivery, two items, two histories,
	// two steps and two checked values in both saved and prior messages.
	const records = 15
	if err := CheckRecordLimit(data, records); err != nil {
		t.Fatalf("rejected exactly fitting saved and prior checklists: %v", err)
	}
	if err := CheckRecordLimit(data, records-1); err == nil || !strings.Contains(err.Error(), "record limit") {
		t.Fatalf("missed nested checked values: %v", err)
	}
	for _, change := range [][2]string{
		{`"value":false`, `"value":null`},
		{`"value":false`, `"value":false,"value":false`},
		{`"value":["a","b"]`, `"value":[["a"],"b"]`},
		{`"answer_digest":`, `"answer_digest":"","answer_digest":`},
		{`"answer_digest":`, `"Answer_digest":`},
		{`"answer":{`, `"answer":{"sensitive-token":"secret",`},
	} {
		bad := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, err := DecodeShared(bad); err == nil || strings.Contains(err.Error(), "sensitive-token") {
			t.Fatalf("accepted or disclosed malformed answer at %q: %v", change[0], err)
		}
	}
	ordinary, err := json.Marshal(storedBatch(t))
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(ordinary, []byte(`"section_start":0`), []byte(`"section_start":0,"answer_digest":""`), 1)
	if _, err := DecodeShared(bad); err == nil {
		t.Fatal("an empty answer_digest silently disappeared from a legacy delivery")
	}
}
