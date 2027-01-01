//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
)

func TestPresentationStreamRechecksBlockedReplay(t *testing.T) {
	for _, change := range []string{"withdraw", "lose source"} {
		t.Run(change, func(t *testing.T) {
			presentationHome(t)
			l, err := presentation.Create("", strings.NewReader("worker"), "Title", "Presenter", true)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			for _, req := range []review.Submission{
				{SubmissionID: "first-submission", Note: "first", Comments: []review.DraftComment{{Quote: "worker", Body: "original"}}},
				{SubmissionID: "second-submission", Note: "second", Comments: []review.DraftComment{{Quote: "worker", Body: "private"}}},
				{SubmissionID: "finish-submission", Finish: true},
			} {
				err := l.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
					req.ReviewID, req.DocumentID, req.Revision = l.ReviewID, l.DocumentID, doc.Revision()
					req.Instance, req.Author = "live", "Jo"
					if req.Note == "second" {
						target := &f.Threads[0]
						req.Replies = []review.DraftReply{{ThreadID: target.ID, Guard: f.Project(review.Access{}).ThreadGuard(target), Body: "private reply"}}
					}
					_, write, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
					return write, err
				})
				if err != nil {
					t.Fatal(err)
				}
			}

			// Hold the first record mid-write, after projection but before
			// the stream can start disclosing the next record.
			r, w := io.Pipe()
			defer r.Close()
			go func() {
				out := presentationOutput{out: w, asJSON: true, wait: true}
				w.CloseWithError(out.stream(t.Context(), l))
			}()
			var first [1]byte
			if _, err := io.ReadFull(r, first[:]); err != nil {
				t.Fatal(err)
			}
			if change == "withdraw" {
				err = l.Store.UpdateChecked(nil, func(_ document.Snapshot, f *review.File) (bool, error) {
					for i := range f.Threads {
						controls := f.Controls(&f.Threads[i], review.Access{})
						c := controls[len(controls)-1]
						if _, err := f.Manage("delete", c.ID, c.Guard, "", "", review.Access{}); err != nil {
							return false, err
						}
					}
					return true, nil
				})
			} else {
				err = os.Remove(l.Path)
			}
			if err != nil {
				t.Fatal(err)
			}
			dec := json.NewDecoder(io.MultiReader(bytes.NewReader(first[:]), r))
			var event presentation.Event
			if err := dec.Decode(&event); err != nil || event.Cursor != 1 {
				t.Fatalf("first event: %+v, %v", event, err)
			}
			err = dec.Decode(&event)
			if change == "lose source" {
				if err == nil || errors.Is(err, io.EOF) {
					t.Fatalf("lost binding: %+v, %v", event, err)
				}
				return
			}
			if err != nil || event.Cursor != 2 || event.Note != "second" || len(event.Comments) != 0 || len(event.Replies) != 0 {
				t.Fatalf("withdrawn opener or reply: %+v, %v", event, err)
			}
			if err := dec.Decode(&event); err != nil || event.Cursor != 3 || event.Event != "review.finished" {
				t.Fatalf("finish: %+v, %v", event, err)
			}
			if err := dec.Decode(&event); err != io.EOF {
				t.Fatalf("after finish: %+v, %v", event, err)
			}
		})
	}
}

