//go:build linux || darwin

package e2e

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestArtifactUpgradeDelivery(t *testing.T) {
	d, p := hostReview(t, flowSource)
	p.submit(t, "original-text-round", "Jo", "Do not drop", false, presentationComment{strings.Index(d.source, "scheduler"), "scheduler", "Which one?"})
	p.stop(t)
	before := d.ok(t, "feedback", p.ReviewID, "--json")
	checkArtifactUpgrade(t, d, 4)
	if d.ok(t, "feedback", p.ReviewID, "--json") != before {
		t.Fatal("v5 changed prior feedback")
	}
}

func grantedMCP(t *testing.T, d draft, file, asset string, extra ...string) *mcpClient {
	t.Helper()
	args := []string{"mcp", file, "--as", "host", "--role", "commenter", "--asset", asset}
	in, next := d.stream(t, append(args, extra...)...)
	c := &mcpClient{in: in, next: next}
	c.initialize(t)
	return c
}

func regionChoice(t *testing.T, image artifactChoice, left int) artifactChoice {
	t.Helper()
	// JSON numbers are float64 when decoded into params. Normalize the new
	// rectangle the same way before comparing it with a reopened thread.
	image.Target = decode[params](t, remoteJSON(t, params{
		"kind": "region", "artifact": image.Target["artifact"], "image": image.Image,
		"rect": params{"x": left, "y": 0, "width": 5000, "height": 5000},
	}))
	return image
}

