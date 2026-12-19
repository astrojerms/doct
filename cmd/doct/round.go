package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/revisionhtml"
	"github.com/astrojerms/doct/internal/revisiontext"
	"github.com/astrojerms/doct/internal/session"
)

const roundHelp = `Inspect and mark your own review pass (Linux and macOS):
  doct round PATH --as HANDLE [--asset RELATIVE ...] [--json | --html -o NEW.html]
  doct round PATH --as HANDLE [--asset RELATIVE ...] --mark-reviewed GUARD [--json]

Use a trusted local .md or .markdown file. No URLs or managed copies. The
adjacent review is optional: round reads it if present and never creates
one. Creating a review later (doct init or a first comment) starts a new
binding, so its baseline is missing until you mark again.

A round compares the file, granted images and discussion with the last pass
you marked as HANDLE (exact and case-sensitive; Jo and jo are different
passes). A handle selects a pass only: it is not a credential and grants
nothing. The baseline is missing before your first mark, available when
your marked history entry still exists, or unavailable with a reason.
Human output also shows where your private history and pass file are kept,
so you can find them before creating a review or remove them later.
doct never substitutes another entry or another reviewer's pass. A damaged
or unsafe pass record can't be marked over: remove just the file the round
names, then inspect again.

Reading a round writes nothing. Only --mark-reviewed with the guard printed
by the round you inspected records a pass, after checkpointing the current
file if no history entry matches it. Any change since inspection, including
your own reply or decision, refuses the mark: inspect again. Opening,
replying, deciding, syncing or exiting never marks a pass. Repeat --asset
with the same grants when marking. Pass records are private plaintext
fingerprints of visible discussion; deleting one affects only that pass.
A new standalone HTML round report is a sensitive copy.
`

type roundArgs struct {
	revision.RoundOptions
	guard, output string
	asJSON, html  bool
}

func (a *roundArgs) parse(args []string) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") || session.Remote(args[0]) {
		return errors.New("doct round requires a local Markdown path, not a session URL")
	}
	a.Path, args = args[0], args[1:]
	var as, mark bool
	for len(args) > 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--as" && !as:
			as = true
			a.Handle, args = pathValue(value, inline, args)
			if !revision.ValidRoundHandle(a.Handle) {
				return errors.New("--as requires your exact handle: letters, digits, _, . or -, without @")
			}
		case name == "--mark-reviewed" && !mark:
			mark = true
			a.guard, args = pathValue(value, inline, args)
			if strings.TrimSpace(a.guard) == "" || strings.HasPrefix(a.guard, "-") {
				return errors.New("--mark-reviewed requires the guard printed by doct round PATH --as HANDLE")
			}
		case name == "--json" && !inline && !a.asJSON:
			a.asJSON = true
		case name == "--html" && !inline && !a.html:
			a.html = true
		case name == "-o" && a.output == "":
			a.output, args = pathValue(value, inline, args)
			if a.output == "" || session.Remote(a.output) {
				return errors.New("-o requires a new local HTML file")
			}
		case name == "--asset":
			value, args = pathValue(value, inline, args)
			if strings.TrimSpace(value) == "" {
				return errors.New("--asset requires a relative path")
			}
			a.Assets = append(a.Assets, value)
		default:
			return errors.New("unexpected argument for doct round; see doct round --help")
		}
	}
	if !as {
		return errors.New("doct round requires --as HANDLE to select your own pass")
	}
	if a.html != (a.output != "") || a.html && a.asJSON {
		return errors.New("use --html -o NEW.html together, without --json")
	}
	if mark && a.html {
		return errors.New("--mark-reviewed writes no report; inspect with --html -o separately")
	}
	return nil
}

func roundCommand(args []string, out io.Writer) error {
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		_, err := io.WriteString(out, roundHelp)
		return err
	}
	var a roundArgs
	if err := a.parse(args[1:]); err != nil {
		return err
	}
	if a.guard != "" {
		return markRound(out, a)
	}
	return showRound(out, a)
}

// Keep the mark command copyable in bash and zsh, including every grant
// the guard covers.
func markCommand(a roundArgs, guard string) string {
	return inspectCommand(a) + " --mark-reviewed " + guard
}

func inspectCommand(a roundArgs) string {
	var b strings.Builder
	fmt.Fprintf(&b, "doct round %s --as %s", shellWord(a.Path), shellWord(a.Handle))
	for _, asset := range a.Assets {
		fmt.Fprintf(&b, " --asset=%s", shellWord(asset))
	}
	return b.String()
}

func showRound(out io.Writer, a roundArgs) error {
	r, err := revision.InspectRound(a.RoundOptions)
	if err != nil {
		return err
	}
	if a.asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	if a.output != "" {
		if err := revisionhtml.WriteRound(a.output, roundReport(r, time.Now())); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Wrote standalone round report (sensitive copy):", printable(a.output))
		return err
	}
	_, err = io.WriteString(out, roundText(r, a))
	return err
}