func TestHTMLArtifactCLIEvidence(t *testing.T) {
	home := presentationHome(t)
	t.Setenv("DOCT_AUTHOR", "Jo")
	const prefix = "<p>Café</p>\r\n"
	const original = `<table data-doct-artifact="cost"><tr><th>Estimate</th><td>5</td></tr></table>`
	const moved = `<table data-doct-artifact="cost"><tr><th>Estimate</th><td>8</td></tr></table>`
	const newPrefix = "<h1>Résumé</h1>\r\n" + prefix
	path := filepath.Join(home, "plan.html")
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(prefix + original)
	host, err := presentation.Create(path, nil, "Review estimates", "Host", false)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	v := artifactList(t, "artifacts", path)
	target := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "html-table", Key: "id:cost"}}
	if v.DocumentID != host.DocumentID || len(v.Artifacts) != 1 || v.Artifacts[0].Target != target ||
		v.Artifacts[0].Start != len(prefix) || v.Artifacts[0].End != len(prefix+original) {
		t.Fatalf("wrong CLI inventory: %+v", v)
	}
	plain := discussionResult(t, "comment", path, "--quote", "Café", "--body=Plain comment")
	if plain.Thread == nil || !plain.Thread.Target.IsZero() {
		t.Fatalf("ordinary HTML text comment changed: %+v", plain)
	}
	if f, err := review.Load(path); err != nil || f.Version != 1 {
		t.Fatalf("discovering HTML artifacts or commenting on text changed the storage version: %+v, %v", f, err)
	}
	var receipt review.Receipt
	if err := host.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
		req := review.Submission{
			ReviewID: host.ReviewID, DocumentID: host.DocumentID, Instance: "live", Revision: v.Revision,
			SubmissionID: "estimates-review", Author: "Jo",
			Comments: []review.DraftComment{{Target: target, Quote: original, Start: len(prefix), Body: "Whole estimate"}},
		}
		r, wrote, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		receipt = r
		return wrote, err
	}); err != nil {
		t.Fatal(err)
	}
	id := receipt.ThreadIDs[0]
	for _, tc := range []struct {
		source, state, quote string
		start                int
	}{
		{prefix + original, "attached", original, len(prefix)},
		{newPrefix + moved, "attached", moved, len(newPrefix)},
		{original + moved, "ambiguous", "", 0},
		{prefix + `<pre data-doct-artifact="cost">Estimate</pre>`, "detached", "", 0},
		{prefix + strings.Replace(original, `="cost"`, `="other"`, 1), "detached", "", 0},
	} {
		write(tc.source)
		th := discussionResult(t, "thread", path, id)
		raw := invoke(t, "feedback", host.ReviewID, "--json")
		var page presentation.Page
		if err := json.Unmarshal([]byte(raw), &page); err != nil || len(page.Events) != 1 || len(page.Events[0].Comments) != 1 {
			t.Fatalf("wrong CLI delivery: %s, %v", raw, err)
		}
		event := page.Events[0]
		c := event.Comments[0]
		if th.Thread == nil || th.Thread.ID != id || c.ThreadID != id || c.MessageID != th.Thread.Messages[0].ID ||
			c.Body != "Whole estimate" || event.Revision != v.Revision || c.CurrentRevision != th.Revision ||
			c.Start != len(prefix) || c.End != len(prefix+original) || c.Quote != original ||
			th.Thread.OriginalQuote != original || th.Thread.Anchor.Quote != original || th.Thread.Anchor.Revision != v.Revision ||
			th.Thread.Target != target || c.Target != target || c.Location.State != tc.state || c.CurrentQuote != tc.quote ||
			c.CurrentQuote != th.Thread.CurrentQuote || !reflect.DeepEqual(c.Location, th.Thread.Location) ||
			c.Stale != (tc.source != prefix+original) || c.SectionID != "" || c.Heading != "" {
			t.Fatalf("inconsistent CLI thread and feedback: %+v / %+v", th.Thread, c)
		}
		if tc.state == "attached" {
			if c.Location.Start == nil || *c.Location.Start != tc.start ||
				c.Location.End == nil || *c.Location.End != tc.start+len(tc.quote) {
				t.Fatalf("wrong current byte range: %+v", c)
			}
		} else if c.Location.Start != nil || c.Location.End != nil || c.Location.Reason == "" {
			t.Fatalf("unplaced discussion received a range: %+v", c)
		}
	}
	write(newPrefix + moved)
	fresh := artifactList(t, "artifacts", path)
	immediate := discussionResult(t, "comment", path, "--target", targetJSON(t, target), "--body=Inspect totals",
		"--revision", fresh.Revision, "--expected-document-id", fresh.DocumentID)
	if immediate.Thread == nil || immediate.Thread.ID == id || immediate.Thread.Target != target ||
		immediate.Thread.Anchor.Quote != moved || immediate.Thread.Anchor.Start != len(newPrefix) {
		t.Fatalf("guarded CLI comment did not select the inspected HTML table: %+v", immediate)
	}
}

