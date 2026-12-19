package exporthtml

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markup"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"golang.org/x/net/html"
)

func parse(t *testing.T, data []byte) *html.Node {
	t.Helper()
	n, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func text(n *html.Node) string {
	var s strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			s.WriteString(child.Data)
		}
	}
	return s.String()
}

func TestProject(t *testing.T) {
	for _, tc := range []struct {
		name, path, source string
		quotes             []string
		want               []string
	}{
		{"repeated unicode", "plan.md", "λ go *go*", []string{"go"}, []string{"go"}},
		{"formatting and overlaps", "plan.md", "abcd *ef* ghi", []string{"bc", "cd *ef* g", "ef* gh"}, []string{"b", "c", "d ", "ef", " g", "h"}},
		{"escaped code", "plan.md", "`</mark><script>!`", []string{"</mark><script>"}, []string{"</mark><script>"}},
		{"skip invisible syntax", "plan.md", "[label](private)", []string{"private"}, nil},
		{"do not split glyphs", "plan.md", "e\u0301 plus", []string{"e", "plus"}, []string{"plus"}},
		{"skip split endpoints in overlaps", "plan.md", "Cafe\u0301 is open", []string{"Cafe", "\u0301 is", "Cafe\u0301 is open", "open"}, []string{"Cafe\u0301 is ", "open"}},
		{"HTML entities and markup", "plan.html", "<em>α &amp; β</em> <b>ok</b>", []string{"α &amp; β", "ok"}, []string{"α ", " β", "ok"}},
		{"source start zero", "plan.md", "one & two", []string{"one", "&", "two"}, []string{"one", "&", "two"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var threads []session.Thread
			for _, quote := range tc.quotes {
				start := strings.LastIndex(tc.source, quote)
				end := start + len(quote)
				threads = append(threads, session.Thread{Location: anchor.Location{State: "attached", Start: &start, End: &end}})
			}
			fragment := markup.Render(tc.path, []byte(tc.source))
			cuts, _ := boundaries(tc.source, threads)
			root := parse(t, []byte(project(fragment, tc.source, cuts)))
			if text(root) != text(parse(t, []byte(fragment))) {
				t.Fatalf("highlighting changed visible text: %q", text(root))
			}
			var got []string
			for node := range root.Descendants() {
				if node.Type == html.ElementNode && node.Data == "mark" {
					got = append(got, text(node))
					if tc.name == "repeated unicode" && node.Parent.Parent.Data != "em" {
						t.Fatal("projected onto the wrong occurrence")
					}
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("projected %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProjectRichPassages(t *testing.T) {
	const source = "```mermaid\r\nflowchart LR\r\nA[Café] --> B[Café]\r\n```\r\n\r\n```go\r\n\treturn worker\r\n\treturn worker\r\n```\r\n"
	fragment := markup.Rich("design.md", []byte(source), nil)
	for _, quote := range []string{"Café", "return worker"} {
		start := strings.LastIndex(source, quote)
		end := start + len(quote)
		cuts, _ := boundaries(source, []session.Thread{{Location: anchor.Location{State: "attached", Start: &start, End: &end}}})
		page := parse(t, []byte(project(fragment, source, cuts)))
		var marked strings.Builder
		drawn, pieces := false, 0
		for n := range page.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			if n.Data == "svg" {
				drawn = true
			}
			if n.Data != "mark" {
				continue
			}
			var offset string
			for _, attr := range n.Attr {
				if attr.Key == "data-offset" {
					offset = attr.Val
				}
			}
			if offset != strconv.Itoa(start+marked.Len()) {
				t.Fatalf("wrong byte offset for %q: %s", quote, offset)
			}
			parent := n.Parent
			for parent != nil && parent.Data != "code" {
				parent = parent.Parent
			}
			if parent == nil {
				t.Fatal("highlight escaped the mapped source")
			}
			marked.WriteString(text(n))
			pieces++
		}
		if !drawn || marked.String() != quote || quote == "return worker" && pieces < 2 {
			t.Fatalf("expected a drawing and exact marks across tokens for %q, got %q in %d pieces", quote, marked.String(), pieces)
		}
	}
}

func TestExportCurrentDiscussionOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "plan.md"
	const body = `</p><script>currentEdit()</script>`
	doc := document.Snapshot{Markdown: []byte("one two three")}
	if err := os.WriteFile(path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	add := func(quote, author, message string) *review.Thread {
		t.Helper()
		a, err := anchor.Select(doc.Markdown, doc.Revision(), quote, nil)
		if err != nil {
			t.Fatal(err)
		}
		thread, err := file.Add(a, author, message)
		if err != nil {
			t.Fatal(err)
		}
		return thread
	}
	thread := add("one two", "Original author", "private-previous")
	file.Stamp(thread, review.Access{Role: "commenter", Name: thread.Author, Key: []byte("private-key")})
	for _, reply := range []string{"private-withdrawn", "private-purged", "**still visible** with `code` and ![alt](https://invalid.test/image)"} {
		if err := thread.Reply("Sam", reply); err != nil {
			t.Fatal(err)
		}
	}
	editor := review.Access{Role: "editor", Name: "Moderator"}
	change := func(op string, index int, body string, access review.Access) {
		t.Helper()
		c := file.Controls(thread, access)[index]
		if _, err := file.Manage(op, c.ID, c.Guard, "", body, access); err != nil {
			t.Fatal(err)
		}
	}
	change("edit", 1, body, editor)
	change("delete", 2, "", editor)
	change("delete", 3, "", editor)
	change("purge", 3, "", review.Access{})
	change("unhighlight", 0, "", editor)
	edited := thread.Messages[0].EditedAt
	controls := file.Controls(thread, editor)
	add("two three", "Another author", "overlap")
	thread = add("one", "private-author", "private-discussion")
	thread.OriginalQuote = "private-quote"
	change("delete-thread", 0, "", editor)
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Export(path, "copy.html", true, nil); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("copy.html")
	if err != nil {
		t.Fatal(err)
	}
	forbidden := []string{"private-", "<script>currentEdit", file.DocumentID, thread.ID}
	for _, h := range file.History {
		if h.Owner != "" {
			forbidden = append(forbidden, h.Owner)
		}
	}
	for _, c := range controls {
		forbidden = append(forbidden, c.Guard)
		if c.Undo != "" {
			forbidden = append(forbidden, c.Undo)
		}
	}
	for _, value := range forbidden {
		if value != "" && bytes.Contains(page, []byte(value)) {
			t.Error("export leaked private data, a control or executable markup")
		}
	}
	var cards []*html.Node
	var marks []string
	for n := range parse(t, page).Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "section":
			cards = append(cards, n)
		case "mark":
			marks = append(marks, text(n))
		}
	}
	if len(cards) != 2 || !slices.Equal(marks, []string{"two three"}) {
		t.Fatalf("exported %d discussions with highlights %q", len(cards), marks)
	}
	if !bytes.Contains(page, []byte("<strong>still visible</strong> with <code>code</code> and alt")) || bytes.Contains(page, []byte("invalid.test/image")) {
		t.Error("missing discussion formatting or exposed image destination")
	}
	visible := text(cards[0])
	for _, want := range []string{"one two", "attached", "Highlight removed", "Original author", "Edited by Moderator", body, "still visible"} {
		if !strings.Contains(visible, want) {
			t.Errorf("missing %q from discussion", want)
		}
	}
	if strings.Count(visible, "Message deleted") != 2 || !bytes.Contains(page, []byte(`datetime="`+edited.Format(time.RFC3339Nano)+`"`)) {
		t.Error("missing deletion slots or exact edit time")
	}
	for _, a := range cards[0].Attr {
		if a.Key == "data-start" || a.Key == "data-end" {
			t.Error("unmarked discussion could still activate a neighboring highlight")
		}
	}
}

func TestExportDesignAnswers(t *testing.T) {
	t.Chdir(t.TempDir())
	const attack = `</code><form><input></form><script>execute()</script><img src=https://invalid.test/>`
	const source = "Café migration\n\n" +
		"~~~doct-question\nversion: 1\nid: order\nkind: rank\nprompt: Which first?\noption: a Old A\noption: b Old B\n~~~\n" +
		"~~~doct-question\nversion: 1\nid: accept\nkind: approve\nprompt: Proceed?\nrecommend: yes\n~~~\n" +
		"~~~doct-question\nversion: 1\nid: retries\nkind: parameter\nprompt: Retries?\ntype: integer\nmin: 0\nmax: 10\n~~~\n" +
		"~~~doct-question\nversion: 1\nid: checked\nkind: checklist\nprompt: Checked?\noption: a Tested\n~~~\n" +
		"~~~doct-question\nversion: 1\nid: explain\nkind: clarify\nprompt: " + attack + "\n~~~"
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(source)}
	questions := question.Scan(doc.Path, doc.Markdown).Questions
	file := review.NewFile()
	send := func(id string, items ...review.DraftComment) {
		t.Helper()
		req := review.Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", DocumentID: file.DocumentID, Instance: "private-listener",
			Revision: doc.Revision(), SubmissionID: "design-answer-export-" + id, Author: "Sam", Comments: items,
		}
		if _, _, err := file.Submit(doc, req, func(int) (string, int) { return "preamble", 0 }); err != nil {
			t.Fatal(err)
		}
	}
	comment := func(index int, value any, body string) review.DraftComment {
		q := questions[index]
		return review.DraftComment{Start: q.Start, Quote: q.Quote, Body: body, Answer: &question.Answer{
			QuestionID: q.ID, Kind: q.Kind, Digest: q.Digest, Value: question.Value{Data: value},
		}}
	}
	send("visible", comment(0, []string{"b", "a"}, "private-old"), comment(1, false, "My explanation"),
		comment(2, 0, "Do not retry"), comment(3, []string{}, "Not yet"), comment(4, attack, "Literal text"))
	send("withdrawn", comment(4, "private-withdrawn", "private-explanation"))
	send("hidden", comment(4, "private-hidden", "private-discussion"))
	change := func(thread, index int, op, body string) {
		t.Helper()
		c := file.Controls(&file.Threads[thread], review.Access{})[index]
		if _, err := file.Manage(op, c.ID, c.Guard, "", body, review.Access{}); err != nil {
			t.Fatal(err)
		}
	}
	change(0, 1, "edit", "My correction")
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "migration", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Reattach(&file.Threads[0], a); err != nil {
		t.Fatal(err)
	}
	if err := file.Threads[5].Reply("Lee", "Surviving reply"); err != nil {
		t.Fatal(err)
	}
	change(5, 1, "delete", "")
	change(6, 0, "delete-thread", "")
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(doc.Path+".doct.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	export := func(dest, current string, include bool) []string {
		t.Helper()
		if err := os.WriteFile(doc.Path, []byte(current), 0600); err != nil {
			t.Fatal(err)
		}
		if err := Export(doc.Path, dest, include, nil); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"private-", file.DocumentID, file.Threads[0].ID, file.Deliveries[0].Items[0].AnswerDigest, file.Deliveries[0].Digest} {
			if bytes.Contains(page, []byte(secret)) {
				t.Fatal("export leaked removed content, identifiers or delivery evidence")
			}
		}
		if !include && (bytes.Contains(page, []byte("My correction")) || bytes.Contains(page, []byte("Old B")) || bytes.Contains(page, []byte("execute()"))) {
			t.Fatal("plain document disclosed discussion data")
		}
		var cards, values []string
		for n := range parse(t, page).Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch n.Data {
			case "section":
				cards = append(cards, text(n))
				for child := range n.Descendants() {
					if child.Type == html.ElementNode && child.Data == "code" {
						values = append(values, text(child))
					}
				}
			case "input", "form", "img":
				t.Fatalf("question or answer produced <%s>", n.Data)
			case "script":
				if strings.Contains(text(n), "execute()") {
					t.Fatal("question or answer emitted script code")
				}
			}
		}
		if include && !slices.Equal(values, []string{`["b","a"]`, "false", "0", "[]", `"` + attack + `"`}) {
			t.Fatalf("discussion values missing, interpreted as markup or out of order: %q", values)
		}
		return cards
	}
	cards := export("reading.html", source, true)
	if len(cards) != 6 {
		t.Fatalf("got %d visible discussion cards", len(cards))
	}
	for i, want := range []string{"Highest priority first", "No · false", "Do not retry", "No items checked", "Literal text"} {
		state := "Current"
		if i == 0 {
			state = "Stale"
		}
		q := questions[i]
		for _, value := range []string{"Design answer to " + q.ID + " (" + q.Kind + ") · " + state, q.Quote, want, doc.Revision(),
			"[" + strconv.Itoa(q.Start) + ", " + strconv.Itoa(q.End) + ")", "Feedback only"} {
			if !strings.Contains(cards[i], value) {
				t.Errorf("answer %s missing %q: %s", q.ID, value, cards[i])
			}
		}
	}
	if !strings.Contains(cards[0], "My correction") || !strings.Contains(cards[0], "migration") ||
		!strings.Contains(cards[5], "Surviving reply") || strings.Contains(cards[5], "Design answer") {
		t.Fatal("body edit, reattachment or withdrawal changed which message carries an answer")
	}
	for _, card := range export("later.html", "Rewritten plan", true)[:5] {
		if !strings.Contains(card, "Stale") {
			t.Fatal("answer from an earlier revision looks current")
		}
	}
	if len(export("plain.html", "Rewritten plan", false)) != 0 {
		t.Fatal("plain document includes discussion")
	}
}

