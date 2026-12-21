package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/setup"
	"github.com/charmbracelet/x/term"
)

const setupHelp = `Manage the bundled doct agent skill offline (Linux and macOS):
  doct setup install [--host codex|claude | --skills-dir DIR] [--json]
  doct setup status [--host codex|claude | --skills-dir DIR] [--json]
  doct setup uninstall [--host codex|claude | --skills-dir DIR] [--json]

Install creates or updates doct/SKILL.md. Status writes nothing. Uninstall
removes only the intact managed package, not settings or reviews. Inspect
and back up modified or unmanaged copies yourself. Reload skills or restart
your agent host after changes. Interactive install asks before following
a skills directory symlink. For scripts, pass the physical --skills-dir.

` + doctorHelp

var errSetupUsage = errors.New("usage: doct setup install|status|uninstall [--host codex|claude | --skills-dir DIR] [--json]; see doct setup --help")

type skillOptions struct {
	host, dir string
	asJSON    bool
}

func (o *skillOptions) parse(args []string) error {
	if err := validArgs(args); err != nil {
		return err
	}
	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !o.asJSON:
			o.asJSON = true
		case name == "--host" || name == "--skills-dir":
			if o.host != "" || o.dir != "" {
				return errors.New("choose at most one --host or --skills-dir")
			}
			value, args = pathValue(value, inline, args)
			if name == "--host" {
				if value != "codex" && value != "claude" {
					return errors.New("--host requires codex or claude")
				}
				o.host = value
			} else {
				if strings.TrimSpace(value) == "" || strings.Contains(value, "://") {
					return errors.New("--skills-dir requires a local directory; use --skills-dir=DIR for a leading dash")
				}
				o.dir = value
			}
		default:
			return errors.New("unexpected or repeated argument; choose [--host codex|claude | --skills-dir DIR] [--json]")
		}
	}
	// Codex uses setup's default. Don't clean HOME for Claude Code either:
	// filepath.Join could hide a symlink followed by a ".." component.
	if o.host == "claude" {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return errors.New("set an absolute HOME or supply --skills-dir DIR")
		}
		o.dir = strings.TrimRight(home, "/") + "/.claude/skills"
	}
	return nil
}

func (o skillOptions) nextStep(status string) string {
	switch status {
	case "modified", "unmanaged":
		return "Inspect and back up this package before switching to the bundled skill."
	case "absent", "outdated":
		install := "doct setup install"
		if o.host != "" {
			install += " --host " + o.host
		} else if o.dir != "" {
			install += " with the same --skills-dir"
		}
		if status == "outdated" {
			return "To refresh this managed copy, use this executable to run " + install + "."
		}
		return "Use this executable to run " + install + "."
	default:
		return "Check the doct skill in your agent host and reload skills if needed."
	}
}

func setupCommand(args []string, out io.Writer) error {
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
	var opts skillOptions
	if err := opts.parse(args); err != nil {
		return err
	}
	var result setup.Result
	var err error
	terminal, _ := out.(*os.File)
	if action == "install" && !opts.asJSON && terminal != nil && term.IsTerminal(terminal.Fd()) &&
		term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stderr.Fd()) {
		result, err = setup.InstallInteractive(opts.dir, func(link, pkg string) (bool, error) {
			return confirmSkillDestination(os.Stdin, os.Stderr, link, pkg)
		})
	} else {
		result, err = setup.Run(action, opts.dir)
	}
	if err != nil {
		return fmt.Errorf("setup %s: %w; see doct setup --help", action, err)
	}
	if opts.asJSON {
		return json.NewEncoder(out).Encode(result)
	}
	hint := "Reload skills or restart your agent host after changes."
	if action == "status" && result.Status != "current" {
		hint = opts.nextStep(result.Status) + " " + hint
	}
	_, err = fmt.Fprintf(out, "doct skill: %s\npath: %s\nchanged: %t\n%s\n", result.Status, printable(result.Path), result.Changed, hint)
	return err
}

func confirmSkillDestination(in io.Reader, prompt io.Writer, link, pkg string) (bool, error) {
	if _, err := fmt.Fprintf(prompt, "%q is a symlink.\nInstall the doct skill in %q? [y/N] ", link, pkg); err != nil {
		return false, err
	}
	line, err := bufio.NewReader(in).ReadSlice('\n')
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	return err == nil && strings.EqualFold(strings.TrimSpace(string(line)), "y"), err
}
