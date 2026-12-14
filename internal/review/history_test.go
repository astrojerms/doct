package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func requireAbsent(t *testing.T, data []byte, private ...string) {
	t.Helper()
	for _, s := range private {
		if bytes.Contains(data, []byte(s)) {
			t.Fatalf("retained %q", s)
		}
	}
}

func TestMessageRedactionScope(t *testing.T) {
	f := managementFixture(t)
	control := func(i int) Control { return f.Controls(&f.Threads[0], Access{})[i] }
	localChange(t, &f, "edit", control(1), "private correction")
	localChange(t, &f, "edit", control(1), "current text")
	localChange(t, &f, "edit", control(2), "private reply correction")
	localChange(t, &f, "delete", control(2), "")
	localChange(t, &f, "unhighlight", control(0), "")
	old := storedDiscussion(t, f)
	private := []string{"private opener", "private correction", "private reply", "private reply correction"}
	for _, s := range private {
		if !bytes.Contains(old, []byte(s)) {
			t.Fatalf("ordinary action discarded %q", s)
		}
	}
	copy := f.SharingCopy()
	data := storedDiscussion(t, copy)
	requireAbsent(t, data, private...)
	if !bytes.Equal(old, storedDiscussion(t, f)) || !bytes.Equal(data, storedDiscussion(t, copy.SharingCopy())) {
		t.Fatal("sharing changed sender or changed twice")
	}
	copy = reloadDiscussion(t, copy)
	th := &copy.Threads[0]
	for _, c := range copy.Controls(th, Access{}) {
		if c.Undo != "" || c.Purge {
			t.Fatal("copy retained original undo capability")
		}
	}
	if !th.Unhighlighted || th.Messages[0].Body != "current text" || !th.Messages[1].Deleted {
		t.Fatal("copy changed visible state")
	}
	localChange(t, &copy, "edit", copy.Controls(th, Access{})[1], "recipient edit")
	localChange(t, &copy, "undo", copy.Controls(th, Access{})[1], "")
	requireAbsent(t, storedDiscussion(t, copy), private...)

	first, second := control(1), control(2)
	if _, err := f.Manage("purge", second.ID, first.Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("cross-target confirmation accepted")
	}
	if result := localChange(t, &f, "purge", first, ""); result == nil || result.Messages[0].Body != "current text" || control(2) != second {
		t.Fatal("message purge changed live content or unrelated recovery")
	}
	requireAbsent(t, storedDiscussion(t, f), private[:2]...)
	if _, err := f.Manage("undo", first.ID, first.Guard, first.Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("restored purged correction")
	}
	localChange(t, &f, "undo", second, "")
	if f.Threads[0].Messages[1].Body != "private reply correction" {
		t.Fatal("unrelated undo failed")
	}
	if _, err := f.Manage("purge", second.ID, second.Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("confirmed an already undone withdrawal")
	}
	localChange(t, &f, "delete", control(2), "")
	localChange(t, &f, "purge", control(2), "")
	f = reloadDiscussion(t, f)
	requireAbsent(t, storedDiscussion(t, f), private...)
	if !f.Threads[0].Messages[1].Deleted || control(2).Purge || control(2).Undo != "" {
		t.Fatal("withdrawn message still recoverable")
	}
}

func TestThreadRetirementKeepsOnlyEvidence(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	ben := Access{Role: "commenter", Name: "Ben", Key: []byte("account proof key")}
	f.Stamp(th, ben)
	proof := f.history(th.Messages[1].ID).Owner
	if err := th.Reply("Ben", "private third"); err != nil {
		t.Fatal(err)
	}
	f.Stamp(th, ben)
	localChange(t, &f, "edit", f.Controls(th, Access{})[2], "private edited reply")
	s, err := th.Suggest(th.Anchor, "Ada", "private suggestion")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Reject(); err != nil {
		t.Fatal(err)
	}
	id := th.ID
	if _, err := f.Add(modelSelection(t, "other"), "Carol", "survives"); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "delete-thread", f.Controls(&f.Threads[0], Access{})[0], "")
	f = reloadDiscussion(t, f)
	c := f.Trash(Access{})[0]
	private := []string{"private passage", "private opener", "private reply", "private third", "private suggestion", "private edited reply", proof, "Ada", "Ben"}
	projection, err := json.Marshal([]any{f.Threads, c})
	if err != nil {
		t.Fatal(err)
	}
	requireAbsent(t, projection, private...)
	shared := f.SharingCopy()
	if f.Trash(Access{})[0] != c {
		t.Fatal("packing changed local recovery")
	}
	localChange(t, &f, "purge", c, "")
	for _, review := range []File{shared, f} {
		requireAbsent(t, storedDiscussion(t, review), private...)
		review = reloadDiscussion(t, review)
		if len(review.Trash(Access{})) != 0 || !review.Threads[0].Hidden() || review.Threads[1].Messages[0].Body != "survives" {
			t.Fatal("retired thread visible or damaged another thread")
		}
		r := review.history(id).Retired
		if len(r) != 4 || r[3].ID != s.ID || r[3].Decision != "rejected" {
			t.Fatal("lost ordered child evidence or proposal finality")
		}
		if _, err := review.Manage("undo", id, c.Guard, c.Undo, "", Access{}); !errors.Is(err, ErrStale) {
			t.Fatal("retired discussion restored")
		}
	}
}

func TestStrictHistoryEvidence(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	localChange(t, &f, "edit", f.Controls(th, Access{})[1], "new opener")
	localChange(t, &f, "delete", f.Controls(th, Access{})[1], "")
	for _, change := range []func(*File){
		func(f *File) { f.Version = 1 },
		func(f *File) { f.DocumentID = "other" },
		func(f *File) { f.History = nil },
		func(f *File) { f.History[0].Target = "orphan" },
		func(f *File) { f.History[0].Steps = f.History[0].Steps[1:] },
		func(f *File) { f.History[0].Steps[0].Prior = nil },
		func(f *File) { f.History[0].Steps[0].Prior.Body = "forged" },
		func(f *File) { f.History[0].Steps[1].Own = true },
		func(f *File) { f.Threads[0].Messages[0].Body = "revived" },
	} {
		bad := reloadDiscussion(t, f)
		change(&bad)
		if err := bad.Validate(); err == nil {
			t.Fatal("accepted inconsistent message history")
		}
	}
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, replace := range [][2]string{
		{`"body":"",`, ``},
		{`"deleted":true`, `"deleted":false`},
		{`"deleted":true`, `"Deleted":true`},
		{`"deleted":true`, `"deleted":true,"deleted":true`},
		{`"prior":{`, `"prior":{"sensitive-token":true,`},
		{`"edited_at":"`, `"edited_at":"sensitive-token`},
	} {
		corrupt := bytes.Replace(data, []byte(replace[0]), []byte(replace[1]), 1)
		if bytes.Equal(corrupt, data) {
			t.Fatalf("missing field %q", replace[0])
		}
		if _, err := DecodeShared(corrupt); err == nil || strings.Contains(err.Error(), "sensitive-token") {
			t.Fatalf("invalid review accepted or leaked through error: %v", err)
		}
	}
	prior := f.History[0].Steps[1].Prior
	localChange(t, &f, "purge", f.Controls(th, Access{})[1], "")
	f.History[0].Steps[1].Prior = prior
	if err := f.Validate(); err == nil {
		t.Fatal("accepted prior payload reinserted after purge")
	}
}
