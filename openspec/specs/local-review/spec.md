# local-review Specification

## Purpose

Let people and agents discuss exact Markdown passages locally without modifying the source. Keep the conversation available across edits, even when its original passage can no longer be located.

## Requirements

### Requirement: Keep a separate local review

Only explicit suggestion acceptance SHALL change Markdown. `doct init PATH` or the first successful highlight or comment SHALL create `PATH.doct.json` as readable JSON with `version` 1, a stable opaque `document_id` independent of revision and `threads` in creation order. Initialization SHALL preserve a valid review. Optional thread fields `assignee` and `suggestions` SHALL be omitted when absent and preserved by unrelated writes.

#### Scenario: Inspect before initializing

- **GIVEN** a document with no sidecar
- **WHEN** a caller runs `doct threads PATH --json`
- **THEN** `document_id` is the empty string and `threads` is an empty array
- **AND** no files are created

#### Scenario: Keep the review across invocations

- **WHEN** a reviewer comments on `plan.md` without initializing, edits the Markdown in another tool and runs `doct init plan.md`
- **THEN** `plan.md.doct.json` retains the same document ID and discussion
- **AND** doct makes no change to the edited source

#### Scenario: Extend an existing review

- **GIVEN** a version 1 review without assignments or suggestions
- **WHEN** a reviewer assigns one thread, proposes an edit and another reviewer replies
- **THEN** that thread retains its ID, assignment and proposal alongside the additional message
- **AND** other threads need no new fields and the file remains version 1

### Requirement: Start a thread on exact source

`doct highlight PATH --quote TEXT` SHALL create an open thread with no messages. `doct comment PATH --quote TEXT --body TEXT` SHALL create one with a first message. Each selection, including reattachment, SHALL match nonempty UTF-8 source exactly, without normalization. An optional `--start N` SHALL identify a matching zero-based byte offset and SHALL be required for repeated quotes, counting overlaps.

#### Scenario: Disambiguate bytes, not characters

- **GIVEN** the source `éaaa` with no review
- **WHEN** a user highlights `aa` without a start
- **THEN** the diagnostic identifies candidate starts 2 and 3 and no sidecar is created
- **AND** retrying with `--start 3` creates a highlight at the half-open range [3, 5)

#### Scenario: Reject an incorrect selection

- **WHEN** the quote is absent, empty or does not match at the supplied start
- **THEN** the selection fails without changing the review

### Requirement: Report current placement independently of status

A thread SHALL preserve `original_quote` and the latest explicitly selected `anchor`. On its selected revision a matching quote SHALL attach at the chosen byte start. On another revision, multiple exact matches SHALL be `ambiguous`; a unique match SHALL be `attached` only if the saved context evidence matches; otherwise the location SHALL be `detached`. `doct reattach PATH ID --quote TEXT` SHALL replace the anchor without changing identity, original quote, status or messages.

#### Scenario: Move a passage with its context

- **GIVEN** a unique quote with saved context
- **WHEN** an editor moves the passage intact, preserving that context and uniqueness
- **THEN** inspection reports the new attached range without rewriting the anchor

#### Scenario: Do not guess between copies

- **WHEN** an edit duplicates the selected quote, even if one copy remains at the old start
- **THEN** inspection reports `ambiguous` without current offsets

#### Scenario: Decline a surviving copy without evidence

- **GIVEN** a quote originally selected from repeated text
- **WHEN** only one copy survives a later edit
- **THEN** the thread is `detached` because there is no evidence identifying the surviving copy

#### Scenario: Repair a resolved thread after deletion

- **GIVEN** a resolved thread whose quote has disappeared
- **WHEN** a reviewer inspects it and reattaches it to a replacement sentence
- **THEN** it is first `detached` without offsets, then `attached` to the new sentence
- **AND** it remains resolved with its original quote and conversation intact

### Requirement: Participate in a persistent discussion

`doct threads PATH` SHALL list all threads in creation order, optionally filtered by `--open` or `--resolved`. `doct thread PATH ID` SHALL show one discussion. `doct reply PATH ID --body TEXT` SHALL append a message only to an open thread. `doct resolve PATH ID` and `doct reopen PATH ID` SHALL set status idempotently. Threads and messages SHALL retain unique opaque IDs, UTC creation times and display authors (`--author NAME`, otherwise `DOCT_AUTHOR`, otherwise `local`).

