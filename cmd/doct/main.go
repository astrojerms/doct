package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/document"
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

const help = `Read and review Markdown locally or in a live session.

Usage:
  doct serve PATH [--addr 127.0.0.1:7331]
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

Serve a local file on loopback and open the printed URL in a browser.
Use --addr 127.0.0.1:0 for a free port. Stop the server with Ctrl-C.
For read, tui and review commands, PATH can also be the session URL.
In tui, press ? for keyboard help or q to quit.

Non-interactive review commands accept --json. Add --revision REV to any write to
require the Markdown revision from doct read --json PATH.
Use exact Markdown source for --quote. For repeated text, give --start
as a zero-based UTF-8 byte offset. Use --body=--text for a value beginning
with --. Authors are display names, defaulting to DOCT_AUTHOR or local.

The first highlight or comment creates PATH.doct.json; init is optional.
The sidecar can retain quotes after the source text is deleted.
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
	case "read":
		return read(args[1:], stdout)
	case "serve":
		return serve(args[1:], stdout)
	}
	cmd := command{name: args[0]}
	if err := cmd.parse(args[1:]); err != nil {
		return err
	}
	if cmd.name == "tui" {
		return tui.Run(cmd.path, cmd.author, stdout)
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
	var revision, markdown string
	if session.Remote(path) {
		view, err := session.Read(context.Background(), path)
		if err != nil {
			return err
		}
		if !asJSON {
			_, err := io.WriteString(stdout, view.Markdown)
			return err
		}
		revision, markdown = view.Revision, view.Markdown
	} else {
		// Reading local Markdown must work even if its review is corrupt.
		doc, err := document.Read(path)
		if err != nil {
			return err
		}
		if !asJSON {
			_, err := stdout.Write(doc.Markdown)
			return err
		}
		revision, markdown = doc.Revision(), string(doc.Markdown)
	}
	return json.NewEncoder(stdout).Encode(struct {
		Path     string `json:"path"`
		Revision string `json:"revision"`
		Markdown string `json:"markdown"`
	}{
		Path:     path,
		Revision: revision,
		Markdown: markdown,
	})
}
