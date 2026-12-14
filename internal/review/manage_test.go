package review

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func managementFixture(t *testing.T) File {
	t.Helper()
	f := NewFile()
	th, err := f.Add(modelSelection(t, "private passage"), "Ada", "@first private opener")
	if err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("Ben", "private reply"); err != nil {
		t.Fatal(err)
	}
	return f
}

func storedDiscussion(t *testing.T, f File) []byte {
	t.Helper()
	data, err := encodeReview(&f)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func reloadDiscussion(t *testing.T, f File) File {
	t.Helper()
	loaded, err := DecodeShared(storedDiscussion(t, f))
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func localChange(t *testing.T, f *File, op string, c Control, body string) *Thread {
	t.Helper()
	undo := ""
	if op == "undo" {
		undo = c.Undo
	}
	got, err := f.Manage(op, c.ID, c.Guard, undo, body, Access{})
	if err != nil {
		t.Fatalf("%s: %v", op, err)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("after %s: %v", op, err)
	}
	return got
}

func TestMessageActionScopeAndGuard(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	if err := th.Assign("team"); err != nil {
		t.Fatal(err)
	}
	s, err := th.Suggest(th.Anchor, "Carol", "replacement")
	if err != nil {
		t.Fatal(err)
	}
	proposal := *s
	original := th.Messages[0]
	controls := func() []Control { return f.Controls(&f.Threads[0], Access{}) }
	start := controls()
	if _, err := f.Manage("edit", original.ID, start[1].Guard, "", "\n ", Access{}); err == nil || f.Version != 1 {
		t.Fatal("blank edit upgraded review")
	}
	localChange(t, &f, "edit", start[1], "@second new opener")
	firstEdit := th.Messages[0]
	if f.Version != 2 || firstEdit.Author != original.Author || !firstEdit.CreatedAt.Equal(original.CreatedAt) || firstEdit.EditedAt == nil || firstEdit.EditedBy != "local" || len(Inbox(f.Threads, "first")) != 0 || len(Inbox(f.Threads, "second")) != 1 {
		t.Fatal("correction lost origin, attribution or mentions")
	}
	if _, err := f.Manage("delete", original.ID, start[1].Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("stale edit/delete: %v", err)
	}
	edit := controls()[1]
	localChange(t, &f, "delete", edit, "")
	withdrawn := controls()[1]
	if _, err := f.Manage("undo", original.ID, withdrawn.Guard, edit.Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("superseded undo: %v", err)
	}
	if _, err := f.Manage("edit", original.ID, withdrawn.Guard, "", "again", Access{}); err == nil {
		t.Fatal("edited withdrawn message")
	}
	if err := th.Reply("Carol", "later"); err != nil {
		t.Fatal(err)
	}
	localChange(t, &f, "delete", start[2], "")
	if len(Inbox(f.Threads, "team")) != 1 || len(Inbox(f.Threads, "second")) != 0 || !th.Messages[0].Deleted || th.Messages[0].Body != "" {
		t.Fatal("withdrawal broke slot or routing")
	}
	f = reloadDiscussion(t, f)
	th = localChange(t, &f, "undo", withdrawn, "")
	if !reflect.DeepEqual(th.Messages[0], firstEdit) || !th.Messages[1].Deleted || th.Messages[2].Body != "later" || th.Assignee != "team" || th.Suggestions[0] != proposal {
		t.Fatal("targeted undo changed another contribution")
	}
	if c := controls()[1]; c.Undo != "" || c.Guard == edit.Guard || !c.Purge {
		t.Fatal("undo restored a stale capability or dropped older recovery")
	}
	if _, err := f.Manage("undo", original.ID, withdrawn.Guard, withdrawn.Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("repeated withdrawal undo succeeded")
	}
}

func TestVerifiedMessagePermissions(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	owner := Access{Role: "commenter", Name: "Ben", Key: []byte("unique server account credential")}
	if f.Controls(th, owner)[2].Manage {
		t.Fatal("legacy name granted ownership")
	}
	if err := th.Reply("Ben", "verified contribution"); err != nil {
		t.Fatal(err)
	}
	f.Stamp(th, owner)
	f = reloadDiscussion(t, f)
	th = &f.Threads[0]
	c := f.Controls(th, owner)[3]
	if !c.Manage || f.Controls(th, owner)[2].Manage {
		t.Fatal("proof not bound to one message")
	}
	for _, a := range []Access{{Role: "reader", Name: owner.Name, Key: owner.Key}, {Role: "commenter", Name: owner.Name}, {Role: "commenter", Name: owner.Name, Key: []byte("different authority")}, {Role: "commenter", Name: "someone", Key: owner.Key}} {
		if f.Controls(th, a)[3].Manage {
			t.Fatal("unverified actor granted management")
		}
		if _, err := f.Manage("delete", c.ID, c.Guard, "", "", a); !errors.Is(err, ErrDenied) {
			t.Fatalf("direct impersonation: %v", err)
		}
	}
	if _, err := f.Manage("edit", c.ID, c.Guard, "", "mine", owner); err != nil {
		t.Fatal(err)
	}
	c = f.Controls(th, owner)[3]
	if c.Undo == "" || c.Purge {
		t.Fatal("incorrect own-action permissions")
	}
	if _, err := f.Manage("undo", c.ID, c.Guard, c.Undo, "", owner); err != nil {
		t.Fatal(err)
	}
	editor := Access{Role: "editor", Name: "Moderator"}
	for _, op := range []string{"edit", "delete"} {
		body := ""
		if op == "edit" {
			body = "moderated"
		}
		c = f.Controls(th, editor)[3]
		if _, err := f.Manage(op, c.ID, c.Guard, "", body, editor); err != nil {
			t.Fatal(err)
		}
		if op == "edit" && (th.Messages[2].Author != "Ben" || th.Messages[2].EditedBy != "Moderator") {
			t.Fatal("moderator replaced original authorship")
		}
		c = f.Controls(th, editor)[3]
		if c.Undo == "" || f.Controls(th, owner)[3].Undo != "" {
			t.Fatal("wrong moderation undo permissions")
		}
		if _, err := f.Manage("undo", c.ID, c.Guard, c.Undo, "", owner); !errors.Is(err, ErrDenied) {
			t.Fatalf("moderation bypass: %v", err)
		}
		for _, a := range []Access{owner, editor, {Role: "open"}} {
			if _, err := f.Manage("purge", c.ID, c.Guard, "", "", a); !errors.Is(err, ErrDenied) {
				t.Fatalf("non-local purge: %v", err)
			}
		}
	}
	public, err := json.Marshal([]any{owner, th, f.Controls(th, editor), f.Trash(editor)})
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"verified contribution", "moderated", f.history(c.ID).Owner, string(owner.Key)} {
		if bytes.Contains(public, []byte(private)) {
			t.Fatal("private material in projection")
		}
	}
}

func TestThreadVisibilityAndGuard(t *testing.T) {
	f := managementFixture(t)
	th := &f.Threads[0]
	control := func() Control { return f.Controls(th, Access{})[0] }
	old := control()
	s, err := th.Suggest(th.Anchor, "Carol", "private suggestion")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Manage("delete-thread", th.ID, old.Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatalf("stale thread deletion: %v", err)
	}
	if _, err := f.Manage("delete-thread", th.ID, control().Guard, "", "", Access{}); err == nil || !strings.Contains(err.Error(), "pending") {
		t.Fatalf("pending proposal: %v", err)
	}
	localChange(t, &f, "unhighlight", control(), "")
	removed := control()
	if err := f.Reattach(th, modelSelection(t, "new location")); err != nil {
		t.Fatal(err)
	}
	if th.Unhighlighted || control().Undo != "" || s.Anchor == th.Anchor || s.Status != "pending" {
		t.Fatal("reattach left removal active or moved suggestion")
	}
	if _, err := f.Manage("undo", th.ID, control().Guard, removed.Undo, "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("old removal overwrote reattachment")
	}
	if err := s.Reject(); err != nil {
		t.Fatal(err)
	}
	if err := th.Assign("team"); err != nil {
		t.Fatal(err)
	}
	th.SetResolved(true)
	localChange(t, &f, "unhighlight", control(), "")
	c := control()
	localChange(t, &f, "delete", f.Controls(th, Access{})[2], "")
	localChange(t, &f, "purge", f.Controls(th, Access{})[2], "")
	if _, err := f.Manage("delete-thread", th.ID, c.Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("missed message change")
	}
	before := reloadDiscussion(t, f)
	message := f.Controls(th, Access{})[1]
	if localChange(t, &f, "delete-thread", control(), "") != nil || !th.Hidden() || len(f.Trash(Access{Role: "commenter"})) != 0 || len(Inbox(f.Threads, "team")) != 0 {
		t.Fatal("inactive thread remained visible")
	}
	if _, err := f.Find(th.ID); err == nil {
		t.Fatal("hidden lookup succeeded")
	}
	if _, _, err := f.Suggestion(s.ID); err == nil {
		t.Fatal("hidden suggestion available")
	}
	if _, err := f.Manage("delete", message.ID, message.Guard, "", "", Access{}); !errors.Is(err, ErrStale) {
		t.Fatal("modified hidden child")
	}
	f = reloadDiscussion(t, f)
	trash := f.Trash(Access{})[0]
	th = localChange(t, &f, "undo", trash, "")
	if !reflect.DeepEqual(*th, before.Threads[0]) || control().Undo != "" || f.Controls(th, Access{})[2].Undo != "" || message.Guard == f.Controls(th, Access{})[1].Guard {
		t.Fatal("broader undo restored child recovery or rolled back another decision")
	}
}
