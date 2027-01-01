package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/buildinfo"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/tui"
)

func main() {
	args := os.Args[1:]
	if err := run(args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "doct:", diagnostic(err))
		if len(args) > 0 {
			switch args[0] {
			case "feedback", "present", "resume", "demo":
				if errors.Is(err, context.Canceled) {
					os.Exit(130)
				}
				if args[0] == "feedback" && errors.Is(err, context.DeadlineExceeded) {
					os.Exit(124)
				}
			}
		}
		os.Exit(1)
	}
}

func diagnostic(err error) string {
	return printable(err.Error())
}

// Errors and session responses can include untrusted terminal controls.
func printable(text string) string {
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return strconv.Quote(text)
		}
	}
	return text
}

const help = `Read and review Markdown or HTML locally or in a live session.

` + generalHelp + revisionHelp + "\n" + roundHelp + "\n" + syncHelp + "\n" +
	demoHelp + "\n" + presentationHelp + "\n" + servingHelp + reviewWorkHelp +
	workspaceHelp + "\n" + setupHelp + "\n" + mcpHelp + localHelp + sharingHelp

const generalHelp = `Usage (PATH is a local file or a session URL):
  doct version
  doct --version
  doct author [--set NAME | --clear] [--json]
  doct tui PATH [--author NAME] [--asset RELATIVE ...]
  doct read [--json] PATH
  doct artifacts PATH [--asset RELATIVE ...] [--json]
  doct questions PATH [--json]
  doct search PATH [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--json]
  doct init PATH
  doct highlight PATH --quote TEXT [--start N] [--author NAME]
  doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME] [--asset RELATIVE ...]
  doct comment PATH --target JSON --revision REV --expected-document-id ID [--instance INSTANCE] --body TEXT [--author NAME] [--asset RELATIVE ...]
  doct threads PATH [--open | --resolved] [--asset RELATIVE ...]
  doct thread PATH ID [--asset RELATIVE ...]
  doct reply PATH ID --body TEXT [--author NAME]
  doct resolve PATH ID
  doct reopen PATH ID
  doct reattach-candidates PATH ID [--start N --revision REV --cursor TOKEN] [--json]
  doct reattach PATH ID --quote TEXT [--start N]
  doct link PATH MESSAGE_ID
  doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN
  doct delete PATH MESSAGE_ID --guard TOKEN
  doct unhighlight PATH THREAD_ID --guard TOKEN
  doct delete-thread PATH THREAD_ID --guard TOKEN
  doct trash PATH
  doct undo PATH ID --guard TOKEN --undo ACTION_ID

In tui, press ? for keyboard help or q to quit. For --quote, use exact source
including markup. For repeated text, give --start as a zero-based UTF-8 byte
offset. Use --body=--text for a value beginning with --. Use doct author to
inspect, set or clear your saved terminal display name. Contributions use
--author, DOCT_AUTHOR, the saved name, then local, in that order. A display
name does not prove ownership.

Use doct questions to inspect design questions, recommendations and visible
answers. A stale answer still shows the original choice. Inspect its thread
by ID. Answer in a browser or terminal presentation with Send review.
Approval is feedback, not permission to act or a review request response.

Use doct artifacts PATH --json to discover diagrams, technical previews,
members, fenced code, tables and local image references. Copy a target from
artifacts or elements instead of --quote and --start. Supply the snapshot's
--revision and --expected-document-id ('' before initialization). A URL also
requires its --instance. Reply by thread ID, even if the target is unplaced.
Only text threads support reattach, request and suggest.

Use reattach-candidates to inspect exact copies of a text thread's quote
without moving it. Check the context, then use reattach with --quote,
--start and the inspected --revision. A single match can still be wrong.

For an image region, combine kind "region", the artifact and verified image
objects and a rect with integer x, y, width and height in basis points
(0–10000 from top left, positive area inside the image). Repeat --asset
for each local image to verify, relative to the Markdown file. Each command
needs its own grants. URLs use the listener's grants; workspaces have none.

Search matches literal text ignoring case in source, quotes and current
messages. Filters combine and limit results to discussions. For search,
--author filters by exact creator or participant name, not your identity.
Omit --query to browse threads. Source ranges are UTF-8 bytes, end exclusive.

Inspect thread for message IDs, guards and undo action IDs. Link gives a
message URL or a portable fragment for a file. Delete withdraws only the
chosen comment or reply. Unhighlight removes just the mark. Delete-thread
hides the whole discussion, including all messages; decide pending proposals
first. Inspect trash for deleted thread IDs and recovery controls. Edit and
deletion retain earlier text in the sidecar. Undo reverses the latest
reversible action on one target. Questions and evidence in review requests
are immutable; post a new request instead. If a guard is stale, inspect again.

The first highlight or comment creates PATH.doct.json; init is optional.
The sidecar can retain quotes after the source text is deleted. Recording
discussion history or verified message ownership upgrades the sidecar to
version 2. Review requests, responses and agent contributions require version
3. Sending or finishing a presented review requires version 4. Saving an
artifact discussion requires version 5. Sending a queued reply requires
version 6. The first address evidence, or an acceptance that records its
applied revision, requires version 7. Sending a design answer requires
version 8. Posting a technical artifact member requires version 9. Posting
a whole HTML artifact comment requires version 10. Upgrade all clients
before writing these formats.

`

