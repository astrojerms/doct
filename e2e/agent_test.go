package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Decode the public CLI and MCP results, not the implementation's model.
func decode[T any](t *testing.T, text string) T {
	t.Helper()
	var got T
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", text, err)
	}
	return got
}

type suggestion struct {
	ID, Author, Replacement, Status string
	AppliedRevision                 string `json:"applied_revision"`
	Agent                           bool
	CreatedAt                       time.Time `json:"created_at"`
	Anchor                          struct {
		Quote, Revision string
		Start           int
	}
}

// appliedRevision is the source revision an acceptance records.
func appliedRevision(markdown string) string {
	sum := sha256.Sum256([]byte(markdown))
	return "sha256:" + hex.EncodeToString(sum[:])
}

type proposal struct {
	Suggestion suggestion
	Diff       string
}

type agentThread struct {
	thread
	Assignee    string
	Suggestions []suggestion
}

func (d draft) contents(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(d.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAgentSuggestions(t *testing.T) {
	const prefix = "# Café\r\n\r\nKeep **one** here. Use "
	const quote, suffix = "**one**", " queue.  \r\nEnd"
	d := newDraft(t, prefix+quote+suffix)
	initial := d.json(t, "comment", path, "--quote", quote, "--start", strconv.Itoa(len(prefix)), "--body", "How many?", "--json")
	id := initial.Thread.ID
	d.rejectUpdate(t, "suggest", path, id, "--json") // Missing --with is not a deletion.
	d.rejectUpdate(t, "suggest", path, id, "--with", quote)
	bad := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "none\x1b[2J", "--json")).Suggestion
	if bad.Author != "Alex" || bad.Status != "pending" {
		t.Fatalf("unexpected default author or status: %+v", bad)
	}
	rejected := decode[proposal](t, d.ok(t, "reject", path, bad.ID, "--json"))
	bad.Status = "rejected"
	if rejected.Suggestion != bad {
		t.Fatalf("unexpected rejection: %+v", rejected)
	}
	d.rejectUpdate(t, "accept", path, bad.ID)

	const replacement = "**two**"
	p := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", replacement, "--author", "Sam", "--revision", initial.Revision, "--json"))
	s := p.Suggestion
	if s.ID == "" || s.ID == bad.ID || s.Author != "Sam" || s.Status != "pending" || s.CreatedAt.IsZero() || s.Replacement != replacement ||
		s.Anchor.Quote != quote || s.Anchor.Start != len(prefix) || s.Anchor.Revision != initial.Revision {
		t.Fatalf("unexpected proposal: %+v", p)
	}
	contains(t, p.Diff, "- "+quote, "+ "+replacement)
	d.ok(t, "assign", path, id, "--to", "Jo")
	out := d.ok(t, "thread", path, id)
	contains(t, out, "Jo", bad.ID, "rejected", s.ID, "pending", "Sam", "- "+quote, "+ "+replacement)
	if strings.Contains(out, "\x1b") {
		t.Fatalf("unescaped suggestion in terminal output: %q", out)
	}
	// A later discussion and a new thread target must not redirect the proposal.
	replied := d.json(t, "reply", path, id, "--body", "Agreed.", "--json").Thread
	if decode[struct{ Version int }](t, d.contents(t, path+".doct.json")).Version != 1 {
		t.Fatal("assignment, suggestions and reply upgraded a legacy review")
	}
	d.ok(t, "reattach", path, id, "--quote", "Keep")
	d.rejectUpdate(t, "accept", path, s.ID, "--revision", initial.Revision, "--json")
	back := d.json(t, "reattach", path, id, "--quote", quote, "--start", strconv.Itoa(len(prefix)), "--json").Thread
	d.rejectUpdate(t, "accept", path, s.ID, "--guard", replied.control(t, id).Guard)
	accepted := decode[proposal](t, d.ok(t, "accept", path, s.ID, "--revision", initial.Revision, "--guard", back.control(t, id).Guard, "--json"))
	// Acceptance records the revision its replacement produced.
	s.Status, s.AppliedRevision = "accepted", appliedRevision(prefix+replacement+suffix)
	if accepted.Suggestion != s || accepted.Diff != p.Diff {
		t.Fatalf("unexpected acceptance: %+v", accepted)
	}
	if got := d.contents(t, path); got != prefix+replacement+suffix {
		t.Fatalf("accepted the wrong range: %q", got)
	}
	stored := decode[struct {
		Version    int
		DocumentID string `json:"document_id"`
		Threads    []agentThread
	}](t, d.contents(t, path+".doct.json"))
	// Only the first recorded applied revision upgrades the review, to v7.
	if stored.Version != 7 || stored.DocumentID != initial.DocumentID || len(stored.Threads) != 1 {
		t.Fatalf("changed review identity: %+v", stored)
	}
	detail := decode[struct {
		Thread agentThread
		Diffs  map[string]string
	}](t, d.ok(t, "thread", path, id, "--json"))
	if detail.Diffs[s.ID] != p.Diff || detail.Diffs[bad.ID] != rejected.Diff {
		t.Fatalf("missing proposal diffs in thread JSON: %+v", detail.Diffs)
	}
	for _, got := range []agentThread{stored.Threads[0], detail.Thread} {
		if got.ID != id || got.Assignee != "Jo" || got.OriginalQuote != quote || got.Anchor.Quote != quote ||
			!slices.Equal(got.Messages, replied.Messages) || !slices.Equal(got.Suggestions, []suggestion{bad, s}) {
			t.Fatalf("lost discussion or proposal history: %+v", got)
		}
	}
}

