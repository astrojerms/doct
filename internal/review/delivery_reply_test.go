package review

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/document"
)

// Start with a legacy discussion whose creator, first message author and
// creation times need not identify a subsequent presentation contribution.
func submitFollowups(t *testing.T, f *File, stream string) (Submission, Receipt) {
	t.Helper()
	doc := document.Snapshot{Markdown: []byte("Review café here.")}
	th := &f.Threads[0]
	guard := f.Project(Access{Role: "open"}).ThreadGuard(th)
	req := Submission{
		ReviewID: stream, SubmissionID: storageSend, DocumentID: f.DocumentID,
		Instance: "listener", Author: "Ada", Revision: doc.Revision(), Note: "permanent note",
		Comments: []DraftComment{{Start: 0, Quote: "Review", Body: "new opener"}},
		Replies: []DraftReply{
			{Index: 0, ThreadID: th.ID, Guard: guard, Body: "first private question"},
			{Index: 2, ThreadID: th.ID, Guard: guard, Body: "second private question"},
		},
	}
	r, added, err := f.Submit(doc, req, preambleSection)
	if err != nil || !added || len(r.ReplyIDs) != 2 || len(r.ThreadIDs) != 1 {
		t.Fatalf("submit: %+v, added=%t, err=%v", r, added, err)
	}
	return req, r
}

func TestPresentationStorageReplyJSON(t *testing.T) {
	f := mergeExample(t)
	req, r := submitFollowups(t, &f, storageReview)
	f = reloadDiscussion(t, f)
	want := []DeliveryReply{{Index: 0, ThreadID: "topic", MessageID: r.ReplyIDs[0]}, {Index: 2, ThreadID: "topic", MessageID: r.ReplyIDs[1]}}
	if f.Version != 6 || !reflect.DeepEqual(f.Deliveries[0].Replies, want) {
		t.Fatal("lost the combined order, parent or submitted IDs")
	}
	ledger, err := json.Marshal(f.Deliveries)
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, ledger, req.Replies[0].Guard, "private question", "new opener", "café", `"body"`, `"quote"`)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"", `"index":null,`, `"index":0.0,`, `"index":0,"index":0,`, `"Index":0,`, `"index":0,"body":"sensitive-token",`, `"index":0,"guard":"sensitive-token",`, `"index":0,"start":0,`} {
		bad := bytes.Replace(data, []byte(`"index":0,`), []byte(prefix), 1)
		if _, err := DecodeShared(bad); err == nil || strings.Contains(err.Error(), "sensitive-token") {
			t.Fatalf("accepted or disclosed malformed reply %q: %v", prefix, err)
		}
	}
}

