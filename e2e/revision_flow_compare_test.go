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

type revisionPlacement struct {
	ThreadID       string `json:"thread_id"`
	Change, Status string
	Unhighlighted  bool
	Before, After  artifactLocation
}

type revisionComparison struct {
	Before, After struct {
		Selector, Revision string
		Images             []revisionImage
	}
	Placements   []revisionPlacement
	Hunks        []struct{ Blocks []struct{ Kind, Text string } }
	ImageChanges []struct{ Path, Change, Before, After string } `json:"image_changes"`
}

func (c revisionComparison) placement(t *testing.T, id string) revisionPlacement {
	t.Helper()
	for _, p := range c.Placements {
		if p.ThreadID == id {
			return p
		}
	}
	t.Fatalf("missing placement %s in %+v", id, c.Placements)
	return revisionPlacement{}
}

func (d draft) compareVersions(t *testing.T, before, after string, flags ...string) revisionComparison {
	t.Helper()
	out := d.ok(t, append([]string{"compare", path, before, after, "--json"}, flags...)...)
	exclude(t, out, "data:image/", "iVBORw0KGgo")
	c := decode[revisionComparison](t, out)
	if c.Before.Selector != before || c.After.Selector != after {
		t.Fatalf("wrong versions: %s", out)
	}
	return c
}

func TestRevisionFlowCompare(t *testing.T) {
	const paragraph = "The scheduler always records its decision."
	// Move the surrounding passage intact so the text anchor can verify both sides.
	const passage = "Each job is assigned to a single worker.\n\n" + paragraph + "\n\nThe log is available to the next worker."
	const oldEdge, newEdge = "A -->|yes| B", "A -->|yes| A"
	const original = "# Café\n\n" + flowStart + "A[Run]\nB[Run]\n" + oldEdge + "\nA -->|no| B\n```\n\n" + passage + "\n"
	const moved = "# Rerouted\n\n" + passage + "\n\n" + flowStart + "B[Run]\nA[Run]\n" + newEdge + "\nA -->|no| B\n```\n"
	d := sessionProject(t)
	d.edit(t, original)
	d.ok(t, "init", path)
	first := d.checkpoint(t)
	view := decode[artifactListing](t, d.ok(t, "artifacts", path, "--json"))
	flow := choice(t, d.source, view.Artifacts, "flowchart", "jobs")
	comment := func(kind, statement string) string {
		t.Helper()
		c := choice(t, d.source, flow.Elements, kind, statement)
		return d.json(t, view.args(t, c, "Review this")...).Thread.ID
	}
	node, edge := comment("node", "A[Run]"), comment("edge", oldEdge)
	text := d.json(t, "comment", path, "--quote", paragraph, "--body", "Why always?", "--json").Thread.ID
	d.edit(t, moved)
	second := d.checkpoint(t)
	d.edit(t, moved+"\n"+flowStart+"X --> Y\n```\n")
	third := d.checkpoint(t)
	d.edit(t, "Different draft on disk")
	h := d.revisions(t)
	d.checkVersion(t, "current", h.Revision, d.source)
	for _, pair := range []struct {
		from, to                              revisionEntry
		before, after, removed, added, change string
	}{
		{first, second, original, moved, oldEdge, newEdge, "lost"},
		{second, first, moved, original, newEdge, oldEdge, "regained"},
	} {
		c := d.compareVersions(t, pair.from.ID, pair.to.ID)
		if c.Before.Revision != pair.from.Revision || c.After.Revision != pair.to.Revision {
			t.Fatalf("wrong comparison: %+v", c)
		}
		for id, quote := range map[string]string{node: "A[Run]", text: paragraph} {
			p := c.placement(t, id)
			if p.Change != "moved" {
				t.Fatalf("expected moved %s: %+v", quote, p)
			}
			start := strings.Index(pair.before, quote)
			p.Before.check(t, "attached", start, start+len(quote))
			start = strings.Index(pair.after, quote)
			p.After.check(t, "attached", start, start+len(quote))
		}
		p := c.placement(t, edge)
		if p.Change != pair.change {
			t.Fatalf("expected edge %s: %+v", pair.change, p)
		}
		attached, detached := p.Before, p.After
		if pair.change == "regained" {
			attached, detached = detached, attached
		}
		start := strings.Index(original, oldEdge)
		attached.check(t, "attached", start, start+len(oldEdge))
		detached.check(t, "detached", 0, 0)
		var added, removed strings.Builder
		for _, h := range c.Hunks {
			for _, b := range h.Blocks {
				switch b.Kind {
				case "add":
					added.WriteString(b.Text)
				case "remove":
					removed.WriteString(b.Text)
				}
			}
		}
		contains(t, added.String(), pair.added, strings.SplitN(pair.after, "\n", 2)[0])
		contains(t, removed.String(), pair.removed, strings.SplitN(pair.before, "\n", 2)[0])
		terminal := d.ok(t, "compare", path, pair.from.ID, pair.to.ID)
		contains(t, terminal, oldEdge, newEdge, "Café", "Rerouted", node, text, edge)
		exclude(t, terminal, "Different draft on disk")
	}
	ambiguous := d.compareVersions(t, first.ID, third.ID)
	for _, id := range []string{node, edge} {
		ambiguous.placement(t, id).After.check(t, "ambiguous", 0, 0)
	}
	if !reflect.DeepEqual(d.revisions(t), h) {
		t.Fatal("inspection retained an external edit")
	}
	d.check(t, true)
}

