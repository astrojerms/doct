package revision

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/review"
)

func design(source string) Side {
	md := []byte(source)
	return Side{Markdown: md, Revision: sourceRevision(md), Images: []Image{}}
}

func compareDesigns(t *testing.T, before, after Side, threads ...review.Thread) Comparison {
	t.Helper()
	before.Selector, after.Selector = "first", "second"
	c, err := comparison(Meta{Path: "plan.md"}, before, after, &review.File{Threads: threads})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func discussion(t *testing.T, s Side, id, quote string) review.Thread {
	t.Helper()
	a, err := anchor.Select(s.Markdown, s.Revision, quote, nil)
	if err != nil {
		t.Fatal(err)
	}
	return review.Thread{ID: id, Status: "open", Anchor: a, OriginalQuote: quote}
}

func visualDiscussion(t *testing.T, s Side, target artifact.Target) review.Thread {
	t.Helper()
	a, err := artifact.Build("plan.md", s.Markdown, s.Assets).Select(target, s.Revision)
	if err != nil {
		t.Fatal(err)
	}
	return review.Thread{ID: target.Kind, Status: "open", Anchor: a, OriginalQuote: a.Quote, Target: target}
}

func TestComparisonCurrentSelectionAndPrivacy(t *testing.T) {
	first := design("Review the worker.\n")
	second := design("Café\n\nReview the worker.\n")
	th := discussion(t, first, "moved", "worker")
	th.Unhighlighted, th.Status = true, "resolved"
	th.OriginalQuote = "previous anchor"
	th.Messages = []review.Message{{Body: "private message"}}
	detached := discussion(t, design("unselected design"), "other", "unselected design")
	c := compareDesigns(t, first, second, th, detached, review.Thread{ID: "hidden thread", Deleted: true})
	if len(c.Placements) != 2 {
		t.Fatalf("wrong visible threads: %+v", c.Placements)
	}
	p := c.Placements[0]
	if p.ThreadID != th.ID || p.Status != "resolved" || !p.Unhighlighted || p.Change != "moved" || p.Quote != "worker" ||
		*p.After.Start != len("Café\n\nReview the ") || *p.Before.Start != len("Review the ") {
		t.Fatalf("incorrect projection: %+v", p)
	}
	if lost := c.Placements[1]; lost.Change != "detached" || lost.Before.Reason == "" || lost.After.End != nil {
		t.Fatalf("unexpected detached placement: %+v", lost)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private message", "previous anchor", "hidden thread", "unselected design"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("leaked %q in %s", private, data)
		}
	}
	dup := compareDesigns(t, first, design("Review the worker.\nReview the worker."), th).Placements[0]
	if dup.Change != "ambiguous" || dup.After.Start != nil || dup.After.Reason == "" {
		t.Fatalf("guessed a duplicate passage: %+v", dup)
	}
}

func TestComparisonDrawingMovesAndLostEdge(t *testing.T) {
	const head = "```mermaid\nflowchart LR\n%% id: dispatch\n"
	first := design(head + "A[Run] --> B[Run]\nB --> C\n```\n\n")
	second := design(head + "C --> A\nA[Run] --> D[Run]\nB[Waiting] --> C\n```\n\n")
	e := artifact.Build("plan.md", first.Markdown, nil).Entries()[0]
	var node, edge artifact.Target
	for _, m := range e.Elements {
		if m.Kind == "node" && m.Key == "B" {
			node = m.Target
		}
		if m.Kind == "edge" && strings.Contains(string(first.Markdown[m.Start:m.End]), "Run") {
			edge = m.Target
		}
	}
	n, r := visualDiscussion(t, first, node), visualDiscussion(t, first, edge)
	p := compareDesigns(t, first, second, n, r).Placements
	if p[0].Change != "moved" || p[1].Change != "lost" || p[1].After.Reason != "missing diagram element" {
		t.Fatalf("projected by quote or label: %+v", p)
	}
	if got := compareDesigns(t, second, first, r).Placements[0]; got.Change != "regained" {
		t.Fatalf("wrong reverse placement: %+v", got)
	}
	dup := design(string(first.Markdown) + string(second.Markdown))
	if got := compareDesigns(t, first, dup, n).Placements[0]; got.Change != "ambiguous" || got.After.Start != nil {
		t.Fatalf("guessed a parent: %+v", got)
	}
	if hidden := compareDesigns(t, design("old"), design("new"), n).Placements[0]; hidden.Kind != "node" || !hidden.Target.IsZero() || hidden.Quote != "" {
		t.Fatalf("exposed third design: %+v", hidden)
	}
}

