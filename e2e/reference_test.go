package e2e

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const referenceReview = path + ".doct.json"

// Inspect all of stdout before treating any of it as shareable text.
func (d draft) reference(t *testing.T, v response) string {
	t.Helper()
	line := d.ok(t, "reference", v.Path, v.Thread.ID)
	prefix := fmt.Sprintf("doct:v1:%x:%x:", sha256.Sum256([]byte(v.DocumentID)), sha256.Sum256([]byte(d.source)))
	digest, ok := strings.CutPrefix(line, prefix)
	if !ok || !regexp.MustCompile(`^[0-9a-f]{64}\n$`).MatchString(digest) {
		t.Fatalf("expected just the document, source and selection digests, got %q", line)
	}
	exclude(t, line, v.DocumentID, v.Thread.ID, v.Thread.control(t, v.Thread.ID).Guard, v.Path)
	return strings.TrimSuffix(line, "\n")
}

func TestReferencePullRequest(t *testing.T) {
	privatePreferences(t)
	t.Setenv("PATH", t.TempDir()) // No gh, Git or other helpers.
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	const source = "Café: worker and worker.\r\n"
	const quote, question = "worker", "PrivateQuestion"
	sender := newDraft(t, source)
	start := strings.LastIndex(source, quote)
	comment := func(offset int) response {
		return sender.json(t, "comment", path, "--quote", quote, "--start", strconv.Itoa(offset), "--body", question, "--json")
	}
	comment(strings.Index(source, quote))
	comment(start) // Same selection, wording and author, different discussion.
	selected := comment(start)
	id := selected.Thread.ID
	before := sender.contents(t, referenceReview)

	// A separately authorized copy, not a location or an attachment in the PR.
	recipient := draft{dir: localProjectDir(t), source: source}
	const local = "./Reviewer copy.markdown"
	recipient.writeFixture(t, local, source)
	recipient.writeFixture(t, local+".doct.json", before)
	ref := sender.reference(t, selected)
	exclude(t, ref, quote, question, sender.dir, selected.Thread.Messages[0].ID)
	sender.check(t, true)
	if sender.contents(t, referenceReview) != before {
		t.Fatal("generating a reference changed the sender's review")
	}
	// Only copy the inline code, never evaluate or submit the comment itself.
	commentBody := "For this review: `" + ref + "`"
	copied := strings.Split(commentBody, "`")[1]
	recipient.reject(t, "follow", local, commentBody)
	follow := func() response {
		t.Helper()
		out := recipient.ok(t, "follow", local, copied, "--json")
		if out != recipient.ok(t, "thread", local, id, "--json") {
			t.Fatalf("follow differed from current thread detail: %s", out)
		}
		exclude(t, out, "BeforeCorrection", "WithdrawnReply", sender.dir)
		v := decode[response](t, out)
		if v.Path != local || v.DocumentID != selected.DocumentID || v.Revision != selected.Revision || v.Thread.ID != id {
			t.Fatalf("wrong destination: %s", out)
		}
		v.Thread.attached(t, start, quote)
		return v
	}
	first := follow()
	if first.Thread.Status != "open" || len(first.Thread.Messages) != 1 || first.Thread.Messages[0].Body != question {
		t.Fatalf("wrong opening discussion: %+v", first.Thread)
	}
	if recipient.contents(t, local+".doct.json") != before {
		t.Fatal("following changed the recipient's review")
	}
	for _, body := range []string{"BeforeCorrection", "WithdrawnReply"} {
		recipient.ok(t, "reply", local, id, "--body", body, "--author", "Sam")
	}
	th := recipient.detail(t, local, id)
	edit, withdraw := th.Messages[1].ID, th.Messages[2].ID
	recipient.ok(t, "edit", local, edit, "--guard", th.control(t, edit).Guard, "--body", "CorrectedReply")
	recipient.ok(t, "delete", local, withdraw, "--guard", th.control(t, withdraw).Guard)
	recipient.ok(t, "resolve", local, id)
	current := follow()
	messages := current.Thread.Messages
	if current.Thread.Status != "resolved" || len(messages) != 3 || messages[1].Author != "Sam" || messages[1].Body != "CorrectedReply" ||
		!messages[2].Deleted || messages[2].Body != "" || current.Thread.control(t, id).Guard == first.Thread.control(t, id).Guard || recipient.reference(t, current) != ref {
		t.Fatalf("reference did not retain the selection across conversation changes: %+v", current.Thread)
	}
	plain := recipient.ok(t, "follow", local, copied)
	contains(t, plain, id, "resolved", "CorrectedReply")
	exclude(t, plain, "BeforeCorrection", "WithdrawnReply")
	if plain != recipient.ok(t, "thread", local, id) || sender.contents(t, referenceReview) != before || recipient.contents(t, local) != source {
		t.Fatal("detail differed or crossed the local copy boundary")
	}
	recipient.ok(t, "delete-thread", local, id, "--guard", current.Thread.control(t, id).Guard)
	for _, args := range [][]string{{"follow", local, copied, "--json"}, {"reference", local, id}} {
		exclude(t, recipient.reject(t, args...), question, "CorrectedReply", "BeforeCorrection", "WithdrawnReply")
	}
}

