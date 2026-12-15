## MODIFIED Requirements

### Requirement: Keep a separate local review

Only explicit suggestion acceptance SHALL change source bytes. `doct init PATH` or the first highlight or comment SHALL create readable `PATH.doct.json` with stable opaque `document_id` independent of revision and `threads` in creation order. Preserve valid reviews on init. Use v1 initially, at least v2 for history or verified ownership and v3 for typed messages or agent attribution. Upgrade atomically on the first write requiring it. Read all three without migration. Never downgrade.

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
- **WHEN** a reviewer assigns one thread, proposes an edit and another reviewer replies locally
- **THEN** that thread retains its ID, assignment and proposal alongside the additional message
- **AND** absent `assignee` and `suggestions` fields stay omitted on other threads, unrelated writes preserve existing values and the file remains version 1

#### Scenario: Protect history from older clients

- **GIVEN** a valid version 1 sidecar
- **WHEN** a reviewer inspects it, then withdraws a reply or posts a verified protected message
- **THEN** inspection alone changes no bytes and the successful write preserves the review ID and upgrades to version 2
- **AND** a v0.5.1 review client fails closed rather than displaying retained text or writing over the new review
- **AND** merely changing the version number on a v1 review does not produce a valid v2 review

#### Scenario: Introduce review metadata only when needed

- **GIVEN** valid v1 and v2 discussions with assignments and pending suggestions
- **WHEN** a reader inspects the summary or notifications, a writer makes an ordinary local reply and then a reviewer posts an explicit request
- **THEN** inspection writes nothing, the ordinary reply preserves each version and only the request upgrades each review to v3 with its identity, content, proposals and existing history intact
- **AND** clients supporting at most v2 refuse the new sidecar rather than ignoring metadata or overwriting it

#### Scenario: Preserve agent attribution without upgrading ordinary human activity

- **WHEN** an authorized remote agent makes its first comment, reply or suggestion on a v1 or v2 review
- **THEN** the stored message or suggestion identifies the agent with `agent: true` in v3, and a later ordinary write preserves the marker and version
- **AND** a human using the same display label locally does not acquire that marker or authority

### Requirement: Withdraw or correct one message in place

`doct delete PATH MESSAGE_ID --guard TOKEN` SHALL withdraw one ordinary message, keeping its slot with `deleted` true and an empty body. `doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN` SHALL replace a visible ordinary message's body with nonblank text and report an edit marker, UTC time and editor (`edited_at`, `edited_by`) separate from authorship. Retain prior state privately for undo. Neither action nor undo edits source. Requests and responses are immutable.

#### Scenario: Withdraw the opener, a reply and the last message

- **GIVEN** an assigned thread with a comment, two replies and a pending proposal
- **WHEN** a reviewer deletes the opener and then one reply by ID
- **THEN** each withdrawal hides only its own body and leaves the other messages in place
- **AND** both withdrawal and correction preserve IDs, creation times, authors, children, order, quote, anchor, highlight, resolution, assignment, suggestion targets and decisions
- **AND** withdrawing the remaining reply leaves the thread, highlight and proposal intact

#### Scenario: Restore one deletion after restart

- **GIVEN** someone replied after the opening comment was withdrawn
- **WHEN** an authorized reviewer restarts and undoes that withdrawal with the current target guard and matching action ID
- **THEN** the original comment returns in place without removing the later reply
- **AND** repeating undo or using the old action ID with a newer deletion's guard cannot restore a newer withdrawal

#### Scenario: Correct two authors' messages

- **WHEN** a moderator edits a comment and a reply, then undoes just the reply edit
- **THEN** the comment still reports its original author and creation time alongside the moderator and edit time and the reply regains its prior state
- **AND** blank text, edits of withdrawn messages and undo of a correction superseded by a newer edit fail without mutation

## ADDED Requirements

### Requirement: Validate annotated discussion messages

Requests and responses SHALL be immutable discussion messages with additional structured metadata in version 3. Validate the complete relationship, including retained messages where present, before publishing or using a review. Preserve message IDs, original authors, creation order, current-only projection, target guards and the existing whole-thread history, undo and purge boundaries.

#### Scenario: Reject impossible relationships

- **WHEN** a review contains typed or agent metadata under an older version, malformed targets, combined request and response fields, unknown outcomes, a missing or later request, a response in another thread or from the wrong handle, individual edit or withdrawal history for a typed message, or two responses to one request
- **THEN** review inspection and writes fail without repairing, truncating or replacing the file
- **AND** independent source reading remains possible

#### Scenario: Preserve evidence through moderation

- **WHEN** a moderator or the original author tries to correct or withdraw a request or response by ID with a valid guard
- **THEN** individual actions are unavailable and direct calls fail, while ordinary neighboring messages remain manageable
- **AND** hiding and restoring the whole eligible thread preserves both messages and their identities; purging it removes the retained question, quote and evidence without leaking them through derived views