func TestComparisonRegionEvidence(t *testing.T) {
	const md = "<!-- id: sketch -->\n![Plan](panel.svg)\n"
	picture := func(width int) Side {
		img, err := asset.Decode([]byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect width="%d" height="20"/></svg>`, width)))
		if err != nil {
			t.Fatal(err)
		}
		s := design(md)
		s.Images = []Image{{Path: "panel.svg", SHA256: img.SHA256()}}
		s.Assets = asset.Set{"panel.svg": img}
		return s
	}
	first, second := picture(40), picture(60)
	e := artifact.Build("plan.md", first.Markdown, first.Assets).Entries()[0]
	ref := visualDiscussion(t, first, e.Target)
	region := visualDiscussion(t, first, artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: artifact.Rect{Width: 5000, Height: 5000}})
	for _, tt := range []struct {
		after          Side
		change, reason string
	}{{second, "changed", "changed image bytes"}, {design(md), "unavailable", "unverified image"}} {
		c := compareDesigns(t, first, tt.after, ref, region)
		if len(c.Hunks) != 0 || len(c.ImageChanges) != 1 || c.ImageChanges[0].Change != tt.change || c.Placements[0].Change != "unchanged" ||
			c.Placements[1].Change != "lost" || c.Placements[1].After.Reason != tt.reason || c.Placements[1].After.Start != nil {
			t.Fatalf("expected %s: %+v, %+v", tt.reason, c.ImageChanges, c.Placements)
		}
		data, err := json.Marshal(c)
		if err != nil || strings.Contains(string(data), "data:image") || strings.Contains(string(data), `"markdown"`) {
			t.Fatalf("unexpected raw payload: %s, %v", data, err)
		}
	}
}

func TestComparisonReferenceInventory(t *testing.T) {
	first := design("![One][a] ![Two][a] ![Three](gone.png)\n\n[a]: panel.png\n")
	second := design("![Three](new.png) ![Two](panel.png) `![Example](ignored.png)`\n")
	changes := compareDesigns(t, first, second).ImageChanges
	if len(changes) != 3 || changes[0].Path != "gone.png" || changes[0].Change != "removed" || changes[1].Path != "new.png" || changes[1].Change != "added" ||
		changes[2].Path != "panel.png" || changes[2].Change != "unavailable" {
		t.Fatalf("incorrect reference changes: %+v", changes)
	}
}

func TestComparisonRetainsEvidenceBeyondInventory(t *testing.T) {
	var source strings.Builder
	for i := range 4100 {
		fmt.Fprintf(&source, "![Picture](p%d.png)\n\n", i)
	}
	source.WriteString("![Last](z.png)\n")
	before, after := design(source.String()), design("![Last](z.png)\n")
	after.Images = []Image{{Path: "z.png", SHA256: strings.Repeat("f", 64)}}
	c := compareDesigns(t, before, after)
	if !c.ImageChangesLimited {
		t.Fatal("missing inventory limit warning")
	}
	last := c.ImageChanges[len(c.ImageChanges)-1]
	if last.Path != "z.png" || last.Before != "unavailable" || last.After != after.Images[0].SHA256 || last.Change != "unavailable" {
		t.Fatalf("omitted reference mistaken for addition: %+v", last)
	}
}