func markRound(out io.Writer, a roundArgs) error {
	m, err := revision.MarkReviewed(a.RoundOptions, a.guard)
	switch {
	case errors.Is(err, revision.ErrStaleGuard), errors.Is(err, revision.ErrMarkInterrupted), errors.Is(err, revision.ErrMarkUncertain):
		return fmt.Errorf("%w; inspect again with: %s", err, inspectCommand(a))
	case err != nil:
		return err
	}
	if a.asJSON {
		return json.NewEncoder(out).Encode(m)
	}
	how := "reused the matching history entry"
	if m.Checkpointed {
		how = "recorded a new checkpoint"
	}
	_, err = fmt.Fprintf(out, "Marked your pass as %s at entry %s (revision %s); %s.\nThis records only your own pass. It approves, resolves and notifies nothing.\n",
		revisiontext.Safe(m.Handle), m.Entry.ID, m.Entry.Revision, how)
	return err
}

// roundReport passes only what the report may show: never the guard, the
// pass record or other history entries.
func roundReport(r revision.Round, now time.Time) revisionhtml.Round {
	report := revisionhtml.Round{
		Handle: r.Handle, Baseline: r.Baseline.State, BaselineReason: reportReason(r.Baseline),
		GeneratedAt: now, Current: r.Current, Comparison: r.Comparison,
		Work: make([]revisionhtml.WorkGroup, len(r.Work)),
	}
	for i, g := range r.Work {
		items := make([]revisionhtml.WorkItem, len(g.Items))
		for j, item := range g.Items {
			items[j] = revisionhtml.WorkItem{
				Kind: item.Kind, MessageID: item.MessageID, RequestID: item.RequestID,
				AddressID: item.AddressID, SuggestionID: item.SuggestionID,
			}
		}
		report.Work[i] = revisionhtml.WorkGroup{ThreadID: g.ThreadID, Status: g.Status, Items: items}
	}
	// New and changed records can name the same thread. Include only
	// visible decisions, with the thread ID once even for long IDs.
	groups := make(map[string]int)
	for i, records := range [][]revision.RecordChange{r.New, r.Changed} {
		for _, c := range records {
			if c.Result == "" {
				continue
			}
			index, ok := groups[c.ThreadID]
			if !ok {
				index = len(report.Decisions)
				groups[c.ThreadID] = index
				report.Decisions = append(report.Decisions, revisionhtml.DecisionGroup{ThreadID: c.ThreadID})
			}
			g := &report.Decisions[index]
			g.Items = append(g.Items, revisionhtml.Decision{
				New: i == 0, SuggestionID: c.ID, Status: c.Status, AppliedRevision: c.AppliedRevision,
			})
		}
	}
	return report
}

// reportReason replaces local diagnostics, which can name private storage,
// with generic guidance fit for a shareable file.
func reportReason(b revision.Baseline) string {
	switch {
	case b.State != "unavailable":
		return ""
	case b.Entry == "":
		return "Your pass record can't be used. Run doct round in a terminal for how to start your passes again."
	default:
		return "The history entry your pass names is no longer available. Mark again to replace your pass."
	}
}

