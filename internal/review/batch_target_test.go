package review

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/document"
)

// One text selection, two regions and two edges. Each pair shares all of
// start, quote and body, so swapping just the targets changes the intent.
func mixedBatch(t *testing.T, documentID string) (document.Snapshot, asset.Set, Submission) {
	t.Helper()
	const source = "Café\r\n\r\n![plan](private.svg)\r\n\r\n```mermaid\r\nflowchart LR\r\nA[Run] --> B[Run] --> C\r\n```\r\n"
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte(source)}
	image, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><rect width="20" height="10"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	images := asset.Set{"private.svg": image}
	entries := artifact.Build(doc.Path, doc.Markdown, images).Entries()
	if len(entries) != 2 || entries[0].Kind != "image" || entries[1].Kind != "flowchart" {
		t.Fatalf("expected a wireframe and diagram: %+v", entries)
	}
	picture := entries[0]
	comment := DraftComment{Start: picture.Start, Quote: source[picture.Start:picture.End], Body: "Question"}
	comments := []DraftComment{comment}
	for _, x := range []int{0, 5000} {
		comment.Target = artifact.Target{Kind: "region", Artifact: picture.Target.Artifact, Image: picture.Image,
			Rect: artifact.Rect{X: x, Width: 5000, Height: 10000}}
		comments = append(comments, comment)
	}
	for _, member := range entries[1].Elements {
		if member.Target.Kind == "edge" {
			comments = append(comments, DraftComment{Start: member.Start, Quote: source[member.Start:member.End], Body: "Branch?", Target: member.Target})
		}
	}
	if len(comments) != 5 || comments[3].Quote != comments[4].Quote || comments[3].Start != comments[4].Start {
		t.Fatalf("expected two edges in one statement: %+v", comments)
	}
	return doc, images, Submission{ReviewID: storageOther, DocumentID: documentID, Instance: "live", Revision: doc.Revision(),
		SubmissionID: storageSend, Author: "Jo", Note: "Covering both", Comments: comments}
}

func preambleSection(int) (string, int) { return "preamble", 0 }

func TestPresentationBatchMixedReplay(t *testing.T) {
	f := storedBatch(t)
	doc, images, req := mixedBatch(t, f.DocumentID)
	original := stateDigest(f.Deliveries[0])
	r, write, err := f.SubmitWithAssets(doc, req, preambleSection, images)
	if err != nil || !write || r.Cursor != 1 || len(r.ThreadIDs) != len(req.Comments) {
		t.Fatalf("submit: %+v, write=%v err=%v", r, write, err)
	}
	f = reloadDiscussion(t, f)
	if f.Version != 5 || len(f.Deliveries) != 2 || stateDigest(f.Deliveries[0]) != original {
		t.Fatal("mixed submission failed to preserve v4 history")
	}
	items := f.Deliveries[1].Items
	for i, c := range req.Comments {
		th, err := f.Find(r.ThreadIDs[i])
		if err != nil || th.Target != c.Target || th.Anchor.Revision != req.Revision || th.Anchor.Start != c.Start || th.OriginalQuote != c.Quote ||
			th.Messages[0].Body != c.Body || items[i].ThreadID != th.ID || items[i].MessageID != th.Messages[0].ID || items[i].Start != c.Start {
			t.Fatalf("item %d: wrong selection or opener: %+v %v", i, th, err)
		}
	}
	if items[0].TargetDigest != "" || items[1].TargetDigest == items[2].TargetDigest || items[3].TargetDigest == items[4].TargetDigest {
		t.Fatal("delivery did not distinguish the two regions, edges and text")
	}
	for name, change := range map[string]func([]DraftComment){
		"drop target":    func(c []DraftComment) { c[1].Target = artifact.Target{} },
		"resize":         func(c []DraftComment) { c[1].Target.Rect.Width-- },
		"replace pixels": func(c []DraftComment) { c[1].Target.Image.SHA256 = strings.Repeat("0", 64) },
		"swap regions":   func(c []DraftComment) { c[1].Target, c[2].Target = c[2].Target, c[1].Target },
		"swap edges":     func(c []DraftComment) { c[3].Target, c[4].Target = c[4].Target, c[3].Target },
	} {
		t.Run(name, func(t *testing.T) {
			other := req
			other.Comments = slices.Clone(req.Comments)
			change(other.Comments)
			rejectBatch(t, &f, doc, other, ErrSubmissionConflict)
		})
	}

	// Finish after an external edit, then retry without the original grants.
	doc.Markdown = []byte("revised")
	finish := req
	finish.Revision, finish.SubmissionID, finish.Note, finish.Comments, finish.Finish = doc.Revision(), "finish-123456789", "", nil, true
	if _, write, err := f.Submit(doc, finish, nil); err != nil || !write || f.Version != 5 {
		t.Fatalf("finish downgraded v5 or failed: %v", err)
	}
	f = reloadDiscussion(t, f)
	before := stateDigest(f)
	r.Instance, req.Instance = "resumed", "resumed"
	got, write, err := f.Submit(doc, req, nil)
	if err != nil || write || !reflect.DeepEqual(got, r) || stateDigest(f) != before {
		t.Fatalf("retry: got %+v, want %+v and unchanged review, write=%v err=%v", got, r, write, err)
	}
}

