package review

import (
	"bytes"
	"testing"
)

func mergeSnapshot(t *testing.T, f File) File {
	t.Helper()
	data, err := encodeReview(&f)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := DecodeShared(data)
	if err != nil {
		t.Fatal(err)
	}
	return copy
}

func mergeAction(t *testing.T, f *File, op, id, body string) {
	t.Helper()
	controls := f.Trash(Access{})
	for i := range f.Threads {
		controls = append(controls, f.Controls(&f.Threads[i], Access{})...)
	}
	for _, c := range controls {
		if c.ID == id {
			var undo string
			if op == "undo" {
				undo = c.Undo
			}
			if _, err := f.Manage(op, id, c.Guard, undo, body, Access{}); err != nil {
				t.Fatalf("%s %s: %v", op, id, err)
			}
			return
		}
	}
	t.Fatalf("missing control for %s", id)
}

func mergeBothWays(t *testing.T, base, left, right File, conflict bool) (File, []byte) {
	t.Helper()
	var data []byte
	for range 2 {
		// The merger owns its inputs. Round-trip each independently, including
		// forged inputs which must be locally valid but not valid descendants.
		got, err := mergeReviews(mergeSnapshot(t, base), mergeSnapshot(t, left), mergeSnapshot(t, right))
		if (err != nil) != conflict {
			t.Fatalf("want conflict %v, got %v", conflict, err)
		}
		if data != nil && !bytes.Equal(data, got) {
			t.Fatal("branch order changed merged bytes")
		}
		data = got
		left, right = right, left
	}
	if conflict {
		return File{}, nil
	}
	out, err := DecodeShared(data)
	if err != nil {
		t.Fatal(err)
	}
	return out, data
}

func TestMergeIndependentActionsAndOwnership(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Messages = append(base.Threads[0].Messages, mergeReply("second", 1))
	a, b := mergeSnapshot(t, base), mergeSnapshot(t, base)
	mergeAction(t, &a, "unhighlight", "topic", "")
	mergeAction(t, &a, "edit", "first", "correction")
	mergeAction(t, &b, "delete", "second", "")
	b.Threads[0].Messages = append(b.Threads[0].Messages, mergeReply("third", 2))
	owner := Access{Role: "commenter", Name: "Ada", Key: []byte("third-message-author")}
	b.Stamp(&b.Threads[0], owner)
	b.Threads[0].Suggestions[0].Status = "rejected"
	result, _ := mergeBothWays(t, base, a, b, false)
	th := &result.Threads[0]
	if !th.Unhighlighted || th.Suggestions[0].Status != "rejected" || len(th.Messages) != 3 ||
		!sameMessage(th.Messages[0], a.Threads[0].Messages[0]) || !th.Messages[1].Deleted || !sameMessage(th.Messages[2], b.Threads[0].Messages[2]) {
		t.Fatal("independent actions or a reply were lost")
	}
	if !result.Controls(th, owner)[3].Manage {
		t.Fatal("the new reply lost its authenticated owner's proof")
	}
	mergeAction(t, &result, "undo", "second", "")
	if !sameMessage(th.Messages[1], base.Threads[0].Messages[1]) || th.Messages[0].Body != "correction" || len(th.Messages) != 3 {
		t.Fatal("undo lost its private payload or changed other messages")
	}
}

func TestMergeRedactedMessageDescendants(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Messages[0].Body = "private-original"
	prior := mergeSnapshot(t, base)
	mergeAction(t, &prior, "edit", "first", "private-second")
	mergeAction(t, &prior, "edit", "first", "current")
	purged := mergeSnapshot(t, prior)
	mergeAction(t, &purged, "purge", "first", "")
	restore := mergeSnapshot(t, prior)
	mergeAction(t, &restore, "undo", "first", "")
	peer := mergeSnapshot(t, prior)
	peer.Threads[0].Messages = append(peer.Threads[0].Messages, mergeReply("later", 4))
	mergeAction(t, &peer, "edit", "later", "another correction")
	for _, redacted := range []File{purged, prior.SharingCopy()} {
		mergeBothWays(t, prior, redacted, restore, true)
		for _, root := range []File{base, prior} {
			merged, data := mergeBothWays(t, root, redacted, peer, false)
			if bytes.Contains(data, []byte("private-")) || merged.Threads[0].Messages[0].Body != "current" || len(merged.Threads[0].Messages) != 2 {
				t.Fatal("redaction lost a reply, changed the current body or recovered an earlier edit")
			}
			mergeAction(t, &merged, "undo", "later", "")
			if merged.Threads[0].Messages[1].Body != "reply later" {
				t.Fatal("unrelated recovery was lost")
			}
		}
	}
	// A correction after purge can still be undone, but only to the live body.
	next := mergeSnapshot(t, purged)
	mergeAction(t, &next, "edit", "first", "new correction")
	merged, data := mergeBothWays(t, purged, next, purged, false)
	mergeAction(t, &merged, "undo", "first", "")
	if merged.Threads[0].Messages[0].Body != "current" || bytes.Contains(data, []byte("private-")) {
		t.Fatal("post-purge edit crossed the redaction boundary")
	}
}

