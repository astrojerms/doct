# Design

## Context

An editor can change the Markdown between invocations. The content revision is neither a permanent document ID nor a history of those edits.

## Decisions

- Follow ADR 0001: append `.doct.json` to the supplied path. Keep one versioned review with a random document ID and ordered threads. A highlight is a thread with no messages, so a reply needs no conversion. Stable IDs, authors and creation times survive reopening. Status belongs to the thread, not its location.
- Follow ADRs 0002 and 0003: select exact source bytes. Preserve the first quote separately from the latest explicit anchor. Store that anchor's revision, byte start, quote and optional bounded context digest with byte counts. Recompute placement from the current snapshot rather than saving inferred moves. Only explicit reattachment replaces the anchor.
- `internal/review` owns the model and persistence; `cmd/doct` combines these with `internal/document` and `internal/anchor` for people and JSON consumers. Reading Markdown remains independent of review data.
- A Markdown revision guard cannot detect another reply. Serialize cooperating updates with an advisory lock on the containing directory, reload and validate the review under lock, then publish validated JSON by same-directory temporary file and atomic rename after rechecking the source. Locking the replaced file itself would leave waiters on an obsolete file.

## Risks / Trade-offs

Directory locking also serializes unrelated reviews in the directory and limits writes to supported local filesystems. It does not lock editors, make two files transactional or guarantee recovery after power loss. Matching context is evidence, not proof of identity. Sidecars can disclose deleted quotes; names are not authenticated. A failed stdout delivery after publication does not roll back a review.
