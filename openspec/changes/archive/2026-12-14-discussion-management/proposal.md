# Manage discussions without changing the document

## Why

A reviewer who posts in the wrong place needs to withdraw one message without losing the replies. Correcting a question, clearing a highlight, closing a discussion and deleting it have different consequences. Mistakes should be reversible, but sending a reading copy should not send the old text, and a local owner needs a way to remove retained content deliberately.

## What Changes

- **#52:** Delete an opening comment or reply by ID, leaving its place in the conversation. Offer targeted undo after restart. Guard against stale writes even when the source is unchanged.
- **#54:** Edit messages in place, identify edits and moderation, copy links to specific messages and remember local display names separately from protected identity.
- **#55:** Remove a highlight without losing the thread or its placement evidence. Separately confirm deletion of an entire thread and offer restoration by ID. Protect pending proposals.
- **#56:** Preview and confirm irreversible removal of retained payloads for one message or a deleted thread on a trusted local path only. Keep enough evidence to prevent a merge from reviving the text.

## Capabilities

### Modified Capabilities

- `local-review`: Versioned history, guarded actions, undo, purge, author defaults, portable links and human and JSON results.
- `live-review`: Browser actions and links, authenticated ownership, URL commands, guarded HTTP mutations and current-state refresh.
- `terminal-review`: Keyboard selection, confirmation, recovery, links and author preferences on paths and sessions.
- `agent-review`: Current-only inbox and changes, fixed-role MCP operations and proposal safety.
- `sharing`: Non-recoverable discussion copies, current-only HTML and three-way history reconciliation.

## Impact

Version 1 remains readable. **Compatibility boundary:** the first history or verified ownership write upgrades the review to version 2; older clients must reject it rather than silently losing evidence. The source, existing thread links and archive manifest format do not change. A raw sidecar can contain private recovery data; an opt-in discussion package is no longer a byte-for-byte backup. No new source-editing authority, remote purge, Git rewrite or secure erasure is proposed.
