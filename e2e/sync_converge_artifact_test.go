//go:build linux || darwin

package e2e

import (
	"reflect"
	"strings"
	"testing"
)

func TestSyncConvergeArtifactIdentity(t *testing.T) {
	isolatePresentation(t)
	const statement = "A[Run] --> B[Run] --> C"
	const diagram = flowStart + statement + "\n```\n\n"
	const panel = "<!-- id: panel -->\n![Sketch](panel.svg)\n\n"
	const pixels = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="40" height="20"/></svg>`
	hub := newDraft(t, diagram+panel)
	hub.writeFixture(t, "panel.svg", pixels)
	hub.ok(t, "init", path)
	view := decode[artifactListing](t, hub.ok(t, "artifacts", path, "--asset", "panel.svg", "--json"))
	image := choice(t, hub.source, view.Artifacts, "image", "panel.svg")
	var regions []artifactThread
	for _, left := range []int{0, 5000} {
		args := view.args(t, regionChoice(t, image, left), "Which action?")
		regions = append(regions, decode[artifactResult](t, hub.ok(t, append(args, "--asset", "panel.svg")...)).Thread)
	}
	copies := []convergeResult{checkoutConverge(t, hub, "Ada"), checkoutConverge(t, hub, "Bo")}
	var posted []artifactThread
	var answers []message
	for i, c := range copies {
		d := c.local()
		d.absentLocal(t, "panel.svg")
		listing := decode[artifactListing](t, d.ok(t, "artifacts", path, "--json"))
		drawing := choice(t, hub.source, listing.Artifacts, "flowchart", "jobs")
		var edges []artifactChoice
		for _, el := range drawing.Elements {
			if el.Kind == "edge" {
				edges = append(edges, el)
			}
		}
		if len(edges) != 2 || reflect.DeepEqual(edges[0].Target, edges[1].Target) {
			t.Fatalf("missing distinct edges: %+v", edges)
		}
		args := listing.args(t, edges[i], "Explain this transition")
		th := decode[artifactResult](t, d.ok(t, append(args, "--author", []string{"Ada", "Bo"}[i])...)).Thread
		th.original(t, edges[i], hub.source, view.Revision)
		posted = append(posted, th)
		// Deliberately use the same display name and body, but two real posts.
		got := d.json(t, "reply", path, regions[1].ID, "--author", "Reviewer", "--body", "Agreed", "--json").Thread
		answers = append(answers, got.Messages[1])
	}
	if posted[0].Anchor != posted[1].Anchor {
		t.Fatal("edge selections did not share one source statement")
	}
	ada, bo := copies[0].local(), copies[1].local()
	bo.writeFixture(t, "panel.svg", pixels) // File existence alone isn't a grant.
	hub.edit(t, panel+diagram)
	copies[0].reconnect(t)
	copies[1].reconnect(t)
	copies[0].reconnect(t)
	ada.absentLocal(t, "panel.svg")
	for _, d := range []draft{hub, ada, bo} {
		got := decode[artifactResult](t, d.ok(t, "threads", path, "--json"))
		if d.contents(t, path) != hub.source || len(got.Threads) != 4 || got.DocumentID != view.DocumentID {
			t.Fatalf("lost artifact discussions: %+v", got)
		}
		for i, want := range regions {
			th := got.Threads[i]
			if th.ID != want.ID || !reflect.DeepEqual(th.Target, want.Target) || th.Anchor != want.Anchor {
				t.Fatalf("changed rectangle: %+v", th)
			}
			th.Location.check(t, "detached", 0, 0)
		}
		checkConvergedMessages(t, got.Threads[0].Messages, regions[0].Messages)
		checkConvergedMessages(t, got.Threads[1].Messages, regions[1].Messages, answers[:1], answers[1:])
		for _, want := range posted {
			th := decode[artifactResult](t, d.ok(t, "thread", path, want.ID, "--json")).Thread
			if th.ID != want.ID || th.Author != want.Author || th.Anchor != want.Anchor || !reflect.DeepEqual(th.Target, want.Target) {
				t.Fatalf("reassigned edge selection: %+v", th)
			}
			checkConvergedMessages(t, th.Messages, want.Messages)
			start := strings.Index(hub.source, statement)
			th.Location.check(t, "attached", start, start+len(statement))
		}
	}
	if len(hub.revisions(t).Entries) != 0 {
		t.Fatal("discussion-only updates added hub checkpoints")
	}
	hub.edit(t, hub.source+diagram)
	copies[0].reconnect(t)
	for _, th := range posted {
		ada.json(t, "thread", path, th.ID, "--json").Thread.unplaced(t, "ambiguous")
	}
}
