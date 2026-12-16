# Roadmap

## Available in [v0.9.0](https://github.com/astrojerms/doct/releases/tag/v0.9.0)

Open a file directly or [choose Markdown and HTML documents for a workspace](workspaces.md). Switch documents in the browser or terminal, see discussion counts in the tree, search across files and combine open work in one inbox. Follow a link from a proposal to its design notes, bookmark a passage or discussion and return through recent documents.

[Limit reviewers and agents](workspaces.md#choose-who-can-read-and-write) to specific documents. CLI and MCP clients target workspace documents by stable ID. Keep adjacent sidecars or [move reviews into a project directory](workspaces.md#move-review-storage). Single-file commands don't open a workspace automatically.

Use the [terminal](../README.md#terminal-review) or CLI offline, or join a [live browser review](../README.md#live-browser-review). [Correct or withdraw a message](../README.md#manage-a-discussion) without losing replies. Remove a mark, resolve a thread or delete the discussion separately. Upgrade clients before writing [version 2 reviews](../README.md#storage-and-safety).

[Agent review](agent-review.md) keeps assignments, inbox queries, suggestions, decisions, section reads, change streams and role-limited MCP tools local. Only explicit acceptance of an exact suggestion changes the source. Remote editor permission covers the discussion, not the source.

[Share](sharing.md) a document with selected assets or export a standalone HTML reading copy. Include discussions explicitly. Review existing HTML in a passive browser preview, merge sidecars with Git or invite reviewers over protected HTTPS.

Follow a link to a comment, delete it and still see the replies. Undo while the text is retained. A separate [local purge](../README.md#purge-retained-content) removes retained text from the current sidecar, not Git history, exports or other copies.

[Search one review](../README.md#find-a-discussion) by text, author, assignment and status. Use the browser or terminal to jump to the next unread discussion, navigate headings, adjust reading preferences and resume an unfinished local or open-session reply. Protected drafts stay in memory. Agents can search and read the outline without accessing personal state.

[Ask for evidence](agent-review.md#try-a-handoff) on a particular passage and revision. See requests, responses, mentions, assignments and pending proposals in the browser and terminal. Inspect the diff and decide whether to apply it. Approval alone never changes the source. Acceptance requires separate write permission and an exact match to the reviewed revision and current passage.

[Give a remote agent access](sharing.md#give-an-agent-access) to selected reviews over HTTPS, without sharing a person's account or giving it source-write permission. Use the CLI or MCP without a particular model provider. Upgrade review clients before writing [version 3 reviews](../README.md#storage-and-safety).

## Released in [v0.10.0 — Conversational reviews](https://github.com/astrojerms/doct/releases/tag/v0.10.0)

[Review an agent's answer in place](../README.md#present-a-markdown-answer) on Linux or macOS. The first send or finish writes a [version 4 review](../README.md#storage-and-safety); upgrade everyone sharing that sidecar first.

### Example: review a storage design

You ask how workers should share a database. Instead of printing the design in chat, the agent presents its Markdown:

```sh
doct present design.md --title "Worker storage" --author Ada --wait --json
```

1. **Open the answer.** The host gives you the browser URL and terminal command from the first line of output while keeping the process alive. It can also pipe Markdown straight into `doct present` for a temporary review.
2. **[Send feedback together](../README.md#send-a-review).** Privately draft “Who coordinates writes?” on one passage and “What happens after a crash?” on another. Add a shared cover note comparing alternatives and choose **Send review**.
3. **[Continue the task](agent-review.md#receive-a-review).** The host, not doct, resumes the task using the submission stream or a later CLI or local MCP poll. The agent answers both threads and suggests a recovery paragraph. Read it at the same URL, send another round or choose **Finish review**. With `--wait`, the server exits after reporting finish. Neither sending nor finishing grants source-write permission.
4. **[Keep the design](conversational-reviews.md#retention-and-compatibility).** List, resume or archive local presentations. Promote a temporary answer with its discussion to a new directory, or deliberately clean up archived temporary work.
5. **[Enable the optional skill](conversational-reviews.md#install-the-skill)** for long designs, research and plans. Keep short answers in chat. [Resume manually](conversational-reviews.md#continue-the-task) if the host can't wait or schedule another turn. No need to transcribe comments.

## Released in [v0.11.0 — Terminal reading and review](https://github.com/astrojerms/doct/releases/tag/v0.11.0)

[Open a long design in the terminal](../README.md#terminal-review). Read at a comfortable width, scan heading levels, compare table values and follow indented code. Choose automatic, comfortable or compact spacing and system, light or dark appearance. A selected passage still points to the same Markdown bytes after wrapping or resizing.

Follow margin marks to quotes, read replies by author and time and inspect IDs with `m`. Switch between Review, Focus and Reader with Ctrl-L. Even when only one pane fits, Tab brings back the other without losing your draft. Ctrl-J starts another line without sending.

## Released in [v0.12.0 — Rich documents and diagrams](https://github.com/astrojerms/doct/releases/tag/v0.12.0)

[Follow a stalled job](rich-documents.md) through a flowchart, a sequence, a state diagram and an entity-relationship diagram. Read tables and highlighted code in the browser and offline HTML. Review the original statements or image descriptions in a terminal.

Pack selected PNG, JPEG and passive SVG files with the Markdown. After unpacking, choose which images to show for each file review or export.

## Released in [v0.13.0 — Artifact discussions](https://github.com/astrojerms/doct/releases/tag/v0.13.0)

[Point to one step or arrow](rich-documents.md#choose-a-target), a sequence participant or a region of a wireframe. Discuss a whole drawing, code block, table or image separately from its source. [Name targets](rich-documents.md#keep-selections-distinct) so discussions can follow a rearranged diagram. A missing or ambiguous selection stays readable without a guessed mark.

[Inspect and reply by ID](agent-review.md#ask-about-an-artifact) in the browser, terminal, CLI or MCP. [Send a mixed review](conversational-reviews.md#answer-a-question-about-a-drawing) with passage and artifact questions. Verify image regions with separate explicit grants. Upgrade all clients before saving [version 5 reviews](../README.md#storage-and-safety).

## Released in [v0.14.0 — Editing and revision history](https://github.com/astrojerms/doct/releases/tag/v0.14.0)

[Correct Markdown from the keyboard](../README.md#edit-markdown-and-compare-designs) or keep using an external editor. [Compare two designs](revision-history.md) with their diagram source, drawings, granted images and today's discussion targets. Keep checkpoints privately, [inspect competing changes](revision-history.md#if-someone-else-saves) and [restore earlier Markdown](revision-history.md#restore-only-the-markdown) without rolling back the review.

## Released in [v0.15.0 — Offline synchronization and presence](https://github.com/astrojerms/doct/releases/tag/v0.15.0)

[Take a trusted Markdown review offline](offline-sync.md) and bring edits and replies back to the original files. Preview both directions, [choose per passage or assignment](offline-sync.md#decide-or-defer-a-conflict) or defer, then reconnect to catch up. Separately, [join live presence](offline-sync.md#see-whos-here) in a browser or terminal to see who else has joined this document without sharing drafts or keystrokes.

## Released in [v0.16.0 — Editor integrations and distribution](https://github.com/astrojerms/doct/releases/tag/v0.16.0)

[Open a discussion in Vim](editor.md), reply to the thread you inspected and return to its current passage. [Share a reference in a GitHub pull request](github.md) so a teammate with their own matching review can find that conversation offline. Neither operation gives access to a file or starts a server.

On Apple silicon or Intel, [install or upgrade a macOS release](installation.md) directly or through Homebrew. Verify the download and active version, then reopen the existing review.

## Future work

Agree on [OpenSpec scenarios](../CONTRIBUTING.md#describe-the-change) before implementing a change. Give people and agents equivalent discussion operations in the browser, terminal (TUI), CLI and MCP wherever applicable. Document security or permission exceptions. Test real clients against the same review, including denied operations and stale writes. Keep the optional skill current so agents can author readable documents and artifacts, interpret feedback and respond in place.

D2, charts from CSV or JSON, OpenAPI previews and math are ideas to explore, not planned formats.

## Next planned milestone: [v0.17.0 — Terminal visual redesign](https://github.com/astrojerms/doct/milestone/17)

Make designs easy to scan on first launch. Use spacing and color to distinguish heading levels without `#` markers, prose, lists, links and quotes. Give code panels language labels and syntax highlighting, and align table values under distinct headers. Respect light, dark and no-color preferences.

Draw supported Mermaid flowcharts, sequences, state and entity-relationship diagrams with Unicode boxes and arrows. Offer optional inline previews of explicitly granted images on compatible terminals. Keep raw Markdown one action away and show a useful text alternative when a visual is unavailable.

Separate navigation, reading and discussion. Show focus, connection and relevant keys in a compact status bar. Match margin marks to thread cards showing authors, status, replies and drafts. Keep the exact passage or artifact and the draft through keyboard navigation and resizing.

[Review before-and-after screenshots](https://github.com/astrojerms/doct/issues/81) of the [stalled-job design](examples/queue.md) in real terminals at 80×24 and at least 120×40. Require independent visual review alongside automated visual and keyboard tests.

## Later candidate: v1.0.0 — Compatibility

Compatibility guarantees and migrations for stored reviews, stable CLI, JSON, HTTP and MCP contracts, and security and platform testing.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.