const servingHelp = `Serve one local document:
  doct serve PATH [--addr 127.0.0.1:7331] [--asset RELATIVE ...]
  doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY [--asset RELATIVE ...]

Open the printed URL in a browser. Stop with Ctrl-C. Default loopback HTTP has
no authentication: use a trusted machine and don't forward the port.
Repeat --asset for each referenced local PNG, JPEG or passive SVG to
share with readers. Paths are relative to the document, not the working
directory. Images are loaded at startup; workspace serving has no grants.
To share one illustration:
  doct serve notes/plan.md --asset img/wireframe.svg
To review existing HTML on a free local port:
  doct serve notes.html --addr 127.0.0.1:0

Sharing beyond loopback requires a dedicated HTTPS host, a matching TLS
certificate and key, and a private JSON access file. List human accounts in
users (name, role and token) and agents in agents (name, token and grants for
specific document IDs). For example:
  doct serve plan.md --addr review.example.org:8443 \
    --access users.json --cert fullchain.pem --key privkey.pem

Sign in with a human token in the browser. For CLI, tui or MCP, set DOCT_TOKEN
securely in the environment, never in a URL or command argument. Set
DOCT_ORIGIN to the exact trusted HTTPS origin of the session:
  export DOCT_ORIGIN=https://review.example.org:8443
  doct threads "$DOCT_ORIGIN" --open
  doct tui "$DOCT_ORIGIN"

Credentials determine your name and role, not --author. Human readers can
inspect; commenters can also highlight, comment, reply, report addressed
feedback, answer requests, suggest and manage their own verified messages.
Editors can also assign, request, reject and moderate. Remote acceptance
requires a named HTTPS human editor with source_write: true. Changing the
access file revokes access until restart. Agents use separate HTTPS bearer
grants, never browser login.

`

