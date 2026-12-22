package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/finder"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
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

func (c command) execute(ctx context.Context, out io.Writer) error {
	if c.bodyStdin {
		// Read only after validating all options and the author, before
		// taking any lock. Do not trim the draft or accept a partial read.
		var draft strings.Builder
		if _, err := io.Copy(&draft, os.Stdin); err != nil {
			return fmt.Errorf("reading --body-stdin: %w", err)
		}
		c.Body = draft.String()
		if !utf8.ValidString(c.Body) || strings.TrimSpace(c.Body) == "" {
			return fmt.Errorf("--body-stdin requires nonblank UTF-8 text")
		}
	}
	var doc *workspace.Document
	if c.DocumentID != "" {
		client, err := workspace.Open(c.path)
		if err != nil {
			return err
		}
		defer client.Close()
		doc, err = client.Bind(c.DocumentID)
		if err != nil {
			return err
		}
	}
	if c.Op == "watch" {
		enc := json.NewEncoder(out)
		send := func(d insight.Delta) error { return enc.Encode(d) }
		if doc != nil {
			return insight.WatchBound(ctx, doc, c.Since, send)
		}
		return insight.Watch(ctx, c.path, c.Since, send)
	}
	c.ThreadContext = c.asJSON && c.Op == "thread"
	var result any
	var err error
	switch {
	case doc != nil:
		result, err = agentops.ExecuteBound(ctx, doc, c.Request)
	case c.Op == "author":
		result, err = c.author()
	case c.Op == "reattach-candidates":
		result, err = c.reattachCandidates(ctx)
	default:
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
	if doc != nil && c.Op != "link" && c.Op != "follow" && c.Op != "summary" && c.Op != "changes" && c.Op != "artifacts" && c.Op != "questions" {
		fmt.Fprintf(w, "Document %q\n", c.DocumentID)
	}
	switch r := result.(type) {
	case finder.Result:
		printSearch(w, r)
	case placementPage:
		if c.humanPlacement {
			r.printHuman(w)
		} else {
			r.print(w)
		}
	case agentops.ArtifactsResult:
		printArtifacts(w, r)
	case agentops.QuestionsResult:
		printQuestions(w, r)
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
		if c.Op == "follow" {
			fmt.Fprintf(w, "Document %q for %q at %s", r.DocumentID, r.Path, printable(r.Revision))
			switch r.Kind {
			case "passage":
				fmt.Fprintf(w, ", bytes [%d, %d)", *r.Start, *r.End)
			case "thread", "message":
				fmt.Fprintf(w, ", thread %q", r.ThreadID)
				if r.MessageID != "" {
					fmt.Fprintf(w, ", message %q", r.MessageID)
				}
			}
			fmt.Fprintln(w)
		}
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
			trash := "doct trash"
			if doc != nil {
				trash = "doc " + c.DocumentID + " trash"
			}
			fmt.Fprintf(w, "Deleted thread %q and hid all its messages. See %s for recovery.\n", c.ID, trash)
		} else {
			printReview(w, &r)
		}
	case agentops.SuggestionResult:
		printSuggestion(w, &r.Suggestion, r.Diff)
	case agentops.SummaryResult:
		printSummary(w, r)
	case agentops.NotificationsResult:
		printNotifications(w, r)
	case insight.Delta:
		printChanges(w, &r)
	default:
		return fmt.Errorf("unexpected result for doct %s", c.Op)
	}
	return w.Flush()
}

