package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/document"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "doct:", err)
		os.Exit(1)
	}
}

var errUsage = errors.New("usage: doct read [--json] PATH")

func run(args []string, stdout io.Writer) error {
	if len(args) < 2 || args[0] != "read" {
		return errUsage
	}
	args = args[1:]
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
