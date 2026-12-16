package review

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
)

func mergeRegions(t *testing.T, f *File) {
	t.Helper()
	const path = "img/plan.svg"
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte("![Plan](img/plan.svg)")}
	img, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="30"><rect width="20" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	images := asset.Set{path: img}
	entries := artifact.Build(doc.Path, doc.Markdown, images).Entries()
	if len(entries) != 1 || entries[0].Image.Path != path {
		t.Fatalf("missing verified image: %+v", entries)
	}
	e := entries[0]
	req := Submission{
		ReviewID: mergePresentationB, DocumentID: f.DocumentID, Revision: doc.Revision(), Instance: "live",
		SubmissionID: "region-submission", Author: "Sam",
	}
	for _, x := range []int{0, 5000} {
		target := artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image,
			Rect: artifact.Rect{X: x, Width: 5000, Height: 10000}}
		req.Comments = append(req.Comments, DraftComment{Quote: string(doc.Markdown), Body: "Which panel?", Target: target})
	}
	if _, ok, err := f.SubmitWithAssets(doc, req, func(int) (string, int) { return "preamble", 0 }, images); err != nil || !ok {
		t.Fatalf("submitting regions: %v, %v", ok, err)
	}
}

func TestMergeArtifactDeliveries(t *testing.T) {
	base := mergeExample(t)
	mergeSubmit(t, &base, mergePresentationA, "operation-number-1", "prior note")
	images, text := mergeSnapshot(t, base), mergeSnapshot(t, base)
	mergeRegions(t, &images)
	text.Threads[0].Messages = append(text.Threads[0].Messages, mergeReply("answer", 3))
	merged, _ := mergeBothWays(t, base, images, text, false)
	if merged.Version != 5 || !reflect.DeepEqual(merged.Threads[0], text.Threads[0]) ||
		!reflect.DeepEqual(merged.Threads[1:], images.Threads[1:]) || !reflect.DeepEqual(merged.Deliveries, images.Deliveries) {
		t.Fatal("merging an older review lost discussions or changed delivery order")
	}
	items := merged.Deliveries[1].Items
	if items[0].TargetDigest == "" || items[0].TargetDigest == items[1].TargetDigest {
		t.Fatal("different regions were not bound independently")
	}
	left, right := mergeSnapshot(t, merged), mergeSnapshot(t, merged)
	first, second := mergeReply("region-left", 4), mergeReply("region-right", 5)
	left.Threads[1].Messages = append(left.Threads[1].Messages, first)
	right.Threads[1].Messages = append(right.Threads[1].Messages, second)
	result, _ := mergeBothWays(t, merged, left, right, false)
	thread := result.Threads[1]
	if len(result.Threads) != 3 || thread.Target != images.Threads[1].Target || thread.Anchor != images.Threads[1].Anchor ||
		len(thread.Messages) != 3 || !sameMessage(thread.Messages[1], first) || !sameMessage(thread.Messages[2], second) {
		t.Fatal("replies did not reach the original region exactly once")
	}
}

func TestMergeRetiredRegions(t *testing.T) {
	base := NewFile()
	mergeRegions(t, &base)
	deleted := mergeSnapshot(t, base)
	for _, th := range deleted.Threads {
		mergeAction(t, &deleted, "edit", th.Messages[0].ID, "private correction")
		mergeAction(t, &deleted, "delete-thread", th.ID, "")
	}
	purged := mergeSnapshot(t, deleted)
	for _, th := range purged.Threads {
		mergeAction(t, &purged, "purge", th.ID, "")
	}
	for _, stripped := range []File{purged, deleted.SharingCopy()} {
		for _, older := range []File{base, deleted} {
			out, data := mergeBothWays(t, base, older, stripped, false)
			if out.Version != 5 || !reflect.DeepEqual(out.Deliveries, base.Deliveries) || len(out.Trash(Access{})) != 0 {
				t.Fatal("retirement lost delivery evidence or revived recovery")
			}
			for _, secret := range []string{"img/plan.svg", base.Threads[0].Target.Image.SHA256, "Which panel?", "private correction"} {
				if bytes.Contains(data, []byte(secret)) {
					t.Fatalf("merged retired discussion leaked %q", secret)
				}
			}
		}
	}
}

func TestMergeDifferentEdgesOnOneStatement(t *testing.T) {
	doc := document.Snapshot{Path: "graph.md", Markdown: []byte("```mermaid\nflowchart LR\nA --> B --> C\n```\n")}
	idx := artifact.Build(doc.Path, doc.Markdown, nil)
	var edges []artifact.Target
	for _, entry := range idx.Entries() {
		for _, el := range entry.Elements {
			if el.Target.Kind == "edge" {
				edges = append(edges, el.Target)
			}
		}
	}
	if len(edges) != 2 || edges[0] == edges[1] {
		t.Fatalf("expected two distinct edges: %+v", edges)
	}
	a, err := idx.Select(edges[0], doc.Revision())
	if err != nil {
		t.Fatal(err)
	}
	base := NewFile()
	thread, err := base.Add(a, "Sam", "Which direction?")
	if err != nil {
		t.Fatal(err)
	}
	base.Version, thread.Target = 5, edges[0]
	other := mergeSnapshot(t, base)
	other.Threads[0].Target = edges[1]
	mergeBothWays(t, base, other, other, true)
}

func TestMergeArtifactRewrites(t *testing.T) {
	base := NewFile()
	mergeRegions(t, &base)
	// Use ordinary discussions to test origin checks independently of the
	// additional submission evidence which would also reject a rewrite.
	base.Deliveries = nil
	for name, change := range map[string]func(*Thread){
		"rectangle": func(th *Thread) { th.Target.Rect.Width-- },
		"bytes": func(th *Thread) {
			th.Target.Image.SHA256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		},
		"revision": func(th *Thread) { th.Anchor.Revision = digest([]byte("new source")) },
		"offset":   func(th *Thread) { th.Anchor.Start++ },
		"text":     func(th *Thread) { th.Target = artifact.Target{} },
	} {
		t.Run(name, func(t *testing.T) {
			changed := mergeSnapshot(t, base)
			change(&changed.Threads[0])
			mergeBothWays(t, base, changed, base, true)
			mergeBothWays(t, base, changed, changed, true)
			mergeBothWays(t, changed, base, base, true)
			empty := File{Version: 1, DocumentID: base.DocumentID, Threads: []Thread{}}
			mergeBothWays(t, empty, changed, base, true)
			mergeAction(t, &changed, "delete-thread", changed.Threads[0].ID, "")
			mergeBothWays(t, base, changed, changed, true)
			stripped := changed.SharingCopy()
			mergeBothWays(t, base, stripped, stripped, true)
		})
	}
}
