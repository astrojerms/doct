package main

import (
	"bufio"
	"fmt"
	"io"

	"github.com/astrojerms/doct/internal/offline"
)

func printSync(out io.Writer, r offline.Result) error {
	w := bufio.NewWriter(out)
	work, hub := shellWord(r.Work), shellWord(r.Hub)
	fmt.Fprintf(w, "state: %s\nwork: %s\nhub: %s\ndocument_id: %s\nwork_revision: %s\nhub_revision: %s\ndeferral: %s\n",
		r.State, work, hub, printable(r.DocumentID), r.WorkRevision, r.HubRevision, r.Deferral)
	if r.Plan != "" {
		fmt.Fprintf(w, "plan: %s\n", r.Plan)
	}
	switch r.State {
	case "checkout":
		fmt.Fprint(w, syncScope)
		fmt.Fprintf(w, "Review offline:\n  doct tui %s\n  doct edit %s\nReturn the entire private directory, then reconnect:\n  doct sync preview %s %s\n", work, work, work, hub)
	case "ready", "conflicts":
		fmt.Fprintln(w, "Preview only. Nothing published.")
		if len(r.Changes) != 0 {
			fmt.Fprintln(w, "Compatible changes:")
			for _, c := range r.Changes {
				printSyncChange(w, c)
			}
		} else if r.State == "ready" {
			fmt.Fprintln(w, "Both copies already agree. Apply to record the new common version.")
		}
		for _, c := range r.Conflicts {
			printSyncConflict(w, c)
		}
		if len(r.Conflicts) != 0 {
			fmt.Fprintf(w, "Defer the entire plan privately:\n  doct sync defer %s %s --plan %s\n", work, hub, r.Plan)
			fmt.Fprintln(w, "Or replace each CHOOSE independently with work or hub before applying:")
		} else {
			fmt.Fprintln(w, "To apply this plan:")
		}
		fmt.Fprintf(w, "  doct sync apply %s %s --plan %s", work, hub, r.Plan)
		for _, c := range r.Conflicts {
			fmt.Fprintf(w, " --resolve %s=CHOOSE", c.ID)
		}
		fmt.Fprintln(w)
	case "deferred":
		fmt.Fprintf(w, "Reminder saved privately. Nothing published. Reconsider with:\n  doct sync preview %s %s\n", work, hub)
	case "unchanged":
		fmt.Fprintln(w, "Already up to date. No changes needed.")
		if r.Deferral == "stale" {
			fmt.Fprintf(w, "To clear only the stale reminder:\n  doct sync apply %s %s --plan %s\n", work, hub, r.Plan)
		}
	case "applied", "recovered", "needs-new-preview":
		if r.State == "needs-new-preview" {
			fmt.Fprintln(w, "Sync incomplete. The external Markdown save was preserved. Review outstanding work and choose again.")
		} else {
			fmt.Fprintln(w, "Synchronization complete.")
		}
		fmt.Fprintf(w, "Inspect private Markdown history and check both copies:\n  doct history %s\n  doct history %s\n  doct sync preview %s %s\n", work, hub, work, hub)
	}
	return w.Flush()
}

func printSyncRange(w io.Writer, start, count int) {
	switch count {
	case 0:
		fmt.Fprintf(w, "gap after %d base lines", start-1)
	case 1:
		fmt.Fprintf(w, "base line %d", start)
	default:
		fmt.Fprintf(w, "base lines %d–%d", start, start+count-1)
	}
}

func printSyncChange(w io.Writer, c offline.Change) {
	fmt.Fprintf(w, "  %s  %s  ", c.Direction, c.Kind)
	if c.Kind == "source" {
		printSyncRange(w, c.StartLine, c.LineCount)
		fmt.Fprintf(w, ": %q -> %q\n", c.Base, c.Value)
		return
	}
	if c.ThreadID != "" {
		fmt.Fprintf(w, "thread=%q ", c.ThreadID)
	}
	if c.Quote != "" {
		fmt.Fprintf(w, "quote=%q ", c.Quote)
	}
	if c.ID != "" {
		fmt.Fprintf(w, "id=%q ", c.ID)
	}
	if c.Author != "" {
		role := "author"
		if c.Kind == "suggestion" || c.Kind == "suggestion-status" {
			role = "proposer"
		}
		fmt.Fprintf(w, "%s=%q ", role, c.Author)
	}
	if c.Agent {
		fmt.Fprint(w, "agent=true ")
	}
	if c.Answer != nil {
		fmt.Fprintf(w, "choice=%q ", answerChoice(c.Answer))
	}
	if c.Value != "" {
		fmt.Fprintf(w, "value=%q", c.Value)
	} else if c.Kind == "assignment" {
		fmt.Fprint(w, "unassigned")
	}
	fmt.Fprintln(w)
}

func printSyncConflict(w io.Writer, c offline.Conflict) {
	fmt.Fprintf(w, "Conflict %s (%s): ", c.ID, c.Kind)
	empty := "deleted"
	if c.Kind == "source" {
		printSyncRange(w, c.StartLine, c.LineCount)
		fmt.Fprintf(w, "\n  before: %q\n  base: %q\n  after: %q\n", c.Before, c.Base, c.After)
	} else {
		empty = "unassigned"
		fmt.Fprintf(w, "thread %q, quote %q\n", c.ThreadID, c.Quote)
	}
	choice := func(side, text string) {
		fmt.Fprintf(w, "  --resolve %s=%s  %s: ", c.ID, side, side)
		if text == "" {
			fmt.Fprintln(w, empty)
		} else {
			fmt.Fprintf(w, "%q\n", text)
		}
	}
	choice("work", c.Work)
	choice("hub", c.Hub)
}