func TestAgentSavedSuggestionTarget(t *testing.T) {
	d := newDraft(t, "café café")
	initial := d.json(t, "highlight", path, "--quote", "café", "--start", "6", "--json")
	id := initial.Thread.ID
	s := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "tea", "--json")).Suggestion
	d.ok(t, "reattach", path, id, "--quote", "café", "--start", "0")
	for _, out := range []string{d.ok(t, "thread", path, id), d.ok(t, "changes", path)} {
		contains(t, out, "attached bytes [0, 5)", s.ID, "Saved target: bytes [6, 11) at revision "+initial.Revision, "- café", "+ tea")
	}
	d.rejectUpdate(t, "accept", path, s.ID)
	d.rejectUpdate(t, "accept", path, s.ID, "--revision", initial.Revision)
	if got := d.detail(t, path, id).Suggestions; !slices.Equal(got, []suggestion{s}) {
		t.Fatalf("a move changed the pending proposal: %+v", got)
	}
	d.ok(t, "reject", path, s.ID)
	fresh := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "tea", "--json")).Suggestion
	d.ok(t, "accept", path, fresh.ID)
	if got := d.contents(t, path); got != "tea café" {
		t.Fatalf("accepted outside the new range: %q", got)
	}
	// The review now has a new revision; neither historical target may follow it.
	contains(t, d.ok(t, "thread", path, id), "rejected", "Saved target: bytes [6, 11) at revision "+initial.Revision,
		"accepted", "Saved target: bytes [0, 5) at revision "+initial.Revision)
}

func TestAgentStaleEditAndDeletion(t *testing.T) {
	d := newDraft(t, "Use a temporary queue.\n")
	first := d.json(t, "highlight", path, "--quote", "temporary ", "--json")
	id := first.Thread.ID
	old := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "durable ", "--json")).Suggestion
	// The quote is still attached at exactly the same byte offset.
	d.edit(t, d.source+"Unrelated edit.\n")
	current := d.json(t, "thread", path, id, "--json")
	current.Thread.attached(t, len("Use a "), "temporary ")
	d.rejectUpdate(t, "accept", path, old.ID, "--json")
	d.rejectUpdate(t, "accept", path, old.ID, "--revision", current.Revision)
	d.rejectUpdate(t, "suggest", path, id, "--with", "", "--revision", first.Revision)
	deletion := decode[proposal](t, d.ok(t, "suggest", path, id, "--with", "", "--json"))
	if deletion.Suggestion.Anchor.Revision != current.Revision || deletion.Suggestion.Replacement != "" {
		t.Fatalf("deletion not bound to current text: %+v", deletion)
	}
	contains(t, deletion.Diff, "- temporary ")
	url := d.serve(t)
	d.rejectUpdate(t, "reject", url, old.ID, "--guard", current.Thread.control(t, id).Guard)
	rejected := decode[proposal](t, d.ok(t, "reject", url, old.ID, "--json"))
	old.Status = "rejected"
	if rejected.Suggestion != old {
		t.Fatalf("rejecting a stale proposal changed its target: %+v", rejected)
	}
	d.rejectUpdate(t, "accept", path, old.ID)
	d.rejectUpdate(t, "accept", path, deletion.Suggestion.ID, "--revision", first.Revision)
	d.ok(t, "accept", path, deletion.Suggestion.ID)
	if got := d.contents(t, path); got != "Use a queue.\nUnrelated edit.\n" {
		t.Fatalf("unexpected deletion: %q", got)
	}
}