func TestPresentationStorageReplyUpgrade(t *testing.T) {
	f, textDoc, text := batchFixture()
	first, _, err := f.Submit(textDoc, text, batchSection)
	if err != nil {
		t.Fatal(err)
	}
	doc, images, region := mixedBatch(t, f.DocumentID)
	region.Comments = region.Comments[1:2]
	second, _, err := f.SubmitWithAssets(doc, region, preambleSection, images)
	if err != nil {
		t.Fatal(err)
	}
	before := stateDigest(f.Deliveries)
	th, err := f.Find(second.ThreadIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	reply := region
	reply.Comments, reply.SubmissionID = nil, "after-the-region"
	reply.Replies = []DraftReply{{ThreadID: th.ID, Guard: f.Project(Access{}).ThreadGuard(th), Body: "About that region"}}
	third, added, err := f.SubmitWithAssets(doc, reply, nil, images)
	if err != nil || !added || f.Version != 6 || stateDigest(f.Deliveries[:2]) != before {
		t.Fatalf("upgrade changed the v4/v5 ledger: %v", err)
	}
	// Even without a submitted opener, the required first message of an
	// artifact discussion cannot be claimed as a reply.
	bad := reloadDiscussion(t, f)
	bad.Deliveries = bad.Deliveries[2:]
	bad.Deliveries[0].Cursor = 1
	bad.Deliveries[0].Replies[0].MessageID = th.Messages[0].ID
	if bad.Validate() == nil {
		t.Fatal("accepted an artifact opener as a submitted reply")
	}
	mergeAction(t, &f, "delete-thread", th.ID, "")
	shared := reloadDiscussion(t, f.SharingCopy())
	requireAbsent(t, storedDiscussion(t, shared), "About that region", "private.svg")
	for i, req := range []Submission{text, region, reply} {
		want := []Receipt{first, second, third}[i]
		got, write, err := shared.Submit(document.Snapshot{}, req, nil)
		if err != nil || write || !reflect.DeepEqual(got, want) {
			t.Fatalf("lost v%d replay on a retired region: %+v write=%v err=%v", i+4, got, write, err)
		}
	}
}

func TestSubmittedRepliesWithRoundEvidence(t *testing.T) {
	base := mergeExample(t)
	req, receipt := submitFollowups(t, &base, storageReview)
	report, decision := reloadDiscussion(t, base), reloadDiscussion(t, base)
	address, err := report.Address(&report.Threads[0], "Lee", false, "Fixed", receipt.ReplyIDs[0],
		req.Revision, AddressLink{SuggestionID: "one"}, evidenceSource)
	if err != nil {
		t.Fatal(err)
	}
	applied := digest([]byte("Review cafe here."))
	s := &decision.Threads[0].Suggestions[0]
	decision.Version, s.Status, s.AppliedRevision = 7, "accepted", applied
	merged, _ := mergeBothWays(t, base, report, decision, false)
	offline := base.SharingCopy()
	if err := offline.Threads[0].Reply("Jo", "One more question"); err != nil {
		t.Fatal(err)
	}
	f := syncOK(t, base, offline, merged, false).Shared
	th := &f.Threads[0]
	if f.Version != 7 || !reflect.DeepEqual(f.Deliveries, base.Deliveries) || len(th.Messages) != 5 ||
		!reflect.DeepEqual(th.AddressedBy()[receipt.ReplyIDs[0]], []string{address.ID}) ||
		th.Suggestions[0].AppliedRevision != applied {
		t.Fatal("merge or sync lost the submitted reply, address or decision")
	}
	if err := th.Suggestions[1].Reject(); err != nil {
		t.Fatal(err)
	}
	mergeAction(t, &f, "delete", receipt.ReplyIDs[0], "")
	mergeAction(t, &f, "delete-thread", "topic", "")
	f = reloadDiscussion(t, f)
	mergeAction(t, &f, "purge", "topic", "")
	f = reloadDiscussion(t, f)
	got, write, err := f.Submit(document.Snapshot{}, req, nil)
	if err != nil || write || !reflect.DeepEqual(got, receipt) || f.Version != 7 {
		t.Fatalf("lost v6 receipt after v7 purge: %+v, write=%t, err=%v", got, write, err)
	}
}

func TestSubmittedRepliesAfterAddress(t *testing.T) {
	f := mergeExample(t)
	if _, err := f.Address(&f.Threads[0], "Lee", false, "Fixed", "first", digest(evidenceSource), AddressLink{}, evidenceSource); err != nil {
		t.Fatal(err)
	}
	req, receipt := submitFollowups(t, &f, storageReview)
	f = reloadDiscussion(t, f)
	got, write, err := f.Submit(document.Snapshot{}, req, nil)
	if err != nil || write || !reflect.DeepEqual(got, receipt) || f.Version != 7 || f.Threads[0].Messages[1].Address == nil {
		t.Fatalf("lost v7 evidence or reply: %+v, write=%t, err=%v", got, write, err)
	}
	f.Deliveries[0].Replies[0].Index = 1
	if f.Validate() == nil {
		t.Fatal("accepted a submitted reply moved to another slot in v7")
	}
}

func TestPresentationStorageInvalidReplies(t *testing.T) {
	f := mergeExample(t)
	submitFollowups(t, &f, storageReview)
	for name, change := range map[string]func(*File, *Delivery){
		"below v6":             func(f *File, d *Delivery) { f.Version = 5 },
		"v8 without answers":   func(f *File, d *Delivery) { f.Version = 8 },
		"no history":           func(f *File, d *Delivery) { f.Deliveries = nil },
		"no submitted replies": func(f *File, d *Delivery) { d.Replies = nil },
		"empty replies":        func(f *File, d *Delivery) { d.Replies = []DeliveryReply{}; f.Version = 5 },
		"negative":             func(_ *File, d *Delivery) { d.Replies[0].Index = -1 },
		"changed valid index":  func(_ *File, d *Delivery) { d.Replies[0].Index = 1 },
		"changed review":       func(_ *File, d *Delivery) { d.ReviewID = storageOther },
		"changed submission":   func(_ *File, d *Delivery) { d.SubmissionID = "new-submission-id" },
		"changed digest":       func(_ *File, d *Delivery) { d.Digest = digest([]byte("other")) },
		"outside batch":        func(_ *File, d *Delivery) { d.Replies[1].Index = 3 },
		"repeated index":       func(_ *File, d *Delivery) { d.Replies[1].Index = 0 },
		"decreasing":           func(_ *File, d *Delivery) { d.Replies[0].Index, d.Replies[1].Index = 2, 1 },
		"reversed posting order": func(_ *File, d *Delivery) {
			a, b := &d.Replies[0], &d.Replies[1]
			a.MessageID, b.MessageID = b.MessageID, a.MessageID
		},
		"wrong thread":       func(_ *File, d *Delivery) { d.Replies[0].ThreadID = d.Items[0].ThreadID },
		"missing message":    func(_ *File, d *Delivery) { d.Replies[0].MessageID = "unknown" },
		"suggestion":         func(_ *File, d *Delivery) { d.Replies[0].MessageID = "one" },
		"different author":   func(f *File, d *Delivery) { f.Threads[0].Messages[1].Author = "Bo" },
		"remote agent":       func(f *File, d *Delivery) { f.Threads[0].Messages[1].Agent = true },
		"protected":          func(f *File, d *Delivery) { f.ensureHistory(d.Replies[0].MessageID).Owner = digest([]byte("proof")) },
		"repeat within send": func(_ *File, d *Delivery) { d.Replies[1].MessageID = d.Replies[0].MessageID },
		"repeat between streams": func(f *File, d *Delivery) {
			other := *d
			other.ReviewID, other.Items, other.Replies = storageOther, nil, d.Replies[:1]
			f.Deliveries = append(f.Deliveries, other)
		},
		"opener in another stream": func(f *File, d *Delivery) {
			other := *d
			other.ReviewID, other.Items = storageOther, nil
			other.Replies = []DeliveryReply{{ThreadID: d.Items[0].ThreadID, MessageID: d.Items[0].MessageID}}
			f.Deliveries = append(f.Deliveries, other)
		},
		"reply to new thread": func(f *File, d *Delivery) {
			f.Threads[1].Messages = append(f.Threads[1].Messages, mergeReply("late", 3))
			d.Replies[0] = DeliveryReply{ThreadID: d.Items[0].ThreadID, MessageID: "late"}
		},
		"finish with replies": func(_ *File, d *Delivery) { d.Finish, d.Note, d.Items, d.Replies = true, "", nil, d.Replies[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			change(&bad, &bad.Deliveries[0])
			if bad.Validate() == nil {
				t.Fatal("accepted impossible reply evidence")
			}
		})
	}
}

func TestPresentationStorageCombinedLimit(t *testing.T) {
	f, doc, req := replyBatchFixture(t)
	req.Replies = make([]DraftReply, 99)
	reply := inspectedReply(&f, 0, 0, "one more")
	for i := range req.Replies {
		reply.Index = i
		req.Replies[i] = reply
	}
	if _, _, err := f.Submit(doc, req, batchSection); err != nil {
		t.Fatal(err)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("rejected 99 replies plus an opener: %v", err)
	}
	d := &f.Deliveries[0]
	extra, err := f.Add(f.Threads[1].Anchor, d.Author, "one too many")
	if err != nil {
		t.Fatal(err)
	}
	item := d.Items[0]
	item.ThreadID, item.MessageID = extra.ID, extra.Messages[0].ID
	d.Items = append(d.Items, item)
	if f.Validate() == nil {
		t.Fatal("accepted 99 replies plus two openers")
	}
}

func TestPresentationStorageReplyOrigins(t *testing.T) {
	f := mergeExample(t)
	th := &f.Threads[0]
	th.Suggestions[0].Status, th.Suggestions[1].Status = "accepted", "rejected"
	mergeQuestion(&f, "question", 1)
	th.Messages[1].Request.To = "Ada"
	mergeAnswer(&f, "answer", "question", "approve")
	th.Messages[2].Author, th.Messages[2].Agent = "Ada", false
	agent := mergeReply("agent", 6)
	agent.Agent = true
	th.Messages = append(th.Messages, agent, mergeReply("owned", 7))
	owner := Access{Name: "Ada", Role: "commenter", Key: []byte("authority")}
	f.Stamp(th, owner)
	c := f.Controls(th, owner)[len(th.Messages)]
	if _, err := f.Manage("edit", c.ID, c.Guard, "", "corrected", owner); err != nil {
		t.Fatal(err)
	}
	// Same author, body and parent as the next queued reply, but no
	// owner-only action survives to distinguish it after retirement.
	untouched := mergeReply("untouched", 8)
	untouched.Body = "first private question"
	th.Messages = append(th.Messages, untouched)
	f.Stamp(th, owner)
	proof := f.history(untouched.ID).Owner
	// An ordinary immediate reply has no distinguishing ownership proof,
	// action or body, even while still visible.
	if err := th.Reply(untouched.Author, untouched.Body); err != nil {
		t.Fatal(err)
	}
	immediate := th.Messages[len(th.Messages)-1].ID
	req, receipt := submitFollowups(t, &f, storageReview)
	if proof == "" || untouched.Author != req.Author || untouched.Body != req.Replies[0].Body {
		t.Fatal("expected an identical protected reply")
	}
	hidden := reloadDiscussion(t, f)
	mergeAction(t, &hidden, "delete-thread", "topic", "")
	shared := hidden.SharingCopy()
	purged := reloadDiscussion(t, hidden)
	mergeAction(t, &purged, "purge", "topic", "")
	edited := reloadDiscussion(t, f)
	mergeAction(t, &edited, "edit", receipt.ReplyIDs[0], "correction")
	withdrawn := reloadDiscussion(t, edited)
	mergeAction(t, &withdrawn, "delete", receipt.ReplyIDs[0], "")
	restored := reloadDiscussion(t, withdrawn)
	mergeAction(t, &restored, "undo", receipt.ReplyIDs[0], "")
	for name, state := range map[string]File{
		"visible": f, "edited": edited, "withdrawn": withdrawn, "restored": restored,
		"shared withdrawal": withdrawn.SharingCopy(), "saved": hidden, "shared": shared, "purged": purged,
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, state)
			got, write, err := bad.Submit(document.Snapshot{}, req, nil)
			if err != nil || write || !reflect.DeepEqual(got, receipt) {
				t.Fatalf("lost legitimate reply: %+v, write=%t, err=%v", got, write, err)
			}
			for _, id := range []string{"question", "answer", "agent", "owned", "one", untouched.ID, immediate} {
				bad.Deliveries[0].Replies[0].MessageID = id
				if bad.Validate() == nil {
					t.Fatalf("accepted %s as a submitted reply", id)
				}
				rejectBatch(t, &bad, document.Snapshot{}, req, ErrPublicationUncertain)
				data, err := json.Marshal(bad)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := DecodeShared(data); err == nil {
					t.Fatalf("decoded a delivery redirecting a receipt to %s", id)
				}
			}
		})
	}
	for _, retired := range []File{shared, purged} {
		merged, data := mergeBothWays(t, f, hidden, retired, false)
		requireAbsent(t, data, proof, `"owner"`, `"saved"`, `"prior"`, untouched.Body)
		got, write, err := merged.Submit(document.Snapshot{}, req, nil)
		if err != nil || write || !reflect.DeepEqual(got, receipt) {
			t.Fatalf("lost merged receipt: %+v, write=%t, err=%v", got, write, err)
		}
	}
	syncOK(t, hidden, shared, purged, false)
}