func TestReferenceRequiresMatchingPairAndSelection(t *testing.T) {
	const source = "Keep one queue. Use one worker.\n"
	d := newDraft(t, source)
	v := d.json(t, "comment", path, "--quote", "one", "--start", "5", "--body", "PrivateBody", "--json")
	id := v.Thread.ID
	ref := d.reference(t, v)
	copy := draft{dir: localProjectDir(t)}
	copy.reject(t, "follow", path, ref)
	copy.edit(t, source)
	copy.reject(t, "reference", path, id)
	copy.reject(t, "follow", path, ref)
	copy.check(t, false)
	review := decode[params](t, d.contents(t, referenceReview))
	for _, change := range []struct {
		field string
		value any
	}{
		{"document_id", "OtherReview"}, // Same thread ID, quote, anchor and revision.
		{"threads", []any{}},
		{"version", 999},
	} {
		old := review[change.field]
		review[change.field] = change.value
		copy.writeFixture(t, referenceReview, remoteJSON(t, review))
		review[change.field] = old
		copy.rejectUpdate(t, "follow", path, ref, "--json")
		if change.field == "document_id" {
			copy.detail(t, path, id).attached(t, 5, "one")
		} else {
			copy.rejectUpdate(t, "reference", path, id)
		}
	}
	copy.writeFixture(t, referenceReview, `{"version":1,"threads":[`)
	copy.rejectUpdate(t, "reference", path, id)
	copy.rejectUpdate(t, "follow", path, ref)
	d.edit(t, source+"More.\n")
	exclude(t, d.reject(t, "follow", path, ref), "PrivateBody")
	d.edit(t, source)
	start := strings.LastIndex(source, "one")
	d.ok(t, "reattach", path, id, "--quote", "one", "--start", strconv.Itoa(start))
	exclude(t, d.reject(t, "follow", path, ref), "PrivateBody")
	fresh := d.reference(t, v)
	d.json(t, "follow", path, fresh, "--json").Thread.attached(t, start, "one")
	d.check(t, true)
}

func TestReferenceUntrustedData(t *testing.T) {
	d := newDraft(t, "PrivatePassage\n")
	d.ok(t, "comment", path, "--quote", "PrivatePassage", "--body", "PrivateBody\x1b[2J")
	const id = "ThreadSecret `echo bad > marker`\n\x1b[2J"
	review := decode[params](t, d.contents(t, referenceReview))
	review["document_id"] = "DocumentSecret:$(echo bad > marker)"
	review["threads"].([]any)[0].(map[string]any)["id"] = id
	d.writeFixture(t, referenceReview, remoteJSON(t, review))
	before := d.contents(t, referenceReview)
	v := d.json(t, "thread", path, id, "--json")
	ref := d.reference(t, v)
	exclude(t, ref, "ThreadSecret", "DocumentSecret", "PrivatePassage", "PrivateBody")
	if got := d.json(t, "follow", path, ref, "--json"); got.Thread.ID != id || got.DocumentID != v.DocumentID {
		t.Fatalf("opaque IDs changed: %+v", got)
	}
	exclude(t, d.ok(t, "follow", path, ref), "\x1b")
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("reference operation contacted a listener")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer trap.Close()
	d.reject(t, "reference", trap.URL, id)
	d.reject(t, "follow", trap.URL, ref)
	for _, input := range []string{"", trap.URL, path, "`" + ref + "`\n$(echo bad > marker)\x1b[2J", ref + "\n", " " + ref, ref[:len(ref)-1],
		strings.Replace(ref, ":v1:", ":v2:", 1), "doct:v1:" + strings.ToUpper(ref[len("doct:v1:"):])} {
		exclude(t, d.reject(t, "follow", path, input, "--json"), "marker", "\x1b", "PrivateBody", "ThreadSecret", "DocumentSecret")
	}
	d.reject(t, "reference", path, id, "--json")
	d.reject(t, "follow", path, ref, "--asset", "PrivatePassage")
	d.reject(t, "reply", path, id, "--guard", ref, "--revision", v.Revision, "--body", "Not a guard")
	d.check(t, true)
	if d.contents(t, referenceReview) != before {
		t.Fatal("reference operations changed the review")
	}
}
