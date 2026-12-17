package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/astrojerms/doct/internal/setup"
)

const setupHelp = `Manage the bundled doct agent skill offline (Linux and macOS):
  doct setup install [--skills-dir DIR] [--json]
  doct setup status [--skills-dir DIR] [--json]
  doct setup uninstall [--skills-dir DIR] [--json]

Use your host's skills directory (default: $HOME/.agents/skills). For a
project, run from its root with --skills-dir .agents/skills. Use the same
directory each time. Install creates or updates doct/SKILL.md. Status writes
nothing. Uninstall removes only the intact managed package, not settings or
reviews. Inspect and back up modified or unmanaged copies yourself.
Reload skills or restart your agent host after changes.
`

var errSetupUsage = errors.New("usage: doct setup install|status|uninstall [--skills-dir DIR] [--json]; see doct setup --help")

func setupCommand(args []string, out io.Writer) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) == 0 {
		return errSetupUsage
	}
	action, args := args[0], args[1:]
	switch action {
	case "--help", "-h":
		if len(args) != 0 {
			return errSetupUsage
		}
		_, err := io.WriteString(out, setupHelp)
		return err
	case "install", "status", "uninstall":
	default:
		return errSetupUsage
	}
	var dir string
	var asJSON bool
	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !asJSON:
			asJSON = true
		case name == "--skills-dir" && dir == "":
			dir, args = pathValue(value, inline, args)
			if strings.TrimSpace(dir) == "" || strings.Contains(dir, "://") {
				return errors.New("--skills-dir requires a local directory; use --skills-dir=DIR for a leading dash")
			}
		default:
			return fmt.Errorf("unexpected or repeated argument for doct setup %s; see doct setup --help", action)
		}
	}
	result, err := setup.Run(action, dir)
	if err != nil {
		return fmt.Errorf("setup %s: %w; see doct setup --help", action, err)
	}
	if asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	hint := "Reload skills or restart your agent host after changes."
	if action == "status" {
		switch result.Status {
		case "absent", "outdated":
			hint = "Run doct setup install for this skills directory. " + hint
		case "modified", "unmanaged":
			hint = "Inspect and back up this package before moving it aside. " + hint
		}
	}
	_, err = fmt.Fprintf(out, "doct skill: %s\npath: %s\nchanged: %t\n%s\n", result.Status, printable(result.Path), result.Changed, hint)
	return err
}
