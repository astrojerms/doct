package review

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSyncHubEvidenceAndUnsupportedWork(t *testing.T) {
	base := mergeExample(t)
	mergeQuestion(&base, "question", 3)
	work := base.SharingCopy()
	work.Threads[0].Messages = append(work.Threads[0].Messages, mergeReply("offline", 4))
	hub := mergeSnapshot(t, base)
	mergeAnswer(&hub, "answer", "question", "approve")
	hub.Threads[0].Suggestions[0].Status = "rejected"
	mergeSubmit(t, &hub, mergePresentationA, "operation-number-1", "shared delivery")
	if err := hub.Reattach(&hub.Threads[0], modelSelection(t, "new target")); err != nil {
		t.Fatal(err)
	}
	got := syncOK(t, base, work, hub, false)
	thread := got.Shared.Threads[0]
	if thread.Anchor != hub.Threads[0].Anchor || thread.OriginalQuote != base.Threads[0].OriginalQuote || thread.Suggestions[0].Status != "rejected" || len(got.Shared.Deliveries) != 1 || len(thread.Messages) != 4 || thread.Messages[2].ID != "offline" || !thread.Messages[3].Agent || thread.Messages[3].Response.Outcome != "approve" {
		t.Fatal("offline reply displaced hub request, decision, reattachment or attribution")
	}
	for name, change := range map[string]func(*File){
		"answer":   func(f *File) { mergeAnswer(f, "answer", "question", "approve") },
		"request":  func(f *File) { mergeQuestion(f, "new-question", 5) },
		"decision": func(f *File) { f.Threads[0].Suggestions[0].Status = "rejected" },
		"proposal": func(f *File) { f.Threads[0].Suggestions[1].Replacement = "new" },
		"edit":     func(f *File) { mergeAction(t, f, "edit", "first", "private edit") },
		"undo": func(f *File) {
			mergeAction(t, f, "delete", "first", "")
			mergeAction(t, f, "undo", "first", "")
		},
		"purge": func(f *File) {
			mergeAction(t, f, "delete", "first", "")
			mergeAction(t, f, "purge", "first", "")
		},
		"unhighlight": func(f *File) { mergeAction(t, f, "unhighlight", "topic", "") },
		"reattach": func(f *File) {
			if err := f.Reattach(&f.Threads[0], modelSelection(t, "new target")); err != nil {
				t.Fatal(err)
			}
		},
		"delivery": func(f *File) { mergeSubmit(t, f, mergePresentationB, "operation-number-2", "private note") },
		"agent":    func(f *File) { f.Stamp(&f.Threads[0], Access{Agent: true}) },
		"owner":    func(f *File) { f.Stamp(&f.Threads[0], Access{Role: "commenter", Name: "Ada", Key: []byte("new")}) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mergeSnapshot(t, work)
			change(&bad)
			syncBlocked(t, base, bad, hub)
		})
	}
	for name, change := range map[string]func(*File){
		"missing delivery": func(f *File) { f.Deliveries = nil; f.Version = 3 },
		"decision":         func(f *File) { f.Threads[0].Suggestions[0].Status = "accepted" },
		"response":         func(f *File) { f.Threads[0].Messages[3].Response.Outcome = "complete" },
		"agent":            func(f *File) { f.Threads[0].Messages[3].Agent = false },
		"rewritten body":   func(f *File) { f.Threads[0].Messages[0].Body = "private rewrite" },
		"history loss":     func(f *File) { f.History = nil },
	} {
		t.Run("hub "+name, func(t *testing.T) {
			bad := mergeSnapshot(t, got.Shared)
			change(&bad)
			syncBlocked(t, got.Shared, got.Shared, bad)
		})
	}
}

func TestSyncArtifactAndParentIdentity(t *testing.T) {
	base := mergeExample(t)
	work := base.SharingCopy()
	a, target := regionEvidence()
	th, err := work.AddTarget(a, target, "Ada", "private comment")
	if err != nil {
		t.Fatal(err)
	}
	got := syncOK(t, base, work, base, false)
	if got.Shared.Version != 5 || got.Shared.Threads[1].Target != target || got.Shared.Threads[1].Anchor != a || got.Shared.Threads[1].ID != th.ID {
		t.Fatal("lost typed region identity or original evidence")
	}
	next := mergeSnapshot(t, got.Shared)
	next.Threads[1].Messages = append(next.Threads[1].Messages, mergeReply("reply", 8))
	bad := mergeSnapshot(t, got.Shared)
	bad.Threads[1].Target.Rect.X = 5000
	syncBlocked(t, got.Shared, next, bad)
	syncBlocked(t, got.Shared, bad, got.Shared)
	bad = mergeSnapshot(t, got.Shared)
	bad.Threads[0].Messages = append(bad.Threads[0].Messages, mergeReply("reply", 8))
	syncBlocked(t, got.Shared, next, bad)
	bad = mergeSnapshot(t, next)
	bad.Threads[1].Messages[1].Author = "Other"
	syncBlocked(t, got.Shared, next, bad)
	bad = mergeSnapshot(t, got.Shared)
	bad.Threads[1].Messages = append(bad.Threads[1].Messages, bad.Threads[0].Messages[0])
	bad.Threads[0].Messages = []Message{}
	syncBlocked(t, got.Shared, next, bad)
}