func TestMergeRetiredDiscussion(t *testing.T) {
	base := mergeExample(t)
	th := &base.Threads[0]
	owner := Access{Role: "commenter", Name: "Ada", Key: []byte("comment-author")}
	base.Stamp(th, owner)
	th.Messages = append(th.Messages, mergeReply("other", 3))
	base.Stamp(th, owner)
	th.Suggestions[0].Status = "accepted"
	th.Suggestions[1].Status = "rejected"
	deleted := mergeSnapshot(t, base)
	mergeAction(t, &deleted, "edit", "first", "private-edited")
	mergeAction(t, &deleted, "delete-thread", "topic", "")
	purged := mergeSnapshot(t, deleted)
	mergeAction(t, &purged, "purge", "topic", "")
	undo := mergeSnapshot(t, deleted)
	mergeAction(t, &undo, "undo", "topic", "")
	for _, retired := range []File{purged, deleted.SharingCopy()} {
		mergeBothWays(t, deleted, retired, undo, true)
		for _, peer := range []File{base, deleted} {
			got, data := mergeBothWays(t, base, retired, peer, false)
			h := got.history("topic")
			if !got.Threads[0].Hidden() || h.Saved != nil || len(h.Retired) != 4 || h.Retired[2].Decision != "accepted" || h.Retired[3].Decision != "rejected" ||
				got.history("first").Owner != "" || got.history("other").Target != "" || len(got.history("first").Steps) == 0 {
				t.Fatal("retired evidence or ownership redaction lost")
			}
			for _, private := range []string{"private-edited", "reply first", "reply other", "café", base.history("other").Owner} {
				if bytes.Contains(data, []byte(private)) {
					t.Fatal("merge reimported a retired payload or proof")
				}
			}
		}
		mergeBothWays(t, retired, retired, deleted, true)
	}
}

func TestMergeRequiresRestorationBeforeChangingChildren(t *testing.T) {
	base := mergeExample(t)
	base.Threads[0].Suggestions = nil
	deleted := mergeSnapshot(t, base)
	mergeAction(t, &deleted, "delete-thread", "topic", "")
	hidden, _ := mergeBothWays(t, base, deleted, base, false)
	if !hidden.Threads[0].Hidden() || len(hidden.Trash(Access{})) != 1 {
		t.Fatal("merging an unchanged old copy lost the recoverable deletion")
	}

	// A child edit and its undo have no visible effect on the saved snapshot.
	// The action chain still cannot grow while its parent remains deleted.
	changed := mergeSnapshot(t, base)
	mergeAction(t, &changed, "edit", "first", "hidden change")
	mergeAction(t, &changed, "undo", "first", "")
	invalid := mergeSnapshot(t, hidden)
	*invalid.ensureHistory("first") = changed.history("first")
	mergeBothWays(t, hidden, invalid, hidden, true)

	// Once both sides contain the same explicit restore, independent work
	// after that restore can merge using the saved record as the base.
	restored := mergeSnapshot(t, hidden)
	mergeAction(t, &restored, "undo", "topic", "")
	peer := mergeSnapshot(t, restored)
	peer.Threads[0].Messages = append(peer.Threads[0].Messages, mergeReply("after", 2))
	mergeAction(t, &restored, "delete", "first", "")
	merged, _ := mergeBothWays(t, hidden, restored, peer, false)
	msgs := merged.Threads[0].Messages
	if len(msgs) != 2 || !msgs[0].Deleted || msgs[1].ID != "after" {
		t.Fatal("restore lost post-restore changes")
	}
}

func TestMergeRefusesRewritesEvenWhenBothSidesAgree(t *testing.T) {
	base := mergeExample(t)
	forged := mergeSnapshot(t, base)
	forged.Threads[0].Messages[0].Body = "fabricated parent"
	mergeAction(t, &forged, "edit", "first", "apparently legitimate edit")
	mergeBothWays(t, base, forged, forged, true)
	mergeAction(t, &forged, "purge", "first", "")
	mergeBothWays(t, base, forged, forged, true)

	stamped := mergeSnapshot(t, base)
	stamped.Stamp(&stamped.Threads[0], Access{Role: "commenter", Name: "Ada", Key: []byte("authority")})
	mergeBothWays(t, base, stamped, stamped, true)
	mergeBothWays(t, stamped, base, base, true)
	undone := mergeSnapshot(t, base)
	mergeAction(t, &undone, "delete", "first", "")
	mergeAction(t, &undone, "undo", "first", "")
	mergeBothWays(t, undone, base, base, true)

	base.Threads[0].Suggestions[0].Status = "rejected"
	base.Threads[0].Suggestions[1].Status = "accepted"
	for name, change := range map[string]func(*Thread){
		"body":            func(th *Thread) { th.Messages[0].Body = "rewritten" },
		"missing message": func(th *Thread) { th.Messages = []Message{} },
		"decision":        func(th *Thread) { th.Suggestions[0].Status = "accepted" },
		"proposal":        func(th *Thread) { th.Suggestions[0].Replacement = "rewritten" },
		"order":           func(th *Thread) { th.Suggestions[0], th.Suggestions[1] = th.Suggestions[1], th.Suggestions[0] },
	} {
		t.Run(name, func(t *testing.T) {
			bad := mergeSnapshot(t, base)
			change(&bad.Threads[0])
			mergeAction(t, &bad, "delete-thread", "topic", "")
			mergeBothWays(t, base, bad, bad, true)
			mergeAction(t, &bad, "purge", "topic", "")
			mergeBothWays(t, base, bad, bad, true)
		})
	}
}
