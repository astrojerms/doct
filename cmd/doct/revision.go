package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/astrojerms/doct/internal/editor"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/revisionhtml"
	"github.com/astrojerms/doct/internal/revisiontext"
	"github.com/astrojerms/doct/internal/session"
)

const revisionHelp = `Edit and compare local Markdown (Linux and macOS):
  doct edit PATH [--asset RELATIVE ...]
  doct checkpoint PATH [--asset RELATIVE ...] [--json]
  doct history PATH [--json]
  doct show PATH VERSION [--json]
  doct compare PATH FROM TO [--asset RELATIVE ...] [--json | --html -o NEW.html]
  doct restore PATH ID [--asset RELATIVE ...] [--confirm GUARD] [--json]

Use a trusted local .md or .markdown file with an adjacent review. For a new
review, run doct init PATH first. Move a project review back before editing.
No URLs or managed copies. In a terminal, edit without a MESSAGE_ID opens
the Markdown editor: Ctrl+D compares, Ctrl+S saves and Ctrl+Q quits. To
correct a message instead, use doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN.

Checkpoint records the file now. Changed saves and restores keep both versions.
History lists private plaintext copies in recording order and their directory.
Nothing is pruned automatically. Use a whole entry ID, not a revision hash,
or current for the file on disk as VERSION, FROM or TO. Show escapes controls;
use --json for exact Markdown. Compare projects today's discussions on both
versions. A new standalone HTML comparison is a sensitive copy.

Repeat --asset for each live image, relative to the Markdown file. Compare
accepts grants only with current. A restore preview uses today's grants, not
historical images. Stop to cancel, or repeat with the same grants and the
printed --confirm guard. Only Markdown is replaced, not images or discussion.
Avoid simultaneous saves in other editors: doct cannot lock them out.
`

type revisionArgs struct {
	revision.Options
	from, to, confirm, output string
	asJSON                    bool
}

func (a *revisionArgs) parse(args []string) error {
	if err := validArgs(args); err != nil {
		return err
	}
	op, args := args[0], args[1:]
	if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "-") || session.Remote(args[0]) {
		return fmt.Errorf("doct %s requires a local Markdown path, not a session URL", op)
	}
	a.Path, args = args[0], args[1:]
	if op == "show" || op == "restore" || op == "compare" {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("doct %s requires a version after the path; see doct history PATH", op)
		}
		a.from, args = args[0], args[1:]
	}
	if op == "compare" {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
			return errors.New("doct compare requires two versions: FROM TO")
		}
		a.to, args = args[0], args[1:]
	}
	live := op == "edit" || op == "checkpoint" || op == "restore" || op == "compare" && (a.from == "current" || a.to == "current")
	var html bool
	for len(args) > 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !a.asJSON && op != "edit":
			a.asJSON = true
		case name == "--html" && !inline && !html && op == "compare":
			html = true
		case name == "-o" && !inline && a.output == "" && op == "compare":
			a.output, args = pathValue(value, inline, args)
			if a.output == "" || session.Remote(a.output) {
				return errors.New("-o requires a new local HTML file")
			}
		case name == "--asset" && live:
			value, args = pathValue(value, inline, args)
			if strings.TrimSpace(value) == "" {
				return errors.New("--asset requires a relative path")
			}
			a.Assets = append(a.Assets, value)
		case name == "--confirm" && op == "restore" && a.confirm == "":
			a.confirm, args = pathValue(value, inline, args)
			if strings.TrimSpace(a.confirm) == "" {
				return errors.New("--confirm requires the guard from a restore preview")
			}
		case op == "edit":
			return errors.New("doct edit PATH takes only --asset; to correct a message use doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN")
		default:
			return fmt.Errorf("unexpected argument for doct %s; see doct --help", op)
		}
	}
	if html != (a.output != "") || html && a.asJSON {
		return errors.New("use --html -o NEW.html together, without --json")
	}
	return nil
}