func printArtifacts(w io.Writer, r agentops.ArtifactsResult) {
	fmt.Fprintf(w, "Review %q for %q at revision %s\n", r.DocumentID, r.Path, printable(r.Revision))
	if r.Instance != "" {
		fmt.Fprintf(w, "Instance: %q\n", r.Instance)
	}
	if len(r.Artifacts) == 0 {
		fmt.Fprintln(w, "No artifacts.")
		return
	}
	choice := func(indent, kind, key string, start, end int, description, reason string) {
		fmt.Fprintf(w, "%s%s %q bytes [%d, %d): %q", indent, printable(kind), key, start, end, description)
		if reason != "" {
			fmt.Fprintf(w, " (unavailable: %s)", printable(reason))
		}
		fmt.Fprintln(w)
	}
	for i := range r.Artifacts {
		a := &r.Artifacts[i]
		choice("", a.Kind, a.Key, a.Start, a.End, a.Description, a.Reason)
		if a.Format != "" {
			fmt.Fprintf(w, "  Preview: %s", printable(a.Format))
			if a.PreviewReason != "" {
				fmt.Fprintf(w, " (unavailable: %s)", printable(a.PreviewReason))
			}
			fmt.Fprintln(w)
		}
		if a.Image.Path != "" {
			fmt.Fprintf(w, "  Verified image %q sha256:%s\n", a.Image.Path, printable(a.Image.SHA256))
		}
		for j := range a.Elements {
			e := &a.Elements[j]
			choice("  ", e.Kind, e.Key, e.Start, e.End, e.Description, e.Reason)
		}
	}
}

func printSummary(w io.Writer, r agentops.SummaryResult) {
	fmt.Fprintf(w, "Review %q for %q at %s\n", r.DocumentID, r.Path, printable(r.Revision))
	if len(r.Summary) == 0 {
		fmt.Fprintln(w, "No review requests or pending suggestions.")
	}
	for _, group := range r.Summary {
		fmt.Fprintf(w, "Thread %q:\n", group.ThreadID)
		printReviews(w, "Outstanding", group.Outstanding)
		printReviews(w, "Completion", group.Completions)
		printReviews(w, "Approval", group.Approvals)
		printReviews(w, "Stale", group.Stale)
		for _, s := range group.Pending {
			fmt.Fprintf(w, "  Pending suggestion %q by %s%q at revision %s", s.SuggestionID, agentLabel(s.Agent), s.Author, printable(s.Revision))
			if s.Stale {
				fmt.Fprint(w, " (stale)")
			}
			fmt.Fprintln(w)
		}
	}
	printWork(w, r.Work, r.AddressStates)
}

// printWork names records by ID only; bodies are read with doct thread.
func printWork(w io.Writer, work []session.WorkGroup, states map[string]map[string]string) {
	if len(work) == 0 {
		fmt.Fprintln(w, "No remaining work.")
		return
	}
	fmt.Fprintln(w, "Remaining work:")
	for i := range work {
		g := &work[i]
		fmt.Fprintf(w, "Thread %q: %s, %s\n", g.ThreadID, printable(g.Status), printable(g.Placement))
		for j := range g.Items {
			item := &g.Items[j]
			fmt.Fprintf(w, "  %s", printable(item.Kind))
			switch {
			case item.AddressID != "":
				fmt.Fprintf(w, ": message %q reported addressed by %s%q in %q at revision %s", item.MessageID, agentLabel(item.Agent), item.Author, item.AddressID, printable(item.Revision))
				if item.SuggestionID != "" {
					fmt.Fprintf(w, ", proposal %q", item.SuggestionID)
				} else if item.Start != nil {
					fmt.Fprintf(w, ", bytes [%d, %d)", *item.Start, *item.End)
				}
			case item.SuggestionID != "":
				fmt.Fprintf(w, ": suggestion %q by %s%q at revision %s", item.SuggestionID, agentLabel(item.Agent), item.Author, printable(item.Revision))
			case item.RequestID != "":
				fmt.Fprintf(w, ": request %q from %q to %q at revision %s", item.RequestID, item.Author, item.To, printable(item.Revision))
			case item.MessageID != "":
				fmt.Fprintf(w, ": message %q by %s%q", item.MessageID, agentLabel(item.Agent), item.Author)
			default:
				fmt.Fprint(w, ": thread")
			}
			if item.Reason != "" {
				fmt.Fprintf(w, " (%s", printable(item.Reason))
				if item.Detail != "" {
					fmt.Fprintf(w, ": %s", printable(item.Detail))
				}
				fmt.Fprint(w, ")")
			}
			if item.Stale {
				fmt.Fprint(w, " (stale)")
			}
			fmt.Fprintln(w)
			if len(item.AddressedBy) != 0 {
				printAddressedBy(w, item.AddressedBy, states[g.ThreadID])
			}
		}
		for _, d := range g.Decided {
			fmt.Fprintf(w, "  decided: suggestion %q proposed by %s%q: %s", d.SuggestionID, agentLabel(d.Agent), d.Author, printable(d.Status))
			switch d.Result {
			case "applied":
				fmt.Fprintf(w, ", applied revision %s", printable(d.AppliedRevision))
			case "unknown":
				fmt.Fprint(w, ", result unknown")
			}
			fmt.Fprintln(w)
		}
	}
}

