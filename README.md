# doct

Review Markdown with people and agents in your terminal or browser.
Comment on a passage and follow the discussion as the text changes.
By default, doct saves the conversation beside your file, not in the Markdown.

## Install or upgrade

Go is the only installation method for v0.25.0 and later. To install the
latest published version, use [Go](https://go.dev/doc/install) 1.25.0 or later:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
doct version
```

See [installation and upgrades](docs/getting-started/installation.md) to pick
a version, fix `PATH`, or upgrade a shared review. If you installed through
Homebrew or from a binary archive, [switch to the Go installation](docs/getting-started/installation.md#switch-from-homebrew-or-a-binary-archive).

## Try a review

With v0.18.0 or later, run `doct demo`. No project or agent required.
**Use a trusted machine.** Anyone who can reach the local server can read
and change the discussion without signing in. Don't forward the port.

Open the printed URL, enter your name, select **30 seconds**, and choose
**Comment**. Type `Why wait that long?` Choose **Queue comment**, then
**Preview review** and **Send review**. Look for your question beside the
passage. Press Ctrl-C in the serving terminal to stop. The sample stays on
disk. [Try the terminal or remove the sample](docs/getting-started/first-review.md).

To try the document-first browser view, run [`doct demo --html`](docs/getting-started/first-review.md#try-the-html-sample).

## Review an existing file

Run `doct tui plan.md` [offline](docs/guides/terminal.md) or
`doct serve plan.md` for a [local browser review](docs/guides/browser.md).
Both post comments immediately. Run `doct threads plan.md` to see them.
If your [workspace](docs/guides/workspaces.md) stores reviews separately,
use its workspace commands instead.

With v0.20.0 or later, run `doct round plan.md --as Jo` on a local review
to [compare changes since your last pass](docs/guides/revision-history.md#review-since-your-last-pass).
Use your own name. Only marking a pass sets your starting point.
[Upgrade everyone sharing the review](docs/getting-started/installation.md#upgrade-a-shared-review)
before reporting feedback addressed or accepting a proposal with v0.20.0.

## Ask for a decision

[Ask reviewers to choose a storage model](docs/guides/questions.md),
rank trade-offs, or set a retry limit in ordinary Markdown. Inspect the
[example](docs/examples/migration.md) with `doct questions docs/examples/migration.md`.
Reviewers can send answers alongside comments in a presentation. Even
**Yes** grants no permission to implement a choice.
[Upgrade everyone](docs/getting-started/installation.md#upgrade-a-shared-review)
to v0.21.0 or later before the first answer. It requires review format 8.

## Iterate with an agent

Run `doct doctor --host codex` or `doct doctor --host claude` in the
agent's environment. [Install the optional skill](docs/integrations/agent-hosts.md#install-the-skill)
and enable it in your host. Then [review an answer](docs/getting-started/working-with-agents.md):

> Draft a retry policy and present it for review with doct. Reply inline
> and suggest revisions without editing the source.

With v0.19.0 or later, open the agent's link or run its terminal command.
Queue comments and replies privately, then choose **Send review**. The
[local Python agent](docs/integrations/agent-hosts.md#run-the-local-agent)
can answer automatically while it's running. Installing the skill doesn't
start it. For a manual or disconnected host, return to the original task
and say “Check my doct review.”

[Documentation](docs/README.md) · [Keyboard shortcuts](docs/reference/keyboard-shortcuts.md) ·
[Troubleshooting](docs/troubleshooting.md)