func revisionCommand(args []string, out io.Writer) error {
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		_, err := io.WriteString(out, revisionHelp)
		return err
	}
	var a revisionArgs
	if err := a.parse(args); err != nil {
		return err
	}
	switch args[0] {
	case "edit":
		return editor.Run(a.Options)
	case "history":
		list, err := revision.History(a.Options)
		if err != nil {
			return err
		}
		if a.asJSON {
			return json.NewEncoder(out).Encode(list)
		}
		return printHistory(out, list)
	case "checkpoint":
		r, err := revision.Checkpoint(a.Options)
		if err != nil {
			return err
		}
		if a.asJSON {
			return json.NewEncoder(out).Encode(r)
		}
		return printEntry(out, r.Entry)
	case "show":
		r, err := revision.Show(a.Options, a.from)
		if err != nil {
			return err
		}
		if a.asJSON {
			return json.NewEncoder(out).Encode(r)
		}
		_, err = io.WriteString(out, revisiontext.Show(r.Version))
		return err
	case "compare":
		c, err := revision.Compare(a.Options, a.from, a.to)
		if err != nil {
			return err
		}
		if a.asJSON {
			return json.NewEncoder(out).Encode(c)
		}
		if a.output != "" {
			if err := revisionhtml.Write(a.output, c); err != nil {
				return err
			}
			_, err = fmt.Fprintln(out, "Wrote standalone comparison (sensitive copy):", printable(a.output))
			return err
		}
		_, err = io.WriteString(out, revisiontext.Compare(c))
		return err
	case "restore":
		r, err := revision.Restore(a.Options, a.from, a.confirm)
		if err != nil {
			return err
		}
		if a.asJSON {
			return json.NewEncoder(out).Encode(r)
		}
		return printRestore(out, r, a.Assets)
	}
	return errUsage
}

func printEntry(out io.Writer, entry revision.Entry) error {
	origin := entry.Kind
	if entry.RestoredFrom != "" {
		origin += " from " + entry.RestoredFrom
	}
	if _, err := fmt.Fprintf(out, "%s  %s  %s  %s\n", entry.ID, entry.CreatedAt, origin, entry.Revision); err != nil {
		return err
	}
	for _, image := range entry.Images {
		if _, err := fmt.Fprintf(out, "  image %q  %s\n", image.Path, image.SHA256); err != nil {
			return err
		}
	}
	return nil
}

func printHistory(out io.Writer, list revision.Listing) error {
	if _, err := fmt.Fprintf(out, "current  %s  %s\nPrivate history: %s\n", list.Revision, printable(list.Path), printable(list.Directory)); err != nil {
		return err
	}
	if list.Interrupted {
		if _, err := fmt.Fprintln(out, "Interrupted write; outcome unknown. Compare current with the last entry (verified outgoing version).\nWrites are blocked. Preserve wanted copies privately and move the whole history directory aside while inactive."); err != nil {
			return err
		}
	}
	if len(list.Entries) == 0 {
		_, err := fmt.Fprintln(out, "No recorded versions. Use doct checkpoint PATH to keep the current file.")
		return err
	}
	for _, entry := range list.Entries {
		if err := printEntry(out, entry); err != nil {
			return err
		}
	}
	return nil
}

func printRestore(out io.Writer, r revision.Restoration, assets []string) error {
	if r.State == "restored" {
		if _, err := fmt.Fprintln(out, "Restored Markdown only. Images and discussion are unchanged. New history entry:"); err != nil {
			return err
		}
		return printEntry(out, *r.Entry)
	}
	if _, err := fmt.Fprintf(out, "Restore preview: Markdown only. Images and discussion will not be restored.\nBoth sides use today's grants. For historical images, use doct compare PATH current %s.\n", r.Selected.ID); err != nil {
		return err
	}
	if _, err := io.WriteString(out, revisiontext.Compare(*r.Comparison)); err != nil {
		return err
	}
	if r.State == "unchanged" {
		_, err := fmt.Fprintln(out, "Markdown unchanged. No files replaced or history added.")
		return err
	}
	var command strings.Builder
	fmt.Fprintf(&command, "doct restore %s %s", shellWord(r.Path), r.Selected.ID)
	for _, asset := range assets {
		fmt.Fprintf(&command, " --asset=%s", shellWord(asset))
	}
	_, err := fmt.Fprintf(out, "Stop here to cancel. To replace Markdown and keep both versions in private history, confirm with:\n  %s --confirm %s\n", command.String(), r.Guard)
	return err
}

// Keep the confirmation copyable in bash and zsh without interpreting any
// part of a file name as shell syntax or emitting raw terminal controls.
func shellWord(s string) string {
	if strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_./-", r))
	}) < 0 {
		return s
	}
	var b strings.Builder
	b.WriteString("$'")
	for _, r := range s {
		switch {
		case r == '\\' || r == '\'':
			b.WriteByte('\\')
			b.WriteRune(r)
		case !unicode.IsPrint(r):
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, `\%03o`, c)
			}
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