func TestSyncHubSubmittedReplies(t *testing.T) {
	base := mergeExample(t)
	hub, work := mergeSnapshot(t, base), base.SharingCopy()
	_, sent := submitFollowups(t, &hub, storageReview)
	mergeAction(t, &hub, "delete", sent.ReplyIDs[0], "")
	offline := mergeReply("offline", 4)
	offline.CreatedAt = hub.Threads[0].Messages[1].CreatedAt.Add(-1)
	work.Threads[0].Messages = append(work.Threads[0].Messages, offline)
	got := syncOK(t, base, work, hub, false)
	requireAbsent(t, got.Work, "first private question")
	m := got.Shared.Threads[0].Messages
	if len(m) != 4 || m[1].ID != "offline" || m[2].ID != sent.ReplyIDs[0] || !m[2].Deleted ||
		m[3].ID != sent.ReplyIDs[1] || m[3].Body != "second private question" ||
		!sameDelivery(&got.Shared.Deliveries[0], &hub.Deliveries[0]) {
		t.Fatal("offline reply changed or displaced a submitted reply")
	}
	syncBlocked(t, base, hub.SharingCopy(), base)
	published, err := DecodeShared(got.Hub)
	if err != nil {
		t.Fatal(err)
	}
	if !syncOK(t, published, got.Shared, published, false).Unchanged {
		t.Fatal("unchanged exchange did not converge")
	}
	// A new offline artifact cannot downgrade an existing v6 review.
	next := mergeSnapshot(t, got.Shared)
	a, target := regionEvidence()
	if _, err := next.AddTarget(a, target, "Jo", "Which panel?"); err != nil {
		t.Fatal(err)
	}
	back := syncOK(t, published, next, published, false)
	if back.Shared.Version != 6 || back.Shared.Threads[2].Target != target ||
		!sameDelivery(&back.Shared.Deliveries[0], &hub.Deliveries[0]) {
		t.Fatal("lost the new artifact or existing reply history")
	}
}

func TestSyncOptionalArrays(t *testing.T) {
	f := mergeExample(t)
	f.Threads[0].Suggestions = nil
	mergeQuestion(&f, "question", 3)
	base := syncBytes(t, f)
	for name, variant := range map[string][]byte{
		"suggestions": bytes.Replace(base, []byte(`"messages":`), []byte(`"suggestions": [], "messages":`), 1),
		"history":     bytes.Replace(base, []byte(`"threads":`), []byte(`"history": [], "threads":`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			for _, pair := range [][2][]byte{{variant, base}, {base, variant}, {variant, variant}} {
				work, hub := pair[0], pair[1]
				got, err := SyncDiscussion(base, work, hub, "", nil)
				if err != nil || !got.Unchanged || !bytes.Equal(got.Hub, hub) || !bytes.Equal(got.Work, work) {
					t.Errorf("work variant %t, hub variant %t: unchanged=%t, err=%v", bytes.Equal(work, variant), bytes.Equal(hub, variant), got.Unchanged, err)
				}
			}
		})
	}
}

func TestSyncCanonicalUTC(t *testing.T) {
	f := mergeExample(t)
	for i := range f.Threads[0].Suggestions {
		f.Threads[0].Suggestions[i].Status = "rejected"
	}
	for _, hidden := range []bool{false, true} {
		if hidden {
			mergeAction(t, &f, "delete-thread", "topic", "")
		}
		hub := syncBytes(t, f)
		base, lineage, err := ProjectForSync(hub)
		if err != nil {
			t.Fatal(err)
		}
		work := bytes.ReplaceAll(base, []byte(`:00Z"`), []byte(`:00+00:00"`))
		hub = bytes.ReplaceAll(hub, []byte(`:01Z"`), []byte(`:01+00:00"`))
		got, err := SyncDiscussion(base, work, hub, lineage, nil)
		if err != nil || !got.Unchanged || !bytes.Equal(got.Hub, hub) || !bytes.Equal(got.Work, work) {
			t.Errorf("hidden=%t: matching UTC timestamps did not converge: unchanged=%t, err=%v", hidden, got.Unchanged, err)
		}
	}
}

func TestSyncCanonicalEvidenceDoesNotRewriteMatchingFiles(t *testing.T) {
	f := mergeExample(t)
	mergeAction(t, &f, "edit", "first", "current")
	hub, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	base, lineage, err := ProjectForSync(hub)
	if err != nil {
		t.Fatal(err)
	}
	work, err := json.Marshal(f.SharingCopy())
	if err != nil {
		t.Fatal(err)
	}
	got, err := SyncDiscussion(base, work, hub, lineage, nil)
	if err != nil || !got.Unchanged || !bytes.Equal(got.Hub, hub) || !bytes.Equal(got.Work, work) {
		t.Fatalf("rewrote semantically matching files: %v", err)
	}
	if _, err := ValidateSyncBase(base, ""); err == nil {
		t.Fatal("accepted missing lineage")
	}
	if _, err := ValidateSyncBase(syncBytes(t, f), lineage); err == nil {
		t.Fatal("accepted a base containing local recovery payloads")
	}
}
