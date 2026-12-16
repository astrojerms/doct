package review

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/document"
)

const (
	storageReview = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	storageOther  = "234567ABCDEFGHIJKLMNOPQRST"
	storageSend   = "send-0123456789_"
)

func storedBatch(t *testing.T) File {
	t.Helper()
	f := NewFile()
	doc := document.Snapshot{Markdown: []byte("private passage and café")}
	req := Submission{
		ReviewID: storageReview, DocumentID: f.DocumentID, Instance: "server", Revision: doc.Revision(),
		SubmissionID: storageSend, Author: "Ada", Note: "permanent cover note",
		Comments: []DraftComment{
			{Start: 0, Quote: "private passage", Body: "private opener"},
			{Start: len("private passage and "), Quote: "café", Body: "second opener"},
		},
	}
	if _, write, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil || !write {
		t.Fatalf("submit: write=%v err=%v", write, err)
	}
	if err := f.Threads[0].Reply("Ada", "private reply"); err != nil {
		t.Fatal(err)
	}
	return reloadDiscussion(t, f)
}

func TestPresentationStorageUpgrade(t *testing.T) {
	for _, version := range []int{1, 2, 3} {
		f := managementFixture(t)
		switch version {
		case 2:
			localChange(t, &f, "edit", f.Controls(&f.Threads[0], Access{})[1], "correction")
		case 3:
			f = answeredReview(t)
		}
		before := storedDiscussion(t, f)
		f = reloadDiscussion(t, f)
		if f.Version != version || bytes.Contains(before, []byte(`"deliveries"`)) {
			t.Fatalf("inspection migrated v%d", version)
		}
		doc := document.Snapshot{Markdown: []byte("Review private passage here.")}
		req := Submission{ReviewID: storageReview, DocumentID: f.DocumentID, Revision: doc.Revision(), Instance: "instance",
			SubmissionID: storageSend, Author: "Sam", Finish: true}
		if _, write, err := f.Submit(doc, req, nil); err != nil || !write {
			t.Fatalf("finish v%d: write=%v err=%v", version, write, err)
		}
		f = reloadDiscussion(t, f)
		if cursor, finished := f.DeliveryState(storageReview); f.Version != 4 || cursor != 1 || !finished {
			t.Fatalf("lost finish upgrading v%d", version)
		}
		f.Version, f.Deliveries = version, nil
		if !bytes.Equal(before, storedDiscussion(t, f)) {
			t.Fatalf("upgrading v%d changed existing discussion or history", version)
		}
	}
}

func TestPresentationStorageSurvivesCollaboration(t *testing.T) {
	f := storedBatch(t)
	evidence := f.Deliveries
	agent := Access{Agent: true, Name: "bot", Role: "proposer"}
	th := &f.Threads[0]
	if _, err := f.Request(th, th.Anchor, "Ada", agent.Name, "question"); err != nil {
		t.Fatal(err)
	}
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	if err := th.Reply(agent.Name, "answer"); err != nil {
		t.Fatal(err)
	}
	f.Stamp(th, agent)
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	proposal, err := th.Suggest(th.Anchor, agent.Name, "replacement")
	if err != nil {
		t.Fatal(err)
	}
	f.StampSuggestion(proposal, agent)
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	if f.Version != 4 || !reflect.DeepEqual(f.Deliveries, evidence) || th.Messages[2].Request == nil ||
		!th.Messages[3].Agent || !th.Suggestions[0].Agent {
		t.Fatal("collaboration changed delivery history or lost attribution")
	}
}

