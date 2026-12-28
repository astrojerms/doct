package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/server"
	"github.com/astrojerms/doct/internal/session"
)

const protectedPresentationHelp = `For direct HTTPS, use --addr IP:PORT with --public-host DNS, --access FILE,
--cert CERT, and --key KEY together. Bind the host's literal Tailscale IP and
use its certificate-covered DNS name. Configure your tailnet ACLs before
launch. Protected review requires a browser and sign-in. Use a fixed port
to recover a private browser draft: resume with the same public host and port.`

const presentationHelp = `Present Markdown or passive HTML for review (Linux and macOS):
  doct present [FILE] [--asset RELATIVE ...] [--title TITLE] [--author PRESENTER] [--temporary|--persistent] [--addr IP:PORT] [--host-activity DIR] [--wait] [--json]
  doct resume REVIEW_ID [--asset RELATIVE ...] [--addr IP:PORT] [--host-activity DIR] [--wait] [--json]
  doct feedback REVIEW_ID [--asset RELATIVE ...] [--after N] [--wait [--timeout D]] [--json]
  doct sessions [--json]
  doct archive REVIEW_ID [--json]
  doct promote REVIEW_ID NEW_DIR [--json]
  doct cleanup REVIEW_ID [--json]

Present a local .md, .markdown, .html, or .htm file in place, or use
--temporary to copy only its source. Omit FILE or use - to read Markdown
from stdin to EOF into private temporary storage; --persistent keeps that
copy. Source and review: 16 MiB each. Title and presenter are display
labels, not the reviewer's identity. HTML is rendered without active
content or assets.

Only for a Markdown file in place, repeat --asset for each PNG, JPEG or
passive SVG to display, relative to the file's directory. Each command needs
its own grants. Name images again on resume or feedback to verify regions;
otherwise regions are unverified. No grants for HTML, stdin, or managed
copies, even with --persistent.

Keep present or resume running in the foreground. Open the printed URL or
run the terminal command. By default, only loopback is allowed (127.0.0.1:0);
anyone with port access can participate but cannot write source through the
session. Don't forward an open loopback port.

` + protectedPresentationHelp + `

Use Send review to submit queued answers, comments, replies, or a permanent
shared note. Finish review closes submissions, not discussions. Stop serving
with Ctrl-C.

To show a worker's activity, pass --host-activity DIR on each launch.
Use an existing private directory you own (mode 0700, no links). With
--json, review.ready then includes the instance for the worker's heartbeat.
This option doesn't start a worker.

With --json, read the review.ready line before waiting for process exit.
Protected readiness omits the terminal command. By default serving continues
after finish. Add --wait to stream submissions
from the beginning and exit after finish, one JSON object per line with
--json. Separately, feedback polls once, or waits once with --wait (e.g.
--timeout 30s). Pass the last processed cursor to --after, starting at 0.
A timed-out wait exits 124; canceling a wait exits 130. Neither is finish.

Exit and finish keep the files. List review IDs with sessions. Stop serving
before archive, promote or cleanup. Resume reopens an archived review.
Promote saves a temporary review and discussion in a new directory. Cleanup
deletes only an archived temporary review; temporary reviews never expire.
`

// Presentation commands take at most one positional argument. Keep the
// distinction between an omitted file (stdin) and an explicitly empty value.
func presentationOptions(args []string, values map[string]*string, flags map[string]*bool, assets *[]string) (string, error) {
	if err := validArgs(args); err != nil {
		return "", err
	}
	op := args[0]
	var target string
	for args = args[1:]; len(args) > 0; {
		arg := args[0]
		args = args[1:]
		if flag := flags[arg]; flag != nil && !*flag {
			*flag = true
			continue
		}
		if target == "" && arg != "" && (!strings.HasPrefix(arg, "-") || arg == "-" && op == "present") {
			target = arg
			continue
		}
		name, value, inline := strings.Cut(arg, "=")
		if name == "--asset" && assets != nil {
			value, args = pathValue(value, inline, args)
			if strings.TrimSpace(value) == "" {
				return "", errors.New("--asset requires a relative path")
			}
			*assets = append(*assets, value)
			continue
		}
		dst := values[name]
		if dst == nil || *dst != "" {
			return "", fmt.Errorf("unexpected argument for doct %s; see doct --help", op)
		}
		if !inline {
			if len(args) == 0 || strings.HasPrefix(args[0], "--") {
				return "", fmt.Errorf("%s requires a value", name)
			}
			value, args = args[0], args[1:]
		}
		if strings.TrimSpace(value) == "" {
			return "", fmt.Errorf("%s requires a nonblank value", name)
		}
		*dst = value
	}
	return target, nil
}

