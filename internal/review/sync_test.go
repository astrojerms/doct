package review

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func syncBytes(t *testing.T, f File) []byte {
	t.Helper()
	data, err := encodeReview(&f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func syncAttempt(t *testing.T, original, work, hub File, chooseWork bool) (SyncResult, error) {
	t.Helper()
	data := syncBytes(t, original)
	base, lineage, err := ProjectForSync(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateSyncBase(base, lineage); err != nil {
		t.Fatal(err)
	}
	return SyncDiscussion(base, syncBytes(t, work), syncBytes(t, hub), lineage, map[string]bool{"topic": chooseWork})
}

func syncOK(t *testing.T, original, work, hub File, chooseWork bool) SyncResult {
	t.Helper()
	got, err := syncAttempt(t, original, work, hub, chooseWork)
	if err != nil {
		t.Fatal(err)
	}
	projected, _, err := ProjectForSync(got.Hub)
	if err != nil || !bytes.Equal(projected, got.Work) {
		t.Fatalf("hub and work disagree: %v", err)
	}
	return got
}

func syncBlocked(t *testing.T, original, work, hub File) {
	t.Helper()
	got, err := syncAttempt(t, original, work, hub, false)
	if err == nil || strings.Contains(err.Error(), "private") || !reflect.DeepEqual(got, SyncResult{}) {
		t.Fatalf("unsafe discussion admitted or disclosed: %v", err)
	}
}

func TestSyncDiscussionOrderAndDecisions(t *testing.T) {
	base := mergeExample(t)
	a, b := mergeSnapshot(t, base), mergeSnapshot(t, base)
	for i, side := range []*File{&a, &b} {
		id := []string{"a", "b"}[i]
		reply := mergeReply(id, 6)
		reply.Body = "Agreed"
		th := &side.Threads[0]
		th.Messages = append(th.Messages, reply, mergeReply(id+"-follow", 4))
		th.Assignee = []string{"", "bo"}[i]
		mark := Thread{ID: id + "-mark", Author: id, CreatedAt: mergeTime(8), OriginalQuote: th.OriginalQuote, Anchor: th.Anchor, Status: "open", Messages: []Message{}}
		side.Threads = append(side.Threads, mark)
	}
	b.Threads[0].SetResolved(true)
	for _, chooseWork := range []bool{false, true} {
		got := syncOK(t, base, a, b, chooseWork)
		reverse := syncOK(t, base, b, a, !chooseWork)
		if !bytes.Equal(got.Hub, reverse.Hub) || !slices.Equal(got.Assignments, []string{"topic"}) || got.Unchanged {
			t.Fatal("arrival order changed discussion or hid a conflict")
		}
		threads := got.Shared.Threads
		if len(threads) != 3 || threads[1].ID != "a-mark" || threads[2].ID != "b-mark" || threads[0].Status != "resolved" || (threads[0].Assignee == "") != chooseWork {
			t.Fatal("lost a highlight, status or explicit unassignment")
		}
		var ids []string
		for _, m := range threads[0].Messages {
			ids = append(ids, m.ID)
		}
		if !slices.Equal(ids, []string{"first", "a", "a-follow", "b", "b-follow"}) {
			t.Fatalf("duplicate prose or clock skew lost posting order: %v", ids)
		}
		// The hub write survived, but the checkout still has its old base.
		retry := syncOK(t, base, a, got.Shared, chooseWork)
		if !bytes.Equal(retry.Hub, got.Hub) {
			t.Fatal("repeated delivery duplicated a contribution")
		}
		next := mergeSnapshot(t, got.Shared)
		next.Threads[0].SetResolved(false)
		if syncOK(t, got.Shared, next, got.Shared, false).Shared.Threads[0].Status != "open" {
			t.Fatal("failed to reverse the last agreed status")
		}
	}
}

func TestSyncWithdrawalsAndLocalUndo(t *testing.T) {
	base := mergeExample(t)
	th := &base.Threads[0]
	th.Messages[0].Body = "private original"
	owner := Access{Role: "commenter", Name: "Ada", Key: []byte("proof")}
	base.Stamp(th, owner)
	withdrawn := mergeReply("second", 2)
	withdrawn.Body = "private withdrawn"
	th.Messages = append(th.Messages, withdrawn)
	work, hub := base.SharingCopy(), mergeSnapshot(t, base)
	work.Threads[0].Messages = append(work.Threads[0].Messages, mergeReply("offline", 3))
	mergeAction(t, &hub, "edit", "first", "current")
	mergeAction(t, &hub, "delete", "second", "")
	mergeAction(t, &hub, "unhighlight", "topic", "")
	hub.Threads[0].SetResolved(true)
	got := syncOK(t, base, work, hub, false)
	requireAbsent(t, got.Work, "private original", "private withdrawn")
	current := &got.Shared.Threads[0]
	if !current.Unhighlighted || current.Status != "resolved" || current.Messages[0].Body != "current" || !current.Messages[1].Deleted || current.Messages[2].ID != "offline" {
		t.Fatal("stale moderation or missing reply")
	}
	for _, c := range got.Shared.Controls(current, Access{}) {
		if c.Undo != "" || c.Purge {
			t.Fatal("checkout retained private recovery")
		}
	}
	published, err := DecodeShared(got.Hub)
	if err != nil || !published.Controls(&published.Threads[0], owner)[1].Manage {
		t.Fatalf("lost protected attribution: %v", err)
	}
	if !syncOK(t, published, got.Shared, published, false).Unchanged {
		t.Fatal("archive actions made an unchanged hub appear different")
	}
	changed := mergeSnapshot(t, published)
	mergeAction(t, &changed, "undo", "topic", "")
	mergeAction(t, &changed, "undo", "first", "")
	mergeAction(t, &changed, "purge", "second", "")
	next := syncOK(t, published, got.Shared, changed, false)
	requireAbsent(t, next.Hub, "private withdrawn")
	if next.Shared.Threads[0].Messages[0].Body != "private original" || next.Shared.Threads[0].Unhighlighted {
		t.Fatal("legitimate hub undo lost after reconnect")
	}
	// An actual archive on the original hub, unlike the synthetic one,
	// cannot be discarded to claim the same reversible history.
	syncBlocked(t, got.Shared, got.Shared, changed)
}

func TestSyncHiddenLineageAndRetirement(t *testing.T) {
	base := mergeExample(t)
	th := &base.Threads[0]
	th.Suggestions = nil
	th.Messages[0].Body = "private hidden"
	base.Stamp(th, Access{Role: "commenter", Name: "Ada", Key: []byte("proof")})
	mergeAction(t, &base, "edit", "first", "private corrected")
	work, hub := base.SharingCopy(), mergeSnapshot(t, base)
	mergeAction(t, &hub, "delete-thread", "topic", "")
	stale := mergeSnapshot(t, work)
	stale.Threads[0].Messages = append(stale.Threads[0].Messages, mergeReply("private stale", 3))
	syncBlocked(t, base, stale, hub)
	got := syncOK(t, base, work, hub, false)
	requireAbsent(t, got.Work, "private hidden", "private corrected")
	if len(got.Shared.Trash(Access{})) != 0 || !syncOK(t, hub, got.Shared, hub, false).Unchanged {
		t.Fatal("hidden discussion gained recovery or failed to converge")
	}
	restored := mergeSnapshot(t, hub)
	mergeAction(t, &restored, "undo", "topic", "")
	mergeAction(t, &restored, "undo", "first", "")
	if syncOK(t, hub, got.Shared, restored, false).Shared.Threads[0].Messages[0].Body != "private hidden" {
		t.Fatal("hub could not restore its own discussion")
	}
	forged := mergeSnapshot(t, restored)
	forged.ensureHistory("first").Owner = digest([]byte("changed"))
	syncBlocked(t, hub, got.Shared, forged)
	purged := mergeSnapshot(t, hub)
	mergeAction(t, &purged, "purge", "topic", "")
	syncBlocked(t, base, stale, purged)
	retired := syncOK(t, hub, got.Shared, purged, false)
	requireAbsent(t, retired.Work, "private hidden", "private corrected")
	if retired.Unchanged || bytes.Equal(retired.Work, got.Work) {
		t.Fatal("purge of a hidden discussion must advance its retirement evidence")
	}
	archived := syncOK(t, hub, got.Shared, got.Shared, false)
	if archived.Unchanged || !bytes.Equal(archived.Work, got.Work) {
		t.Fatal("a real archive must advance lineage even when the shared discussion is identical")
	}
	syncBlocked(t, purged, retired.Shared, restored)
	// Unrelated offline work can still return directly after purge.
	work.Threads = append(work.Threads, Thread{ID: "other", Author: "Bo", CreatedAt: mergeTime(5), Status: "open", OriginalQuote: th.OriginalQuote, Anchor: th.Anchor, Messages: []Message{}})
	independent := syncOK(t, base, work, purged, false)
	if len(independent.Shared.Threads) != 2 || !independent.Shared.Threads[0].Hidden() || independent.Shared.Threads[1].ID != "other" {
		t.Fatal("purge lost unrelated work")
	}
	requireAbsent(t, independent.Hub, "private hidden", "private corrected")
}