func TestExportReviewEvidence(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "plan.md"
	const quote = "<img src=x>"
	doc := document.Snapshot{Markdown: []byte(quote + " and " + quote)}
	if err := os.WriteFile(path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	start := len(quote + " and ")
	a, err := anchor.Select(doc.Markdown, doc.Revision(), quote, &start)
	if err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	th, err := file.Add(a, "Reviewer", "")
	if err != nil {
		t.Fatal(err)
	}
	file.Version = 3
	add := func(author, body string) *review.Message {
		t.Helper()
		if err := th.Reply(author, body); err != nil {
			t.Fatal(err)
		}
		return &th.Messages[len(th.Messages)-1]
	}
	first := add("Reviewer", "Check the first copy")
	first.Request = &review.ReviewRequest{To: "sam", Quote: quote, Revision: doc.Revision(), Start: 0}
	second := add("Reviewer", "Check the second copy")
	second.Request = &review.ReviewRequest{To: "sam", Quote: quote, Revision: doc.Revision(), Start: start}
	answer := add("sam", "**Evidence** for the second")
	answer.Response = &review.ReviewResponse{RequestID: second.ID, Outcome: "complete"}
	answer.Agent = true
	approval := add("sam", "Verified the first")
	approval.Response = &review.ReviewResponse{RequestID: first.ID, Outcome: "approve"}
	proposal, err := th.Suggest(a, "sam", "<script>replacement</script>")
	if err != nil {
		t.Fatal(err)
	}
	proposal.Agent = true
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{true, false} {
		out := "plain.html"
		if include {
			out = "review.html"
		}
		if err := Export(path, out, include, nil); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{first.ID, second.ID, approval.ID, file.DocumentID, doc.Revision(), "<img src=x>", "<script>replacement"} {
			if bytes.Contains(page, []byte(forbidden)) {
				t.Fatal("export leaked storage metadata or executable markup")
			}
		}
		var discussion string
		for n := range parse(t, page).Descendants() {
			if n.Type == html.ElementNode && n.Data == "aside" {
				discussion = text(n)
			}
		}
		for _, value := range []string{
			"Review request #1 for @sam · Stale", "Requested at byte 0", "Review request #2 for @sam",
			"Check the first copy", "Check the second copy", "Completion for request #2",
			"Evidence for the second", "Approval for request #1 · Stale", "Verified the first",
			"Suggestion · pending", "<script>replacement</script>",
		} {
			if include && !strings.Contains(discussion, value) || !include && bytes.Contains(page, []byte(value)) {
				t.Errorf("unexpected inclusion or omission of %q", value)
			}
		}
		if include && (strings.Count(discussion, "Stale") != 2 || strings.Count(discussion, "Agent · sam") != 2) {
			t.Errorf("wrong stale or agent attribution: %s", discussion)
		}
	}
}

// Reports and decisions read as passive claims, without IDs, digests,
// guards or withdrawn text, and only when discussions are included.
func TestExportAddressEvidenceAndAppliedResults(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "plan.md"
	doc := document.Snapshot{Markdown: []byte("Use one worker.\n")}
	if err := os.WriteFile(path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	rev := doc.Revision()
	a, err := anchor.Select(doc.Markdown, rev, "one worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	th, err := file.Add(a, "Lee", "Why only one?")
	if err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("Jo", "Private reply to correct"); err != nil {
		t.Fatal(err)
	}
	if err := th.Reply("Lee", "How many can write?"); err != nil {
		t.Fatal(err)
	}
	th.Messages[2].CreatedAt = th.Messages[0].CreatedAt
	pending, err := th.Suggest(a, "bot", "two workers")
	if err != nil {
		t.Fatal(err)
	}
	pendingID := pending.ID
	for _, replacement := range []string{"a worker", "some workers"} {
		s, err := th.Suggest(a, "Jo", replacement)
		if err != nil {
			t.Fatal(err)
		}
		s.Status = "accepted"
	}
	th.Suggestions[2].AppliedRevision = document.Snapshot{Markdown: []byte("older")}.Revision()
	other, err := th.Suggest(a, "bot", "three workers")
	if err != nil {
		t.Fatal(err)
	}
	fix, err := file.Address(th, "bot", true, "Proposed two workers", th.Messages[0].ID, rev, review.AddressLink{SuggestionID: pendingID}, doc.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	fixDigest := fix.Address.FeedbackDigest
	if _, err := file.Address(th, "bot", true, "Proposed three workers", th.Messages[2].ID, rev, review.AddressLink{SuggestionID: other.ID}, doc.Markdown); err != nil {
		t.Fatal(err)
	}
	start, end := 4, 14
	edit, err := file.Address(th, "Jo", false, "Edited by hand", th.Messages[1].ID, rev, review.AddressLink{Start: &start, End: &end}, doc.Markdown)
	if err != nil {
		t.Fatal(err)
	}
	editID := edit.ID
	c := file.Controls(th, review.Access{})[3]
	if _, err := file.Manage("edit", c.ID, c.Guard, "", "How many can read?", review.Access{}); err != nil {
		t.Fatal(err)
	}
	c = file.Controls(th, review.Access{})[2]
	if _, err := file.Manage("delete", c.ID, c.Guard, "", "", review.Access{}); err != nil {
		t.Fatal(err)
	}
	guard := file.Project(review.Access{}).ThreadGuard(th)
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{true, false} {
		out := "plain.html"
		if include {
			out = "review.html"
		}
		if err := Export(path, out, include, nil); err != nil {
			t.Fatal(err)
		}
		page, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{
			fixDigest, editID, pendingID, other.ID, th.Messages[0].ID, th.Messages[2].ID,
			guard, rev, th.Suggestions[2].AppliedRevision, "Private reply to correct", "How many can write?",
		} {
			if bytes.Contains(page, []byte(forbidden)) {
				t.Fatalf("export leaked %q", forbidden)
			}
		}
		var discussion string
		for n := range parse(t, page).Descendants() {
			if n.Type == html.ElementNode && n.Data == "aside" {
				discussion = text(n)
			}
		}
		for _, value := range []string{
			"Message #1 · Lee", "Message #3 · Lee", "Suggestion #1 · pending", "Suggestion #4 · pending",
			"Reported addressed · unverified report", "For message #1 · linked suggestion #1, pending", "Proposed two workers",
			"Reported addressed · Stale · unverified report", "For message #3 · linked suggestion #4, pending", "Proposed three workers",
			"Reported addressed · Unavailable · unverified report", "For message #2 · reported bytes [4, 14) of the current revision", "Edited by hand",
			"Suggestion #2 · accepted · result unknown", "Suggestion #3 · accepted · applied at an earlier revision", "Proposed by Jo",
		} {
			if include && !strings.Contains(discussion, value) || !include && bytes.Contains(page, []byte(value)) {
				t.Errorf("unexpected inclusion or omission of %q in %s", value, discussion)
			}
		}
	}
}

func TestExportRepeatedAddressBylines(t *testing.T) {
	t.Chdir(t.TempDir())
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte("Use one worker.\n")}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	rev := doc.Revision()
	a, err := anchor.Select(doc.Markdown, rev, "one worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	const reports = 32
	replyAuthor, proposalAuthor := strings.Repeat("Lee", 1024), strings.Repeat("Sam", 1024)
	err = review.Update(doc, func(file *review.File) error {
		th, err := file.Add(a, "Jo", "Why only one?")
		if err != nil {
			return err
		}
		if err := th.Reply(replyAuthor, "Add another"); err != nil {
			return err
		}
		s, err := th.Suggest(a, proposalAuthor, "two workers")
		if err != nil {
			return err
		}
		for range reports {
			if _, err := file.Address(th, "Bo", false, "Proposed", th.Messages[1].ID, rev, review.AddressLink{SuggestionID: s.ID}, doc.Markdown); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Export(doc.Path, "review.html", true, nil); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile("review.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, author := range []string{replyAuthor, proposalAuthor} {
		if got := bytes.Count(page, []byte(author)); got != 1 {
			t.Errorf("printed a referenced byline %d times, want once", got)
		}
	}
	for _, label := range []string{"For message #2", "linked suggestion #1"} {
		if got := bytes.Count(page, []byte(label)); got != reports {
			t.Errorf("printed %q %d times, want %d", label, got, reports)
		}
	}
}

func TestExportIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "<image onerror=evil>.html"
	const source = `<script>unsafeSource()</script><h1 id="threads">Topic</h1><p>Discuss Topic <img src="https://invalid.test"></p>`
	const payload = `</script><script>unsafeReply()</script><img src="file:///private">`
	doc := document.Snapshot{Path: path, Markdown: []byte(source)}
	if err := os.WriteFile(path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "Discuss", nil)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := file.Add(a, "<i>Alice</i>", "First message")
	if err != nil {
		t.Fatal(err)
	}
	if err := thread.Reply("Bob", payload); err != nil {
		t.Fatal(err)
	}
	if _, err := thread.Suggest(a, "Sue", "<iframe>replacement</iframe>"); err != nil {
		t.Fatal(err)
	}
	thread.Assignee = "sam"
	thread.SetResolved(true)
	thread.OriginalQuote = "deleted-secret"
	thread.ID = `id-private"><img src=x>`
	previous := document.Snapshot{Markdown: []byte("Topic and missing passage")}
	for _, quote := range []string{"Topic", "missing passage"} {
		old, err := anchor.Select(previous.Markdown, previous.Revision(), quote, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Add(old, "earlier reviewer", ""); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, optIn := range []bool{false, true} {
		out := "plain.html"
		if optIn {
			out = "review.html"
		}
		if err := Export(path, out, optIn, nil); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"unsafeSource", "invalid.test", file.DocumentID, "id-private", a.Revision} {
			if bytes.Contains(b, []byte(forbidden)) {
				t.Errorf("%s leaks %s", out, forbidden)
			}
		}
		var policy, article, discussion string
		var marks []string
		var scripts, styles int
		for n := range parse(t, b).Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			for _, attr := range n.Attr {
				if strings.HasPrefix(attr.Key, "on") || attr.Key == "src" || attr.Key == "href" && !strings.HasPrefix(attr.Val, "#") {
					t.Errorf("unsafe attribute %v on %s", attr, n.Data)
				}
				if n.Data == "meta" && attr.Key == "content" && strings.Contains(attr.Val, "default-src") {
					policy = attr.Val
				}
			}
			switch n.Data {
			case "img", "iframe", "object", "base", "link", "form", "i":
				t.Errorf("untrusted element %s", n.Data)
			case "script", "style":
				if n.Data == "script" {
					scripts++
				} else {
					styles++
				}
				sum := sha256.Sum256([]byte(text(n)))
				if !strings.Contains(policy, n.Data+"-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") || strings.Contains(text(n), "unsafeReply") {
					t.Errorf("unexpected %s or CSP mismatch", n.Data)
				}
			case "mark":
				marks = append(marks, text(n))
			case "article":
				article = text(n)
			case "aside":
				discussion = text(n)
			}
		}
		if scripts != 1 || styles != 1 || !strings.Contains(policy, "default-src 'none'") || !strings.Contains(article, "Discuss") {
			t.Errorf("%s: expected inert document and hash-restricted reader, got policy %q and article %q", out, policy, article)
		}
		if optIn {
			if !slices.Equal(marks, []string{"Discuss"}) {
				t.Errorf("projected %q; expected only the attached resolved thread", marks)
			}
			for _, value := range []string{"resolved", "attached", "open", "ambiguous", "detached"} {
				if !strings.Contains(discussion, value) {
					t.Errorf("missing thread status or placement %q", value)
				}
			}
		} else if len(marks) != 0 || discussion != "" {
			t.Error("default export included discussion highlights or panel")
		}
		for _, field := range []string{"<i>Alice</i>", "deleted-secret", "First message", "Bob", payload, "@sam", "<iframe>replacement</iframe>", "Sue", "pending", "missing passage", "earlier reviewer"} {
			if optIn && !strings.Contains(discussion, field) || !optIn && bytes.Contains(b, []byte(html.EscapeString(field))) {
				t.Errorf("%s: unexpected inclusion or omission of %q", out, field)
			}
		}
	}
}
