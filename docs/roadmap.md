# Roadmap

## Available in [v0.5.1](https://github.com/astrojerms/doct/releases/tag/v0.5.1)

Review one document at a time. Use the [terminal](../README.md#terminal-review) or CLI offline, or join a [live browser review](../README.md#live-browser-review). Resolving a thread keeps its messages. Version 0.5.1 can't [edit or delete a comment](../README.md#manage-a-discussion) or open a version 2 review.

[Agent review](agent-review.md) keeps assignments, inbox queries, suggestions, decisions, section reads, change streams and role-limited MCP tools local. Only explicit acceptance of an exact suggestion changes the source. Remote editor permission covers the discussion, not the source.

[Share](sharing.md) a document with selected assets or export a standalone HTML reading copy. Include discussions explicitly. Review existing HTML in a passive browser preview, merge sidecars with Git or invite reviewers over protected HTTPS.

## Planned milestones

These are plans, not shipped features. Development requires an explicit start. See the pinned [Development Status #9](https://github.com/astrojerms/doct/issues/9) for current activity.

**What counts as complete:** Agree on [OpenSpec scenarios](../CONTRIBUTING.md#describe-the-change) before implementing new behavior. Provide equivalent discussion operations in the browser, terminal (TUI), CLI and MCP wherever applicable. Document any security or permission exceptions. Test real clients against the same review, including denied operations and stale writes.

### [v0.6.0 — Discussion management](https://github.com/astrojerms/doct/milestone/6)

Correct or withdraw a comment or reply without losing the conversation. Mark edited messages, hide deleted text behind a deletion marker and preserve replies. Make deleting a whole thread a separate choice. Allow removing a highlight without deleting the discussion.

Remember author identity across sessions. In protected reviews, let authors manage their own messages and editors moderate others. Local display names aren't proof of ownership. Detect conflicting edits and prevent Git merges from silently restoring deleted text.

**Example:** Follow a link to a specific comment, delete it and still see the replies. Undo while the text is retained. A separate, explicit purge removes retained text from the current sidecar, not Git history, exports or other copies. Purged text can't be restored with undo.

### [v0.7.0 — Review experience](https://github.com/astrojerms/doct/milestone/7)

Find your place in a long review. Search text and discussions, filter by author, assignment or status, and navigate by outline or next unread message. Align margin threads with passages and let readers collapse individual threads or the whole margin.

Support persistent drafts, safely formatted Markdown comments, keyboard shortcuts, a command palette and personal configuration including dark and system themes. Make mobile layouts accessible and test in Chromium, Firefox and Safari.

**Example:** Filter to open threads assigned to you, jump to the next unread reply and resume a draft after reopening the review.

### [v0.8.0 — Agent collaboration](https://github.com/astrojerms/doct/milestone/8)

Request a review from any agent without requiring a particular provider. Bring assignments, mentions, suggestions and inline diffs into the browser and TUI. Identify agents, notify reviewers of responses and track structured summaries, completion and approvals. Limit remote agents to explicitly granted documents and actions.

**Example:** Assign a thread to an agent, read its proposal and accept or reject the diff. Approval alone never applies an edit. Acceptance requires separate source-write permission and an exact match to the reviewed revision and passage.

### [v0.9.0 — Workspaces](https://github.com/astrojerms/doct/milestone/9)

Review selected repository documents together. Show discussion counts in a document tree, search across files and combine work in one inbox. Support cross-document links, bookmarks, recent files, project settings and optional storage outside adjacent sidecars.

**Example:** Follow a link from a proposal to its design notes and bookmark the open discussion. Explicit file allowlists and exclusions keep unrelated files out of the tree, search results, links and agent access.

## Later candidates, not commitments

- **v0.10.0:** Lightweight Markdown editing, revision history, comparisons and restoration alongside external editors.
- **v0.11.0:** Offline synchronization, conflict resolution and reviewer presence.
- **v0.12.0:** Editor and GitHub integrations and broader distribution. Prebuilt macOS binaries and Homebrew could come earlier.
- **v1.0.0:** Compatibility guarantees and migrations for stored reviews, stable CLI, JSON, HTTP and MCP contracts, and security and platform testing.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) used labeled examples. The browser now maps selections through source spans in the DOM. The terminal maps grapheme clusters and tabs to source bytes independently of wrapping and display width. Keep testing exact round trips across both views and decline uncertain boundaries rather than silently rounding them.
