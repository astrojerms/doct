package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/buildinfo"
	"github.com/astrojerms/doct/internal/setup"
)

const doctorHelp = `Check the running executable and one skill offline (Linux and macOS):
  doct doctor [--host codex|claude | --skills-dir DIR] [--json]

Doctor reports the executable, version, skill path, status and next step.
It writes nothing and can't tell whether your host activated the skill.

Use the same selection for doctor and setup. Choose --host codex for
$HOME/.agents/skills (the default) or --host claude for $HOME/.claude/skills.
For a custom location, use --skills-dir DIR instead. For a trusted project,
run from its root with --skills-dir .agents/skills. Use a physical path
without symlinks or .. components.
`

type doctorReport struct {
	Executable string `json:"executable"`
	Version    string `json:"version"`
	Path       string `json:"path"`
	Status     string `json:"status"`
	NextStep   string `json:"next_step"`
	Activation string `json:"activation"`
}

func doctorCommand(args []string, out io.Writer) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, doctorHelp)
		return err
	}
	var opts skillOptions
	if err := opts.parse(args); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("doctor: locate running executable: %w", err)
	}
	if !utf8.ValidString(executable) {
		return errors.New("doctor: executable path is not valid UTF-8")
	}
	skill, err := setup.Run("status", opts.dir)
	if err != nil {
		return fmt.Errorf("doctor: %w; see doct doctor --help", err)
	}
	report := doctorReport{
		Executable: executable, Version: buildinfo.Version(),
		Path: skill.Path, Status: skill.Status,
		NextStep: opts.nextStep(skill.Status), Activation: "unknown",
	}
	if opts.asJSON {
		return json.NewEncoder(out).Encode(report)
	}
	_, err = fmt.Fprintf(out, "executable: %s\nversion: %s\npath: %s\ndoct skill: %s\nhost activation: %s\nnext step: %s\n",
		printable(report.Executable), printable(report.Version), printable(report.Path), report.Status, report.Activation, report.NextStep)
	return err
}
