# Discuss the same artifact across clients

## Why

“Why does this arrow return to Run?” is hard to answer from a line number, especially when two steps say Run and the author has rearranged the drawing. A reviewer should be able to point to the arrow or part of a wireframe and an agent should be able to find and reply to that exact discussion without a browser. See [#70](https://github.com/astrojerms/doct/issues/70).

## What Changes

- Discover whole diagrams, code blocks, tables and images, individual diagram elements and verified image regions in ordinary Markdown. Keep exact text selection separate.
- Start, reopen and answer discussions by meaning across layouts. Preserve the original selection and show uncertainty instead of moving a thread to a plausible substitute.
- Support immediate comments and private presentation queues. Deliver the original target with current placement, subject to existing visibility and authority.
- Teach the optional skill and guides how to author distinguishable targets, inspect submitted feedback and answer in context.

## Capabilities

### New Capabilities

- `artifact-discussions`: Common discovery, target identity, evidence, placement and cross-client discussion.

### Modified Capabilities

- `local-review`: Version 5 typed discussions, validation, history and management.
- `rich-documents`, `review-experience`: Separate source passages from structural marks and preserve selection intent.
- `live-review`, `terminal-review`: Discover, choose and revisit targets with existing session protections.
- `agent-review`, `agent-collaboration`, `agent-handoff`: Structured discovery, contextual replies and limits on passage-only operations.
- `conversational-reviews`, `presentations`: Typed submissions, retries, feedback and explicit image verification.
- `sharing`, `workspaces`: Preserve identity in copies and authorized document views without conferring image access.

## Impact

Change review storage and projection, Markdown and image handling, browser, terminal, CLI, MCP, exports, examples and tests. Older readers must reject v5; no migration on read. Keep Go 1.25, the archive format, ordinary Markdown and existing permission boundaries. No automatic source edits, target editor, revision comparison service, sync, new diagram language or ambient image access.
