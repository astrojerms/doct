## MODIFIED Requirements

### Requirement: Keep a separate local review

Only explicit suggestion acceptance SHALL change source. `doct init PATH` or first highlight or comment SHALL create readable `PATH.doct.json` with stable opaque revision-independent `document_id` and `threads` in creation order. Preserve valid reviews on init. Start at v1; require v2+ for history or verified ownership, v3+ for requests, responses or agent attribution, v4+ for deliveries and v5 for artifact targets. Upgrade atomically on first need. Read v1–5 without migration. Never downgrade.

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

### Requirement: Report current placement independently of status

Preserve `original_quote` and the selected `anchor`. Text SHALL attach at the matching chosen start on its revision. On another revision multiple exact matches are `ambiguous`; attach a unique one only with matching saved context; otherwise report `detached`. `doct reattach PATH ID --quote TEXT` SHALL replace a text anchor without changing ID, original quote, status or messages. Artifact targets SHALL use semantic placement, never text fallback or text reattachment.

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

#### Scenario: Keep two readings of the same bytes separate

- **GIVEN** a text thread and an artifact thread quoting the same diagram statement
- **WHEN** the element loses its identity but the statement still matches a text anchor
- **THEN** only the text thread can attach by quote or be explicitly reattached to a passage
- **AND** a direct attempt to reattach the artifact thread fails without changing its selection, mark or status

## ADDED Requirements

### Requirement: Preserve the original artifact selection through discussion changes

A v5 artifact thread SHALL retain its immutable structured `target` beside the exact original `anchor` and `original_quote`. Validate visible and retained selections before use. Bind whole-thread guards and management history to the selection, not its current placement. Preserve ordinary message ownership, attribution, status and recovery rules. Never treat a target as a file grant, text edit or review request.

#### Scenario: Reject incompatible evidence before disclosure or mutation

- **WHEN** a review contains a target below v5, a null or unknown target, fields for the wrong kind, an invalid image digest or rectangle, an inconsistent original anchor or an artifact thread carrying a text request or proposal
- **THEN** review reads and writes fail without falling back to text, ignoring a malformed retained copy or replacing the sidecar
- **AND** a valid selection whose source or image is no longer available remains readable as unplaced

#### Scenario: Manage the same target after it moves

- **WHEN** an authorized reviewer assigns, replies to, corrects a message on, resolves, unmarks and reopens a moved artifact discussion
- **THEN** the selection and original revision survive unchanged and another actor cannot use the author's name as ownership proof
- **AND** a guard for a different selection with the same quote and thread ID cannot authorize deletion

#### Scenario: Restore without resurrecting other content

- **GIVEN** a deliberately unmarked artifact discussion with a withdrawn opener and a visible reply
- **WHEN** a moderator hides it and later restores it after the element disappears
- **THEN** while hidden, neither trash nor ordinary results expose its target, quote or messages
- **AND** restoration returns the original target, unplaced and unmarked, with the opener still withdrawn and reply intact
- **AND** hiding it again and confirming thread purge removes the target and recovery content, retaining only non-content evidence and preventing undo

#### Scenario: Move a v5 review through both workspace stores

- **WHEN** an owner migrates an adjacent review with a submitted region and a diagram discussion to project storage and back
- **THEN** each move preserves all sidecar bytes including the original selections and delivery identities
- **AND** workspace readers can inspect the discussion without an implicit image grant; malformed v5 data cannot be migrated or exposed
