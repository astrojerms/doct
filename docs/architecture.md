# Architecture

## Current boundary

`cmd/doct` handles the command line and output. `internal/document` reads one local UTF-8 Markdown file and derives its revision from the original bytes. The revision identifies content, not a file's identity or its history. Reading needs no parser, sidecar, server, or initialization.

## Planned local-first design

Keep document and review rules in one Go core. Go lets the CLI, server, and terminal UI share that code and ship together without a separate runtime. Add each boundary as its first use case arrives:

- **Storage:** Keep the [Markdown and discussion sidecar](decisions/0001-markdown-and-discussions.md) beside one another. Load a snapshot for review; treat a file watcher notification as a reason to reread, not as the edit itself. Rebuild derived views from source.
- **Selections and threads:** Map rendered selections back to a source revision. Let the core decide whether a passage can still be located after an edit. Keep attachment independent of resolution: losing a passage does not close a thread, and closing a thread does not erase its location.
- **Local clients:** The CLI exposes structured JSON so agents can work with revisions, thread IDs, and suggestions. A keyboard-driven TUI can use the same operations directly on local documents.
- **Shared sessions:** A Go HTTP server coordinates writes for a served document. Browser and connected TUI clients, and CLI writers targeting that session, send operations over HTTP. Server-sent events (SSE) notify clients of changes; clients can fetch a fresh snapshot after disconnecting. Notifications are not the durable record.
- **Rendering:** Show browser highlights and margin threads over sanitized HTML. Treat source, links, and replies as untrusted, including in standalone exports. An export is a snapshot readable without a server, not another editable source of truth.

## Optimistic updates

A suggestion proposes a replacement against a particular revision and passage. Accepting it is a separate write. The writer checks for intervening changes, including external saves, and reports a conflict rather than applying stale text. Discussion updates need their own concurrency check: two replies can race without changing a single Markdown byte.

A single server can serialize its own requests, but cannot lock out arbitrary editors. Before enabling writes, test races between local processes, the server, and external saves, including failure partway through an update. File coordination, recovery, and the wire protocol remain design work. See the [roadmap](roadmap.md) for the experiments that precede a stable format.
