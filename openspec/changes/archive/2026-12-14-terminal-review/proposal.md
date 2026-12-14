# Review Markdown from the keyboard

## Why

Reviewers working in a terminal need to read a document and its conversation together. They should be able to point at the second occurrence of a phrase without counting bytes, whether working offline or alongside someone in a browser.

## What Changes

- Open a local file or a live session with `doct tui`. Navigate rendered Markdown, inspect the raw source and open a local editor at a passage.
- Select a passage to comment or highlight. Follow threads, reply, resolve and reopen without leaving the terminal.
- Refresh after external saves, discussion changes and reconnects. Keep unsent text without carrying a stale target into a new snapshot.

## Capabilities

### New Capabilities

- `terminal-review`: Review one document from an interactive terminal, using the existing local and live review contracts.

## Impact

Adds an interactive Go client, terminal and Unicode layout dependencies, and end-to-end coverage through a pseudo-terminal. No new server endpoints, discussion format, Markdown dialect or changes to the scripted CLI. Editing a document remains the job of a separate local editor; reattaching a thread remains available in the browser and CLI.