func TestPresentationStorageStreams(t *testing.T) {
	f := storedBatch(t)
	doc := document.Snapshot{Markdown: []byte("new source")}
	req := Submission{ReviewID: storageOther, SubmissionID: storageSend, DocumentID: f.DocumentID,
		Instance: "instance", Revision: doc.Revision(), Author: "Sam", Note: "another review"}
	if _, _, err := f.Submit(doc, req, nil); err != nil {
		t.Fatal(err)
	}
	req.ReviewID, req.SubmissionID, req.Note, req.Finish = storageReview, strings.Repeat("Z", 64), "", true
	if _, _, err := f.Submit(doc, req, nil); err != nil {
		t.Fatal(err)
	}
	f = reloadDiscussion(t, f)
	if cursor, done := f.DeliveryState(storageReview); cursor != 2 || !done {
		t.Fatal("missing terminal cursor")
	}
	if cursor, done := f.DeliveryState(storageOther); cursor != 1 || done {
		t.Fatal("finish closed another presentation")
	}
	if cursor, done := f.DeliveryState(strings.Repeat("A", 26)); cursor != 0 || done {
		t.Fatal("unrelated presentation inherited feedback")
	}
	for name, corrupt := range map[string]func(*File){
		"gap":                func(f *File) { f.Deliveries[2].Cursor++ },
		"repeated cursor":    func(f *File) { f.Deliveries[2].Cursor-- },
		"repeated operation": func(f *File) { f.Deliveries[2].SubmissionID = storageSend },
		"reused thread across presentations": func(f *File) {
			d := f.Deliveries[0]
			d.ReviewID = storageOther
			f.Deliveries[1] = d
		},
		"send after finish": func(f *File) {
			d := f.Deliveries[1]
			d.Cursor, d.ReviewID, d.SubmissionID = 3, storageReview, "late-0123456789_"
			f.Deliveries = append(f.Deliveries, d)
		},
		"finish after finish": func(f *File) {
			d := f.Deliveries[2]
			d.Cursor, d.SubmissionID = 3, "late-0123456789_"
			f.Deliveries = append(f.Deliveries, d)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			corrupt(&bad)
			if bad.Validate() == nil {
				t.Fatal("accepted broken delivery history")
			}
		})
	}
}

func TestPresentationStorageRejectsInvalidEvidence(t *testing.T) {
	f := storedBatch(t)
	for name, corrupt := range map[string]func(*File, *Delivery, *DeliveryItem){
		"downgrade":            func(f *File, _ *Delivery, _ *DeliveryItem) { f.Version = 3 },
		"missing history":      func(f *File, _ *Delivery, _ *DeliveryItem) { f.Deliveries = nil },
		"review ID":            func(_ *File, d *Delivery, _ *DeliveryItem) { d.ReviewID = strings.Repeat("8", 26) },
		"document collision":   func(f *File, d *Delivery, _ *DeliveryItem) { d.ReviewID = f.DocumentID },
		"operation ID":         func(_ *File, d *Delivery, _ *DeliveryItem) { d.SubmissionID = "send-0123456789!" },
		"cursor zero":          func(_ *File, d *Delivery, _ *DeliveryItem) { d.Cursor = 0 },
		"digest":               func(_ *File, d *Delivery, _ *DeliveryItem) { d.Digest = "sha256:bad" },
		"revision":             func(_ *File, d *Delivery, _ *DeliveryItem) { d.Revision = digest([]byte("other")) },
		"author":               func(_ *File, d *Delivery, _ *DeliveryItem) { d.Author = "other" },
		"blank note":           func(_ *File, d *Delivery, _ *DeliveryItem) { d.Note = "\n " },
		"finish with feedback": func(_ *File, d *Delivery, _ *DeliveryItem) { d.Finish = true },
		"empty send":           func(_ *File, d *Delivery, _ *DeliveryItem) { d.Note, d.Items = "", nil },
		"unknown thread":       func(_ *File, _ *Delivery, a *DeliveryItem) { a.ThreadID = "other" },
		"cross-thread":         func(_ *File, d *Delivery, a *DeliveryItem) { a.MessageID = d.Items[1].MessageID },
		"reply":                func(f *File, _ *Delivery, a *DeliveryItem) { a.MessageID = f.Threads[0].Messages[1].ID },
		"duplicate thread":     func(_ *File, d *Delivery, a *DeliveryItem) { d.Items[1] = *a },
		"reordered":            func(_ *File, d *Delivery, a *DeliveryItem) { d.Items[1], *a = *a, d.Items[1] },
		"wrong occurrence":     func(_ *File, _ *Delivery, a *DeliveryItem) { a.Start++ },
		"wrong original":       func(f *File, _ *Delivery, _ *DeliveryItem) { f.Threads[0].OriginalQuote = "other" },
		"negative section":     func(_ *File, _ *Delivery, a *DeliveryItem) { a.SectionStart = -1 },
		"late section":         func(_ *File, _ *Delivery, a *DeliveryItem) { a.SectionStart = 1 },
		"shifted preamble":     func(_ *File, d *Delivery, _ *DeliveryItem) { d.Items[1].SectionStart = 1 },
		"section label":        func(_ *File, _ *Delivery, a *DeliveryItem) { a.SectionID = "private heading" },
		"section index":        func(_ *File, _ *Delivery, a *DeliveryItem) { a.SectionID = "s" + strings.Repeat("f", 24) + "-0" },
		"not an opener": func(f *File, _ *Delivery, _ *DeliveryItem) {
			f.Threads[0].CreatedAt = f.Threads[0].CreatedAt.Add(time.Second)
		},
		"agent": func(f *File, _ *Delivery, _ *DeliveryItem) { f.Threads[0].Messages[0].Agent = true },
		"protected contribution": func(f *File, _ *Delivery, a *DeliveryItem) {
			f.ensureHistory(a.MessageID).Owner = digest([]byte("proof"))
		},
		"typed message": func(f *File, d *Delivery, _ *DeliveryItem) {
			f.Threads[0].Messages[0].Request = &ReviewRequest{To: "sam", Revision: d.Revision, Quote: "private passage"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			d := &bad.Deliveries[0]
			corrupt(&bad, d, &d.Items[0])
			if bad.Validate() == nil {
				t.Fatal("accepted incompatible delivery evidence")
			}
		})
	}
}