const reviewWorkHelp = `Review work (local file or session URL):
  doct outline PATH
  doct section PATH ID
  doct changes PATH [--since CURSOR]
  doct watch PATH [--since CURSOR] --json
  doct suggest PATH THREAD_ID --with TEXT [--author NAME]
  doct accept PATH SUGGESTION_ID
  doct reject PATH SUGGESTION_ID
  doct assign PATH THREAD_ID --to NAME
  doct unassign PATH THREAD_ID
  doct inbox PATH --as NAME
  doct request PATH THREAD_ID --to NAME --body QUESTION [--author NAME]
  doct complete PATH REQUEST_ID --body EVIDENCE --revision REV [--author NAME]
  doct approve PATH REQUEST_ID --body EVIDENCE --revision REV [--author NAME]
  doct address PATH THREAD_ID --message MESSAGE_ID --revision REV --guard TOKEN
      (--body EVIDENCE | --body-stdin) [--suggestion SUGGESTION_ID | --start N --end N] [--author NAME]
  doct summary PATH
  doct notifications PATH --as NAME

Use a section ID from outline to read the section including subheadings.
Changes returns a cursor for --since. Watch streams one JSON object per change.
Inbox lists open assignments and @mentions. Notifications also show requests,
answers and replies. Supply handles without @. Only the named reviewer can
answer a request, using its message ID and reviewed revision. Neither outcome
resolves a thread or applies an edit. Summary separates current and stale work.

Address reports that an earlier comment, reply or request question on an
open thread was addressed. Inspect the thread first and pass its revision and
guard. Optionally link one same-thread --suggestion, or the revised bytes as
--start and --end on that revision (--start 0 must be explicit). It is shown
as reported addressed: it never answers, resolves, approves, decides or edits.
Summary also lists remaining work per thread: needs_response,
awaiting_verification, placement_check and pending_decision, with decided
proposals as context. Read bodies with thread. To ask for another round,
post a new guarded request on the current passage (or reply on a detached
or artifact discussion); never retry a write after a lost confirmation
until the thread shows whether it landed.

Suggest proposes a replacement (--with '' for deletion); only accept applies
it. Inspect the exact proposal with thread. A changed source revision
or moved target prevents acceptance. Reject stale proposals and suggest again.
One-shot review commands accept --json. Add --revision REV to a write to
require the source revision from doct read --json PATH. For the review work
above, add --guard TOKEN from the thread target in doct thread to require
that entire discussion unchanged. URL accept requires both --guard and
--revision.

`

const mcpHelp = `MCP over stdio (reader by default):
  doct mcp PATH --as NAME [--role reader|commenter|editor] [--review REVIEW_ID] [--asset RELATIVE ...]
  doct mcp HTTPS_URL --as NAME [--role reader|commenter|proposer]

Use one local file or a protected session with matching agent credentials.
For a local presentation, --review adds read-only feedback polling for the
matching file and review ID. It grants no additional write permission.
The launch role cannot expand an agent's grant. Remote agents may read;
commenters may also comment, reply, report addressed feedback and answer
addressed requests; proposers may also suggest. No remote agent can accept.

`

const localHelp = `Local files only:
  doct reference PATH THREAD_ID
  doct follow PATH REF [--json]
  doct reply PATH ID --revision REV --guard TOKEN (--body-stdin | --body TEXT) [--author NAME] [--json]
  doct purge PATH ID
  doct purge PATH ID --confirm GUARD

For reference, follow and guarded reply, choose a trusted .md or .markdown
file with its adjacent review. Reference prints just one doct:v1: token.
Inspect it before sharing it in a GitHub pull request. It grants no access.
Follow takes that token alone as REF and shows today's discussion only if
the review, exact Markdown revision and thread selection still match.

To reply to a thread as inspected, use the revision and the thread's own
guard from doct thread PATH ID --json. With both, --body-stdin reads exact
nonblank UTF-8 through EOF instead of taking the body on the command line.
If confirmation is lost, inspect the thread before retrying.

Purge first previews one message's retained history or a deleted thread
and all descendants. Only repeat with --confirm and the preview guard to
permanently remove that recovery data. Undo will stop working. This is not
secure disk erasure: Git history, other branches, backups, archives, old
exports and recipients' copies remain. No URL or MCP session can purge.

`

const sharingHelp = `Share local files offline:
  doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]
  doct unpack FILE.doct -o NEW_DIRECTORY
  doct export PATH --html -o NEW.html [--asset RELATIVE ...] [--with-discussions]
  doct merge BASE OURS THEIRS

Pack the original source and any assets you name relative to its directory
(repeat --asset for each file). Unpack into a new directory on Linux or macOS.
Unpacking does not grant access to images. Name them again with --asset
when serving, presenting or exporting the document. Export embeds only
referenced, granted images in a standalone HTML page. Use new output paths.
Pack and export omit discussions by default. Adding --with-discussions
includes current discussion, not recovery data. Quotes and replies may
still reveal text removed from the document. Region discussions retain
the original image path and digest even when the image isn't shared.

Merge takes three discussion sidecars, not source files. As a Git merge driver
use doct merge %O %A %B. Only a clean merge replaces OURS; conflicts leave the
files unchanged and exit nonzero.
`