func TestPresentationStorageReplyRedaction(t *testing.T) {
	f := mergeExample(t)
	f.Threads[0].Suggestions, f.Threads[0].Messages = nil, []Message{} // first reply to a highlight
	req, receipt := submitFollowups(t, &f, storageReview)
	first := receipt.ReplyIDs[0]
	check := func(snapshot File) {
		t.Helper()
		loaded := reloadDiscussion(t, snapshot)
		before := stateDigest(loaded)
		r, write, err := loaded.Submit(document.Snapshot{}, req, nil)
		if err != nil || write || !reflect.DeepEqual(r, receipt) || stateDigest(loaded) != before {
			t.Fatalf("replay altered delivery: %+v, write=%v, err=%v", r, write, err)
		}
	}
	mergeAction(t, &f, "edit", first, "private correction")
	check(f)
	mergeAction(t, &f, "delete", first, "")
	check(f.SharingCopy())
	mergeAction(t, &f, "undo", first, "")
	check(f)
	mergeAction(t, &f, "delete", first, "")
	mergeAction(t, &f, "purge", first, "")
	check(f)
	mergeAction(t, &f, "delete-thread", "topic", "")
	check(f)
	shared := f.SharingCopy()
	mergeAction(t, &f, "undo", "topic", "")
	check(f)
	mergeAction(t, &f, "delete-thread", "topic", "")
	mergeAction(t, &f, "purge", "topic", "")
	for _, retired := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, retired), "private question", "private correction", `"saved"`, `"prior"`)
		check(retired)
	}
}

func TestPresentationStorageReplyReplayRejectsSubstitution(t *testing.T) {
	f := mergeExample(t)
	f.Threads[0].Suggestions = nil
	req, r := submitFollowups(t, &f, storageReview)
	for _, change := range []string{"index", "current", "original", "retired", "retired original"} {
		t.Run(change, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			if change == "index" {
				bad.Deliveries[0].Replies[0].Index = 1
			} else {
				bad.Threads[0].Messages[1].Body = "substituted"
				if strings.Contains(change, "original") {
					mergeAction(t, &bad, "edit", r.ReplyIDs[0], req.Replies[0].Body)
				}
				if strings.HasPrefix(change, "retired") {
					mergeAction(t, &bad, "delete-thread", "topic", "")
				}
				bad = reloadDiscussion(t, bad.SharingCopy())
			}
			rejectBatch(t, &bad, document.Snapshot{}, req, ErrPublicationUncertain)
		})
	}
}
