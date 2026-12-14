package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

func (c command) run(out io.Writer) error {
	ctx := context.Background()
	var result any
	var err error
	if c.status != "" {
		result, err = agentops.ListThreads(ctx, c.path, c.status)
	} else {
		result, err = agentops.Execute(ctx, c.path, c.Request)
	}
	if err != nil {
		return err
	}
	if c.asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	if source, ok := result.(agentops.Source); ok {
		// Like read, section writes exact Markdown bytes, not a formatted view.
		_, err := io.WriteString(out, source.Markdown)
		return err
	}
	w := bufio.NewWriter(out)
	switch r := result.(type) {
	case agentops.Outline:
		for _, s := range r.Sections {
			fmt.Fprintf(w, "%s H%d %q bytes [%d, %d)\n", printable(s.ID), s.Level, s.Heading, s.Start, s.End)
		}
	case agentops.ReviewResult:
		printReview(w, &r)
	case agentops.SuggestionResult:
		printSuggestion(w, &r.Suggestion, r.Diff)
	case insight.Delta:
		printChanges(w, &r)
	default:
		return fmt.Errorf("unexpected result for doct %s", c.Op)
	}
	return w.Flush()
}

func printReview(w io.Writer, r *agentops.ReviewResult) {
	switch {
	case r.Thread != nil:
		printDetail(w, r.Thread, r.Diffs)
	case r.Threads != nil:
		if len(r.Threads) == 0 {
			fmt.Fprintln(w, "No matching threads.")
		}
		for i := range r.Threads {
			printThread(w, &r.Threads[i])
		}
	default:
		fmt.Fprintf(w, "Review %q for %q at %s\n", r.DocumentID, r.Path, printable(r.Revision))
	}
}

func printThread(w io.Writer, t *session.Thread) {
	fmt.Fprintf(w, "Thread %q: %s, %s", t.ID, printable(t.Status), printable(t.Location.State))
	if t.Location.State == "attached" {
		fmt.Fprintf(w, " bytes [%d, %d)", *t.Location.Start, *t.Location.End)
	}
	fmt.Fprintf(w, " by %q at %s: %q\n", t.Author, t.CreatedAt.Format(time.RFC3339Nano), t.Anchor.Quote)
	if t.OriginalQuote != t.Anchor.Quote {
		fmt.Fprintf(w, "  Original quote: %q\n", t.OriginalQuote)
	}
	if t.Assignee != "" {
		fmt.Fprintf(w, "  Assigned to %q\n", t.Assignee)
	}
}

func printDetail(w io.Writer, t *session.Thread, diffs map[string]string) {
	printThread(w, t)
	for _, m := range t.Messages {
		fmt.Fprintf(w, "  Message %q by %q at %s: %q\n", m.ID, m.Author, m.CreatedAt.Format(time.RFC3339Nano), m.Body)
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		diff, ok := diffs[s.ID]
		if !ok { // Changes carries the stored proposals, not derived diffs.
			diff = s.Diff()
		}
		printSuggestion(w, s, diff)
	}
}

func printSuggestion(w io.Writer, s *review.Suggestion, diff string) {
	fmt.Fprintf(w, "  Suggestion %q: %s by %q at %s\n", s.ID, printable(s.Status), s.Author, s.CreatedAt.Format(time.RFC3339Nano))
	fmt.Fprintf(w, "    Saved target: bytes [%d, %d) at revision %s\n", s.Anchor.Start, s.Anchor.Start+len(s.Anchor.Quote), printable(s.Anchor.Revision))
	for line := range strings.SplitSeq(strings.TrimSuffix(diff, "\n"), "\n") {
		fmt.Fprintf(w, "    %s\n", printable(line))
	}
}

func printChanges(w io.Writer, d *insight.Delta) {
	fmt.Fprintf(w, "Review %q for %q at %s\n", d.DocumentID, d.Path, printable(d.Revision))
	for _, s := range d.Sections {
		fmt.Fprintf(w, "Changed span %q bytes [%d, %d): %q\n", s.ID, s.Start, s.End, s.Markdown)
	}
	for _, id := range d.RemovedSections {
		fmt.Fprintf(w, "Removed section %q\n", id)
	}
	if len(d.SectionOrder) != 0 {
		fmt.Fprintf(w, "Section order: %q\n", d.SectionOrder)
	}
	for i := range d.Threads {
		printDetail(w, &d.Threads[i], nil)
	}
	for _, id := range d.RemovedThreads {
		fmt.Fprintf(w, "Removed thread %q\n", id)
	}
	if len(d.ThreadOrder) != 0 {
		fmt.Fprintf(w, "Thread order: %q\n", d.ThreadOrder)
	}
	fmt.Fprintf(w, "Cursor: %s\n", printable(d.Cursor))
}
