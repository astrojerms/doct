package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/portable"
)

func portableCommand(args []string, out io.Writer) error {
	verb := args[0]
	if len(args) < 2 || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return fmt.Errorf("doct %s requires a local path", verb)
	}
	for _, arg := range args[1:] {
		if !utf8.ValidString(arg) {
			return errors.New("arguments must be valid UTF-8")
		}
	}
	input, args := args[1], args[2:]
	var output string
	var assets []string
	var discussions bool
	for len(args) > 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case verb == "pack" && name == "--with-discussions" && !inline && !discussions:
			discussions = true
		case name == "-o" && output == "", verb == "pack" && name == "--asset":
			if !inline && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				value, args = args[0], args[1:]
			}
			if value == "" {
				return fmt.Errorf("%s requires a path", name)
			}
			if name == "-o" {
				output = value
			} else {
				assets = append(assets, value)
			}
		default:
			return fmt.Errorf("unexpected argument %q for doct %s; see doct --help", name, verb)
		}
	}
	if output == "" {
		return fmt.Errorf("doct %s requires -o OUTPUT", verb)
	}
	if verb == "pack" {
		if err := portable.Pack(input, output, assets, discussions); err != nil {
			return err
		}
	} else if err := portable.Unpack(input, output); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, printable(output))
	return err
}
