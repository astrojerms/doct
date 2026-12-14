# Architecture

## Current boundary

`cmd/doct` handles the command line and output. `internal/document` reads one local UTF-8 Markdown file and derives its revision from the original bytes. The revision identifies content, not a file's identity or its history. Reading needs no parser, sidecar, server, or initialization.

`internal/anchor` selects [exact Markdown bytes](decisions/0002-source-anchors.md). It records the revision, quote, start and, where useful, a digest of the quote with bounded surrounding context. `internal/session` computes placement against the current snapshot for each result. It never replaces the stored selection with an inferred move.

`internal/review` stores a version 1 [discussion sidecar](decisions/0001-markdown-and-discussions.md) at `PATH.doct.json`. A document ID identifies the review across edits. A highlight starts a thread with no messages. Resolution is independent of placement. Reattaching replaces the anchor but preserves the first quote, status and discussion. The [CLI and JSON interface](../README.md#review-commands) expose these operations without a server.

## Local writes

A caller can guard a write with a Markdown revision. This cannot detect two replies racing without changing a single Markdown byte. Cooperating doct writers take an advisory lock on the containing directory and reload the latest review under lock. Locking only the sidecar would not protect its replacement. The writer validates the update, prepares a private temporary file in the same directory, rechecks the Markdown revision and publishes by atomic rename.

This serializes even unrelated reviews in that directory. It requires a [supported local filesystem](../README.md#storage-and-safety) and cannot prevent a save by another editor after the check. The two files are not a transaction.

## Agent review

Optional assignments and suggestions live on version 1 threads. An inbox is a query over open threads, not a notification log. A suggestion snapshots the currently located passage with a new anchor. Reattaching or relocating the thread never changes the suggestion. Only explicit acceptance can write Markdown; acceptance requires the exact revision and matching bytes, not relocation evidence.

Acceptance holds the same directory lock across two atomic replacements, Markdown first and then review. A temporary recovery record at `PATH.doct.accept` guards against confusing an interrupted operation with an unrelated edit. Readers can observe the intermediate state. See [interrupted acceptance](agent-review.md#interrupted-acceptance) for recovery and filesystem limits.

`internal/insight` uses Goldmark heading boundaries to read a section with its descendants, but splits change records at **every** heading to avoid resending nested content. A portable cursor lets another process compare source and discussion snapshots, including placement, without a database. A watch emits differences, not every intervening edit.

`internal/agentops` shares local operations between the CLI and `internal/mcp`. The [stdio server](agent-review.md#connect-an-mcp-client) binds a local path, display handle and role at startup. Tool discovery and individual calls both enforce the role. This is not a sandbox or authentication layer. The HTTP service does not expose these new commands.

## Live review

`internal/session` routes the [review commands](../README.md#review-commands) and interactive terminal actions to a local path or a session URL. `internal/server` exposes these operations for one document and serves the embedded browser client. The sidecar remains authoritative even while the server runs. Local clients can participate without connecting.

| Endpoint | Contract |
| --- | --- |
| `GET /api/document` | Snapshot with basename `path`, `instance`, `revision`, `document_id`, exact `markdown`, rendered `html` when present and `threads` with current locations. |
| `POST /api/threads` | JSON `op` (`init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` or `reattach`), required `revision`, optional `instance` and applicable `id`, `quote`, `start`, `body`, `author`. Returns `document_id`, `revision` and the affected `thread` except on initialization. Request errors include `error`; stale writes return 409. |
| `GET /api/events` | Server-sent events on connection and when Markdown or review content changes, including external saves. |

Each server start gets a fresh opaque `instance` identifier. The browser and interactive terminal send it with writes so that a replacement server at the same URL rejects them with 409 even if the Markdown is identical. This guard is not authentication.

Events tell clients to fetch a fresh snapshot. They are neither durable nor a log of individual edits. Reconnecting recovers current state even if several changes were missed. Repeating a write after a lost response could duplicate a message, so clients must inspect the review first.

`internal/markdown` uses Goldmark to render the snapshot. Visible text runs that match the source carry their starting byte offsets. The browser converts [selection endpoints](decisions/0003-rendered-coordinates.md) within those runs from DOM offsets to UTF-8 bytes, then slices the original source, not the visible string. This distinguishes repeated passages and preserves intervening syntax. Uncertain endpoints are not rounded. Attached ranges can be projected back onto mapped text; unplaced threads remain in the margin.

The listener is loopback-only. Host and browser-origin checks, bounded JSON requests and a restrictive content security policy limit exposure to other websites. Markdown cannot supply executable HTML or load remote resources; discussion content is text. These controls do not authenticate local users or protect against local programs with access to the port.

## Interactive terminal

`internal/tui` presents the document and its discussion in a [keyboard-driven review](../README.md#terminal-review). It uses the same Markdown renderer as the browser. A visible grapheme or tab has a display width and, where known, a half-open interval of source bytes. The cursor selects whole cells, not individual screen columns. A selection spans the first cell's start through the last cell's end, preserving intervening source syntax but not inserting line breaks at screen wraps. Raw mode exposes Markdown syntax. Neither view passes through untrusted terminal controls.

Local file changes and session events both trigger snapshot refreshes. Drafts stay in the client and remain separate from their selected range or thread. A change of revision or server instance requires a fresh choice of target before posting. For a local path, the user can hand the terminal to an external editor at the source line; doct does not run a shell or treat a remote document name as a local path.
