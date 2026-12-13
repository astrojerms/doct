# Design

## Context

The Markdown file is the source of truth. A read must work on an ordinary file created outside doct, without registration or embedded markers.

## Goals / Non-Goals

Return the original document and, on request, a revision of those exact bytes. Editing, persistent identity and discussion anchoring are out of scope. Future discussions can live in sidecars with anchors into the Markdown; reading does not create them.

## Decisions

- Read the file once and validate UTF-8 before emitting output. Streaming directly to stdout could leak a partial document before an invalid byte is detected. Parsing and re-rendering Markdown could change whitespace or line endings.
- In JSON mode, hash the same bytes used for `markdown`, not a second read, the path or the JSON encoding. Use `sha256:` followed by lowercase hexadecimal so consumers know which digest to compare. Identical bytes at different paths share a revision; editing a byte changes the digest. A revision is not a persistent document ID or a stable anchor.
- Keep file reading and revision calculation in `internal/document`. The command in `cmd/doct` handles arguments, output encoding, diagnostics and exit status. Go's standard library covers both layers.

## Risks / Trade-offs

Buffering requires memory proportional to the document size. A concurrent writer can change the file during or after a read; the revision describes the bytes returned, not a lock on the file.
