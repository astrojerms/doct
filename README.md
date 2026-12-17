# doct

Review Markdown with people and agents in your terminal or browser.
Comment on a passage and follow the discussion as the text changes.
By default, doct saves the conversation beside your file, not in the Markdown.

## Install or upgrade

With Go 1.25 or later:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
doct version
```

On macOS 15, you can [install a prebuilt release](docs/getting-started/macos.md)
without Go. See [installation and upgrades](docs/getting-started/installation.md)
for `PATH` help and shared reviews.

## Review an existing file

[Try your first review on a disposable sample](docs/getting-started/first-review.md)
or use your own Markdown file. If your [workspace](docs/guides/workspaces.md)
stores reviews separately, use its workspace commands instead.

**Browser and agent reviews use an unauthenticated localhost server by
default.** Anyone who can reach it can read and change the discussion.
Use a trusted machine and don't forward the port.

- **Terminal, offline:** Run `doct tui plan.md`. Move with the arrow keys,
  press `v`, extend the selection, and press `c`. Type a question and press
  Enter to post it. Press `q` to quit.
- **Browser:** Run `doct serve plan.md`, open the printed URL, and enter
  your name. Select a passage, choose **Comment**, type a question, and
  choose **Post comment**.

Both methods post comments immediately. Run `doct threads plan.md` to see
the saved thread.

## Iterate with an agent

Terminal and browser reviews don't require a skill. For an agent, check
`doct setup --help` and [install the optional skill](docs/integrations/agent-hosts.md#install-the-skill)
(manually on v0.17.0). Then [review the agent's answer](docs/getting-started/working-with-agents.md).
Try this prompt:

> Draft a retry policy and present it for review with doct. Reply inline
> and suggest revisions without editing the source.

Open the agent's link or run its terminal command. New comments stay private
until you choose **Send review**. Replies post immediately. If the agent
doesn't resume, tell it “Check my doct review.”

[Documentation](docs/README.md) · [Keyboard shortcuts](docs/reference/keyboard-shortcuts.md) ·
[Troubleshooting](docs/troubleshooting.md)
