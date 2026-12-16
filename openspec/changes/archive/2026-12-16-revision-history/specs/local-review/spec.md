## MODIFIED Requirements

### Requirement: Keep a separate local review

Only explicit acceptance, local save or confirmed restore SHALL edit source. `doct init PATH` or first highlight or comment SHALL create readable `PATH.doct.json` with stable opaque `document_id` across revisions and `threads` in creation order. Preserve reviews on init. Start v1; require v2+ for history or verified ownership, v3+ for requests, responses or agent attribution, v4+ for deliveries and v5 for artifact targets. Upgrade atomically on need. Read v1–5 without migration. Never downgrade.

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

### Requirement: Guard discussion transitions independently of source edits

Message `edit`, `delete`, `unhighlight`, `delete-thread` and `undo` SHALL require `PATH ID --guard TOKEN`. Check document, target, state and action lineage under the write lock alongside revision, storage and interrupted-acceptance checks. Reject stale intent without retry or partial publication. Undo SHALL require `--undo ACTION_ID` and restore only the latest authorized reversible action on that target once, without exposing earlier undos.

#### Scenario: Race corrections without a source edit

- **GIVEN** two callers holding the same guard for a reply
- **WHEN** one edits it and the other submits an edit or deletion with the old guard
- **THEN** only the first change persists even though the Markdown revision is unchanged
- **AND** the old guard is still invalid after an undo returns the text to its previous value

#### Scenario: Confirm against a changed thread

- **WHEN** someone replies, reattaches or adds a proposal after another reviewer inspects a thread but before that reviewer submits a guarded deletion
- **THEN** the deletion fails and the intervening change survives because the guard covers messages, anchor, mark, status, assignment and proposals
- **AND** a guard copied from a different review or target also fails

#### Scenario: Distinguish corrections from source editing

- **WHEN** a reviewer uses `doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN`
- **THEN** only the guarded message correction is requested, even on a terminal
- **AND** incomplete message options, a missing ID with those options or an invalid guard fail without opening a Markdown editor or recording a checkpoint

## ADDED Requirements

### Requirement: Protect the local Markdown binding

Markdown editing and revision commands SHALL require a trusted local Markdown file with a valid initialized adjacent review, each at most 16 MiB. Check the path, directory and review identity before disclosure and again before publication. Reject links, special files, private doct storage as source, unsafe aliases and unsupported storage. Never follow a replacement, initialize implicitly or use a source digest alone as identity.

#### Scenario: Start from an ordinary file

- **WHEN** the user tries to edit or checkpoint `notes.md` without a review
- **THEN** doct explains how to initialize an adjacent review explicitly and creates neither review nor history
- **AND** after `doct init notes.md` the user can edit and checkpoint that file

#### Scenario: Use the real document rather than a link

- **WHEN** the user selects a path through a symlink
- **THEN** doct declines and directs the user to select the trusted real path instead, without reading through or replacing the link
- **AND** a hard-linked source, linked review, FIFO, HTML document or managed temporary presentation is not eligible either

#### Scenario: Do not transfer a pending decision

- **GIVEN** an open edit or restore preview
- **WHEN** the directory or file is replaced even with identical source, the adjacent review disappears or its ID changes
- **THEN** the pending write fails without changing either document, adopting replacement history or applying the draft to the new binding

### Requirement: Publish guarded Markdown changes safely

Local saves and confirmed restores SHALL serialize with cooperating doct writers. Before atomic replacement recheck write permission, binding, exact current revision and any interrupted acceptance. Preserve ordinary source permissions and a recoverable copy of the previous bytes. Reject stale intent without automatic retry. Explain the limits of coordination with independent editors.

#### Scenario: Protect the original mode

- **WHEN** the owner saves a private `0600` file or restores a `0640` file
- **THEN** readers see only complete source versions and the saved file retains its original mode
- **AND** a read-only source cannot be replaced just because its directory permits renaming

#### Scenario: Compete for one revision

- **WHEN** two different edits, a restore or an exact suggestion acceptance compete to replace the same revision
- **THEN** at most one change wins and stale writers report conflict without overwriting the winner or recording their change as applied
- **AND** a concurrent successful reply survives in the same review

#### Scenario: A save arrives from another tool

- **WHEN** another editor changes the source before the final check on save or restore
- **THEN** doct leaves the newer file intact and lets the user compare it with the pending draft or retained restore choice before deciding again

#### Scenario: Preserve interrupted work

- **WHEN** an interrupted suggestion acceptance needs recovery or the previous source cannot be retained safely
- **THEN** save and restore refuse to replace source or discard recovery evidence
- **AND** if publication is interrupted, the user can recover the previous Markdown and distinguish the actual file from an uncommitted change

### Requirement: Keep source checkpoints private and bounded

Revision storage SHALL be owner-only, outside shared files, scoped to path and review ID. Allow at most 256 entries and 256 MiB of combined Markdown and image payload per binding. Validate entries before use. Never retain discussion data, credentials, drafts or session grants there. Explain what persists and how to remove it. Do not silently prune saved choices, overwrite damaged history or create history during ordinary review.

#### Scenario: Keep separate histories across copies and reviews

- **WHEN** a document and review are copied to another path, or a new review starts at the original path
- **THEN** neither binding inherits the earlier checkpoints, even if the Markdown matches
- **AND** checkpointing either copy does not replace the earlier history

#### Scenario: Refuse unsafe history

- **WHEN** private storage is redirected, readable by others, damaged, over its limits or bound to another document
- **THEN** doct refuses affected operations without disclosing the suspect contents, publishing partial checkpoints or replacing source or prior entries
- **AND** ordinary `doct read PATH` still returns the source independently

#### Scenario: Run out of space for a restore

- **WHEN** recording both the current file and a restore would exceed the entry or payload limit
- **THEN** neither entry is added, all previous choices remain available and the current source is unchanged

#### Scenario: Keep deleted discussion out of old revisions

- **GIVEN** a checkpoint taken while a discussion was visible
- **WHEN** the reviewer withdraws a message, hides and purges a thread, then compares and restores the checkpoint
- **THEN** neither stored history nor comparison reveals the removed discussion and the review remains purged
- **AND** browsing, replying and purging do not capture or erase any Markdown revisions
