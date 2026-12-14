# Review a shared local document live

## Why

A reader wants to comment on rendered prose and see an agent's reply without refreshing. The agent needs exact Markdown and stable thread IDs, not a copy of the browser's presentation.

## What Changes

- Serve one document and its existing review on loopback. Notify connected clients when either file changes.
- Map rendered selections to exact source bytes, show highlights and margin discussions, and let reviewers navigate, reply, resolve, reopen and reattach.
- Accept a session URL in the CLI's read and review commands, retaining their output contracts and revision checks.

## Capabilities

### New Capabilities

- `live-review`: Discuss one local Markdown file from a browser and CLI clients sharing the same durable review.

## Impact

Adds an optional HTTP server, embedded web assets and a Markdown parser to the Go binary. No change to sidecar format, local-only workflows or Markdown. No hosting, authentication, document editing, terminal UI or export.
