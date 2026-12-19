## MODIFIED Requirements

### Requirement: Keep a separate local review

Only acceptance, local save, confirmed restore or explicit sync SHALL edit source. `doct init PATH` or first highlight/comment SHALL create missing readable `PATH.doct.json` with stable opaque `document_id` and `threads` in creation order. Start at v1 and upgrade atomically only when a write first needs a later version, up to v7. Read v1–7 without migration. Never downgrade.

#### Scenario: Require each version only for its evidence

- **WHEN** a write first stores a given kind of evidence
- **THEN** history or verified ownership requires v2 or later, requests, responses or agent attribution v3 or later, deliveries v4 or later, artifact targets v5 or later, submitted replies v6 or later, and address evidence or a recorded applied revision v7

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

- **WHEN** an authorized remote agent makes its first text comment, reply or suggestion on a v1 or v2 review
- **THEN** the stored message or suggestion identifies the agent with `agent: true` in v3, and a later ordinary write preserves the marker and version
- **AND** a human using the same display label locally does not acquire that marker or authority

#### Scenario: Upgrade only when publishing an artifact discussion

- **GIVEN** valid v1 through v4 reviews of illustrated Markdown
- **WHEN** reviewers list targets, inspect threads, queue or cancel comments or attempt an invalid selection
- **THEN** each sidecar stays byte-identical; ordinary text activity still needs only its previous minimum version
- **AND** the first committed artifact comment, immediate or submitted, writes v5 while preserving IDs, thread order, history, ownership, assignments, proposals and prior deliveries

#### Scenario: Keep older clients from erasing artifact evidence

- **WHEN** a reviewer starts a new review with an artifact comment and later withdraws, hides and purges that discussion
- **THEN** the first write creates v5 and subsequent writes retain v5 even without a visible artifact thread
- **AND** doct v0.12.0 refuses review access without rewriting the file; the Markdown remains readable independently

#### Scenario: Edit without changing the review format

- **WHEN** the owner checkpoints, edits, saves and restores Markdown beside a valid review
- **THEN** the review remains byte-identical, including its ID, version, thread history, proposal decisions and any deliveries
- **AND** no markers or review metadata enter the Markdown

#### Scenario: Reconcile an ordinary review

- **WHEN** two reviewers synchronize Markdown corrections and replies on a v1 review
- **THEN** each source remains plain Markdown and each adjacent review still uses v1 with the original document ID
- **AND** neither file needs sync metadata for ordinary local review

#### Scenario: Upgrade only on the first round evidence

- **GIVEN** valid v1 through v6 reviews with pending suggestions and legacy accepted decisions
- **WHEN** reviewers inspect, compare, mark a private pass, reply, reject a proposal or attempt an invalid address
- **THEN** each sidecar keeps its version and bytes except for the ordinary changes requested
- **WHEN** the first address commits or an acceptance records its applied revision
- **THEN** that write upgrades to v7, preserving IDs, order, history, ownership, deliveries, decisions and artifact targets; readers supporting at most v6 refuse the review without rewriting it and later changes and purge retain v7
- **AND** neither a private pass nor a comparison adds data to the sidecar

## ADDED Requirements

### Requirement: Validate address evidence and applied results

Address metadata and `applied_revision` SHALL occur only in v7. An address SHALL be immutable typed evidence naming an earlier comment, ordinary reply or request in its own thread, with a valid digest, revision and at most one link. `applied_revision` SHALL occur only on accepted suggestions. Validate visible, saved and retired records within existing limits before using or publishing a review.

#### Scenario: Accept only well-formed evidence

- **WHEN** doct validates an address message
- **THEN** it requires a nonblank body without request or response fields, a valid `feedback_digest` and SHA-256 `revision`, and either no link, a `suggestion_id` of a suggestion in the same thread, or both `start` and `end` with `0 <= start <= end`, never both link kinds
- **AND** an `applied_revision` must be a SHA-256 revision on an `accepted` suggestion

#### Scenario: Reject forged or ambiguous evidence

- **WHEN** a review contains address or applied evidence below v7, an address targeting itself, a later message, a response, another address or a message in another thread, a missing digest, a suggestion from another thread, a single or reversed range endpoint, combined link kinds, or an applied revision on a pending or rejected suggestion
- **THEN** review reads and writes fail without repairing, truncating or replacing the file, and the Markdown remains independently readable

#### Scenario: Moderate around immutable evidence

- **WHEN** a moderator corrects or withdraws the addressed message and then tries to correct or withdraw the address by ID
- **THEN** the addressed message changes normally and its evidence becomes stale or unavailable, while individual actions on the address are unavailable and direct calls fail
- **AND** hiding and restoring the whole thread preserves the address and decisions; purging it removes evidence bodies and retained content while keeping message identities, decision status and applied revisions needed for finality and merge

#### Scenario: Address an artifact discussion without editing it

- **WHEN** a contributor addresses a comment on a diagram discussion in a v5 review
- **THEN** the review upgrades to v7, the address is valid without a range or suggestion and the discussion still cannot carry a text request or proposal
- **AND** the original target remains unchanged and no image grant is implied

