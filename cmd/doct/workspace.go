package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/mcp"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/tui"
	"github.com/astrojerms/doct/internal/workspace"
)

const workspaceHelp = `Review an explicit workspace (ROOT is local; ORIGIN is a session root URL):
  doct workspace ROOT init FILE...
  doct workspace ROOT migrate ID --to project|adjacent
  doct workspace ROOT serve [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]
  doct workspace ROOT|ORIGIN list [--json]
  doct workspace ROOT|ORIGIN search [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--offset N] [--json]
  doct workspace ROOT|ORIGIN inbox [--as HANDLE] [--offset N] [--json]
  doct workspace ROOT|ORIGIN doc ID COMMAND ... [--json]
  doct workspace ROOT|ORIGIN doc ID link [MESSAGE_ID | --thread THREAD_ID | --revision REV --start N --end M] [--json]
  doct workspace ROOT|ORIGIN doc ID follow FRAGMENT [--json]
  doct workspace ROOT|ORIGIN tui [--author NAME] [--link FRAGMENT]
  doct workspace ROOT|HTTPS_ORIGIN mcp --as HANDLE --allow ID[,ID...] [--role ROLE]

Initialize each file with doct init first. Workspace init takes only those
root-relative paths and creates doct.workspace.json. Review it before use.
Reviews stay adjacent by default. To move them, stop writers, finish pending
acceptances, back up, set storage in the configuration and migrate each ID.
Move back to adjacent before using single-file tools. Protected users need
explicit documents in the separate private access file.

Use the exact document ID from list, never a path or prefix. After doc ID,
use a review command without PATH, e.g. doc ID read --json, doc ID questions
or doc ID threads.
For artifact comments, doc ID supplies --expected-document-id. Use the
--revision and, on URLs, --instance from doc ID artifacts --json.
No per-document init, purge, sharing or editor launch. Link prints a portable
fragment; follow checks it in this workspace without opening a viewer. Passage
links use exact UTF-8 byte ranges, end exclusive. Search and inbox return up
to 200 rows; advance --offset by the number returned. If doc ID search exceeds
200 matches, use workspace search instead. Local and open inbox require --as;
protected inbox uses your login. MCP requires an explicit list of IDs; the
launch role (reader by default) cannot expand an HTTPS agent grant.
`

var errWorkspaceUsage = errors.New("usage: doct workspace ROOT|ORIGIN COMMAND; see doct workspace --help")

func workspaceCommand(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, workspaceHelp)
		return err
	}
	if len(args) < 2 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return errWorkspaceUsage
	}
	if err := validArgs(args); err != nil {
		return err
	}
	target, op, args := args[0], args[1], args[2:]
	if (op == "init" || op == "migrate" || op == "serve") && !workspace.ValidRoot(target) {
		return errors.New("workspace init, migrate and serve require a local workspace root")
	}
	cmd := newCommand(op)
	cmd.path = target
	switch op {
	case "init":
		if len(args) == 0 {
			return errors.New("usage: doct workspace ROOT init FILE...")
		}
		for _, path := range args {
			if strings.HasPrefix(path, "-") {
				return errors.New("workspace init expects only relative file names")
			}
		}
		if err := project.Init(target, args); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Created", project.Filename)
		return err
	case "migrate":
		return cmd.migrate(args, out)
	case "serve":
		return serve(target, args, true, out)
	case "list", "search", "inbox":
		return cmd.queryWorkspace(args, out)
	case "doc":
		if len(args) < 2 || !project.ValidID(args[0]) {
			return errors.New("workspace doc requires an exact document ID and review command")
		}
		cmd.DocumentID, cmd.Op = args[0], args[1]
		if err := cmd.parse(args[2:]); err != nil {
			return err
		}
		return cmd.run(out)
	case "tui":
		var link string
		if err := cmd.options(args, map[string]*string{"--author": &cmd.Author, "--link": &link}); err != nil {
			return err
		}
		if err := cmd.resolveWorkspaceAuthor(); err != nil {
			return err
		}
		return tui.RunWorkspace(target, cmd.Author, link, out)
	case "mcp":
		var allow string
		if err := cmd.options(args, map[string]*string{"--as": &cmd.Author, "--role": &cmd.role, "--allow": &allow}); err != nil {
			return err
		}
		if cmd.Author == "" || allow == "" {
			return errors.New("workspace mcp requires --as HANDLE and --allow ID[,ID...]")
		}
		return mcp.RunWorkspace(context.Background(), target, cmd.Author, cmd.role, allow, os.Stdin, out)
	default:
		return errWorkspaceUsage
	}
}

func (c *command) resolveWorkspaceAuthor() error {
	// With credentials, the authenticated actor is the only author. Never
	// forward or bound a display preference that the session won't use.
	if session.Remote(c.path) && os.Getenv("DOCT_TOKEN") != "" {
		c.Author = ""
		return nil
	}
	if err := c.resolveAuthor(); err != nil {
		return err
	}
	if len(c.Author) > catalog.MaxFieldBytes {
		return fmt.Errorf("workspace names cannot exceed %d UTF-8 bytes", catalog.MaxFieldBytes)
	}
	return nil
}

