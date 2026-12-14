package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/exporthtml"
	"github.com/astrojerms/doct/internal/session"
)

func exportCommand(args []string, out io.Writer) error {
	usage := errors.New("usage: doct export PATH --html -o NEW.html [--with-discussions]")
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be valid UTF-8")
		}
	}
	if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return usage
	}
	path, args := args[1], args[2:]
	var html, discussions bool
	var output string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--html" && !html:
			html = true
		case arg == "--with-discussions" && !discussions:
			discussions = true
		case arg == "-o" && output == "" && len(args) > 0 && args[0] != "" && !strings.HasPrefix(args[0], "-"):
			output, args = args[0], args[1:]
		default:
			return usage
		}
	}
	if !html || output == "" {
		return usage
	}
	if session.Remote(path) || session.Remote(output) {
		return errors.New("export requires local files, not session URLs")
	}
	if ext := strings.ToLower(filepath.Ext(output)); ext != ".html" && ext != ".htm" {
		return errors.New("export output must be a new .html or .htm file")
	}
	if err := exporthtml.Export(path, output, discussions); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "Exported %s\n", printable(output))
	return err
}