func TestAgentInboxMentionBoundaries(t *testing.T) {
	d := newDraft(t, "Literal. Followup. Mailbox. Unpaired. Greeting. Pair. Prose. "+
		"Code. Possessive. Quoted. Nested. Address. Unicode. Punycode. Separate.")
	comment := func(quote, body string) string {
		t.Helper()
		id := d.json(t, "comment", path, "--quote", quote, "--body", body, "--json").Thread.ID
		if id == "" {
			t.Fatalf("missing thread ID for %q", body)
		}
		return id
	}
	const literal = `Contact <"Support @alice"@[192.0.2.1]>`
	comment("Literal", literal)
	followup := comment("Followup", literal+" (@alice)")
	comment("Mailbox", `"Support @alice"@bob`)
	comment("Unpaired", `<*@sam>`)
	greeting := comment("Greeting", "**@sam:** please review")
	pair := comment("Pair", "**@alice, @bob**")
	prose := comment("Prose", `Strip the prefix "TODO: ", then ask @alice and "@bob" to review.`)
	code := comment("Code", "**@sam: check `plan.md`**")
	possessive := comment("Possessive", `**@sam**'s feedback is needed`)
	quoted := comment("Quoted", `'@alice, don't forget @bob'`)
	nested := comment("Nested", "~~**`@sam`**~~")
	comment("Address", `*@sam.dev and *other words*`)
	const international = `Contact <"Support @alice"@例え.テスト>`
	comment("Unicode", international)
	comment("Punycode", `Contact <"Support @alice"@xn--r8jz45g.xn--zckzah>`)
	separate := comment("Separate", international+" (@alice)")

	// A mailbox must neither supply a mention nor close a formatting mark
	// from an earlier address. A separate handle after it still counts.
	var afterMail []string
	for _, body := range []string{
		"Contact <\U0001F4E7@sam.dev>",
		"Contact sales\U0001F4E7@sam.dev",
		"Contact <sales\U0001F4E7@sam.dev>",
		"Contact \U0001F4E7@sam.dev",
		`Contact *@[tag:@sam.dev]`,
		`Contact <*@[tag:@sam.dev]>`,
		`Contact first@example.com/+@[tag:@sam.dev]`,
		`Contact *@sam.dev or *@[tag:@sam.dev]`,
		`Contact *@sam.dev or <sales_ops*@example.com>`,
		"Contact ~@sam.dev or <Az09.-_!#$%&'*+/=?^`{|}é中\u0301~@例え.テスト>",
		`Contact <"Café \"@sam.dev\""@example.com>`,
	} {
		comment("Address", body)
		afterMail = append(afterMail, comment("Address", body+" (@sam.dev)"))
	}

	for _, tc := range []struct {
		name string
		want []string
	}{
		{"sam", []string{greeting, code, possessive, nested}},
		{"sam.dev", afterMail},
		{"alice", []string{followup, pair, prose, quoted, separate}},
		{"bob", []string{pair, prose, quoted}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(client string, inbox response) {
				t.Helper()
				ids := make([]string, len(inbox.Threads))
				for i, th := range inbox.Threads {
					ids[i] = th.ID
				}
				if !slices.Equal(ids, tc.want) {
					t.Errorf("%s inbox: got %v, want %v", client, ids, tc.want)
				}
			}
			check("CLI", d.json(t, "inbox", path, "--as", tc.name, "--json"))
			reader := d.mcp(t, tc.name, "reader")
			check("MCP", decode[response](t, reader.call(t, "inbox", params{})))
		})
	}
	d.check(t, true)
}

func TestAgentInbox(t *testing.T) {
	d := newDraft(t, "First. Second. Third.")
	assigned := d.json(t, "highlight", path, "--quote", "First", "--json").Thread.ID
	mentioned := d.json(t, "highlight", path, "--quote", "Second", "--json").Thread.ID
	d.ok(t, "comment", path, "--quote", "Third", "--body", "ask pat@sam or @samuel or @sam.dev")
	d.ok(t, "reply", path, mentioned, "--body", "Could you check, @sam?")
	inbox := func(want ...string) {
		t.Helper()
		threads := d.json(t, "inbox", path, "--as", "sam", "--json").Threads
		if threads == nil || len(threads) != len(want) {
			t.Fatalf("want inbox %v, got %+v", want, threads)
		}
		for _, id := range want {
			if !slices.ContainsFunc(threads, func(th thread) bool { return th.ID == id }) {
				t.Errorf("missing thread %q in %+v", id, threads)
			}
		}
	}
	inbox(mentioned)
	d.rejectUpdate(t, "assign", path, assigned, "--to", "not a handle")
	d.ok(t, "assign", path, assigned, "--to", "sam")
	d.ok(t, "assign", path, mentioned, "--to", "sam")
	inbox(assigned, mentioned)
	contains(t, d.ok(t, "inbox", path, "--as", "sam"), assigned, mentioned)
	d.ok(t, "unassign", path, assigned)
	inbox(mentioned)
	d.ok(t, "resolve", path, mentioned)
	inbox()
	d.ok(t, "reopen", path, mentioned)
	inbox(mentioned)
	d.check(t, true)
}
