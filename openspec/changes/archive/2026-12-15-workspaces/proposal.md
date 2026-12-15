# Review selected documents together

## Why

A reviewer comparing `plan/notes.md` and `design/notes.md` needs to find questions in both, follow a reference to the second document and answer in the right discussion. Serving the repository would expose unrelated work. A filename, a matching quote or even an identical revision cannot identify the intended review.

## What Changes

- **#49:** Open an explicit workspace with an owner-approved list of initialized documents. Show a directory tree and discussion counts. Bind each operation to one authorized review, even during a switch or reconnect. Never discover a project from a single-file command.
- **#50:** Search visible source and discussions together, combine reviewers' work in one inbox and link to exact passages, threads and messages across files. Offer personal bookmarks and recent documents in the browser and terminal. Recheck access before showing or following a destination.
- **#51:** Keep adjacent sidecars by default. Offer a shared project directory for reviews, with a reversible, conflict-refusing move. Require explicit document scope for protected users and agents, including an independent launch limit for MCP.

## Capabilities

### New Capabilities

- `workspaces`: Explicit project selection, bounded file access, tree, cross-document queries, links, personal navigation and safe switching.

### Modified Capabilities

- `local-review`: Select and move workspace review storage without changing identity, history or acceptance safety.
- `live-review`: Serve a scoped catalog and separate review endpoints under one origin. Recheck policy, file binding and identity through writes and live updates.
- `agent-review`: Provide local and connected workspace commands and scoped stdio tools with explicit document selection.

## Impact

This adds an opt-in `doct workspace` interface, not a new review format, a directory server or a repository index. Existing path and single-review session commands keep their contracts. Project storage requires coordination: older clients and single-file tools still look beside the source. Move the review back before using those workflows. No hosted service, automatic file discovery, arbitrary editor launch, executable project settings or new source-write authority.
