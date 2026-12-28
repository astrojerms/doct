# doct documentation

## Get started

1. [Install or upgrade doct with Go](getting-started/installation.md).
   If you already use a prebuilt copy, [switch to the Go installation](getting-started/installation.md#switch-from-homebrew-or-a-binary-archive).
2. [Post your first comment](getting-started/first-review.md) with `doct demo`.
   Check the saved discussion and remove the sample when you're done.
3. [Review an agent's answer](getting-started/working-with-agents.md) if you
   want to send questions together and read the replies in place.

[**Troubleshoot a problem**](troubleshooting.md) if you can't open a review,
find your feedback, recover a draft, or save a change.

## Read and discuss a document

- [Review offline in the terminal](guides/terminal.md) or
  [start a live browser review](guides/browser.md).
- [Find a thread, correct a message, or restore a discussion](guides/discussions.md).
- [Ask and answer design questions](guides/questions.md). Try all seven
  [question kinds](guides/questions.md#question-kinds) in the [migration plan](examples/migration.md).
- [Comment on a diagram, table, code block, or image](guides/diagrams-and-images.md).
  See the [stalled-job example](examples/queue.md).
- [Change reading preferences](reference/configuration.md),
  [resume an ordinary draft](reference/configuration.md#resume-a-draft), or
  [save a private round for later](getting-started/working-with-agents.md#save-a-private-round).

## Edit and collaborate

- [Choose a review workflow](guides/workflows.md).
- [Review a presentation from a phone over a configured tailnet](guides/phone-review.md).
- [Edit Markdown, compare versions, and restore a revision](guides/revision-history.md).
- [Review multiple documents in a workspace](guides/workspaces.md).
- [Share a copy, merge discussions with Git, or invite reviewers over HTTPS](guides/sharing.md).
- [Bring back offline changes](guides/offline-sync.md) or
  [see who's in a live review](guides/offline-sync.md#see-whos-here).

## Integrate doct with other tools

- [Check your installation with `doct doctor`](reference/cli.md#agent-skill-setup)
  and [set up the skill for Codex, Claude Code, or another host](integrations/agent-hosts.md#install-the-skill).
- [Run the local Python agent](integrations/agent-hosts.md#run-the-local-agent)
  or [connect your own host](integrations/agent-hosts.md#continue-the-task).
- [Request evidence and review proposed edits with an agent](integrations/agents.md).
- [Review from Vim](integrations/vim.md) or
  [reference a discussion in a GitHub pull request](integrations/github.md).

## Reference

- [Keyboard shortcuts](reference/keyboard-shortcuts.md) and
  [configuration](reference/configuration.md)
- [Command line](reference/cli.md), [JSON for scripts](reference/cli.md#json-for-scripts),
  and [review requests and proposals](reference/review-commands.md)
- [Storage, permissions, and review formats](reference/storage.md)
- [Design question results](reference/cli.md#design-questions) and
  [presentation sessions and feedback](reference/presentations.md)
- [Model Context Protocol (MCP) tools](reference/mcp.md) and
  [HTTP API](reference/http-api.md)

## Development

- [Contribute to doct](../CONTRIBUTING.md) or
  [write and review technical documentation](../.agents/skills/technical-writing/SKILL.md).
- Read the [vision](development/vision.md) and [roadmap](development/roadmap.md).
- See the [product and UX audit](development/product-ux-audit.md) for observed
  workflows and modernization criteria, and [Working Margin](../DESIGN.md)
  for the shared design across Web, terminal, and CLI.
- Explore the [architecture](development/architecture.md),
  [design decisions](development/decisions/), and [behavior specifications](../openspec/specs/).
