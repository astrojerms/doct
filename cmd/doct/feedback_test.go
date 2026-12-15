//go:build darwin || linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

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
				{SubmissionID: "first-submission", Note: "first"},
				{SubmissionID: "second-submission", Note: "second", Comments: []review.DraftComment{{Quote: "worker", Body: "private"}}},
				{SubmissionID: "finish-submission", Finish: true},
			} {
				err := l.Store.UpdateChecked(nil, func(doc document.Snapshot, f *review.File) (bool, error) {
					req.ReviewID, req.DocumentID, req.Revision = l.ReviewID, l.DocumentID, doc.Revision()
					req.Instance, req.Author = "live", "Jo"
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
					c := f.Controls(&f.Threads[0], review.Access{})[1]
					_, err := f.Manage("delete", c.ID, c.Guard, "", "", review.Access{})
					return true, err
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
			if err != nil || event.Cursor != 2 || event.Note != "second" || len(event.Comments) != 0 {
				t.Fatalf("withdrawn opener: %+v, %v", event, err)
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
