# Vision: review Markdown where it lives

People and agents should be able to discuss a specific part of a design
without moving the document into another editor or service. Your Markdown
stays readable on its own. A separate [review file](decisions/0001-markdown-and-discussions.md)
keeps the questions, replies, and evidence.

## A review you can do today

A designer highlights “one database per worker” in the browser and asks,
“Who coordinates writes?” An agent reads the discussion and its surrounding
text as JSON. It replies with evidence and suggests a replacement sentence.
A teammate inspects the change in a terminal. If the designer has already
rewritten the paragraph in their editor, the teammate sees a conflict instead
of overwriting the new wording.

Even if the sentence disappears, reviewers can still find the original quote,
read the replies, and decide whether to reattach the thread or resolve it.
Sharing just the Markdown gives someone a clean document.

The designer can [ask which storage model to use](../guides/questions.md)
in the Markdown itself. Each reviewer's choice opens a separate discussion.
Readers can distinguish a rejection from silence and see which decisions
still apply after an edit. A choice never authorizes implementation.

The designer can also [ask about one arrow or part of a wireframe](../guides/diagrams-and-images.md#choose-a-target).
An agent can identify the selected connection without seeing the drawing.
If the author moves a uniquely named step, the question can follow it. If two
steps now match, the discussion stays available without pointing at either.

## Design priorities

- **Work locally and offline first.** A server enables live discussion. It
  shouldn't be a prerequisite for opening a file.
- **Make review accessible to both people and agents.** Aim for equivalent
  operations across clients without scraping a page or hand-editing metadata.
  Identity and permissions still determine who can act.
- **Prefer an unplaced discussion to a wrong highlight.** Preserve the
  original evidence when an edit makes the intended passage uncertain.
- **Let the document be the answer.** Reviewers choose when to share their
  questions. An agent host can return to the same passages without asking
  anyone to paste feedback into chat.

The focus is asynchronous review with live discussion updates, not simultaneous
keystroke editing, a hosted workspace, or a new Markdown dialect.

## Released capabilities

See the [release history](roadmap.md#release-history) for versions and
compatibility notes and [GitHub Releases](https://github.com/astrojerms/doct/releases)
for published downloads.

| Goal | Where to start |
| --- | --- |
| Try a review without a project | Starting in v0.18.0, [run `doct demo`](../getting-started/first-review.md) and send a question on a sample. To work with an agent, [check the running copy and skill](../integrations/agent-hosts.md#install-the-skill) with `doct doctor`. |
| Read and discuss a document | Use the [terminal](../guides/terminal.md#terminal-review) or [CLI](../reference/cli.md#try-a-review) offline, or join a [live browser review](../guides/browser.md#live-browser-review). You can also annotate [existing HTML](../guides/sharing.md#discuss-existing-html) without inserting markers. |
| Keep a discussion useful after edits | [Correct or withdraw a message](../guides/discussions.md#manage-a-discussion) without losing replies. Remove a mark without closing the thread, or reattach a passage in the browser or CLI. [Compare earlier Markdown](../guides/revision-history.md) without rolling back the review. |
| Ask for evidence or a proposed edit | [Assign work and request a review](../integrations/agents.md#try-a-handoff) on an exact passage and revision. Use the CLI or [MCP tools](../reference/mcp.md) to read a section and propose changes. Inspect the diff in the browser or terminal. A reply, an approval, and accepting an edit are separate actions. A [remote agent](../guides/sharing.md#give-an-agent-access) can suggest wording but can't apply it. |
| Review a long answer together | [Send questions and follow-ups together](../getting-started/working-with-agents.md) in the browser or terminal. The [local Python agent](../integrations/agent-hosts.md#run-the-local-agent) can answer from the design while you review. Finish when you're done asking, even if you disagree. Feedback isn't permission to run commands or apply edits. |
| Choose what to share | [Send a copy](../guides/sharing.md) with or without discussions, merge sidecars in Git, or invite reviewers over HTTPS. [Choose workspace documents](../guides/workspaces.md) without disclosing the rest of the repository, or [take a review offline](../guides/offline-sync.md) and reconcile both copies later. |
| Stay in an existing workflow | [Reply from Vim](../integrations/vim.md) or [reference a discussion from GitHub](../integrations/github.md). A reference identifies a selection. It doesn't reveal the discussion or provide a way to download it. |

For how clients share the same review, see the [architecture](architecture.md).
For ideas that haven't shipped, see [future work](roadmap.md#future-work).
