## MODIFIED Requirements

### Requirement: Keep a separate local review

Only explicit suggestion acceptance SHALL change source bytes. `doct init PATH` or the first successful highlight or comment SHALL create readable JSON at `PATH.doct.json` with a stable opaque `document_id` independent of revision and `threads` in creation order. Preserve valid reviews on init. Use v1 until the first history or verified message ownership write; then atomically store v2 with its evidence. Read both versions without migration. Never downgrade.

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

### Requirement: Participate in a persistent discussion

`doct threads PATH` SHALL list visible threads in creation order, filterable by `--open` or `--resolved`. `doct thread PATH ID` SHALL show one current discussion. `doct reply PATH ID --body TEXT` SHALL append only to a visible open thread. `doct resolve PATH ID` and `doct reopen PATH ID` SHALL set status idempotently. Threads and messages SHALL retain unique opaque IDs, UTC creation times and original display authors.

#### Scenario: Discuss a highlight after losing its target

- **GIVEN** an open highlight now detached from the source
- **WHEN** another author replies and a reviewer inspects the thread
- **THEN** the original author and new message author are distinct, and the reply body is preserved verbatim
- **AND** the thread remains open and detached

#### Scenario: Resolve and resume

- **WHEN** a reviewer resolves a thread twice and attempts a reply
- **THEN** the thread appears only in the resolved filter and the reply fails without appending a message
- **AND** reopening twice permits another reply after all prior messages

## ADDED Requirements

### Requirement: Address current discussion actions explicitly

`thread` detail SHALL expose IDs, target guards and authorized undo action IDs. `doct trash PATH` SHALL list only authorized deleted-thread recovery controls, not content. `edit`, `delete`, `unhighlight`, `delete-thread`, `undo`, `link`, `trash` and `purge` SHALL offer terminal-safe human and `--json` results. No inspection, result or diagnostic SHALL disclose private recovery data.

#### Scenario: Inspect actions without disclosing history

- **GIVEN** a thread with an edited reply, a withdrawn message and another thread deleted as a unit
- **WHEN** a local reviewer inspects detail and trash in text and JSON
- **THEN** the reviewer can identify each available action, its target and the tokens needed to perform it
- **AND** JSON `controls` identifies the thread then its messages by `id`, `guard` and applicable `manage`, `undo` and `purge` capabilities
- **AND** the deleted thread is absent from ordinary inspection and `trash` identifies it without quotes or messages
- **AND** no previous body appears, including in nested results

### Requirement: Guard discussion transitions independently of source edits

`edit`, `delete`, `unhighlight`, `delete-thread` and `undo` SHALL require `PATH ID --guard TOKEN`. Check document, target, state and action lineage under the write lock alongside revision, storage and interrupted-acceptance checks. Reject stale intent without retry or partial publication. Undo SHALL require `--undo ACTION_ID` and restore only the latest authorized reversible action on that target once, without exposing earlier undos.

#### Scenario: Race corrections without a source edit

- **GIVEN** two callers holding the same guard for a reply
- **WHEN** one edits it and the other submits an edit or deletion with the old guard
- **THEN** only the first change persists even though the Markdown revision is unchanged
- **AND** the old guard is still invalid after an undo returns the text to its previous value

#### Scenario: Confirm against a changed thread

- **WHEN** someone replies, reattaches or adds a proposal after another reviewer inspects a thread but before that reviewer submits a guarded deletion
- **THEN** the deletion fails and the intervening change survives because the guard covers messages, anchor, mark, status, assignment and proposals
- **AND** a guard copied from a different review or target also fails

### Requirement: Withdraw or correct one message in place

`doct delete PATH MESSAGE_ID --guard TOKEN` SHALL withdraw just that message, retaining its slot with `deleted` true and an empty body. `doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN` SHALL replace only a visible message's body with nonblank text and report an edited marker, UTC time and editor separate from authorship (`edited_at`, `edited_by` in JSON). Retain prior state privately for recovery. Neither action nor undo SHALL edit Markdown or HTML.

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

### Requirement: Suppress a mark without discarding placement

`doct unhighlight PATH THREAD_ID --guard TOKEN` SHALL set `unhighlighted` independently of attached, ambiguous or detached location. Suppress only that thread's mark, preserving placement evidence, quote, discussion, assignment, status, links and immutable proposal targets. Undo SHALL NOT paint at an uncertain location. Explicit reattachment SHALL restore the mark at the chosen range and supersede prior removal intent.

#### Scenario: Keep discussing an unmarked passage