func roundText(r revision.Round, a roundArgs) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Round for %s as %s\nCurrent revision: %s\n", printable(r.Path), revisiontext.Safe(r.Handle), revisiontext.Safe(r.Revision))
	switch r.Baseline.State {
	case "missing":
		b.WriteString("Baseline: missing. Nothing to compare against yet: you have not marked a pass here.\n")
		b.WriteString("The whole current document and all outstanding work below are yours to review.\n")
	case "available":
		fmt.Fprintf(&b, "Baseline: available. Your pass at entry %s (revision %s).\n", revisiontext.Safe(r.Baseline.Entry), revisiontext.Safe(r.Baseline.Revision))
	default:
		fmt.Fprintf(&b, "Baseline: unavailable. %s\n", revisiontext.Safe(r.Baseline.Reason))
		b.WriteString("No other entry or reviewer's pass is used instead. The current document and all outstanding work follow.\n")
	}
	// Local cleanup locations, for this terminal only: never in a report.
	if r.HistoryDirectory != "" {
		fmt.Fprintf(&b, "Private history: %s\n", printable(r.HistoryDirectory))
	}
	if r.PassFile != "" {
		fmt.Fprintf(&b, "Your pass file: %s\n", printable(r.PassFile))
	}
	if r.DocumentID == "" && (r.HistoryDirectory != "" || r.PassFile != "") {
		b.WriteString("This file has no review yet. Creating one (doct init or a first comment) starts a new binding: the history and pass above stay on disk, and later rounds won't show where. Note these locations first.\n")
	}
	if c := r.Comparison; c != nil {
		b.WriteString("\nSource changes since your pass")
		coarse := false
		for _, e := range c.Inline {
			coarse = coarse || e.Coarse
		}
		switch {
		case len(c.Inline) == 0:
			b.WriteString(": none in Markdown\n")
		case coarse:
			b.WriteString(" (coarse: too different to align; one replacement covers the exact changed source)\n")
		default:
			fmt.Fprintf(&b, ": %d inline edits\n", len(c.Inline))
		}
		if !c.Touched.BeforeLimited {
			sections(&b, "Touched sections before", c.Touched.Before)
		}
		if !c.Touched.AfterLimited {
			sections(&b, "Touched sections after", c.Touched.After)
		}
		b.WriteString("\n")
		b.WriteString(revisiontext.Compare(*c))
	}
	if r.Baseline.State == "available" {
		records(&b, "New since your pass", r.New)
		records(&b, "Changed since your pass", r.Changed)
	}
	work(&b, r.Work)
	fmt.Fprintf(&b, "\nFull current document: doct read %s\n", shellWord(r.Path))
	if r.Comparison != nil {
		fmt.Fprintf(&b, "Both sides in full: %s --html -o NEW.html\n", inspectCommand(a))
	}
	if len(r.Work)+len(r.New)+len(r.Changed) != 0 {
		b.WriteString("Read a discussion: doct thread PATH ID\n")
	}
	b.WriteString("\nNothing was marked.")
	switch {
	case r.Baseline.State == "unavailable" && r.Baseline.Entry == "" && r.PassFile != "":
		b.WriteString(" Marking is refused until you remove only your pass file shown above; then inspect again.\n")
	case r.Baseline.State == "unavailable" && r.Baseline.Entry == "":
		b.WriteString(" Marking is refused until the problem above is fixed; then inspect again.\n")
	default:
		fmt.Fprintf(&b, " To record this exact state as your pass, run:\n  %s\n", markCommand(a, r.Guard))
	}
	return b.String()
}

func sections(b *strings.Builder, label string, list []insight.Section) {
	fmt.Fprintf(b, "%s:", label)
	if len(list) == 0 {
		b.WriteString(" none\n")
		return
	}
	b.WriteString("\n")
	for _, s := range list {
		heading := s.Heading
		if s.ID == "preamble" {
			heading = "(before the first heading)"
		}
		fmt.Fprintf(b, "  %s %s at byte %d\n", revisiontext.Safe(s.ID), revisiontext.Safe(heading), s.Start)
	}
}

func records(b *strings.Builder, label string, list []revision.RecordChange) {
	fmt.Fprintf(b, "\n%s:", label)
	if len(list) == 0 {
		b.WriteString(" none\n")
		return
	}
	b.WriteString("\n")
	for _, c := range list {
		fmt.Fprintf(b, "  %s %s in thread %s", revisiontext.Safe(c.Kind), revisiontext.Safe(c.ID), revisiontext.Safe(c.ThreadID))
		if c.Kind == "suggestion" {
			proposalStatus(b, c.Status, c.Result, c.AppliedRevision)
		}
		b.WriteString("\n")
	}
}

func proposalStatus(b *strings.Builder, status, result, applied string) {
	fmt.Fprintf(b, ": %s", revisiontext.Safe(status))
	switch result {
	case "applied":
		fmt.Fprintf(b, ", produced revision %s", revisiontext.Safe(applied))
	case "unknown":
		b.WriteString(", applied result unknown (recorded before upgrade)")
	}
}

func work(b *strings.Builder, groups []session.WorkGroup) {
	b.WriteString("\nOutstanding work")
	if len(groups) == 0 {
		b.WriteString(": none\n")
		return
	}
	b.WriteString(" by thread:\n")
	for _, g := range groups {
		fmt.Fprintf(b, "  Thread %s (%s, %s): %s\n", revisiontext.Safe(g.ThreadID), revisiontext.Safe(g.Status), revisiontext.Safe(g.Placement), revisiontext.Safe(strings.Join(g.Kinds, ", ")))
		for _, item := range g.Items {
			fmt.Fprintf(b, "    %s", revisiontext.Safe(item.Kind))
			for _, field := range [][2]string{
				{"message", item.MessageID}, {"request", item.RequestID}, {"address", item.AddressID},
				{"proposal", item.SuggestionID}, {"reason", item.Reason},
			} {
				if field[1] != "" {
					fmt.Fprintf(b, " %s %s", field[0], revisiontext.Safe(field[1]))
				}
			}
			if item.Stale {
				b.WriteString(" (stale)")
			}
			if item.Kind == "awaiting_verification" {
				b.WriteString(" (reported addressed, not verified)")
			}
			b.WriteString("\n")
		}
		for _, d := range g.Decided {
			fmt.Fprintf(b, "    decided proposal %s", revisiontext.Safe(d.SuggestionID))
			proposalStatus(b, d.Status, d.Result, d.AppliedRevision)
			b.WriteString("\n")
		}
	}
}
