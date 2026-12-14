# Review Markdown locally

## Why

People and agents need to discuss a passage across editor saves without adding markers to the document or losing the conversation when the passage disappears.

## What Changes

- Store highlights and discussion threads in an adjacent, versioned JSON file on first use or explicit initialization.
- Select exact Markdown source, report uncertain placements and allow manual reattachment without losing the original quote.
- List, inspect, reply to, resolve and reopen threads through the CLI. Offer structured JSON and optional Markdown revision checks.

## Capabilities

### New Capabilities

- `local-review`: Share a persistent, passage-based review across local CLI invocations.

## Impact

Adds review commands and sidecar storage to the Go CLI. Markdown and `doct read` stay unchanged. Writes require local file coordination. No server, rendered selections, document edits or automatic merging.