func TestRevisionFlowImages(t *testing.T) {
	const file = "panel.png"
	const source = "<!-- id: first -->\n![Map](panel.png)\n"
	d := sessionProject(t)
	d.edit(t, source)
	d.ok(t, "init", path)
	old, newer, latest := planPNG(t, 8), planPNG(t, 16), planPNG(t, 32)
	image := func(data string) revisionImage {
		return revisionImage{file, fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
	}
	d.writeFixture(t, file, old)
	d.writeFixture(t, "unused.png", latest)
	missing := d.checkpoint(t, "--asset", "unused.png")
	first := d.checkpoint(t, "--asset", file)
	bot := grantedMCP(t, d, path, file)
	view := decode[artifactListing](t, bot.call(t, "artifacts", params{}))
	panel := choice(t, source, view.Artifacts, "image", file)
	region := decode[response](t, bot.call(t, "comment", view.comment(regionChoice(t, panel, 0), "This corner?"))).Thread.ID
	whole := decode[response](t, bot.call(t, "comment", view.comment(panel, "Entire map"))).Thread.ID
	d.writeFixture(t, file, newer)
	second := d.checkpoint(t, "--asset", file)
	if len(missing.Images) != 0 || !slices.Equal(first.Images, []revisionImage{image(old)}) || !slices.Equal(second.Images, []revisionImage{image(newer)}) || first.ID == second.ID || first.Revision != second.Revision || first.Revision != d.json(t, "read", "--json", path).Revision {
		t.Fatalf("wrong image-only history: %+v", d.revisions(t))
	}
	h := d.revisions(t)
	sidecar := d.contents(t, path+".doct.json")
	fileInfo := func() os.FileInfo {
		t.Helper()
		info, err := os.Stat(filepath.Join(d.dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return info
	}
	original := fileInfo()
	noop := decode[restoreResult](t, d.ok(t, "restore", path, first.ID, "--asset", file, "--json"))
	contains(t, strings.ToLower(d.ok(t, "restore", path, first.ID, "--asset", file)), "image")
	if noop.State != "unchanged" || noop.Guard != "" || !os.SameFile(original, fileInfo()) ||
		d.contents(t, path) != source || d.contents(t, file) != newer || !reflect.DeepEqual(d.revisions(t), h) {
		t.Fatal("same Markdown offered a write or restored historical pixels")
	}
	gap := d.compareVersions(t, missing.ID, "current", "--asset", file)
	if len(gap.ImageChanges) != 1 || gap.ImageChanges[0].Change != "unavailable" || len(gap.Before.Images) != 0 || !slices.Equal(gap.After.Images, second.Images) {
		t.Fatalf("filled missing historical evidence from live images: %+v", gap)
	}
	if err := os.Remove(filepath.Join(d.dir, file)); err != nil {
		t.Fatal(err)
	}
	both := d.compareVersions(t, first.ID, second.ID)
	if len(both.Hunks) != 0 || len(both.ImageChanges) != 1 || both.ImageChanges[0].Path != file || both.ImageChanges[0].Change != "changed" || both.ImageChanges[0].Before != image(old).SHA256 || both.ImageChanges[0].After != image(newer).SHA256 {
		t.Fatalf("lost historical pixels: %+v", both)
	}
	contains(t, d.ok(t, "compare", path, first.ID, second.ID), file)
	ref, corner := both.placement(t, whole), both.placement(t, region)
	ref.Before.check(t, "attached", panel.Start, panel.End)
	ref.After.check(t, "attached", panel.Start, panel.End)
	corner.Before.check(t, "attached", panel.Start, panel.End)
	corner.After.check(t, "detached", 0, 0)
	unverified := gap.placement(t, region).Before
	unverified.check(t, "detached", 0, 0)
	if corner.Change != "lost" || corner.After.Reason == unverified.Reason {
		t.Fatal("missing and changed image evidence were indistinguishable")
	}

	d.writeFixture(t, file, newer)
	d.edit(t, "# Another map\n\n"+source)
	current := d.checkpoint(t, "--asset", file)
	before := d.revisions(t)
	original = fileInfo()
	pending := d.previewRestore(t, first.ID, "--asset", file)
	projected := pending.Comparison.placement(t, region)
	projected.After.check(t, "detached", 0, 0)
	if !slices.Equal(pending.Comparison.After.Images, current.Images) || projected.After.Reason != corner.After.Reason {
		t.Fatal("restore preview borrowed historical image evidence")
	}
	// Stop at preview. Neither a missing grant nor a changed image may reuse it.
	if !os.SameFile(original, fileInfo()) || !fileInfo().ModTime().Equal(stamp) ||
		d.contents(t, path) != d.source || d.contents(t, file) != newer ||
		d.contents(t, path+".doct.json") != sidecar || !reflect.DeepEqual(d.revisions(t), before) {
		t.Fatal("stopping at preview changed the design, review or history")
	}
	d.reject(t, "restore", path, first.ID, "--confirm", pending.Guard)
	d.writeFixture(t, file, latest)
	d.reject(t, "restore", path, first.ID, "--asset", file, "--confirm", pending.Guard)
	if d.contents(t, path) != d.source || d.contents(t, file) != latest || d.contents(t, path+".doct.json") != sidecar || !reflect.DeepEqual(d.revisions(t), before) {
		t.Fatal("preview or stale confirmation changed the design, review or history")
	}
	restored := d.confirmRestore(t, d.previewRestore(t, first.ID, "--asset", file), "--asset", file)
	entries := d.revisions(t).Entries
	if len(entries) != len(before.Entries)+2 || d.contents(t, path) != source || d.contents(t, file) != latest {
		t.Fatalf("lost image-only outgoing work: %+v", entries)
	}
	out := entries[len(entries)-2]
	if out.Kind != "before" || out.Revision != current.Revision || !slices.Equal(out.Images, []revisionImage{image(latest)}) || !slices.Equal(restored.Images, out.Images) {
		t.Fatalf("wrong grant recorded on restore: %+v, %+v", out, restored)
	}
}
