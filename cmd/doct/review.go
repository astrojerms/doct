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
	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

type authorResult struct {
	Author string `json:"author"`
}

func (c command) author() (authorResult, error) {
	if c.clearAuthor || c.Author != "" {
		return authorResult{c.Author}, preferences.SetAuthor(c.Author)
	}
	name, err := preferences.Author()
	return authorResult{name}, err
}

func (c command) run(out io.Writer) error {
	ctx := context.Background()
	var result any
	var err error
	if c.Op == "author" {
		result, err = c.author()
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
	case finder.Result:
		printSearch(w, r)
	case agentops.Outline:
		for _, s := range r.Sections {
			fmt.Fprintf(w, "%s H%d %q bytes [%d, %d)\n", printable(s.ID), s.Level, s.Heading, s.Start, s.End)
		}
	case authorResult:
		if r.Author == "" {
			fmt.Fprintln(w, "No saved display author.")
		} else {
			fmt.Fprintf(w, "Saved display author: %q\n", r.Author)
		}
	case agentops.LinkResult:
		fmt.Fprintln(w, printable(r.Link))
	case agentops.TrashResult:
		if len(r.Trash) == 0 {
			fmt.Fprintln(w, "No recoverable deleted threads.")
		}
		for _, control := range r.Trash {
			fmt.Fprintf(w, "Deleted thread %q", control.ID)
			printControl(w, control, nil)
		}
	case agentops.PurgeResult:
		printPurge(w, r)
	case agentops.ReviewResult:
		if c.Op == "delete-thread" {
			fmt.Fprintf(w, "Deleted thread %q and hid all its messages. See doct trash for recovery.\n", c.ID)
		} else {
			printReview(w, &r)
		}
	case agentops.SuggestionResult:
		printSuggestion(w, &r.Suggestion, r.Diff)
	case insight.Delta:
		printChanges(w, &r)
	default:
		return fmt.Errorf("unexpected result for doct %s", c.Op)
	}
	return w.Flush()
}

func printPurge(w io.Writer, r agentops.PurgeResult) {
	if r.Purged {
		fmt.Fprintf(w, "Purged recovery data for %s %q. Undo is no longer available.\n", r.Scope, r.ID)
		return
	}
	fmt.Fprintf(w, "Purge preview for review %q at %q (revision %s):\n", r.DocumentID, r.Path, printable(r.Revision))
	if r.Scope == "message" {
		fmt.Fprintf(w, "  Message %q in thread %q: all superseded edits and withdrawn text, not other messages.\n", r.ID, r.ThreadID)
	} else {
		fmt.Fprintf(w, "  Deleted thread %q including its quotes and all descendant recovery data. Final decision evidence remains.\n", r.ID)
	}
	fmt.Fprintln(w, printable(r.Warning))
	fmt.Fprintf(w, "To confirm this irreversible purge, repeat with --confirm %s\n", printable(r.Guard))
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

func printSearch(w io.Writer, r finder.Result) {
	if len(r.Source) == 0 && len(r.Threads) == 0 {
		fmt.Fprintln(w, "No matches.")
		return
	}
	fmt.Fprintf(w, "Matches for %q at %s\n", r.Path, printable(r.Revision))
	for _, hit := range r.Source {
		fmt.Fprintf(w, "Source bytes [%d, %d): %q\n", hit.Start, hit.End, hit.Snippet)
	}
	for i := range r.Threads {
		hit := &r.Threads[i]
		printPlacement(w, hit.ID, hit.Status, hit.Location)
		fmt.Fprintf(w, " by %q", hit.Author)
		if hit.Assignee != "" {
			fmt.Fprintf(w, ", assigned to %q", hit.Assignee)
		}
		if hit.Unhighlighted {
			fmt.Fprint(w, ", highlight removed")
		}
		fmt.Fprintf(w, ": %q\n", hit.Snippet)
		for _, m := range hit.Messages {
			fmt.Fprintf(w, "  Message %q by %q\n", m.ID, m.Author)
		}
	}
}

func printPlacement(w io.Writer, id, status string, location anchor.Location) {
	fmt.Fprintf(w, "Thread %q: %s, %s", id, printable(status), printable(location.State))
	if location.State == "attached" {
		fmt.Fprintf(w, " bytes [%d, %d)", *location.Start, *location.End)
	}
}

func printThread(w io.Writer, t *session.Thread) {
	printPlacement(w, t.ID, t.Status, t.Location)
	fmt.Fprintf(w, " by %q at %s: %q\n", t.Author, t.CreatedAt.Format(time.RFC3339Nano), t.Anchor.Quote)
	if t.Unhighlighted {
		fmt.Fprintln(w, "  Highlight removed (unhighlighted).")
	}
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
		fmt.Fprintf(w, "  Message %q by %q at %s", m.ID, m.Author, m.CreatedAt.Format(time.RFC3339Nano))
		if m.Deleted {
			fmt.Fprintln(w, ": [deleted]")
			continue
		}
		if m.EditedAt != nil {
			fmt.Fprintf(w, " (edited by %q at %s)", m.EditedBy, m.EditedAt.Format(time.RFC3339Nano))
		}
		fmt.Fprintf(w, ": %q\n", m.Body)
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		diff, ok := diffs[s.ID]
		if !ok { // Changes carries the stored proposals, not derived diffs.
			diff = s.Diff()
		}
		printSuggestion(w, s, diff)
	}
	for _, control := range t.Controls {
		fmt.Fprintf(w, "  Target %q", control.ID)
		printControl(w, control, t)
	}
}

func printControl(w io.Writer, c review.Control, t *session.Thread) {
	fmt.Fprintf(w, ": --guard %s", printable(c.Guard))
	if c.Manage && t != nil {
		if c.ID == t.ID {
			if !t.Unhighlighted {
				fmt.Fprint(w, "; unhighlight")
			}
			fmt.Fprintf(w, "; delete-thread (hide all %d messages, retained for recovery)", len(t.Messages))
		} else {
			fmt.Fprint(w, "; edit or delete this message (retained for recovery)")
		}
	}
	if c.Undo != "" {
		fmt.Fprintf(w, "; undo --undo %s", printable(c.Undo))
	}
	if c.Purge {
		fmt.Fprint(w, "; purge preview available")
	}
	fmt.Fprintln(w)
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
