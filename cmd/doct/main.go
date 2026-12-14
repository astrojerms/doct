package main

import (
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
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "doct:", diagnostic(err))
		os.Exit(1)
	}
}

// File system errors can include literal paths supplied by the caller.
func diagnostic(err error) string {
	text := err.Error()
	for _, r := range text {
		if !unicode.IsPrint(r) {
			return strconv.Quote(text)
		}
	}
	return text
}

const help = `Read and review local Markdown.

Usage:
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

All review commands accept --json. Add --revision REV to any write to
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
	if args[0] == "read" {
		return read(args[1:], stdout)
	}
	cmd := command{name: args[0]}
	if err := cmd.parse(args[1:]); err != nil {
		return err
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

	doc, err := document.Read(args[0])
	if err != nil {
		return err
	}
	if !asJSON {
		_, err := stdout.Write(doc.Markdown)
		return err
	}
	return json.NewEncoder(stdout).Encode(struct {
		Path     string `json:"path"`
		Revision string `json:"revision"`
		Markdown string `json:"markdown"`
	}{
		Path:     doc.Path,
		Revision: doc.Revision(),
		Markdown: string(doc.Markdown),
	})
}
