package main

import (
	"context"
	"encoding/json"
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
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/mcp"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/tui"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "doct:", diagnostic(err))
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

Usage (PATH is a local file or a session URL):
  doct version
  doct --version
  doct tui PATH [--author NAME]
  doct read [--json] PATH
  doct init PATH
  doct highlight PATH --quote TEXT [--start N] [--author NAME]
  doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME]
  doct threads PATH [--open | --resolved]
  doct thread PATH ID
  doct reply PATH ID --body TEXT [--author NAME]
  doct resolve PATH ID
  doct reopen PATH ID
  doct reattach PATH ID --quote TEXT [--start N]

In tui, press ? for keyboard help or q to quit. For --quote, use exact source
including markup. For repeated text, give --start as a zero-based UTF-8 byte
offset. Use --body=--text for a value beginning with --. Display names default
to DOCT_AUTHOR or local, except in authenticated sessions.

The first highlight or comment creates PATH.doct.json; init is optional.
The sidecar can retain quotes after the source text is deleted.

Serve one local document:
  doct serve PATH [--addr 127.0.0.1:7331]
  doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY

Open the printed URL in a browser. Stop with Ctrl-C. Default loopback HTTP has
no authentication: use a trusted machine and don't forward the port.
To review existing HTML on a free local port:
  doct serve notes.html --addr 127.0.0.1:0

Sharing beyond loopback requires a dedicated HTTPS host, a matching TLS
certificate and key, and a private JSON access file. Its users array lists
each name, role (reader, commenter or editor) and secret token. For example:
  doct serve plan.md --addr review.example.org:8443 \
    --access users.json --cert fullchain.pem --key privkey.pem

Sign in with your token in the browser. For CLI or tui, supply DOCT_TOKEN
securely in the environment, never in a URL or command argument. Set
DOCT_ORIGIN to the exact trusted HTTPS origin of the session:
  export DOCT_ORIGIN=https://review.example.org:8443
  doct threads "$DOCT_ORIGIN" --open
  doct tui "$DOCT_ORIGIN"

Credentials determine your name and role, not --author. Readers can inspect;
commenters can also highlight, comment and reply. Editors can manage the
discussion, not edit the source.

Local files only:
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
  doct mcp PATH --as NAME [--role reader|commenter|editor]

Use a section ID from outline to read the section including subheadings.
Changes returns a cursor for --since. Watch streams one JSON object per change.
Suggest proposes a replacement (--with '' for deletion); only accept edits
Markdown. Inspect proposals with thread. Inbox lists open assignments and
@mentions. MCP serves one file over stdio, with the reader role by default.

One-shot review commands above accept --json. Add --revision REV to a review
write to require the source revision from doct read --json PATH.

Share local files offline:
  doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]
  doct unpack FILE.doct -o NEW_DIRECTORY
  doct export PATH --html -o NEW.html [--with-discussions]
  doct merge BASE OURS THEIRS

Pack the original source and any assets you name relative to its directory
(repeat --asset for each file). Unpack into a new directory on Linux or macOS.
Export creates a standalone HTML page for offline reading. Use new output paths.
Pack and export omit discussions by default. Adding --with-discussions can
reveal deleted text.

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
	case "version", "--version":
		if len(args) != 1 {
			return errors.New("usage: doct version or doct --version")
		}
		_, err := fmt.Fprintln(stdout, "doct", buildinfo.Version())
		return err
	case "read":
		return read(args[1:], stdout)
	case "serve":
		return serve(args[1:], stdout)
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
	switch cmd.Op {
	case "tui":
		return tui.Run(cmd.path, cmd.Author, stdout)
	case "mcp":
		return mcp.Run(context.Background(), cmd.path, cmd.Author, cmd.role, os.Stdin, stdout)
	case "watch":
		if session.Remote(cmd.path) {
			return errors.New("watch requires a local file, not a session URL")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		// Keep delivery serial, but let main exit on a signal even if a
		// stalled reader leaves the watch blocked in a stdout write.
		done := make(chan error, 1)
		go func() {
			enc := json.NewEncoder(stdout)
			done <- insight.Watch(ctx, cmd.path, cmd.Since, func(d insight.Delta) error {
				return enc.Encode(d)
			})
		}()
		select {
		case <-ctx.Done():
		case err := <-done:
			if ctx.Err() == nil {
				return err
			}
		}
		return nil
	}
	return cmd.run(stdout)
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
		return fmt.Errorf("cannot represent path %q in JSON: not valid UTF-8", args[0])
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