func (c command) migrate(args []string, out io.Writer) error {
	if len(args) == 0 || !project.ValidID(args[0]) {
		return errors.New("usage: doct workspace ROOT migrate ID --to project|adjacent")
	}
	var to string
	if err := c.options(args[1:], map[string]*string{"--to": &to}); err != nil {
		return err
	}
	if to != project.Shared && to != project.Adjacent {
		return errors.New("migration requires --to project or --to adjacent")
	}
	p, err := project.Open(c.path)
	if err != nil {
		return err
	}
	defer p.Close()
	if err := p.Migrate(args[0], to); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Document %q uses %s storage.\n", args[0], to)
	return err
}

// These workspace operations have no path argument. A missing selector means
// the document itself only for link, never for a malformed passage or follow.
func (c *command) parseDestination(args []string) error {
	switch c.Op {
	case "read":
		return c.options(args, nil)
	case "follow":
		if len(args) == 0 {
			return errors.New("follow requires a workspace fragment")
		}
		target, err := catalog.Parse(args[0])
		if err != nil {
			return err
		}
		if target.DocumentID != c.DocumentID {
			return catalog.ErrUnavailable
		}
		c.Fragment = args[0]
		return c.options(args[1:], nil)
	}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if strings.TrimSpace(args[0]) == "" {
			return errors.New("link requires a nonblank message ID")
		}
		c.ID = args[0]
		return c.options(args[1:], nil)
	}
	var start, end string
	if err := c.options(args, map[string]*string{
		"--thread": &c.ThreadID, "--revision": &c.Revision, "--start": &start, "--end": &end,
	}); err != nil {
		return err
	}
	if c.Revision == "" && start == "" && end == "" {
		return nil
	}
	if c.ThreadID != "" || c.Revision == "" || start == "" || end == "" {
		return errors.New("passage link requires only --revision, --start and --end")
	}
	lo, err := decimal("--start", start)
	if err != nil {
		return err
	}
	hi, err := decimal("--end", end)
	if err != nil {
		return err
	}
	if lo >= hi {
		return errors.New("--end must be greater than --start")
	}
	c.Start, c.End = &lo, &hi
	return nil
}

func (c command) queryWorkspace(args []string, out io.Writer) error {
	q := catalog.Query{Op: c.Op}
	var offset string
	var values map[string]*string
	switch c.Op {
	case "search":
		values = map[string]*string{
			"--query": &q.Query, "--author": &q.Author, "--assignee": &q.Assignee,
			"--status": &q.Status, "--offset": &offset,
		}
	case "inbox":
		values = map[string]*string{"--as": &q.As, "--offset": &offset}
	}
	if err := c.options(args, values); err != nil {
		return err
	}
	if offset != "" {
		n, err := decimal("--offset", offset)
		if err != nil {
			return err
		}
		q.Offset = n
	}
	client, err := workspace.Open(c.path)
	if err != nil {
		return err
	}
	defer client.Close()
	result, err := client.Query(context.Background(), q)
	if err != nil {
		return err
	}
	if c.asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	w := bufio.NewWriter(out)
	if c.Op == "list" {
		if len(result.Documents) == 0 {
			fmt.Fprintln(w, "No available documents.")
		}
		for _, d := range result.Documents {
			fmt.Fprintf(w, "%q  %s  %d open / %d total threads\n", d.Path, printable(d.DocumentID), d.Open, d.Threads)
		}
		return w.Flush()
	}
	if len(result.Matches) == 0 {
		fmt.Fprintln(w, "No matches.")
	}
	for _, m := range result.Matches {
		fmt.Fprintf(w, "%q  %s at %s", m.Path, printable(m.DocumentID), printable(m.Revision))
		if m.Kind == "passage" {
			fmt.Fprintf(w, ", bytes [%d, %d)", m.Start, m.End)
		} else {
			fmt.Fprintf(w, ", thread %q", m.ThreadID)
			if m.MessageID != "" {
				fmt.Fprintf(w, ", message %q", m.MessageID)
			}
		}
		if len(m.Reasons) != 0 {
			fmt.Fprintf(w, " (%s)", printable(strings.Join(m.Reasons, ", ")))
		}
		fmt.Fprintf(w, ": %q\n", m.Snippet)
		if !m.Target.IsZero() {
			fmt.Fprintf(w, "  Target: %s\n", printable(m.Target.String()))
		}
		fmt.Fprintf(w, "  %s\n", printable(m.Fragment))
	}
	if result.Partial {
		fmt.Fprintln(w, "Partial results: some discussions have IDs too long for a portable link.")
	}
	if result.HasMore {
		fmt.Fprintf(w, "More results: repeat with --offset %d\n", q.Offset+len(result.Matches))
	}
	return w.Flush()
}
