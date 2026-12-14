# Review proposed Markdown edits with an agent

## Why

An agent should be able to find a request, read just the relevant section and propose an exact edit. A reviewer should see what would change and decide whether to apply it. A later save, even elsewhere in the document, must not silently turn the proposal into an edit of a different snapshot.

## What Changes

- **#16:** Suggest a replacement or deletion on a thread, inspect the diff and explicitly accept or reject it. Only acceptance can write Markdown.
- **#17:** Assign a thread to a handle and find open work by assignment or mention in a message.
- **#18:** Read outlines and sections, compare snapshots, follow changes as newline-delimited JSON and expose a role-limited set of tools over Model Context Protocol (MCP) stdio.

## Capabilities

### New Capabilities

- `agent-review`: Local collaboration, revision-bound suggestions, incremental reads and scoped MCP tools for one file.

### Modified Capabilities

- `local-review`: Allow explicit acceptance as the sole source-writing exception and expose optional collaboration data in thread results.
- `live-review`: Keep the existing set of session operations explicit. The new commands do not grant remote access to local editing.

## Impact

Adds local CLI commands and a stdio interface, not a network service, user directory or durable event log. Review data stays beside the document. **Compatibility:** version 1 sidecars without the optional fields still work. Older strict readers reject sidecars containing assignments or suggestions; upgrade clients sharing such a review. Markdown needs no conversion. The browser and interactive terminal gain no new controls.
