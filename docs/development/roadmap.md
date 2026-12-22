# Roadmap

The [vision](vision.md) describes the product goals. The [architecture](architecture.md)
describes the current implementation. This roadmap doesn't authorize work
or promise releases. For features by version, see the [release history](#release-history).

## Future work

The goal is to review an agent's design, ask questions, compare revisions,
and make decisions without copying feedback into chat. Check
[development status](https://github.com/astrojerms/doct/issues/9) for active work.

### Candidates

Reassess these candidates after using the review workflows on real designs.

- [Review dashboard](https://github.com/astrojerms/doct/issues/94).
  Find pending decisions, new replies, and work waiting on agents across
  selected projects. Search, resume, archive, promote, export, or clean up
  eligible reviews from the browser or terminal.
- [v1.0.0: Stability and compatibility](https://github.com/astrojerms/doct/milestone/24).
  Define and test migration and recovery for stored reviews, stable CLI,
  JSON, HTTP, and MCP contracts, and security and platform support. This
  is a long-term target, not a guarantee for current releases.
  [Compatibility scenarios](https://github.com/astrojerms/doct/issues/96).

### Before implementation

1. Agree on [OpenSpec scenarios](../../CONTRIBUTING.md#describe-the-change).
   Describe how people and agents accomplish the same task in the browser,
   terminal, CLI, and MCP wherever applicable. Document permission and security
   exceptions.
2. Test real clients against the same review, including denied operations and
   stale writes. For selection changes, include the [placement criteria](#selections-and-relocation).
3. Keep the [optional agent skill](../integrations/agent-hosts.md#install-the-skill)
   current so agents can author readable documents and artifacts, interpret
   feedback, and respond in place.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte
ranges and exact quotes with bounded context. A surviving match alone isn't
proof of identity. As the examples grow, measure correct, wrong, ambiguous,
and lost placements separately.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md)
used labeled examples. The browser now maps selections through source spans
in the DOM. The terminal maps grapheme clusters and tabs to source bytes
independently of wrapping and display width. Keep testing exact round trips
across both views. Decline uncertain boundaries instead of rounding them.

## Release history

Start with [installation](../getting-started/installation.md) to choose a
version. Release numbers identify the program, not the [sidecar format](../reference/storage.md#storage-and-safety).
**Upgrade everyone sharing a review before writing a newer format.** Older
clients must refuse unsupported versions rather than discard evidence.

| First action that needs the format | Minimum sidecar version |
| --- | --- |
| Manage a message or thread, reattach a passage, or record protected ownership | 2 |
| Request or answer a review, or record remote agent attribution | 3 |
| Submit a presentation batch or finish | 4 |
| Publish an artifact discussion, immediately or in a batch | 5 |
| Send a queued reply in a presentation | 6 |
| Report feedback addressed, or accept a proposal and record its applied revision | 7 |
| Submit a design answer in a presentation | 8 |
| Post or submit a discussion on a technical artifact member | 9 |

### v0.25.0: Review technical designs inline

Starting with this version, doct releases use [Go installation](../getting-started/installation.md)
only. If you installed from an archive or through Homebrew,
[switch to the Go installation](../getting-started/installation.md#switch-from-homebrew-or-a-binary-archive).
Older downloads remain available.

[Compare architecture revisions and discuss individual members](../guides/diagrams-and-images.md#review-a-technical-design)
of flat D2 diagrams, display math, CSV or JSON bar charts, and inline
OpenAPI examples. The browser and terminal let you choose the same targets;
CLI and MCP expose their exact source. Unsupported previews remain readable
as source. See [#95](https://github.com/astrojerms/doct/issues/95).

On compact browser layouts, press Shift+Tab from **Document** to reach
**Skip to Threads** without scrolling away from what you're reading.
Returning to **Document** restores that position. See
[#119](https://github.com/astrojerms/doct/issues/119).

Only posting or sending the first technical artifact member comment writes
sidecar format 9. Previewing, drafting, and commenting on a whole fence
don't require it. Upgrade all readers before publishing a member comment.
See [#135](https://github.com/astrojerms/doct/issues/135) for release status.

### [v0.24.1](https://github.com/astrojerms/doct/releases/tag/v0.24.1): Install the skill through a symlink

When your skills directory is symlinked, `doct setup install` shows the
physical destination and asks before writing. For scripts, pass the physical
path with `--skills-dir`. This release doesn't change the sidecar format.
See [#130](https://github.com/astrojerms/doct/issues/130) for release status.

### [v0.24.0](https://github.com/astrojerms/doct/releases/tag/v0.24.0): A quieter Web reader

Read with a slimmer browser toolbar, a simpler discussion margin, and
updated light and dark themes. Hover over or focus a toolbar icon to
see what it does. On compact or touch layouts, find the same actions by
name in **Tools**. The reattachment preview uses the same visual style
and still requires you to choose a match and confirm.

This release doesn't change the TUI, CLI, or sidecar format. See
[#126](https://github.com/astrojerms/doct/issues/126) for release status.

### [v0.23.0](https://github.com/astrojerms/doct/releases/tag/v0.23.0): Working Margin and Proof Strip

Switch between the document and its threads without losing your place or
your reply draft. In the browser, compare [reattachment matches](../reference/cli.md#inspect-possible-placements)
in context before confirming. In the terminal, match numbered passage marks
to the active thread and keep essential shortcuts visible in compact panes.

For a read-only candidate comparison, use `doct reattach-candidates PATH ID --format human`.
The default and JSON output are unchanged. This release doesn't introduce
a sidecar format. See [#121](https://github.com/astrojerms/doct/issues/121) for release status.

### [v0.22.0](https://github.com/astrojerms/doct/releases/tag/v0.22.0): Review workflow improvements

Use the keyboard to [comment on an exact browser search match](../guides/browser.md#browser-shortcuts-and-search)
or open [Review activity](../guides/browser.md#check-review-activity) to find
unread discussions and work waiting for you. In the terminal, doct warns
before quitting if it can't verify recovery of an unsent comment or reply.

Use [`doct help COMMAND`](../reference/cli.md#get-help-for-a-command) for
focused help, or [inspect possible placements](../reference/cli.md#inspect-possible-placements)
before reattaching a discussion in the browser or CLI. This release doesn't
introduce a sidecar format. See [#115](https://github.com/astrojerms/doct/issues/115)
for release status.

### [v0.21.0](https://github.com/astrojerms/doct/releases/tag/v0.21.0): Interactive design documents

[Ask for a decision](../guides/questions.md) in a Markdown code block.
Reviewers can choose or rank options, approve or decline, adjust an integer
or text parameter, check items, and clarify a point. They can send answers
with comments and replies in one private review. An approval grants no
permission to act.

[Inspect every visible answer](../reference/cli.md#design-questions) with
`doct questions` or the MCP `questions` tool. Follow the original discussion
by ID. A change anywhere in the document makes earlier choices stale.
[Upgrade everyone](../getting-started/installation.md#upgrade-a-shared-review)
to v0.21.0 or later before sending the first answer. See the
[milestone](https://github.com/astrojerms/doct/milestone/21) and the
[release verification on #93](https://github.com/astrojerms/doct/issues/93#issuecomment-7860776274).

### [v0.20.0](https://github.com/astrojerms/doct/releases/tag/v0.20.0): Iterative document review

[See what changed since your own last pass](../guides/revision-history.md#review-since-your-last-pass)
with `doct round PATH --as HANDLE`, in the [browser](../guides/browser.md#compare-since-your-last-pass),
or in the [terminal](../guides/terminal.md#compare-since-your-last-pass).
Each reviewer's pass is private and advances only when they choose
**Mark reviewed**. Additions, changes, and inert removed text appear inline
in the rendered document.

Agents [report feedback addressed](../reference/review-commands.md#report-addressed-feedback)
with explicit evidence that never resolves the thread. Accepting a proposal
records the revision it produced. CLI, MCP, and both clients share the same
[remaining work](../reference/review-commands.md#remaining-work).
[Upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)
before the first address or acceptance. See the
[milestone](https://github.com/astrojerms/doct/milestone/20) and
[#92](https://github.com/astrojerms/doct/issues/92) for release status.

### [v0.19.0](https://github.com/astrojerms/doct/releases/tag/v0.19.0): Seamless agent conversations

[Ask a follow-up](../getting-started/working-with-agents.md) in the browser
or live terminal. Preview replies, new comments, and a cover note together.
Only **Send review** shares the round. Ordinary reviews still post immediately.
[Upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)
before the first send that includes a reply.

Drafts stay in memory unless you enable encrypted recovery for that draft.
Keep the code separately. Return under the same name in the same terminal
profile or browser profile and address, including the port. If a send lost
its receipt, retry that send instead of creating another round.

[Run the local Python host](../integrations/agent-hosts.md) to answer
questions from the document automatically. Watch for activity and new
replies without leaving the review. With a manual or disconnected host,
return to the original task and say **Check my doct review**. See the
[milestone](https://github.com/astrojerms/doct/milestone/19) and
[#91](https://github.com/astrojerms/doct/issues/91) for release status.

### [v0.18.0](https://github.com/astrojerms/doct/releases/tag/v0.18.0): Installation and onboarding

[Try `doct demo`](../getting-started/first-review.md) to send an inline
question from the browser or terminal without a project or agent. Check
the saved comment, then remove only that sample.

This release introduced [Linux binary archives](../getting-started/linux.md)
for amd64 and arm64, which don't require Go. Use `doct doctor` to identify
the running copy and check one skill.
[Install or refresh the bundled skill](../integrations/agent-hosts.md#install-the-skill)
for Codex, Claude Code, or a custom directory. Check activation in the
host. See the [milestone](https://github.com/astrojerms/doct/milestone/18)
and [#90](https://github.com/astrojerms/doct/issues/90) for release status.

### [v0.17.0](https://github.com/astrojerms/doct/releases/tag/v0.17.0): Terminal visual redesign

[Trace a stalled job in the terminal](../guides/diagrams-and-images.md#try-the-terminal).
Follow four kinds of Mermaid drawing, compare a table with the highlighted
Go guard, and press `t` for source. [Preview a local image](../guides/diagrams-and-images.md#terminal-image-previews)
with an explicit grant or keep reading its description. Start in dark mode or
[choose light, system, or monochrome](../reference/configuration.md#reading-preferences).

[Follow a margin mark](../guides/terminal.md#choose-a-reading-view) to a
discussion card. Switch panes or resize while drafting without losing the
passage, arrow, or reply. See the [milestone](https://github.com/astrojerms/doct/milestone/17)
and [#81](https://github.com/astrojerms/doct/issues/81) for the 80×24 and
128×44 visual review and release record.

### [v0.16.0](https://github.com/astrojerms/doct/releases/tag/v0.16.0): Editor integrations and distribution

[Open a discussion in Vim](../integrations/vim.md), reply to the thread you
inspected, and return to its current passage. [Share a reference in a GitHub pull request](../integrations/github.md)
so a teammate with a matching review can find that conversation offline.
Neither operation grants file access or starts a server.

This release introduced [macOS binary archives and a Homebrew formula](../getting-started/macos.md)
for Apple silicon and Intel. Those installation methods apply to historical
releases, not to v0.25.0 and later.

### [v0.15.0](https://github.com/astrojerms/doct/releases/tag/v0.15.0): Offline synchronization and presence

[Take a trusted Markdown review offline](../guides/offline-sync.md) and bring
edits and replies back to the original files. Preview both directions,
[choose per passage or assignment](../guides/offline-sync.md#decide-or-defer-a-conflict)
or defer, then reconnect to catch up.

Separately, [join live presence](../guides/offline-sync.md#see-whos-here) in
a browser or terminal to see who else joined this document without sharing
drafts or keystrokes.

### [v0.14.0](https://github.com/astrojerms/doct/releases/tag/v0.14.0): Editing and revision history

[Correct Markdown from the keyboard](../guides/workflows.md#edit-markdown-and-compare-designs)
or keep using an external editor. [Compare two designs](../guides/revision-history.md)
with diagram source, drawings, granted images, and today's discussion targets.
Keep checkpoints privately, [inspect competing changes](../guides/revision-history.md#if-someone-else-saves),
and [restore earlier Markdown](../guides/revision-history.md#restore-only-the-markdown)
without rolling back the review.

### [v0.13.0](https://github.com/astrojerms/doct/releases/tag/v0.13.0): Artifact discussions

[Point to one step or arrow](../guides/diagrams-and-images.md#choose-a-target),
a sequence participant, or a region of a wireframe. Discuss a whole drawing,
code block, table, or image separately from its source. [Name targets](../guides/diagrams-and-images.md#keep-selections-distinct)
so discussions can follow a rearranged diagram. A missing or ambiguous
selection stays readable without a guessed mark.

[Inspect and reply by ID](../integrations/agents.md#ask-about-an-artifact)
in the browser, terminal, CLI, or MCP. [Send a mixed review](../integrations/agent-hosts.md#answer-a-question-about-a-drawing)
with passage and artifact questions. Verify image regions with separate,
explicit grants. Publishing an artifact discussion requires sidecar version 5.

### [v0.12.0](https://github.com/astrojerms/doct/releases/tag/v0.12.0): Rich documents and diagrams

[Follow a stalled job](../guides/diagrams-and-images.md) through a flowchart,
sequence, state diagram, and entity-relationship diagram. Read tables and
highlighted code in the browser and offline HTML. In this release, terminal
review used the original statements and image descriptions.

Pack selected PNG, JPEG, and passive SVG files with the Markdown. After
unpacking, choose which images to show for each file review or export.

### [v0.11.0](https://github.com/astrojerms/doct/releases/tag/v0.11.0): Terminal reading and review

[Open a long design in the terminal](../guides/terminal.md#terminal-review).
Read at a comfortable width, scan heading levels, compare table values, and
follow indented code. Choose automatic, comfortable, or compact spacing and
system, light, or dark appearance. Wrapping and resizing preserve the
selection's Markdown bytes.

Follow margin marks to quotes, read replies by author and time, and inspect
IDs with `m`. Switch between **Review**, **Focus**, and **Reader** with
Ctrl-L. Even when only one pane fits, Tab brings back the other without
losing your draft. Ctrl-J starts another line without sending.

### [v0.10.0](https://github.com/astrojerms/doct/releases/tag/v0.10.0): Conversational reviews

[Review an agent's answer in place](../getting-started/working-with-agents.md#present-a-markdown-answer)
on Linux or macOS. The first send or finish requires sidecar version 4.

For example, instead of printing a storage design in chat, a host can present
its Markdown:

```sh
doct present design.md --title "Worker storage" --author Ada --wait --json
```

1. **Open the answer.** The host shares the browser URL and terminal command
   from the first output line and keeps the process alive. It can also pipe
   Markdown into `doct present` for a temporary review.
2. **[Send feedback together](../getting-started/working-with-agents.md#send-a-review).**
   Privately draft “Who coordinates writes?” on one passage and “What happens
   after a crash?” on another. Add a shared cover note comparing alternatives
   and choose **Send review**.
3. **[Continue the task](../integrations/agents.md#receive-a-review).** The
   host, not doct, resumes the task from the submission stream or a later CLI
   or local MCP poll. Read the replies and proposed recovery paragraph at the
   same URL. Send another round or choose **Finish review**. With `--wait`,
   the server exits after reporting finish. Neither action grants source-write
   permission.
4. **[Keep the design](../reference/presentations.md#retention-and-compatibility).**
   List, resume, or archive local presentations. Promote a temporary answer
   with its discussion to a new directory, or deliberately clean up archived
   temporary work.

For long designs, research, and plans, the [optional skill](../integrations/agent-hosts.md#install-the-skill)
helps hosts present the answer. Keep short answers in chat. [Resume manually](../integrations/agent-hosts.md#continue-the-task)
if the host can't wait or schedule another turn. You don't need to transcribe
comments.

### Available by [v0.9.0](https://github.com/astrojerms/doct/releases/tag/v0.9.0)

These capabilities were already available by v0.9.0, not necessarily first
introduced in that release.

- **Read and navigate.** Use the [terminal](../guides/terminal.md#terminal-review)
  or CLI offline, or join a [live browser review](../guides/browser.md#live-browser-review).
  [Search one review](../guides/discussions.md#find-a-discussion) by text,
  author, assignment, and status. Navigate headings, jump to the next unread
  discussion, adjust preferences, and resume an unfinished local or open-session
  reply. Protected drafts stay in memory. Agents can search and read the
  outline without accessing personal state.
- **Manage a discussion.** [Correct or withdraw a message](../guides/discussions.md#manage-a-discussion)
  without losing replies. Follow a message link after withdrawal. Remove a
  mark, resolve a thread, and delete a discussion separately. Undo while the
  text is retained. A [local purge](../guides/discussions.md#purge-retained-content)
  removes retained text from the current sidecar, not Git history, exports,
  or other copies. Managed changes require sidecar version 2.
- **Work with agents offline or over HTTPS.** [Agent review](../integrations/agents.md)
  supports assignments, inbox queries, suggestions, decisions, section reads,
  change streams, and role-limited MCP tools offline. A [scoped HTTPS agent](../guides/sharing.md#give-an-agent-access)
  can also read selected reviews and follow changes. Commenters can reply and
  answer addressed requests. Proposers can additionally suggest edits. Use
  the CLI or MCP without sharing a human account or requiring a particular
  model provider. Remote agent attribution requires sidecar version 3.
- **Separate evidence from edits.** [Ask for evidence](../integrations/agents.md#try-a-handoff)
  on a particular passage and revision. Requests and responses require sidecar
  version 3. See answers, mentions, assignments, and pending proposals in the
  browser and terminal. Inspect the diff before deciding. Approval never
  changes source. Acceptance requires an exact match to the reviewed revision
  and current passage. Only a human HTTPS editor explicitly granted
  `source_write: true` can accept remotely. Discussion editor permission alone
  isn't enough.
- **Share deliberately.** [Package a document and selected assets](../guides/sharing.md)
  or export standalone HTML. Include discussions explicitly. Review existing
  HTML in a passive browser preview, merge sidecars with Git, or invite
  reviewers over protected HTTPS.
- **Select workspace documents.** [Choose Markdown and HTML files](../guides/workspaces.md),
  switch between reviews, see counts in the tree, search across files, and
  combine open work in one inbox. Follow links, bookmark passages and
  discussions, and return through recent documents. [Limit access](../guides/workspaces.md#choose-who-can-read-and-write)
  by document. CLI and MCP clients use stable IDs. Keep adjacent sidecars or
  [move reviews into a project directory](../guides/workspaces.md#move-review-storage).
  Single-file commands don't open a workspace automatically.