func TestArtifactWrappedImages(t *testing.T) {
	const first = "![First:\n    - Running\n    - Retrying](panel.svg)"
	const second = "![Second](panel.svg)"
	const primary = "<!-- id: first -->\n"
	const backup = "<!-- id: second -->\n[" + second + "](details.md)\n\n"
	const source = primary + first + "\n\n" + backup
	d := newDraft(t, source)
	d.writeFixture(t, "panel.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="40" height="20"/></svg>`)
	bot := grantedMCP(t, d, path, "panel.svg")
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--asset", "panel.svg", "--json"))
	bare := choice(t, source, view.Artifacts, "image", first)
	linked := choice(t, source, view.Artifacts, "image", second)
	if source[bare.Start:bare.End] != first || source[linked.Start:linked.End] != second || reflect.DeepEqual(bare.Target, linked.Target) {
		t.Fatalf("wrong image choices: %+v", view.Artifacts)
	}
	region := regionChoice(t, bare, 5000)
	opened := decode[artifactResult](t, bot.call(t, "comment", view.comment(region, "Top right?")))
	view.DocumentID = opened.DocumentID
	whole := decode[artifactResult](t, bot.call(t, "comment", view.comment(linked, "Second panel?"))).Thread

	check := func(regionState, wholeState string) {
		t.Helper()
		got := decode[artifactResult](t, d.ok(t, "threads", path, "--asset", "panel.svg", "--json")).Threads
		if len(got) != 2 || got[0].ID != opened.Thread.ID || got[1].ID != whole.ID {
			t.Fatalf("lost image discussions: %+v", got)
		}
		got[0].original(t, region, source, view.Revision)
		got[1].original(t, linked, source, view.Revision)
		start := strings.Index(d.source, first)
		got[0].Location.check(t, regionState, start, start+len(first))
		start = strings.Index(d.source, second)
		got[1].Location.check(t, wholeState, start, start+len(second))
	}
	check("attached", "attached")
	const moved = "# Café\n\n" + backup + primary + "[" + first + "](details.md)\n\n"
	d.edit(t, moved)
	check("attached", "attached")
	d.edit(t, moved+primary+"**["+first+"](other.md)**\n")
	check("ambiguous", "attached")
	// Making the originals headings must not transfer either discussion
	// to a copy that still uses paragraphs.
	const headings = primary + "[" + first + "](details.md)\n---\n\n<!-- id: second -->\n## " + second + "\n\n"
	d.edit(t, headings+source)
	check("ambiguous", "ambiguous")
	d.edit(t, headings)
	check("attached", "attached")
	d.edit(t, "["+first+"](details.md)\n\n"+second)
	anonymous := decode[artifactListing](t, bot.call(t, "artifacts", params{}))
	if len(anonymous.Artifacts) != 2 || anonymous.Artifacts[0].Target != nil || anonymous.Artifacts[1].Target != nil {
		t.Fatalf("selected between anonymous copies: %+v", anonymous.Artifacts)
	}
	d.edit(t, source)
	check("attached", "attached")
}

func TestArtifactGuide(t *testing.T) {
	const wire = "img/queue.svg"
	guide := draft{dir: "../docs/examples"}
	d := newDraft(t, guide.contents(t, "queue.md"))
	if err := os.Mkdir(filepath.Join(d.dir, "img"), 0700); err != nil {
		t.Fatal(err)
	}
	data := guide.contents(t, wire)
	d.writeFixture(t, wire, data)
	cli := d.ok(t, "artifacts", path, "--asset", wire, "--json")
	bot := grantedMCP(t, d, path, wire)
	tools := bot.call(t, "artifacts", params{})
	exclude(t, tools, "data:image/", "<svg")
	view := decode[artifactListing](t, cli)
	want := decode[params](t, cli)
	if want["document_id"] != "" || view.Path != path || view.Revision == "" {
		t.Fatal("CLI did not expose the uninitialized design binding")
	}
	// The CLI echoes its argument; stdio MCP pins the absolute launch path.
	want["path"] = filepath.Join(d.dir, path)
	if !reflect.DeepEqual(want, decode[params](t, tools)) {
		t.Fatal("CLI and local MCP did not expose the same fresh design")
	}
	flow := choice(t, d.source, view.Artifacts, "flowchart", "%% id: verify")
	sequence := choice(t, d.source, view.Artifacts, "sequence", "%% id: claims")
	image := choice(t, d.source, view.Artifacts, "image", wire)
	if image.Image["path"] != wire || image.Image["sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(data))) {
		t.Fatalf("wireframe evidence did not match original file: %v", image.Image)
	}
	region := regionChoice(t, image, 5000)
	d.reject(t, view.args(t, region, "No local grant")...)
	bot.denied(t, "comment", view.comment(regionChoice(t, image, 5001), "Clipped"))
	bot.denied(t, "artifacts", params{"asset": wire})
	d.absentLocal(t, path+".doct.json")
	choices := []artifactChoice{
		region, flow, choice(t, d.source, flow.Elements, "edge", "A[Check] --> B[Check]"),
		choice(t, d.source, sequence.Elements, "participant", "participant W as Worker"), image,
	}
	var ids []string
	for i, c := range choices {
		body := fmt.Sprintf("Explain step %d", i)
		var out string
		if i%2 == 0 {
			out = d.ok(t, append(view.args(t, c, body), "--asset", wire)...)
		} else {
			out = bot.call(t, "comment", view.comment(c, body))
		}
		posted := decode[artifactResult](t, out)
		posted.Thread.original(t, c, d.source, view.Revision)
		ids = append(ids, posted.Thread.ID)
		if i == 0 {
			view.DocumentID = posted.DocumentID
		}
	}
	// Reopen the same review, without inheriting the first process's grants.
	cursor := decode[delta](t, bot.call(t, "changes", params{})).Cursor
	reader := d.mcp(t, "host", "commenter")
	update := decode[delta](t, reader.call(t, "changes", params{"since": cursor}))
	if update.Revision != view.Revision || len(update.Sections) != 0 || len(update.Threads) != 1 || update.Threads[0].ID != ids[0] {
		t.Fatalf("lost grant should only change the region: %+v", update)
	}
	update.Threads[0].unplaced(t, "detached")
	verified := decode[artifactResult](t, d.ok(t, "threads", path, "--asset", wire, "--json"))
	if len(verified.Threads) != len(choices) {
		t.Fatalf("lost discussions: %v", verified.Threads)
	}
	for i, id := range ids {
		c := choices[i]
		got := decode[artifactResult](t, reader.call(t, "thread", params{"id": id})).Thread
		if got.ID != id || verified.Threads[i].ID != id {
			t.Fatalf("reopened wrong thread for %s", id)
		}
		got.original(t, c, d.source, view.Revision)
		verified.Threads[i].original(t, c, d.source, view.Revision)
		verified.Threads[i].Location.check(t, "attached", c.Start, c.End)
		if i == 0 {
			got.Location.check(t, "detached", 0, 0)
		} else {
			got.Location.check(t, "attached", c.Start, c.End)
		}
	}
	if d.contents(t, path) != d.source || d.contents(t, wire) != data {
		t.Fatal("discussion changed the design")
	}
}

type artifactFeedback struct {
	Cursor int
	Events []struct {
		Revision     string
		SubmissionID string `json:"submission_id"`
		Comments     []struct {
			hostComment
			Target          params
			CurrentRevision string `json:"current_revision"`
			CurrentQuote    string `json:"current_quote"`
			Location        artifactLocation
		}
	}
}

func TestArtifactFeedbackRoundTrip(t *testing.T) {
	const wire = "screen.png"
	const source = flowSource + "\n![Screen](screen.png)\n"
	const submission = "mixed-questions-01"
	d := sessionProject(t)
	d.edit(t, source)
	pixels := planPNG(t, 8)
	d.writeFixture(t, wire, pixels)
	p := startPresentation(t, d, "", "present", path, "--asset", wire)
	view := decode[artifactListing](t, d.ok(t, "artifacts", p.URL, "--json"))
	flow := choice(t, source, view.Artifacts, "flowchart", "jobs")
	edge := choice(t, source, flow.Elements, "edge", "|yes|")
	image := choice(t, source, view.Artifacts, "image", wire)
	left, right := regionChoice(t, image, 0), regionChoice(t, image, 5000)
	text := artifactChoice{Start: edge.Start, End: edge.End}
	items := []artifactChoice{text, edge, right, left}
	comments := make([]params, len(items))
	for i, c := range items {
		comments[i] = params{"quote": source[c.Start:c.End], "start": c.Start, "body": "What happens here?"}
		if c.Target != nil {
			comments[i]["target"] = c.Target
		}
	}
	batch := p.batch(submission, "Jo", "Review these together", false)
	batch["comments"] = comments
	const sidecar = path + ".doct.json"
	before := d.contents(t, sidecar)
	comments[3]["target"] = edge.Target // valid key and quote separately, wrong pair
	p.request(t, "/api/review", batch, 400)
	if d.contents(t, sidecar) != before {
		t.Fatal("bad final target published a partial batch")
	}
	comments[3]["target"] = left.Target
	send := func() presentationReceipt {
		t.Helper()
		return decode[presentationReceipt](t, p.request(t, "/api/review", batch, 200))
	}
	r := send()
	if len(r.ThreadIDs) != len(items) || r.Cursor != 1 || r.SubmissionID != submission {
		t.Fatalf("wrong mixed receipt: %+v", r)
	}
	before = d.contents(t, sidecar)
	comments[3]["target"] = right.Target
	p.request(t, "/api/review", batch, 409)
	comments[3]["target"] = left.Target
	poll := func(granted bool) string {
		t.Helper()
		args := []string{"feedback", p.ReviewID, "--json"}
		if granted {
			args = append(args, "--asset", wire)
		}
		out := d.ok(t, args...)
		exclude(t, out, "target_digest", "data:image/")
		return out
	}
	check := func(out, current, regionState string) artifactFeedback {
		t.Helper()
		feed := decode[artifactFeedback](t, out)
		if feed.Cursor != 1 || len(feed.Events) != 1 || feed.Events[0].SubmissionID != submission || feed.Events[0].Revision != p.Revision || len(feed.Events[0].Comments) != len(items) {
			t.Fatalf("lost delivery: %s", out)
		}
		for i, got := range feed.Events[0].Comments {
			c := items[i]
			quote := source[c.Start:c.End]
			if got.ThreadID != r.ThreadIDs[i] || got.MessageID == "" || got.Start != c.Start || got.End != c.End || got.Quote != quote || !reflect.DeepEqual(got.Target, c.Target) {
				t.Fatalf("lost original feedback at %d: %+v", i, got)
			}
			if i == 0 {
				continue
			}
			state := "attached"
			if i >= 2 {
				state = regionState
			}
			start := strings.Index(d.source, quote)
			got.Location.check(t, state, start, start+len(quote))
			if got.CurrentRevision != current || got.Stale != (current != p.Revision || state != "attached") || state == "attached" && got.CurrentQuote != quote {
				t.Fatalf("wrong current placement at %d: %+v", i, got)
			}
		}
		return feed
	}
	unverified := check(poll(false), p.Revision, "detached")
	initial := poll(true)
	check(initial, p.Revision, "attached")
	host := grantedMCP(t, d, p.Path, wire, "--review", p.ReviewID)
	host.denied(t, "feedback", params{"asset": wire})
	checkHostJSON(t, host.call(t, "feedback", params{}), decode[params](t, initial))
	d.writeFixture(t, wire, planPNG(t, 9))
	changed := check(poll(true), p.Revision, "detached")
	if changed.Events[0].Comments[2].Location.Reason == unverified.Events[0].Comments[2].Location.Reason {
		t.Fatal("replacement and missing grant were indistinguishable")
	}
	// Both running processes still have the old admitted snapshot.
	checkHostJSON(t, host.call(t, "feedback", params{}), decode[params](t, initial))
	live := decode[artifactResult](t, d.ok(t, "thread", p.URL, r.ThreadIDs[2], "--json")).Thread
	live.Location.check(t, "attached", image.Start, image.End)
	view.Path = path
	d.reject(t, append(view.args(t, right, "Old bytes"), "--asset", wire)...)
	d.writeFixture(t, wire, pixels)
	d.edit(t, "# New context\n\n"+source)
	if !reflect.DeepEqual(send(), r) || d.contents(t, sidecar) != before {
		t.Fatal("rejected, stale or replayed intent changed the review")
	}
	p.stop(t)
	current := d.json(t, "read", "--json", path).Revision
	check(poll(true), current, "attached")
	id := r.ThreadIDs[2]
	detail := func() thread {
		return decode[response](t, host.call(t, "thread", params{"id": id})).Thread
	}
	answer := params{"id": id, "revision": current, "guard": detail().control(t, id).Guard, "body": "Upper right"}
	d.ok(t, "reply", path, id, "--body", "Please clarify")
	host.denied(t, "reply", answer)
	answer["guard"] = detail().control(t, id).Guard
	host.call(t, "reply", answer)
	check(host.call(t, "feedback", params{}), current, "attached")
	d.ok(t, "pack", path, "--with-discussions", "--asset", wire, "-o", "design.doct")
	d.ok(t, "unpack", "design.doct", "-o", "copy")
	copyDraft := draft{dir: filepath.Join(d.dir, "copy")}
	copyDraft.json(t, "thread", path, id, "--json").Thread.unplaced(t, "detached")
	back := decode[artifactResult](t, copyDraft.ok(t, "thread", path, id, "--asset", wire, "--json")).Thread
	back.original(t, right, source, p.Revision)
	start := strings.Index(d.source, back.Anchor.Quote)
	back.Location.check(t, "attached", start, start+len(back.Anchor.Quote))
	if len(back.Messages) != 3 || back.Messages[2].Body != "Upper right" || !slices.Equal(back.Messages, detail().Messages) || copyDraft.contents(t, path) != d.source {
		t.Fatal("archive changed the conversation or the source")
	}
}

func TestArtifactWorkspaceBinding(t *testing.T) {
	p := newLocalProject(t)
	const source = flowSource + "\n![Mock](screen.png)\n"
	for _, name := range []string{localDesign, localPlan} {
		p.writeFixture(t, name, source)
	}
	p.writeFixture(t, "design/screen.png", planPNG(t, 2))
	view := decode[artifactListing](t, p.ok(t, "artifacts", localDesign, "--asset", "screen.png", "--json"))
	region := regionChoice(t, choice(t, source, view.Artifacts, "image", "screen.png"), 5000)
	saved := decode[artifactResult](t, p.ok(t, append(view.args(t, region, "Check the button"), "--asset", "screen.png")...))
	before := p.contents(t, localPlan+".doct.json")
	p.setStorage(t, "project")
	p.move(t, p.plan, localPlan, "project")
	p.move(t, p.design, localDesign, "project")
	bot := p.tools(t, p.design, "commenter", localPlan, p.plan)
	bot.denied(t, "artifacts", params{"document_id": p.plan})
	scoped := decode[artifactListing](t, bot.call(t, "artifacts", params{"document_id": p.design}))
	cli := decode[artifactListing](t, p.ok(t, "workspace", ".", "doc", p.design, "artifacts", "--json"))
	if !reflect.DeepEqual(scoped, cli) || scoped.DocumentID != p.design || scoped.Path != localDesign || choice(t, source, scoped.Artifacts, "image", "screen.png").Image != nil {
		t.Fatal("workspace discovery lost scope or exposed an ungranted image")
	}
	th := decode[artifactResult](t, bot.call(t, "thread", params{"document_id": p.design, "id": saved.Thread.ID})).Thread
	th.original(t, region, source, view.Revision)
	th.Location.check(t, "detached", 0, 0)
	bot.denied(t, "comment", params{"document_id": p.design, "target": region.Target, "body": "No grant", "revision": scoped.Revision})
	flow := choice(t, source, scoped.Artifacts, "flowchart", "jobs")
	args := params{"document_id": p.plan, "target": flow.Target, "body": "Why?", "revision": scoped.Revision}
	bot.denied(t, "comment", args)
	args["document_id"] = p.design
	posted := decode[artifactResult](t, bot.call(t, "comment", args)).Thread
	posted.original(t, flow, source, view.Revision)
	p.doc(t, p.design, "reply", posted.ID, "--body", "For clarity")
	p.setStorage(t, "adjacent")
	p.move(t, p.plan, localPlan, "adjacent")
	p.move(t, p.design, localDesign, "adjacent")
	after := decode[artifactResult](t, p.ok(t, "thread", localDesign, posted.ID, "--json")).Thread
	after.original(t, flow, source, view.Revision)
	if len(after.Messages) != 2 || after.Messages[1].Body != "For clarity" || p.contents(t, localPlan+".doct.json") != before {
		t.Fatal("lost reply or changed the identical out-of-scope document")
	}
}