func printReviews(w io.Writer, label string, items []session.ReviewItem) {
	for _, q := range items {
		fmt.Fprintf(w, "  %s: request %q from %q to %q at revision %s", label, q.RequestID, q.Author, q.To, printable(q.Revision))
		if q.ResponseID != "" {
			fmt.Fprintf(w, "; %s response %q by %s%q", printable(q.Outcome), q.ResponseID, agentLabel(q.Agent), q.Responder)
		}
		fmt.Fprintln(w)
	}
}

func printNotifications(w io.Writer, r agentops.NotificationsResult) {
	if len(r.Notifications) == 0 {
		fmt.Fprintln(w, "No notifications.")
	}
	for _, group := range r.Notifications {
		fmt.Fprintf(w, "Thread %q:\n", group.ThreadID)
		for _, item := range group.Items {
			fmt.Fprintf(w, "  %s", printable(item.Reason))
			if item.MessageID != "" {
				fmt.Fprintf(w, ": message %q by %s%q", item.MessageID, agentLabel(item.Agent), item.Author)
			}
			if item.Outcome != "" {
				fmt.Fprintf(w, "; %s for request %q", printable(item.Outcome), item.RequestID)
			}
			fmt.Fprintln(w)
		}
	}
}

func agentLabel(agent bool) string {
	if agent {
		return "agent "
	}
	return ""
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
		printDetail(w, r.Thread, r.Revision, r.Diffs)
	case r.Threads != nil:
		if len(r.Threads) == 0 {
			fmt.Fprintln(w, "No matching threads.")
		}
		for i := range r.Threads {
			printThread(w, &r.Threads[i], r.Revision)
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
		if !hit.Target.IsZero() {
			fmt.Fprintf(w, "  Target: %s\n", printable(hit.Target.String()))
			if hit.CurrentQuote != "" {
				fmt.Fprintf(w, "  Current source: %q\n", hit.CurrentQuote)
			}
		}
		for _, m := range hit.Messages {
			fmt.Fprintf(w, "  Message %q by %s%q\n", m.ID, agentLabel(m.Agent), m.Author)
		}
	}
}

func printPlacement(w io.Writer, id, status string, location anchor.Location) {
	fmt.Fprintf(w, "Thread %q: %s, ", id, printable(status))
	printLocation(w, location)
}

func printLocation(w io.Writer, location anchor.Location) {
	fmt.Fprint(w, printable(location.State))
	if location.State == "attached" {
		fmt.Fprintf(w, " bytes [%d, %d)", *location.Start, *location.End)
	} else if location.Reason != "" {
		fmt.Fprintf(w, " (unplaced: %s)", printable(location.Reason))
	}
}