func TestPresentationStorageStrictJSON(t *testing.T) {
	f := storedBatch(t)
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"start":0,"section_id"`, `"section_id"`},
		{`,"section_start":0`, ``},
		{`"section_start":0`, `"section_start":null`},
		{`"section_start":0`, `"section_start":0,"target_digest":""`},
		{`"section_start":0`, `"section_start":0,"target_digest":null`},
		{`"section_start":0`, `"section_Start":0`},
		{`"cursor":1`, `"cursor":1,"cursor":1`},
		{`"items":[`, `"finish":false,"items":[`},
		{`"note":"permanent cover note"`, `"note":""`},
		{`"thread_id":`, `"body":"sensitive-token","thread_id":`},
		{`"submission_id":`, `"secret":"sensitive-token","submission_id":`},
	} {
		bad := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if bytes.Equal(bad, data) {
			t.Fatalf("missing fixture field %q", change[0])
		}
		if _, err := DecodeShared(bad); err == nil || strings.Contains(err.Error(), "sensitive-token") {
			t.Fatalf("accepted or disclosed malformed delivery at %q: %v", change[0], err)
		}
	}
}

func TestPresentationStorageRejectsSubstitutedTarget(t *testing.T) {
	f := NewFile()
	doc, images, req := mixedBatch(t, f.DocumentID)
	if _, _, err := f.SubmitWithAssets(doc, req, preambleSection, images); err != nil {
		t.Fatal(err)
	}
	for name, corrupt := range map[string]func(*File, *Delivery){
		"missing digest": func(_ *File, d *Delivery) { d.Items[1].TargetDigest = "" },
		"invalid digest": func(_ *File, d *Delivery) { d.Items[1].TargetDigest = "private.svg" },
		"added to text":  func(_ *File, d *Delivery) { d.Items[0].TargetDigest = d.Items[1].TargetDigest },
		"other region":   func(f *File, _ *Delivery) { f.Threads[1].Target = f.Threads[2].Target },
		"other edge":     func(f *File, _ *Delivery) { f.Threads[3].Target = f.Threads[4].Target },
		"substituted digest": func(_ *File, d *Delivery) {
			d.Items[1].TargetDigest = d.Items[2].TargetDigest
		},
		"original occurrence": func(f *File, d *Delivery) {
			d.Items[1].Start++
			f.Threads[1].Anchor.Start++
		},
		"reviewed revision": func(f *File, d *Delivery) {
			d.Revision = digest([]byte("other"))
			for i := range f.Threads {
				f.Threads[i].Anchor.Revision = d.Revision
			}
		},
		"original quote": func(f *File, _ *Delivery) {
			th := &f.Threads[1]
			th.Anchor.Quote = strings.Replace(th.Anchor.Quote, "plan", "view", 1)
			th.OriginalQuote = th.Anchor.Quote
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := reloadDiscussion(t, f)
			corrupt(&bad, &bad.Deliveries[0])
			data, err := json.Marshal(bad)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeShared(data); err == nil || strings.Contains(err.Error(), "private.svg") {
				t.Fatalf("accepted or disclosed mismatched selection: %v", err)
			}
		})
	}
}

func TestPresentationStorageRetiredRegion(t *testing.T) {
	f := NewFile()
	doc, images, req := mixedBatch(t, f.DocumentID)
	req.Comments = req.Comments[1:2]
	receipt, _, err := f.SubmitWithAssets(doc, req, preambleSection, images)
	if err != nil {
		t.Fatal(err)
	}
	evidence := stateDigest(f.Deliveries)
	data, err := json.Marshal(f.Deliveries)
	if err != nil {
		t.Fatal(err)
	}
	private := []string{"private.svg", req.Comments[0].Target.Image.SHA256, `"rect"`, req.Comments[0].Body, "data:image/"}
	requireAbsent(t, data, private...)
	control := func(i int) Control { return f.Controls(&f.Threads[0], Access{})[i] }
	localChange(t, &f, "edit", control(1), "new private question")
	localChange(t, &f, "delete", control(1), "")
	localChange(t, &f, "delete-thread", control(0), "")
	f = reloadDiscussion(t, f)
	bad := reloadDiscussion(t, f)
	bad.Deliveries[0].Items[0].TargetDigest = digest([]byte("another selection"))
	if bad.Validate() == nil {
		t.Fatal("did not verify the digest against a hidden thread")
	}
	shared := f.SharingCopy()
	th := localChange(t, &f, "undo", f.Trash(Access{})[0], "")
	if th.Target != req.Comments[0].Target || !th.Messages[0].Deleted {
		t.Fatal("undo changed the region or revived a withdrawn message")
	}
	localChange(t, &f, "delete-thread", control(0), "")
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	for _, retired := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, retired), append(private, "new private question")...)
		retired = reloadDiscussion(t, retired)
		got, write, err := retired.Submit(doc, req, nil)
		if err != nil || write || !reflect.DeepEqual(got, receipt) || stateDigest(retired.Deliveries) != evidence || !retired.Threads[0].Hidden() {
			t.Fatalf("replay after retirement: %+v write=%t err=%v", got, write, err)
		}
		retired.Version = 4
		if retired.Validate() == nil {
			t.Fatal("v4 accepted a retired typed delivery")
		}
		retired.Version = 5
		for _, replacement := range []string{"", digest([]byte("other region"))} {
			retired.Deliveries[0].Items[0].TargetDigest = replacement
			if retired.Validate() == nil {
				t.Fatal("retirement allowed removal or substitution of target evidence")
			}
		}
	}
}

func TestPresentationStorageRedaction(t *testing.T) {
	f := storedBatch(t)
	evidence := f.Deliveries
	data, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, data, "private passage", "private opener", "private reply", "café", "second opener")
	control := func(i int) Control { return f.Controls(&f.Threads[0], Access{})[i] }
	localChange(t, &f, "edit", control(1), "private correction")
	copy := reloadDiscussion(t, f.SharingCopy())
	requireAbsent(t, storedDiscussion(t, copy), "private opener")
	if copy.Threads[0].Messages[0].Body != "private correction" {
		t.Fatal("sharing lost current correction")
	}
	localChange(t, &f, "delete", control(1), "")
	copy = reloadDiscussion(t, f.SharingCopy())
	requireAbsent(t, storedDiscussion(t, copy), "private opener", "private correction")
	if !copy.Threads[0].Messages[0].Deleted || !reflect.DeepEqual(copy.Deliveries, evidence) {
		t.Fatal("sharing lost withdrawal or delivery")
	}
	localChange(t, &f, "undo", control(1), "")
	if f.Threads[0].Messages[0].Body != "private correction" {
		t.Fatal("sharing discarded sender's undo")
	}
	localChange(t, &f, "delete", control(1), "")
	localChange(t, &f, "purge", control(1), "")
	if err := f.Reattach(&f.Threads[0], modelSelection(t, "new selection")); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "delete-thread", control(0), "")
	f = reloadDiscussion(t, f)
	bad := reloadDiscussion(t, f)
	bad.Deliveries[0].Items[0].MessageID = bad.history(bad.Threads[0].ID).Saved.Messages[1].ID
	if bad.Validate() == nil {
		t.Fatal("accepted hidden reply instead of opener")
	}
	shared := f.SharingCopy()
	th := localChange(t, &f, "undo", f.Trash(Access{})[0], "")
	if !th.Messages[0].Deleted || th.OriginalQuote != "private passage" || th.Anchor.Quote != "new selection" {
		t.Fatal("restore lost original evidence or revived a withdrawn opener")
	}
	requireAbsent(t, storedDiscussion(t, f), "private opener", "private correction")
	localChange(t, &f, "delete-thread", control(0), "")
	localChange(t, &f, "purge", f.Trash(Access{})[0], "")
	for _, retired := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, retired), "private passage", "private opener", "private correction", "private reply", "new selection")
		retired = reloadDiscussion(t, retired)
		if len(retired.Trash(Access{})) != 0 || !retired.Threads[0].Hidden() || !reflect.DeepEqual(retired.Deliveries, evidence) {
			t.Fatal("retirement lost submission evidence or kept recovery")
		}
		d := &retired.Deliveries[0]
		d.Items = d.Items[:1]
		d.Author = "forged"
		if retired.Validate() == nil {
			t.Fatal("accepted a different author after retirement")
		}
		d.Author = "Ada"
		d.Items[0].MessageID = retired.history(retired.Threads[0].ID).Retired[1].ID
		if retired.Validate() == nil {
			t.Fatal("accepted retired reply instead of opener")
		}
	}
}
