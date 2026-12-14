## MODIFIED Requirements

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
