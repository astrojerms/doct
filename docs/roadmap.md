# Roadmap

## Available in [v0.7.0](https://github.com/astrojerms/doct/releases/tag/v0.7.0)

Review one document at a time. Use the [terminal](../README.md#terminal-review) or CLI offline, or join a [live browser review](../README.md#live-browser-review). [Correct or withdraw a message](../README.md#manage-a-discussion) without losing replies. Remove a mark, resolve a thread or delete the discussion separately. Upgrade clients before writing [version 2 reviews](../README.md#storage-and-safety).

[Agent review](agent-review.md) keeps assignments, inbox queries, suggestions, decisions, section reads, change streams and role-limited MCP tools local. Only explicit acceptance of an exact suggestion changes the source. Remote editor permission covers the discussion, not the source.

[Share](sharing.md) a document with selected assets or export a standalone HTML reading copy. Include discussions explicitly. Review existing HTML in a passive browser preview, merge sidecars with Git or invite reviewers over protected HTTPS.

Follow a link to a comment, delete it and still see the replies. Undo while the text is retained. A separate [local purge](../README.md#purge-retained-content) removes retained text from the current sidecar, not Git history, exports or other copies.

[Search one review](../README.md#find-a-discussion) by text, author, assignment and status. Use the browser or terminal to jump to the next unread discussion, navigate headings, adjust reading preferences and resume an unfinished local or open-session reply. Protected drafts stay in memory. Agents can search and read the outline without accessing personal state.

## Release candidate: [v0.8.0 — Agent collaboration](https://github.com/astrojerms/doct/milestone/8)

In this checkout, [ask for evidence](agent-review.md#try-a-handoff) on a particular passage and revision. See requests, responses, mentions, assignments and pending proposals in the browser and terminal. Inspect the diff and decide whether to apply it. Approval alone never changes the source. Acceptance requires separate write permission and an exact match to the reviewed revision and current passage.

[Give a remote agent access](sharing.md#give-an-agent-access) to one initialized review over HTTPS, without sharing a person's account or giving it source-write permission. Use the CLI or MCP without a particular model provider. Upgrade review clients before writing [version 3 reviews](../README.md#storage-and-safety). See [Development Status #9](https://github.com/astrojerms/doct/issues/9) for release progress.

## Planned milestones

These are plans, not shipped features. Development requires an explicit start.

**What counts as complete:** Agree on [OpenSpec scenarios](../CONTRIBUTING.md#describe-the-change) before implementing new behavior. Provide equivalent discussion operations in the browser, terminal (TUI), CLI and MCP wherever applicable. Document any security or permission exceptions. Test real clients against the same review, including denied operations and stale writes.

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
