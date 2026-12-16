package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/exporthtml"
	"github.com/astrojerms/doct/internal/session"
)

func exportCommand(args []string, out io.Writer) error {
	usage := errors.New("usage: doct export PATH --html -o NEW.html [--asset RELATIVE ...] [--with-discussions]")
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return usage
	}
	path, args := args[1], args[2:]
	var html, discussions bool
	var output string
	var assets []string
	for len(args) > 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--html" && !inline && !html:
			html = true
		case name == "--with-discussions" && !inline && !discussions:
			discussions = true
		case name == "-o" && !inline && output == "", name == "--asset":
			value, args = pathValue(value, inline, args)
			if value == "" {
				return usage
			}
			if name == "-o" {
				output = value
			} else {
				assets = append(assets, value)
			}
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
	if err := exporthtml.Export(path, output, discussions, assets); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "Exported %s\n", printable(output))
	return err
}
