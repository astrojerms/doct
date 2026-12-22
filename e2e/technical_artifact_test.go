package e2e

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTechnicalArtifactEvidenceAcrossCLIAndMCP(t *testing.T) {
	fixture := draft{dir: "../docs/examples"}
	source := strings.ReplaceAll("# Café 🧰\n\n"+fixture.contents(t, "architecture-review.md"), "\n", "\r\n")
	d := newDraft(t, source)
	listing := func() artifactListing { return decode[artifactListing](t, d.ok(t, "artifacts", path, "--json")) }
	view := listing()
	bot := d.mcp(t, "technical-reviewer", "commenter")
	cli := decode[params](t, d.ok(t, "artifacts", path, "--json"))
	cli["path"] = filepath.Join(d.dir, path)
	if mcp := decode[params](t, bot.call(t, "artifacts", params{})); !reflect.DeepEqual(cli, mcp) {
		t.Fatalf("CLI and MCP disagree on discovery:\nCLI: %+v\nMCP: %+v", cli, mcp)
	}
	d.absentLocal(t, path+".doct.json")

	find := func(fence, kind, statement string) artifactChoice {
		t.Helper()
		parent := choice(t, source, view.Artifacts, "code", fence)
		return choice(t, source, parent.Elements, kind, statement)
	}
	whole := choice(t, source, view.Artifacts, "code", "```d2")
	opened := decode[artifactResult](t, d.ok(t, view.args(t, whole, "Can we simplify this design?")...))
	opened.Thread.original(t, whole, source, view.Revision)
	version := func() int { return decode[struct{ Version int }](t, d.contents(t, path+".doct.json")).Version }
	if got := version(); got != 5 {
		t.Fatalf("whole-fence discussion changed legacy format: %d", got)
	}
	view.DocumentID = opened.DocumentID
	choices := []artifactChoice{
		find("```d2", "d2-node", "worker: Worker"),
		find("```d2", "d2-edge", "worker -> cache: Lookup"),
		find("```math", "equation", `\sqrt`),
		find("```chart-csv", "chart-value", "miss,Cache miss,28"),
		find("```chart-json", "chart-value", `"tail"`),
		find("```openapi", "api-operation", `"post"`),
		find("```openapi", "api-request-example", `"job": 42`),
		find("```openapi", "api-response-example", `"cacheHit"`),
	}
	var threads []artifactThread
	for i, c := range choices {
		body := fmt.Sprintf("How should we interpret choice %d?", i+1)
		var out string
		if i%2 == 0 {
			out = bot.call(t, "comment", view.comment(c, body))
		} else {
			out = d.ok(t, view.args(t, c, body)...)
		}
		th := decode[artifactResult](t, out).Thread
		th.original(t, c, source, view.Revision)
		th.Location.check(t, "attached", c.Start, c.End)
		threads = append(threads, th)
	}
	if got := version(); got != 9 {
		t.Fatalf("first technical member should require format 9, got %d", got)
	}

	moved := "# Updated plan\r\n\r\n" + strings.Replace(source, "hit,Cache hit,12\r\nmiss,Cache miss,28", "miss,Cache miss,28\r\nhit,Cache hit,12", 1)
	d.edit(t, moved)
	for _, original := range threads {
		fromMCP := decode[artifactResult](t, bot.call(t, "thread", params{"id": original.ID})).Thread
		fromCLI := decode[artifactResult](t, d.ok(t, "thread", path, original.ID, "--json")).Thread
		if fromMCP.Anchor != original.Anchor || fromCLI.Anchor != original.Anchor ||
			!reflect.DeepEqual(fromMCP.Target, original.Target) || !reflect.DeepEqual(fromCLI.Target, original.Target) ||
			!reflect.DeepEqual(fromMCP.Location, fromCLI.Location) {
			t.Fatalf("moving changed original evidence for %s: %+v / %+v", original.ID, fromMCP, fromCLI)
		}
		start := strings.Index(moved, original.Anchor.Quote)
		fromMCP.Location.check(t, "attached", start, start+len(original.Anchor.Quote))
	}

	d.edit(t, strings.Replace(moved, "miss,Cache miss,28", "miss,Cache miss,28\r\nmiss,Other,9", 1))
	duplicate := decode[artifactResult](t, bot.call(t, "thread", params{"id": threads[3].ID})).Thread
	duplicate.Location.check(t, "ambiguous", 0, 0)
	duplicate.original(t, choices[3], source, view.Revision)
	d.edit(t, strings.Replace(moved, threads[2].Anchor.Quote, "", 1))
	missing := decode[artifactResult](t, d.ok(t, "thread", path, threads[2].ID, "--json")).Thread
	missing.Location.check(t, "detached", 0, 0)
	missing.original(t, choices[2], source, view.Revision)
}
