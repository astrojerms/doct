package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/server"
)

const demoHelp = `Try an inline comment on a built-in sample (Linux and macOS):
  doct demo [--json]

Open the printed URL or run the terminal command in another terminal.
Select "30 seconds", queue a comment, preview it, and send the review.
No file, stdin, or agent needed. Anyone who can reach the loopback port
can participate. Don't forward it. With --json, stdout contains only the
review.ready line. Press Ctrl-C to stop. The temporary files stay until
you run doct archive REVIEW_ID and then doct cleanup REVIEW_ID.
`

const demoMarkdown = `# Try doct

Retry failed jobs after 30 seconds.

Ask about the delay: **Why wait that long?**

**Browser:** Enter your name in **Reviewer**. Select the delay, choose
**Comment**, and type your question. Choose **Queue comment**, then
**Preview review** and **Send review**.

**Terminal:** Press **A**, then Ctrl-U. Type your name and press Enter.
Use the arrows to reach the 3. Press **v**, move through the last s, and
press **c**. Type your question. Press Enter to queue, **V** to preview,
and **s** to send.
`

func demo(args []string, out io.Writer) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, demoHelp)
		return err
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "--json" {
		return errors.New("usage: doct demo [--json]; see doct demo --help")
	}
	lease, err := presentation.Prepare("", strings.NewReader(demoMarkdown), "Try doct", "doct demo", true)
	if err != nil {
		return err
	}
	output := presentationOutput{out: out, asJSON: len(args) == 1, demo: true}
	return output.foreground(lease, server.PresentationConfig{})
}

func (r presentationReady) printDemo(out io.Writer) error {
	if _, err := io.WriteString(out, `Open loopback review: anyone who can reach the port can participate.
Don't forward the port. Open the URL or run the command in another terminal.

`); err != nil {
		return err
	}
	if err := r.print(out, false); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, `
Choose a reviewer name and select "30 seconds". Ask "Why wait that long?"
In the browser, choose Comment, type your question, then choose Queue comment,
Preview review, and Send review. In the terminal, follow the sample's keys.

After stopping, to delete only this sample and its discussion, run:
doct archive %s
doct cleanup %s
`, r.ReviewID, r.ReviewID)
	return err
}
