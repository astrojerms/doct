## MODIFIED Requirements

### Requirement: Participate in a persistent discussion

`doct threads PATH` SHALL list visible threads in creation order, filterable by `--open` or `--resolved`. `doct thread PATH ID` SHALL show one current discussion. `doct reply PATH ID --body TEXT` SHALL append only to a visible open thread. A guarded local reply MAY take `--body-stdin` instead. `doct resolve PATH ID` and `doct reopen PATH ID` SHALL set status idempotently. Threads and messages SHALL retain unique opaque IDs, UTC creation times and original display authors.

#### Scenario: Discuss a highlight after losing its target

- **GIVEN** an open highlight now detached from the source
- **WHEN** another author replies and a reviewer inspects the thread
- **THEN** the original author and new message author are distinct, and the reply body is preserved verbatim
- **AND** the thread remains open and detached

#### Scenario: Resolve and resume

- **WHEN** a reviewer resolves a thread twice and attempts a reply
- **THEN** the thread appears only in the resolved filter and the reply fails without appending a message
- **AND** reopening twice permits another reply after all prior messages

#### Scenario: Send a multiline draft

- **WHEN** a reviewer supplies a nonblank UTF-8 draft on stdin to `doct reply PATH ID --revision REV --guard TOKEN --body-stdin --json` with fresh values
- **THEN** one reply preserves the exact text including line endings and the returned thread shows it under the chosen display author
- **AND** using `--body TEXT` instead with the same preconditions is also supported

## ADDED Requirements

### Requirement: Reply to the discussion as inspected

`doct reply PATH ID --guard TOKEN` SHALL require a local path, explicit `--revision REV` and the inspected whole-thread guard. At publication require the same review, source revision and guarded thread state, including selection and discussion history. Require exactly one of `--body TEXT` or `--body-stdin`; stdin requires both guards. Never refresh guards or retry automatically. Preserve ordinary unguarded replies.

#### Scenario: Change the conversation without editing Markdown

- **GIVEN** two reviewers inspected the same thread and source
- **WHEN** one replies and the other submits a guarded reply from the earlier view
- **THEN** the second submission fails with empty stdout and a diagnostic on stderr, preserving only the first reply
- **AND** a correction followed by undo, reattachment or replacement review reusing the thread ID also invalidates the earlier guard

#### Scenario: Limit the guard to the inspected target and revision

- **WHEN** another thread receives a reply without changing the inspected discussion or source
- **THEN** the guarded reply can still succeed and both contributions survive
- **AND** changing only the Markdown revision instead prevents the guarded reply even if the passage remains attached

#### Scenario: Reject ambiguous or incomplete intent

- **WHEN** a caller supplies two body sources, blank or invalid UTF-8 input, stdin without a guard, a guard without a revision or a guard for a different thread
- **THEN** doct exits nonzero with a diagnostic on stderr, no stdout and no change to either file

### Requirement: Inspect a local reference without opening another review

`doct reference PATH THREAD_ID` SHALL print only the selected reference and a newline. `doct follow PATH REF` SHALL show the matching current discussion as for `doct thread`, including `--json` support. Use only the chosen local Markdown file and its valid initialized adjacent review. Neither command SHALL initialize, modify or search for a review. On failure exit nonzero with a safe diagnostic on stderr and empty stdout.

#### Scenario: Follow on a separate authorized copy

- **WHEN** a reviewer follows a reference on an independently obtained matching pair at a different location with `--json`
- **THEN** the result identifies the supplied local path, document ID, source revision and selected visible thread with its current placement and controls
- **AND** a reference alone cannot authorize a reply

#### Scenario: No alternative file or partial result

- **WHEN** the chosen review is missing, unreadable, invalid or unsupported, or the reference no longer matches it
- **THEN** the command fails without printing a reference or discussion, opening another review or changing either file