- **GIVEN** two overlapping highlights, one without messages
- **WHEN** a reviewer removes one mark, reloads and an editor moves the passage with its context
- **THEN** only the other mark remains painted and both threads are still findable by ID
- **AND** the unmarked open thread still accepts replies even if it started empty

#### Scenario: Recover a mark safely

- **WHEN** a reviewer undoes mark removal after the quote becomes ambiguous
- **THEN** there is no guessed highlight and the reviewer can explicitly reattach to a chosen copy
- **AND** the old undo cannot overwrite that reattachment

### Requirement: Hide and restore a whole thread

`doct delete-thread PATH THREAD_ID --guard TOKEN` SHALL hide a resolved or open discussion and its mark as one recoverable unit. Reject ordinary lookup and writes to a hidden thread. A pending proposal SHALL block deletion with an explanation that it needs a decision first. Restore by guarded undo without restoring separately withdrawn messages or changing other targets.

#### Scenario: Restore only the thread

- **GIVEN** a resolved, assigned, deliberately unmarked discussion with a withdrawn reply and a decided suggestion
- **WHEN** a reviewer deletes it, restarts and restores it from trash
- **THEN** ordinary views, links and reply attempts could not access it while deleted
- **AND** its previous position, status, assignment, mark choice and decision return with the reply still withdrawn
- **AND** restoring the thread does not expose an older highlight-removal undo; explicit reattachment can restore the mark

#### Scenario: Keep a pending edit intact

- **WHEN** a reviewer attempts to delete a thread containing a pending proposal and then removes its highlight instead
- **THEN** deletion is refused, removing the mark succeeds and the same proposal remains pending against its original bytes

### Requirement: Purge one confirmed scope on a trusted path

Only local path CLI and TUI users SHALL be able to preview and purge retained content. `doct purge PATH ID` SHALL preview without writing. Require separate `--confirm GUARD` for that exact scope and state. Purge SHALL atomically discard all selected recovery payloads, preserving minimal identity, decision and merge evidence, live bodies, unrelated recoveries and source bytes. Never purge implicitly, discard pending proposals or claim secure disk erasure.

#### Scenario: Understand irreversible scope

- **WHEN** a user requests a preview
- **THEN** it identifies one message history under a visible thread or a deleted thread including descendants by stable ID, without retained bodies
- **AND** before confirmation it warns that undo will stop working and Git history, other branches, backups, archives, old exports and recipients' copies survive
- **AND** the CLI supplies a distinct confirmation guard bound to the scope, target state and source revision; a normal message or trash guard cannot authorize purge

#### Scenario: Forget prior edits and a deleted reply separately

- **GIVEN** a message with several edits and a different withdrawn reply with retained edits of its own
- **WHEN** a local user previews and confirms purge for the first message
- **THEN** the serialized review contains its current body but none of its superseded bodies, including redundant recovery copies
- **AND** the reply is independently recoverable until purged separately, after which restoring its parent cannot resurrect it

#### Scenario: Forget a deleted thread

- **WHEN** a reviewer confirms purge of a deleted thread containing a quote, messages, retained edits and a final suggestion decision
- **THEN** its content and descendant recovery data are absent from the serialized review, decision finality is preserved and undo fails clearly after restart
- **AND** other discussions and the document are unchanged

#### Scenario: Refuse a changed scope

- **WHEN** a caller cancels, reuses a confirmation on another ID, tries to purge a visible thread, races with undo or encounters interrupted proposal acceptance
- **THEN** no unconfirmed purge is published, competing successful changes survive and any acceptance recovery record remains intact
- **AND** repeating a completed confirmation cannot affect another action

### Requirement: Keep identity defaults and links portable

`doct author` SHALL inspect the saved local display default, `--set NAME` SHALL set or change it and `--clear` SHALL remove it. Keep preference data out of reviews and shared copies. `doct link PATH MESSAGE_ID` SHALL return a portable `#message?` fragment with encoded `document`, `thread` and `id` parameters for a visible message only. Never include a local absolute path, body, credential or invented server.

#### Scenario: Change the default without granting authority

- **WHEN** a reviewer sets a default, restarts, changes it and clears it
- **THEN** local and open terminal contributions use `--author NAME`, then `DOCT_AUTHOR`, then the saved default, then `local`
- **AND** no existing attribution or ownership changes

#### Scenario: Reference identical replies offline

- **WHEN** a reviewer gets links to two identical replies in one thread
- **THEN** each reference identifies its own message ID under the same document and thread and a withdrawn or missing target yields no link
