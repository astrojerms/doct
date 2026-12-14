## MODIFIED Requirements

### Requirement: Share revision-guarded operations

`POST /api/threads` SHALL accept JSON `op` only for `init`, `highlight`, `comment`, `reply`, `resolve`, `reopen` and `reattach`. Require `revision`, applicable `id`, `quote`, `body` and explicit `author` on highlights, comments and replies. Use local `start` rules, validation and serialized storage. Return `document_id`, `revision` and any affected `thread`. Request errors SHALL include a JSON `error` string, with HTTP 409 for stale revisions or mismatched nonempty `instance`.

#### Scenario: Guard writes against a server restart

- **WHEN** a client fetches `GET /api/document`
- **THEN** the snapshot includes an opaque `instance` identifier unique to each server start
- **AND** the browser includes that identifier in every write, while other clients may omit it
- **AND** a nonempty `instance` that differs from the server's is rejected without a write

#### Scenario: Reject stale intent

- **GIVEN** Markdown changed since a reviewer selected text, even though the quote still matches
- **WHEN** the old revision is submitted
- **THEN** the server returns 409 and neither file changes
- **AND** omitting the revision also fails without a write

#### Scenario: Reuse a session URL for another document

- **GIVEN** a reviewer is drafting a comment on `one/plan.md` and the server restarts at the same URL with a byte-identical `two/plan.md`, neither with a review
- **WHEN** a comment carrying the previous `instance` arrives before the browser refreshes
- **THEN** the server returns 409 without creating a review
- **AND** after refresh the browser preserves the draft but requires a new selection before posting

#### Scenario: Cooperate with offline writers

- **WHEN** a session client and a local CLI process successfully reply to the same open thread concurrently
- **THEN** the next document snapshot and the on-disk review include each reply exactly once

#### Scenario: Reject a remote acceptance

- **GIVEN** a pending suggestion on the current revision
- **WHEN** a client posts `accept` with its ID and the matching revision
- **THEN** the server rejects the operation without changing either file

### Requirement: Target a session from the CLI

`doct read`, `init`, `highlight`, `comment`, `threads`, `thread`, `reply`, `resolve`, `reopen` and `reattach` SHALL accept an HTTP or HTTPS session base URL instead of a path, preserving their output and error contracts with the supplied URL as JSON `path`. URL writes SHALL send the explicit revision when given or obtain the current one before writing. The client SHALL NOT automatically replay a mutation on failure.

#### Scenario: Inspect a browser comment and respond

- **WHEN** an agent runs `doct read URL`, `doct read --json URL` and `doct threads URL --open --json`
- **THEN** plain output preserves the exact Markdown bytes, read JSON contains only `path`, `revision` and `markdown`, and the list includes the open browser comment with its location
- **AND** `doct reply URL ID --body 'Agreed.'` persists a reply in the same sidecar

#### Scenario: Keep an explicit guard

- **WHEN** the agent submits an outdated `--revision` to a session
- **THEN** the command exits nonzero with a diagnostic on stderr and empty stdout and does not retry with a newer revision
