# Architecture

## Current boundary

`cmd/doct` handles the command line and output. `internal/document` reads one local UTF-8 Markdown file and derives its revision from the original bytes. The revision identifies content, not a file's identity or its history. Reading needs no parser, sidecar, server, or initialization.

`internal/anchor` selects [exact Markdown bytes](decisions/0002-source-anchors.md). It records the revision, quote, start and, where useful, a digest of the quote with bounded surrounding context. The CLI computes placement against the current snapshot for each result. It never replaces the stored selection with an inferred move.

`internal/review` stores a version 1 [discussion sidecar](decisions/0001-markdown-and-discussions.md) at `PATH.doct.json`. A document ID identifies the review across edits. A highlight starts a thread with no messages. Resolution is independent of placement. Reattaching replaces the anchor but preserves the first quote, status and discussion. The [CLI and JSON interface](../README.md#review-commands) expose these operations without a server.

## Local writes

A caller can guard a write with a Markdown revision. This cannot detect two replies racing without changing a single Markdown byte. Cooperating doct writers take an advisory lock on the containing directory and reload the latest review under lock. Locking only the sidecar would not protect its replacement. The writer validates the update, prepares a private temporary file in the same directory, rechecks the Markdown revision and publishes by atomic rename.

This serializes even unrelated reviews in that directory. It requires a [supported local filesystem](../README.md#storage-and-safety) and cannot prevent a save by another editor after the check. The two files are not a transaction. Review commands never write Markdown.

## Planned clients

Keep document and review rules in the Go core as new clients arrive:

- **Selections:** Map [rendered selections](decisions/0003-rendered-coordinates.md) back to a source revision. A keyboard-driven TUI can use the same operations as the CLI on local documents.
- **Shared sessions:** A Go HTTP server coordinates writes for a served document. Browser and connected TUI clients, and CLI writers targeting that session, send operations over HTTP. Server-sent events (SSE) notify clients of changes; clients can fetch a fresh snapshot after disconnecting. Notifications are not the durable record.
- **Rendering:** Show browser highlights and margin threads over sanitized HTML. Treat source, links, and replies as untrusted, including in standalone exports. An export is a snapshot readable without a server, not another editable source of truth.
- **Suggestions:** Propose a replacement against a particular revision and passage. Accepting it would be a separate Markdown write. Before enabling this, test races between local processes, the server and external saves, including failure partway through an update. Report conflicts rather than applying stale text.