func present(args []string, input io.Reader, out io.Writer) error {
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		_, err := io.WriteString(out, presentationHelp)
		return err
	}
	output := presentationOutput{out: out}
	var title, author, activityDir string
	var config server.PresentationConfig
	var temporary, persistent bool
	values := map[string]*string{
		"--addr": &config.Addr, "--public-host": &config.PublicHost, "--access": &config.Access,
		"--cert": &config.Cert, "--key": &config.Key, "--host-activity": &activityDir,
	}
	flags := map[string]*bool{"--json": &output.asJSON, "--wait": &output.wait}
	if args[0] == "present" {
		values["--title"], values["--author"] = &title, &author
		flags["--temporary"], flags["--persistent"] = &temporary, &persistent
	}
	target, err := presentationOptions(args, values, flags, &config.Assets)
	if err != nil {
		return err
	}
	if err := config.Validate(); err != nil {
		return err
	}
	if activityDir != "" {
		output.activity, err = presentation.OpenActivity(activityDir)
		if err != nil {
			return err
		}
		defer output.activity.Close()
	}
	var lease *presentation.Lease
	launch := config.LaunchOptions()
	if args[0] == "resume" {
		if target == "" {
			return errors.New("doct resume requires a review ID")
		}
		lease, err = launch.PrepareResume(target)
	} else {
		if temporary && persistent {
			return errors.New("choose only one of --temporary and --persistent")
		}
		if session.Remote(target) {
			return errors.New("doct present requires a local Markdown or HTML file, or Markdown on stdin")
		}
		if target == "" || target == "-" {
			target, temporary = "", !persistent
		}
		lease, err = launch.Prepare(target, input, title, author, temporary)
	}
	if err != nil {
		return err
	}
	return output.foreground(lease, config)
}

type presentationOutput struct {
	out                io.Writer
	activity           *presentation.Activity
	asJSON, wait, demo bool
}

func (p presentationOutput) foreground(lease *presentation.Lease, config server.PresentationConfig) (err error) {
	defer func() {
		if closeErr := lease.Close(); err == nil {
			err = closeErr
		}
	}()

	// Don't trap interrupts while the caller is still piping input to EOF.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return p.serve(ctx, lease, config)
}

type presentationReady struct {
	Event string `json:"event"`
	presentation.Record
	Revision string `json:"revision"`
	URL      string `json:"url"`
	TUI      string `json:"tui,omitempty"`
	Instance string `json:"instance,omitempty"`
}

func (p presentationOutput) serve(ctx context.Context, lease *presentation.Lease, config server.PresentationConfig) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stream chan error
	err := server.ServePresentation(ctx, lease, config, p.activity, func(url, revision, instance string) error {
		ready := presentationReady{Event: "review.ready", Record: lease.Record, Revision: revision, URL: url}
		if !config.Protected() {
			ready.TUI = "doct tui " + url
			if strings.Contains(url, "[") { // IPv6 brackets are shell glob syntax.
				ready.TUI = "doct tui '" + url + "'"
			}
		}
		if p.activity != nil {
			ready.Instance = instance
		}
		if err := p.emit(ctx, ready, func() error {
			if p.demo {
				return ready.printDemo(p.out)
			}
			return ready.print(p.out, p.wait)
		}); err != nil {
			return err
		}
		if p.wait {
			stream = make(chan error, 1)
			go func() {
				stream <- p.stream(ctx, lease)
				cancel() // Drain in-flight HTTP acknowledgements before returning.
			}()
		}
		return nil
	})
	if stream != nil {
		cancel() // A listener error must also interrupt an idle feedback read.
		if streamErr := <-stream; err == nil {
			err = streamErr
		}
	}
	return err
}

func (p presentationOutput) stream(ctx context.Context, lease *presentation.Lease) error {
	return lease.StreamFeedback(ctx, func(event presentation.Event) error {
		return p.emit(ctx, event, func() error { return writeFeedbackEvent(p.out, event) })
	})
}

// Serialize and flush every record before requesting more. A stalled stdout
// reader must not prevent Ctrl-C from closing the listener and releasing the
// lease. Only the output goroutine may outlive cancellation, never a store read.
func (p presentationOutput) emit(ctx context.Context, record any, human func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() {
		var err error
		if p.asJSON {
			err = json.NewEncoder(p.out).Encode(record)
		} else {
			err = human()
		}
		if f, ok := p.out.(interface{ Flush() error }); ok && err == nil {
			err = f.Flush()
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r presentationReady) print(out io.Writer, wait bool) error {
	storage := "persistent"
	if r.Temporary {
		storage = "temporary"
	}
	lifetime := "Serving even after finish. Press Ctrl-C to stop."
	if wait {
		lifetime = "Streaming feedback until finish. Press Ctrl-C to cancel."
	}
	terminal := ""
	if r.TUI != "" {
		terminal = "\nTerminal: "
	}
	_, err := fmt.Fprintf(out, "Review: %s\nTitle: %q\nPresenter: %q\nSource (%s): %q\nBrowser: %s%s%s\n%s Files are kept.\n",
		r.ReviewID, r.Title, r.Author, storage, r.Path, r.URL, terminal, r.TUI, lifetime)
	return err
}