func TestPresentationBatchRejectsInvalidArtifactAtomically(t *testing.T) {
	f := NewFile()
	doc, images, req := mixedBatch(t, f.DocumentID)
	rejectBatch(t, &f, doc, req, ErrInvalidSubmission) // No image grant.
	for _, problem := range []string{"malformed", "stale image", "text subrange", "ambiguous image", "missing edge", "HTML"} {
		t.Run(problem, func(t *testing.T) {
			bad, source := req, doc
			bad.Comments = slices.Clone(req.Comments)
			switch problem {
			case "malformed":
				bad.Comments[2].Target.Rect.Width++
				if !errors.Is(bad.Validate(), ErrInvalidSubmission) {
					t.Fatal("accepted overflowing rectangle for transmission")
				}
			case "stale image":
				bad.Comments[2].Target.Image.SHA256 = strings.Repeat("0", 64)
			case "text subrange":
				c := &bad.Comments[4]
				c.Start++
				c.Quote = c.Quote[1:]
			case "ambiguous image":
				source.Markdown = []byte(string(doc.Markdown) + "\r\n" + req.Comments[1].Quote)
			case "missing edge":
				source.Markdown = []byte(strings.Replace(string(doc.Markdown), " --> C", " --> D", 1))
			case "HTML":
				source.Path = "plan.html"
			}
			bad.Revision = source.Revision()
			before := stateDigest(f)
			r, write, err := f.SubmitWithAssets(source, bad, func(int) (string, int) {
				t.Fatal("derived sections before validating all targets")
				return "", 0
			}, images)
			if !errors.Is(err, ErrInvalidSubmission) || write || !reflect.DeepEqual(r, Receipt{}) || stateDigest(f) != before {
				t.Fatalf("invalid batch: %+v write=%v err=%v", r, write, err)
			}
		})
	}
}

func TestPresentationBatchReplayRejectsRewrittenEvidence(t *testing.T) {
	f := NewFile()
	doc, images, req := mixedBatch(t, f.DocumentID)
	if _, _, err := f.SubmitWithAssets(doc, req, preambleSection, images); err != nil {
		t.Fatal(err)
	}
	// The replacement selection and its digest agree, but the operation ID
	// still carries the intent hash for a different rectangle.
	f.Threads[1].Target = f.Threads[2].Target
	items := f.Deliveries[0].Items
	items[1].TargetDigest = items[2].TargetDigest
	f = reloadDiscussion(t, f)
	before := stateDigest(f)
	r, write, err := f.Submit(doc, req, nil)
	if !errors.Is(err, ErrPublicationUncertain) || write || !reflect.DeepEqual(r, Receipt{}) || stateDigest(f) != before || strings.Contains(err.Error(), "private.svg") {
		t.Fatalf("expected uncertain replay without mutation or disclosure: %+v write=%v err=%v", r, write, err)
	}
}

func TestPresentationBatchV5Digest(t *testing.T) {
	doc := document.Snapshot{Path: "plan.md", Markdown: []byte("![plan](private.svg)")}
	intent := `{"review_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","document_id":"document","instance":"","revision":"` + doc.Revision() +
		`","submission_id":"send-0123456789_","author":"Jo","comments":[{"start":0,"quote":"![plan](private.svg)","body":"Why?",` +
		`"target":{"kind":"artifact","artifact":{"kind":"image","key":"` + digest([]byte("private.svg")) + `"}}}]}`
	var req Submission
	if err := json.Unmarshal([]byte(intent), &req); err != nil {
		t.Fatal(err)
	}
	f := NewFile()
	f.DocumentID, req.Instance = req.DocumentID, "live"
	req.Replies = []DraftReply{} // The omitted and empty lists encode identically.
	r, write, err := f.Submit(doc, req, preambleSection)
	if err != nil || !write || f.Version != 5 || f.Deliveries[0].Digest != digest([]byte(intent)) || r.ReplyIDs != nil {
		t.Fatalf("pre-v6 intent changed: %+v, write=%t, err=%v", r, write, err)
	}
	requireAbsent(t, storedDiscussion(t, f), `"replies"`)
}

func TestPresentationBatchV4Digest(t *testing.T) {
	// Pre-v5 normalized request bytes: an instance is not durable intent.
	const intent = `{"review_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","document_id":"document","instance":"","revision":"sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","submission_id":"send-0123456789_","author":"Jo","comments":[{"start":0,"quote":"abc","body":"Why?"}]}`
	var req Submission
	if err := json.Unmarshal([]byte(intent), &req); err != nil {
		t.Fatal(err)
	}
	f := NewFile()
	f.DocumentID, req.Instance = req.DocumentID, "live"
	doc := document.Snapshot{Markdown: []byte("abc")}
	if _, write, err := f.Submit(doc, req, preambleSection); err != nil || !write {
		t.Fatalf("submit: write=%v err=%v", write, err)
	}
	if f.Deliveries[0].Digest != digest([]byte(intent)) || f.Version != 4 {
		t.Fatal("text delivery no longer matches the v4 intent")
	}
	requireAbsent(t, storedDiscussion(t, f), `"target"`, `"target_digest"`)
}