#### Scenario: Discuss a highlight after losing its target

- **GIVEN** an open highlight now detached from the source
- **WHEN** another author replies and a reviewer inspects the thread
- **THEN** the original author and new message author are distinct, and the reply body is preserved verbatim
- **AND** the thread remains open and detached

#### Scenario: Resolve and resume

- **WHEN** a reviewer resolves a thread twice and attempts a reply
- **THEN** the thread appears only in the resolved filter and the reply fails without appending a message
- **AND** reopening twice permits another reply after all prior messages

### Requirement: Inspect a review in the terminal

`doct --help` SHALL describe the commands. Human review output SHALL identify threads, quotes, status and placement including attached offsets, with authors, times and message bodies in detail. It SHALL NOT emit untrusted terminal control sequences.

#### Scenario: Inspect a message containing a terminal escape sequence

- **WHEN** a user runs `doct thread PATH ID` on a discussion containing a control sequence in a reply
- **THEN** the reply remains readable without emitting the raw control sequence

### Requirement: Return structured review results

`init`, `threads`, `thread`, `highlight`, `comment`, `reply`, `resolve`, `reopen` and `reattach` SHALL accept `--json` to emit one object with the supplied `path`, current Markdown `revision` and `document_id`. `init` SHALL return these fields alone, `threads` SHALL add a `threads` array and the remaining commands in this list SHALL add one `thread`. Single-thread results with suggestions SHALL include `diffs` keyed by suggestion ID.

#### Scenario: Use the same thread across commands

- **WHEN** a script creates a comment with `--json` and uses the returned ID to inspect it and list threads in JSON
- **THEN** each thread includes `id`, `author`, `created_at`, `status`, `original_quote`, `anchor`, `messages` and `location`
- **AND** messages are ordered objects with `id`, `author`, `created_at` and `body`; times use RFC 3339 UTC
- **AND** `location` includes `state` and only for `attached` a byte `start` and exclusive `end`

#### Scenario: Review several proposals

- **WHEN** a caller inspects an assigned thread with two suggestions using `doct thread PATH ID --json`
- **THEN** `thread.assignee` identifies the handle and each entry in `thread.suggestions` identifies its own status and replacement
- **AND** looking up each suggestion ID in `diffs` returns that proposal's diff

### Requirement: Reject unsafe or invalid operations

Every review mutation SHALL accept `--revision REV` and reject a mismatch with the Markdown revision from `doct read --json PATH`. Argument, input, lookup, validation and stale revision errors SHALL leave the review unchanged, report the problem on stderr, exit nonzero and leave stdout empty. Review reads SHALL NOT initialize or repair a sidecar.

#### Scenario: Act on stale text

- **GIVEN** an agent has read a document and a human changes it without removing the selected quote
- **WHEN** the agent submits a comment guarded by the earlier revision
- **THEN** doct rejects the stale write even though the quote still matches

#### Scenario: Reject malformed requests

- **WHEN** a caller supplies an unknown or inapplicable option, invalid argument count, invalid UTF-8, invalid start, blank body, blank author, blank ID or unknown thread ID
- **THEN** doct reports the error without a success result or sidecar write

### Requirement: Publish local changes safely

On supported local filesystems, cooperating doct writers SHALL serialize review updates, apply each to the latest valid sidecar, recheck the source revision before publication and replace the sidecar atomically. They SHALL NOT overwrite invalid or unsupported data, symlinks or special files.

#### Scenario: Concurrent replies

- **WHEN** two local doct processes successfully reply to the same open thread
- **THEN** both messages persist exactly once and readers see only complete reviews

#### Scenario: Fail closed on incompatible storage

- **GIVEN** a corrupt sidecar, unsupported version, unknown field or non-regular sidecar path
- **WHEN** a user runs `doct init PATH`
- **THEN** the operation fails without replacing the sidecar or leaving temporary files
- **AND** `doct read PATH` can still read the Markdown independently