var errUsage = errors.New("usage: doct read [--json] PATH or doct --help for review commands")

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(stdout, help)
		return err
	}
	switch args[0] {
	case "help":
		return commandHelp(args[1:], stdout)
	case "version", "--version":
		if len(args) != 1 {
			return errors.New("usage: doct version or doct --version")
		}
		_, err := fmt.Fprintln(stdout, "doct", buildinfo.Version())
		return err
	case "read":
		return read(args[1:], stdout)
	case "reference", "follow":
		return referenceCommand(args, stdout)
	case "workspace":
		return workspaceCommand(args[1:], stdout)
	case "sync":
		return syncCommand(args[1:], stdout)
	case "setup":
		return setupCommand(args[1:], stdout)
	case "doctor":
		return doctorCommand(args[1:], stdout)
	case "demo":
		return demo(args[1:], stdout)
	case "edit":
		// A positional message ID always belongs to the guarded review command.
		if len(args) <= 2 || strings.HasPrefix(args[2], "-") {
			return revisionCommand(args, stdout)
		}
	case "checkpoint", "history", "show", "compare", "restore":
		return revisionCommand(args, stdout)
	case "round":
		return roundCommand(args, stdout)
	case "present", "resume":
		return present(args, os.Stdin, stdout)
	case "feedback":
		return feedback(args, stdout)
	case "sessions", "archive", "promote", "cleanup":
		return lifecycle(args, stdout, os.Stderr)
	case "serve":
		if len(args) < 2 {
			return errServeUsage
		}
		return serve(args[1], args[2:], false, stdout)
	case "pack", "unpack":
		return portableCommand(args, stdout)
	case "export":
		return exportCommand(args, stdout)
	case "merge":
		return mergeCommand(args, stdout)
	}
	cmd := newCommand(args[0])
	if err := cmd.parse(args[1:]); err != nil {
		return err
	}
	if cmd.Op == "mcp" {
		// A presentation admits grants against its own bound directory.
		return cmd.runMCP(context.Background(), os.Stdin, stdout)
	}
	if len(cmd.assets) != 0 {
		images, err := portable.Images(cmd.path, cmd.assets)
		if err != nil {
			return err
		}
		cmd.Images = images
	}
	if cmd.Op == "tui" {
		return tui.Run(cmd.path, cmd.Author, stdout, cmd.Images)
	}
	return cmd.run(stdout)
}

func (c command) run(out io.Writer) error {
	if c.Op != "watch" {
		return c.execute(context.Background(), out)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Keep delivery serial, but let main exit on a signal even if a
	// stalled reader leaves the watch blocked in a stdout write.
	done := make(chan error, 1)
	go func() { done <- c.execute(ctx, out) }()
	select {
	case <-ctx.Done():
	case err := <-done:
		if ctx.Err() == nil {
			return err
		}
	}
	return nil
}

func read(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	asJSON := args[0] == "--json"
	if asJSON {
		args = args[1:]
	}
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return errUsage
	}
	if asJSON && !utf8.ValidString(args[0]) {
		return errors.New("cannot represent path in JSON: not valid UTF-8")
	}

	path := args[0]
	if !asJSON && !session.Remote(path) {
		// No digest or string conversion needed for plain local reads.
		doc, err := document.Read(path)
		if err != nil {
			return err
		}
		_, err = stdout.Write(doc.Markdown)
		return err
	}
	cmd := newCommand("read")
	cmd.path, cmd.asJSON = path, asJSON
	return cmd.run(stdout)
}
