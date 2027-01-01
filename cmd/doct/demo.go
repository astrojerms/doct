package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/server"
)

const demoHelp = `Try an inline comment on a built-in sample (Linux and macOS):
  doct demo [--json]
  doct demo --html [--json]

For the default Markdown sample, open the printed URL or run the terminal
command in another terminal. With --html, open the URL for the report
outline and walkthrough.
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

const demoHTMLTitle = "Try doct with HTML"

const demoHTML = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>` + demoHTMLTitle + `</title></head>
<body>
<h1>` + demoHTMLTitle + `</h1>
<p>This sample worker retry plan is fictional. Read the policy and try leaving a question on an exact passage.</p>
<nav data-doct-outline>
  <ul>
    <li><a href="#retry">Retry policy</a></li>
    <li><a href="#walkthrough">Walkthrough</a></li>
  </ul>
</nav>
<section id="walkthrough">
  <h2>Walkthrough</h2>
  <details>
    <summary>How to leave feedback</summary>
    <ol>
      <li>Open <strong>More</strong> and enter your name in <strong>Reviewer</strong>.</li>
      <li>Use <strong>Outline</strong> to jump to <strong>Retry policy</strong>. Select just the delay (no period) and choose <strong>Comment</strong>.</li>
      <li>Ask “Why wait that long?” and choose <strong>Queue comment</strong>. Your question is still private.</li>
      <li>To discuss the whole visual instead, choose <strong>Comment on figure</strong> below the timeline.</li>
      <li>Choose <strong>Review &amp; send</strong>, check the quote, then choose <strong>Send review</strong>. Use <strong>Comments</strong> to open the discussion.</li>
    </ol>
  </details>
</section>
<section id="retry">
  <h2>After a failed job</h2>
  <p>Retry failed jobs after 30 seconds.</p>
  <p>The delay gives a short outage time to clear. After two failed retries, stop retrying and notify the operator.</p>
  <figure data-doct-artifact="retry-timeline" data-doct-layout="wide">
    <svg viewBox="0 0 480 104">
      <title>Retry timeline: failure, wait thirty seconds, then retry</title>
      <rect x="0" y="0" width="480" height="104" fill="#eef2f5"/>
      <path d="M58 55H424" stroke="#41586c" stroke-width="2"/>
      <circle cx="58" cy="55" r="8" fill="#41586c"/>
      <circle cx="424" cy="55" r="8" fill="#276348"/>
      <g fill="#253441" font-family="sans-serif" font-size="18" text-anchor="middle">
        <text x="58" y="84">Failure</text>
        <text x="241" y="36">30 s</text>
        <text x="424" y="84">Retry</text>
      </g>
    </svg>
    <figcaption>Time between a failed job and its first retry.</figcaption>
  </figure>
</section>
</body>
</html>
`

func demo(args []string, out io.Writer) error {
	if err := validArgs(args); err != nil {
		return err
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, demoHelp)
		return err
	}
	output := presentationOutput{out: out, demo: true}
	var html bool
	for _, arg := range args {
		switch {
		case arg == "--json" && !output.asJSON:
			output.asJSON = true
		case arg == "--html" && !html:
			html = true
		default:
			return errors.New("usage: doct demo [--html] [--json]; see doct demo --help")
		}
	}
	var lease *presentation.Lease
	var err error
	if html {
		lease, err = prepareHTMLDemo()
	} else {
		lease, err = presentation.Prepare("", strings.NewReader(demoMarkdown), "Try doct", "doct demo", true)
	}
	if err != nil {
		return err
	}
	return output.foreground(lease, server.PresentationConfig{})
}

func prepareHTMLDemo() (*presentation.Lease, error) {
	// File presentations require canonical parents, including on macOS
	// where the system temporary directory can be behind /var.
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(tmp, "doct-demo-*")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "demo.html")
	err = os.WriteFile(path, []byte(demoHTML), 0600)
	var lease *presentation.Lease
	if err == nil {
		lease, err = presentation.Prepare(path, nil, demoHTMLTitle, "doct demo", true)
	}
	if removeErr := os.RemoveAll(dir); removeErr != nil {
		if lease != nil {
			removeErr = errors.Join(removeErr, lease.Close())
		}
		return nil, errors.Join(err, removeErr)
	}
	return lease, err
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
	steps := `
Choose a reviewer name and select "30 seconds". Ask "Why wait that long?"
In the browser, choose Comment, type your question, then choose Queue comment,
Preview review, and Send review. In the terminal, follow the sample's keys.
`
	if !markdown.IsDocument(r.Path) {
		steps = `
Open the browser and expand "How to leave feedback" for the walkthrough.
Under More, enter a Reviewer name. Use Outline to jump to Retry policy.
Select "30 seconds", choose Comment, and ask "Why wait that long?"
Choose Queue comment, Review & send, then Send review. Open Comments to
see the thread.
`
	}
	_, err := fmt.Fprintf(out, `%s
After stopping, to delete only this sample and its discussion, run:
doct archive %s
doct cleanup %s
`, steps, r.ReviewID, r.ReviewID)
	return err
}
