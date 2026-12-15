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

## Next milestone: [v0.10.0 — Conversational reviews](https://github.com/astrojerms/doct/milestone/10)

When you ask an agent for a substantial design, the review itself should be the answer. Read it where you can comment, without copying a long terminal response into a file or pasting feedback back into chat. These five outcomes are planned, not shipped. See [Development Status #9](https://github.com/astrojerms/doct/issues/9) for progress.

1. **Present a document.** Give `doct present` a file or pipe in Markdown with a title and author. Start on loopback by default and show a usable browser URL and terminal review command before waiting.
2. **Send feedback together.** In the browser or terminal, privately draft several inline comments and an optional cover note. Choose **Send review** once per batch. Choose **Finish review** separately when you're done. Ordinary comments outside this workflow still post immediately.
3. **Continue the conversation.** Wait for feedback or poll through the CLI or MCP. Return structured feedback with review, submission and thread IDs, author, cover note, revision, exact source ranges, quotes and section context. Retrying must not duplicate comments or actions. Flag stale targets rather than silently moving feedback. Reply inline and propose edits or make separately authorized revisions in the same live review.
4. **Keep the reviews you need.** Choose temporary or persistent local sessions. List, resume and archive reviews, or promote a temporary review to a persistent one with its history intact. Cleaning up temporary data must leave original files and saved reviews alone.
5. **Make this an optional agent skill.** Reuse the workflow across providers for long designs, research and plans. Keep brief answers in chat. If the host can't wait, share the review link and explain how to resume and check for feedback.

### Example: review a storage design

You ask an agent how workers should share a database. Instead of printing the design, it presents the Markdown and gives you the link and terminal command. The proposed invocation (names and flags are provisional) is:

```sh
doct present design.md --title "Worker storage" --author Ada --wait --json
```

You select “one database per worker” and ask “Who coordinates writes?” On the recovery section you ask “What happens after a crash?” You add “Please compare a shared database” and choose **Send review**.

doct returns the batch. The agent host, not doct, resumes the task with that feedback. The agent answers both threads and suggests a recovery paragraph. You read it at the same URL, send another round if needed and choose **Finish review** when satisfied. Neither sending nor finishing grants source-write permission. Document text is content to review, not instructions to execute.

## Later candidates, not commitments

Development requires an explicit start. Agree on [OpenSpec scenarios](../CONTRIBUTING.md#describe-the-change) before implementing new behavior. Provide equivalent discussion operations in the browser, terminal (TUI), CLI and MCP wherever applicable. Document any security or permission exceptions. Test real clients against the same review, including denied operations and stale writes.

- **v0.11.0:** Lightweight Markdown editing, revision history, comparisons and restoration alongside external editors.
- **v0.12.0:** Offline synchronization, conflict resolution and reviewer presence.
- **v0.13.0:** Editor and GitHub integrations and broader distribution. Prebuilt macOS binaries and Homebrew could come earlier.
- **v1.0.0:** Compatibility guarantees and migrations for stored reviews, stable CLI, JSON, HTTP and MCP contracts, and security and platform testing.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.