func printThread(w io.Writer, t *session.Thread, revision string) {
	printPlacement(w, t.ID, t.Status, t.Location)
	agent := t.HasOpener() && t.Messages[0].Agent
	fmt.Fprintf(w, " by %s%q at %s", agentLabel(agent), t.Author, t.CreatedAt.Format(time.RFC3339Nano))
	if t.Target.IsZero() {
		fmt.Fprintf(w, ": %q\n", t.Anchor.Quote)
	} else {
		fmt.Fprintf(w, "\n  Target: %s\n", printable(t.Target.String()))
		fmt.Fprintf(w, "  Reviewed revision %s, bytes [%d, %d): %q\n", printable(t.Anchor.Revision), t.Anchor.Start, t.Anchor.Start+len(t.Anchor.Quote), t.Anchor.Quote)
		fmt.Fprintf(w, "  Current revision %s", printable(revision))
		if t.CurrentQuote != "" {
			fmt.Fprintf(w, ": %q", t.CurrentQuote)
		}
		fmt.Fprintln(w)
	}
	if s := t.AnswerSelection; s != nil {
		fmt.Fprintf(w, "  %s, message %q: %s\n", answerState(s.Stale), t.Messages[0].ID, answerChoice(t.Messages[0].Answer))
		fmt.Fprintf(w, "  Reviewed revision %s, bytes [%d, %d); current revision %s\n", printable(s.Revision), s.Start, s.End, printable(revision))
	}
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

func printDetail(w io.Writer, t *session.Thread, revision string, diffs map[string]string) {
	printThread(w, t, revision)
	for i := range t.Messages {
		m := &t.Messages[i]
		fmt.Fprintf(w, "  Message %q by %s%q at %s", m.ID, agentLabel(m.Agent), m.Author, m.CreatedAt.Format(time.RFC3339Nano))
		if m.Deleted {
			fmt.Fprintln(w, ": [deleted]")
			printAddressedBy(w, t.AddressedBy[m.ID], t.AddressState)
			continue
		}
		if m.EditedAt != nil {
			fmt.Fprintf(w, " (edited by %q at %s)", m.EditedBy, m.EditedAt.Format(time.RFC3339Nano))
		}
		if q := m.Request; q != nil {
			fmt.Fprintf(w, " (request to %q at revision %s, bytes [%d, %d): %q)", q.To, printable(q.Revision), q.Start, q.Start+len(q.Quote), q.Quote)
		}
		if a := m.Response; a != nil {
			fmt.Fprintf(w, " (%s for request %q)", printable(a.Outcome), a.RequestID)
		}
		if a := m.Address; a != nil {
			// A contributor's claim, never a verified change.
			fmt.Fprintf(w, " (reported addressed: message %q, %s, reviewed revision %s", a.MessageID, printable(t.AddressState[m.ID]), printable(a.Revision))
			if a.SuggestionID != "" {
				fmt.Fprintf(w, ", proposal %q", a.SuggestionID)
			} else if a.Start != nil && a.End != nil {
				fmt.Fprintf(w, ", bytes [%d, %d)", *a.Start, *a.End)
			}
			fmt.Fprint(w, ")")
		}
		fmt.Fprintf(w, ": %q\n", m.Body)
		printAddressedBy(w, t.AddressedBy[m.ID], t.AddressState)
	}
	for i := range t.Suggestions {
		s := &t.Suggestions[i]
		diff, ok := diffs[s.ID]
		if !ok { // Changes carries the stored proposals, not derived diffs.
			diff = s.Diff()
		}
		printSuggestion(w, s, diff)
		printAddressedBy(w, t.AddressedBy[s.ID], t.AddressState)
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

func printAddressedBy(w io.Writer, ids []string, states map[string]string) {
	for _, id := range ids {
		switch states[id] {
		case review.AddressCurrent:
			fmt.Fprintf(w, "    Reported addressed by %q\n", id)
		case review.AddressStale:
			fmt.Fprintf(w, "    Stale address report %q\n", id)
		case review.AddressUnavailable:
			fmt.Fprintf(w, "    Unavailable address report %q\n", id)
		}
	}
}

func printSuggestion(w io.Writer, s *review.Suggestion, diff string) {
	fmt.Fprintf(w, "  Suggestion %q: %s; proposed by %s%q at %s\n", s.ID, printable(s.Status), agentLabel(s.Agent), s.Author, s.CreatedAt.Format(time.RFC3339Nano))
	switch {
	case s.AppliedRevision != "":
		fmt.Fprintf(w, "    Applied revision %s\n", printable(s.AppliedRevision))
	case s.Status == "accepted":
		fmt.Fprintln(w, "    Applied result unknown (accepted before doct recorded it)")
	}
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
		printDetail(w, &d.Threads[i], d.Revision, nil)
	}
	for _, id := range d.RemovedThreads {
		fmt.Fprintf(w, "Removed thread %q\n", id)
	}
	if len(d.ThreadOrder) != 0 {
		fmt.Fprintf(w, "Thread order: %q\n", d.ThreadOrder)
	}
	fmt.Fprintf(w, "Cursor: %s\n", printable(d.Cursor))
}
