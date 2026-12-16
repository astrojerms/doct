package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/astrojerms/doct/internal/offline"
)

const syncScope = `Protect the entire plaintext checkout, including earlier Markdown, names,
paths, quotes and shared notes. Later withdrawals and purges cannot recall it.
Return only trusted copies. Bring back Markdown edits, highlights, passage or
artifact comments, replies, assignment or unassignment, resolve and reopen.
Keep moderation, reattachment, requests, proposals and decisions on the hub.
`

const syncHelp = `Review offline and reconnect (Linux and macOS):
  doct sync checkout HUB DIR [--json]
  doct sync preview WORK HUB [--json]
  doct sync defer WORK HUB --plan ID [--json]
  doct sync apply WORK HUB --plan ID [--resolve CONFLICT=work|hub ...] [--json]
  doct sync recover WORK HUB [--json]

Use a trusted local Markdown file with an initialized adjacent review as HUB.
For a new review, run doct init HUB first. No sessions or project stores.
Checkout creates a new private directory DIR. Review the printed WORK file
with doct tui or edit it offline. Return the whole directory to reconnect to
that original hub. File access is required; a session role is not enough.
` + syncScope + `
Preview writes nothing. Stop there, defer a conflicting plan privately, or
apply it to both copies. Use full IDs from preview. Choose once per conflict:
--resolve ID=work keeps the offline alternative, --resolve ID=hub the hub's.
Preview again after changes. Take turns saving: independent editors can race
the final check and readers can see partial updates. After interruption stop
writers, preview, then recover if pending without moving either copy. Use
doct history on each file to inspect outgoing Markdown. For exact values use
--json; printed commands use bash or zsh quoting.
`

type syncArgs struct {
	plan    string
	choices map[string]string
	asJSON  bool
}

func (a *syncArgs) parse(op string, args []string) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) < 2 {
		return fmt.Errorf("doct sync %s requires two local paths; see doct sync --help", op)
	}
	for _, path := range args[:2] {
		if strings.TrimSpace(path) == "" || strings.HasPrefix(path, "-") || strings.Contains(path, "://") {
			return errors.New("sync requires local paths, not options or URLs; prefix a leading dash with ./")
		}
	}
	needsPlan := op == "defer" || op == "apply"
	args = args[2:]
	for len(args) != 0 {
		name, value, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch {
		case name == "--json" && !inline && !a.asJSON:
			a.asJSON = true
		case name == "--plan" && needsPlan && a.plan == "":
			a.plan, args = pathValue(value, inline, args)
			if strings.TrimSpace(a.plan) == "" || strings.HasPrefix(a.plan, "-") {
				return errors.New("--plan requires the full ID from sync preview")
			}
		case name == "--resolve" && op == "apply":
			value, args = pathValue(value, inline, args)
			id, side, _ := strings.Cut(value, "=")
			if strings.TrimSpace(id) == "" || strings.HasPrefix(id, "-") || side != "work" && side != "hub" {
				return errors.New("use --resolve CONFLICT=work or --resolve CONFLICT=hub")
			}
			if a.choices[id] != "" {
				return errors.New("duplicate --resolve: choose exactly once per conflict")
			}
			if a.choices == nil {
				a.choices = make(map[string]string)
			}
			a.choices[id] = side
		default:
			return fmt.Errorf("unexpected or repeated argument for doct sync %s; see doct sync --help", op)
		}
	}
	if needsPlan && a.plan == "" {
		return fmt.Errorf("doct sync %s requires --plan ID from sync preview", op)
	}
	return nil
}

var errSyncUsage = errors.New("usage: doct sync checkout|preview|defer|apply|recover; see doct sync --help")

func syncCommand(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errSyncUsage
	}
	op, args := args[0], args[1:]
	switch op {
	case "--help", "-h":
		if len(args) != 0 {
			return errSyncUsage
		}
		_, err := io.WriteString(out, syncHelp)
		return err
	case "checkout", "preview", "defer", "apply", "recover":
	default:
		return errSyncUsage
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, syncHelp)
		return err
	}
	var a syncArgs
	if err := a.parse(op, args); err != nil {
		return err
	}
	var r offline.Result
	var err error
	switch op {
	case "checkout":
		r, err = offline.Checkout(args[0], args[1])
	case "preview":
		r, err = offline.Preview(args[0], args[1])
	case "defer":
		r, err = offline.Defer(args[0], args[1], a.plan)
	case "apply":
		r, err = offline.Apply(args[0], args[1], a.plan, a.choices)
	case "recover":
		r, err = offline.Recover(args[0], args[1])
	}
	if err != nil {
		if op == "checkout" {
			return err
		}
		return syncFailure(err, args[0], args[1])
	}
	if a.asJSON {
		return json.NewEncoder(out).Encode(r)
	}
	return printSync(out, r)
}

func syncFailure(err error, work, hub string) error {
	switch {
	case errors.Is(err, offline.ErrPending):
		return fmt.Errorf("%s; stop writers and leave both copies in place. Only for the interrupted checkout, run: doct sync recover %s %s", diagnostic(err), shellWord(work), shellWord(hub))
	case errors.Is(err, offline.ErrStalePlan):
		return fmt.Errorf("%s; inspect the new plan and choose again: doct sync preview %s %s", diagnostic(err), shellWord(work), shellWord(hub))
	case errors.Is(err, offline.ErrUnsupported):
		return fmt.Errorf("%s; keep this copy private. Take a fresh checkout and reapply only supported work against current targets. Perform special actions afresh on the authorized hub. Never copy the old sidecar over it. Replace NEW_DIR with an unused directory: doct sync checkout %s NEW_DIR", diagnostic(err), shellWord(hub))
	default:
		return err
	}
}