func TestFeedbackRegionGrants(t *testing.T) {
	home := presentationHome(t)
	const source = "![Wire](wire.svg)"
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`
	path := filepath.Join(home, "design.md")
	image := filepath.Join(home, "wire.svg")
	for name, contents := range map[string]string{path: source, image: svg, filepath.Join(home, "extra.svg"): svg} {
		if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	host, err := presentation.Prepare(path, nil, "", "", false, "wire.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	if _, err := host.Activate(t.Context()); err != nil {
		t.Fatal(err)
	}
	entry := artifact.Build(path, []byte(source), host.Images).Entries()[0]
	target := artifact.Target{Kind: "region", Artifact: entry.Target.Artifact, Image: entry.Image,
		Rect: artifact.Rect{X: 5000, Width: 5000, Height: 5000}}
	for _, req := range []review.Submission{
		{SubmissionID: "first-submission", Comments: []review.DraftComment{{Quote: source, Target: target, Body: "corner?"}}},
		{SubmissionID: "finish-submission", Finish: true},
	} {
		err := host.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
			req.ReviewID, req.DocumentID, req.Revision = host.ReviewID, host.DocumentID, doc.Revision()
			req.Instance, req.Author = "live", "Jo"
			_, write, err := f.SubmitWithAssets(doc, req, func(int) (string, int) { return "preamble", 0 }, host.Images)
			return write, err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(t.TempDir())
	poll := func(flags ...string) presentation.FeedbackComment {
		t.Helper()
		raw := invoke(t, append([]string{"feedback", host.ReviewID, "--json"}, flags...)...)
		var page presentation.Page
		if err := json.Unmarshal([]byte(raw), &page); err != nil || page.Cursor != 2 || !page.Finished ||
			strings.Contains(raw, "target_digest") || strings.Contains(raw, "extra.svg") || strings.Contains(raw, "data:image") {
			t.Fatalf("unsafe replay: %s, %v", raw, err)
		}
		c := page.Events[0].Comments[0]
		if c.Target != target || c.CurrentRevision != page.Events[0].Revision || c.Quote != source {
			t.Fatalf("lost region: %+v", c)
		}
		return c
	}
	missing := poll()
	if !missing.Stale || missing.Location.State != "detached" || missing.Location.Reason == "" || missing.Location.Start != nil {
		t.Fatalf("inherited listener grants: %+v", missing)
	}
	granted := poll("--asset", "extra.svg", "--asset=wire.svg")
	if granted.Stale || granted.Location.State != "attached" || granted.ThreadID != missing.ThreadID || granted.CurrentQuote != source {
		t.Fatalf("unverified matching grant: %+v", granted)
	}
	for _, name := range []string{"missing.svg", "../wire.svg", "wire.svg"} {
		var out bytes.Buffer
		if err := run([]string{"feedback", host.ReviewID, "--json", "--asset", "wire.svg", "--asset", name}, &out); err == nil || out.Len() != 0 {
			t.Fatalf("partial result for invalid grant %q: %v, %s", name, err, out.String())
		}
	}
	if err := os.WriteFile(image, []byte(strings.Replace(svg, `width="10"`, `width="11"`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	changed := poll("--asset", "wire.svg")
	if !changed.Stale || changed.Location.State != "detached" || changed.Location.Reason == "" || changed.Location.Reason == missing.Location.Reason {
		t.Fatalf("missed replacement: %+v", changed)
	}
	text := invoke(t, "feedback", host.ReviewID, "--asset", "wire.svg")
	for _, want := range []string{target.Image.SHA256, "5000", changed.Location.Reason, "stale"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	var out bytes.Buffer
	if err := (presentationOutput{out: &out, asJSON: true, wait: true}).stream(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	var event presentation.Event
	if err := json.NewDecoder(&out).Decode(&event); err != nil || event.Comments[0].Stale || event.Comments[0].Location.State != "attached" {
		t.Fatalf("wait stream reopened image: %+v, %v", event, err)
	}
	if err := host.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		grants []string
		want   presentation.FeedbackComment
	}{{nil, missing}, {[]string{"wire.svg"}, changed}, {[]string{"wire.svg"}, granted}} {
		if !tc.want.Stale {
			if err := os.WriteFile(image, []byte(svg), 0600); err != nil {
				t.Fatal(err)
			}
		}
		resumed, err := presentation.PrepareResume(host.ReviewID, tc.grants...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := resumed.Activate(t.Context()); err != nil {
			resumed.Close()
			t.Fatal(err)
		}
		page, err := resumed.Feedback(t.Context(), 0, false)
		resumed.Close()
		if err != nil || page.Cursor != 2 {
			t.Fatalf("resume lost delivery: %+v, %v", page, err)
		}
		got := page.Events[0].Comments[0]
		if got.Stale != tc.want.Stale || got.Location.Reason != tc.want.Location.Reason ||
			got.Location.State != tc.want.Location.State || got.ThreadID != granted.ThreadID || got.Target != target {
			t.Fatalf("unexpected region after resume: %+v", got)
		}
	}
}

func TestFeedbackCommand(t *testing.T) {
	presentationHome(t)
	const quote = "worker\x1b[2J"
	l, err := presentation.Create("", strings.NewReader(quote), "Title", "Presenter", true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, flags := range [][]string{
		{"--after", "-1"}, {"--after=1.2"}, {"--after="}, {"--after", "1"},
		{"--after", "0", "--after=0"}, {"--after=9999999999999999999999"}, {"--wait", "--wait"},
		{"--timeout", "1s"}, {"--wait", "--timeout=0"}, {"--wait", "--timeout=-1s"},
		{"--wait", "--timeout=1"}, {"--wait", "--timeout="}, {"--json"}, {"another"},
		{"--asset", "private.svg"}, {"--asset=private.svg"},
	} {
		var out bytes.Buffer
		err := run(append([]string{"feedback", l.ReviewID, "--json"}, flags...), &out)
		if err == nil || out.Len() != 0 || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("invalid %q: %v, %s", flags, err, out.String())
		}
	}
	var out bytes.Buffer
	err = run([]string{"feedback", l.ReviewID, "--wait", "--json", "--timeout=1ns"}, &out)
	if !errors.Is(err, context.DeadlineExceeded) || out.Len() != 0 {
		t.Fatalf("timeout: %v, %q", err, out.String())
	}
	const body = "comment\nreview.finished\x1b[35m"
	err = l.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
		_, write, err := f.Submit(doc, review.Submission{
			ReviewID: l.ReviewID, DocumentID: l.DocumentID, Revision: doc.Revision(), Instance: "live",
			SubmissionID: "first-submission", Author: "Jo\r", Note: "note\x1b[2J",
			Comments: []review.DraftComment{{Quote: quote, Body: body}},
		}, func(int) (string, int) { return "preamble", 0 })
		return write, err
	})
	if err != nil {
		t.Fatal(err)
	}
	text := invoke(t, "feedback", l.ReviewID)
	if strings.ContainsAny(text, "\r\x1b") || strings.Contains(text, "\nreview.finished") || !strings.Contains(text, "comment") {
		t.Fatalf("unsafe or missing feedback: %q", text)
	}
	raw := invoke(t, "feedback", l.ReviewID, "--json", "--wait", "--after=0", "--timeout", "2s")
	var page presentation.Page
	if err := json.Unmarshal([]byte(raw), &page); err != nil || page.ReviewID != l.ReviewID || page.DocumentID != l.DocumentID ||
		len(page.Events) != 1 || len(page.Events[0].Comments) != 1 || page.Events[0].Comments[0].Body != body ||
		strings.Contains(raw, `"digest"`) || strings.Contains(raw, `"history"`) || strings.Contains(raw, `"instance"`) {
		t.Fatalf("machine feedback lost text or disclosed private fields: %s, %v", raw, err)
	}
}
