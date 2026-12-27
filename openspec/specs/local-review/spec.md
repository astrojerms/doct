# local-review Specification

## Purpose

Let people and agents discuss exact passages without modifying Markdown or HTML. Keep conversations available across source edits and explicit moves between adjacent and project storage. Let reviewers correct or withdraw messages, remove marks and restore deleted threads without overwriting someone else's work. Separate reversible changes from explicitly purging retained content on a trusted local path.

## Requirements

### Requirement: Keep a separate local review

Only acceptance, local save, confirmed restore or explicit sync SHALL edit source. `doct init PATH` or first highlight/comment SHALL create missing readable `PATH.doct.json` with stable opaque `document_id` and `threads` in creation order. Start at v1 and upgrade atomically only when a write first needs a later version, up to v8. Read v1–8 without migration. Never downgrade.

#### Scenario: Require each version only for its evidence

- **WHEN** a write first stores a given kind of evidence
- **THEN** history or verified ownership requires v2 or later, requests, responses or agent attribution v3 or later, deliveries v4 or later, artifact targets v5 or later, submitted replies v6 or later, address evidence or a recorded applied revision v7 or later, and submitted design answers v8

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
- **AND** the first committed artifact comment, immediate or submitted without replies or design answers, writes v5 while preserving IDs, thread order, history, ownership, assignments, proposals and prior deliveries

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
- **THEN** that write upgrades to v7, preserving IDs, order, history, ownership, deliveries, decisions and artifact targets; readers supporting at most v6 refuse the review without rewriting it and later changes and purge retain at least v7
- **AND** neither a private pass nor a comparison adds data to the sidecar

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

Single-review mutations SHALL accept `--revision REV` and reject a mismatch with the Markdown revision from `doct read --json PATH`. Sync SHALL instead guard both pairs together. Argument, input, lookup, validation and stale revision errors SHALL leave the review unchanged, report the problem on stderr, exit nonzero and leave stdout empty. Review reads SHALL NOT initialize or repair a sidecar.

#### Scenario: Act on stale text

- **GIVEN** an agent has read a document and a human changes it without removing the selected quote
- **WHEN** the agent submits a comment guarded by the earlier revision
- **THEN** doct rejects the stale write even though the quote still matches

#### Scenario: Reject malformed requests

- **WHEN** a caller supplies an unknown or inapplicable option, invalid argument count, invalid UTF-8, invalid start, blank body, blank author, blank ID or unknown thread ID
- **THEN** doct reports the error without a success result or sidecar write

#### Scenario: Do not accept a source revision as a sync plan

- **WHEN** the hub receives a reply after preview without changing the Markdown
- **THEN** the earlier plan cannot authorize publication even though both source revisions still match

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

### Requirement: Validate annotated discussion messages

Requests and responses SHALL be immutable discussion messages with additional structured metadata in version 3. Validate the complete relationship, including retained messages where present, before publishing or using a review. Preserve message IDs, original authors, creation order, current-only projection, target guards and the existing whole-thread history, undo and purge boundaries.

#### Scenario: Reject impossible relationships

- **WHEN** a review contains typed or agent metadata under an older version, malformed targets, combined request and response fields, unknown outcomes, a missing or later request, a response in another thread or from the wrong handle, individual edit or withdrawal history for a request, response or address, or two responses to one request
- **THEN** review inspection and writes fail without repairing, truncating or replacing the file
- **AND** independent source reading remains possible

#### Scenario: Preserve evidence through moderation

- **WHEN** a moderator or the original author tries to correct or withdraw a request or response by ID with a valid guard
- **THEN** individual actions are unavailable and direct calls fail, while ordinary neighboring messages remain manageable
- **AND** hiding and restoring the whole eligible thread preserves both messages and their identities; purging it removes the retained question, quote and evidence without leaking them through derived views

### Requirement: Use exactly one configured workspace store

Workspace reviews SHALL use `PATH.doct.json` by default or `.doct/reviews/KEY.doct.json` under the root with `storage: "project"`. `KEY` is the lowercase hex SHA-256 digest of the exact case-sensitive document ID. Use the same stem with `.doct.txn` for recovery. Check both locations. Require one initialized review with the configured ID in the selected store. Preserve review format and upgrade rules.

#### Scenario: Keep equal basenames and equal content distinct

- **GIVEN** two sources named `notes.md` with identical bytes, different IDs and independent discussions in project storage
- **WHEN** a reviewer replies to a thread in one and reads both again
- **THEN** only the selected review changes, in its own project file, without an adjacent review or source edit
- **AND** moving its source and updating only the configured path with the same ID preserves the discussion on reopen

#### Scenario: Refuse split histories

- **WHEN** the configured review is absent, unreadable, malformed, too large, for a different document or present in both locations, even byte-identically
- **THEN** ordinary workspace operations cannot expose or update that document, create a review or choose a copy by age
- **AND** a local owner can diagnose the storage problem without a remote caller learning private paths

### Requirement: Move a review without rewriting its history

`doct workspace ROOT migrate ID --to project|adjacent` SHALL be local and match the configured destination, which need not exist. Under ordered directory locks validate source, binding, review ID, both locations and absence of pending transactions. Publish a private copy exclusively and durably. Recheck both copies before removing the unchanged original. Never overwrite conflicting data or edit source, JSON or configuration.

#### Scenario: Move out and back

- **GIVEN** several adjacent reviews, including one with retained history, a typed request and a pending proposal
- **WHEN** the owner sets project storage, migrates each ID, sets adjacent storage again and migrates each back
- **THEN** each move preserves every review byte, source byte and ID, touches no other review and leaves only the intended copy after success
- **AND** the existing Git driver can merge independent contributions and refuse conflicting histories in project storage, and single-file review and sharing work again in adjacent storage

#### Scenario: Resume at a safe boundary

- **WHEN** the destination already contains the same valid bytes as the original after interrupted publication
- **THEN** another explicit move can verify both and finish removing just the original
- **AND** if only the valid destination remains, repeating the move succeeds without rewriting it

#### Scenario: Never choose between conflicting copies

- **WHEN** a move finds no review, different bytes in the two locations, a wrong ID, invalid or unsafe input, either transaction marker, a changed binding or a direction contrary to configuration
- **THEN** it fails without replacing or deleting either copy or disturbing pending recovery
- **AND** an interrupted or competing publication cannot remove the last verified copy or replace a newly arrived destination

### Requirement: Serialize workspace decisions and preserve recovery

Workspace writes and moves SHALL share locks with adjacent writers. Lock distinct directories once in stable order. Recheck ID, bindings, authority and preconditions under lock. Validate size and format of inputs and outputs before publication. Stage privately in each destination directory, preserve source permissions and replace atomically per file. Only explicit exact acceptance may edit source. Retain journal and verified recovery rules across directories.

#### Scenario: Coordinate writers across locations

- **WHEN** two replies race or a move races a cooperating update
- **THEN** successful contributions survive exactly once in the authoritative history, or a stale operation fails without creating a competing review
- **AND** if the proposed review or replacement source would exceed workspace limits, neither file changes

#### Scenario: Lose authority around acceptance

- **WHEN** permission or the inspected target changes before committing an acceptance
- **THEN** the stale action cannot publish an edit
- **AND** once source publication commits the decision, subsequent login expiry does not prevent recording it in the selected review or entitle the expired caller to the result

#### Scenario: Recover only a proven acceptance

- **GIVEN** source publication succeeded but recording the decision in project storage was interrupted
- **WHEN** another operation attempts an unrelated mutation or migration
- **THEN** it cannot alter the review, move it or discard the journal
- **AND** an authorized retry of the same acceptance with verified files and journal finishes without changing source twice; corrupted, conflicting or alternate-location evidence cannot authorize recovery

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

### Requirement: Reconnect only the authorized pair

Sync SHALL require a trusted local Markdown hub and initialized adjacent review, each at most 16 MiB. Bind to the original absolute path, containing directory identity and document ID. Require a distinct private checkout with its matching working pair and common starting evidence. Check bindings and current filesystem authority before disclosure, publication and recovery. Reject unsafe paths, aliases and damaged or oversized inputs and results. Never discover another hub or use session access.

#### Scenario: Bring the review home

- **GIVEN** the hub is unavailable while a reviewer edits a private checkout on another machine
- **WHEN** they return the entire checkout to a new private location and explicitly select the original hub again
- **THEN** a new preview compares their work with the current pair there, including a normal editor save that replaced the Markdown file
- **AND** while unavailable the hub was neither recreated nor substituted and local review remained possible

#### Scenario: Refuse a lookalike

- **WHEN** the reviewer selects an identical copy elsewhere, replaces the hub directory, changes either review ID or supplies a loose pair without its checkout evidence
- **THEN** sync refuses without revealing alternatives, adopting the new binding or changing either review

#### Scenario: Decline unsafe files

- **WHEN** either end uses a linked path, hard-linked file, special file, managed temporary presentation, project store or another name for the other end
- **THEN** the operation fails without following the reference, creating a replacement or exposing the other review
- **AND** missing, corrupt or publicly readable private checkout state does not authorize a reconnect

#### Scenario: Lose access after preview

- **WHEN** the owner removes access to the hub, makes its files read-only or removes directory write permission
- **THEN** the previous plan cannot publish, reveal conflicts or redirect work to another review
- **AND** a current or former session role, even one allowed to accept a proposal, cannot substitute for local file authority

### Requirement: Publish one guarded reconciliation

Apply SHALL guard the checkout, common state and exact source and review files at both ends against the preview. Validate the complete result before publishing. Serialize with cooperating doct writers, recheck authority and file state before replacement, publish complete files individually and preserve source permissions. Never overwrite intervening work detected at those checks. Explain that independent editors can race the last check and readers may observe partial progress.

#### Scenario: Compete for the hub

- **WHEN** two checkouts apply plans against the same hub and one finishes first
- **THEN** the stale plan cannot overwrite that result and a fresh preview includes the first reviewer's work
- **AND** an intervening successful ordinary reply or save is protected in the same way

#### Scenario: Save from another editor

- **WHEN** either source is replaced after preview, even with identical bytes, or either review changes before apply
- **THEN** apply rejects the stale plan without changing either pair and directs the reviewer to preview again

#### Scenario: Refuse an incomplete operation

- **WHEN** either end has interrupted suggestion acceptance, or the merged Markdown or review would exceed 16 MiB
- **THEN** no sync change reaches either pair and existing recovery evidence remains intact

### Requirement: Recover an interrupted reconciliation

After interruption, doct SHALL distinguish pending work from success. Keep private recovery evidence until both pairs and their new common state are durable. Prevent competing doct mutations from invalidating pending publication. Explicit recovery SHALL finish only verified outstanding work on the same authorized pairs, never replay completed contributions or replace unexpected files. Explain what remains and how to continue safely without editing private metadata.

#### Scenario: Stop between files or between copies

- **WHEN** apply stops after replacing only Markdown, after updating just one pair or before recording the common result
- **THEN** the reviewer can identify and resume the interrupted operation after restart, even after a second interruption
- **AND** a competing sync, ordinary save, discussion change or storage move cannot invalidate an unfinished publication
- **AND** completed recovery leaves both pairs in agreement with one copy of each reply and a fresh preview finds nothing pending

#### Scenario: Lose the result after publication

- **WHEN** both pairs and their new common state were saved but the reviewer missed the success response
- **THEN** retry or fresh inspection reveals completion without reapplying changes or creating another checkpoint

#### Scenario: Keep an intervening external edit

- **WHEN** an editor changes Markdown while publication is interrupted but the bindings, reviews and prior recovery evidence remain verifiable
- **THEN** recovery preserves the external edit in place and earlier versions privately, reports incomplete reconciliation and permits a fresh preview from the last common state
- **AND** the reviewer can reconcile again without discarding work, duplicating published replies or silently reusing old choices

#### Scenario: Refuse an unsafe restart

- **WHEN** access is lost, a different checkout is supplied, a review unexpectedly changes or recovery evidence is damaged
- **THEN** recovery stops with safe guidance, preserving the files and pending evidence without disclosing content or claiming completion
- **AND** temporary unavailability can be resolved by returning the original authorized files before trying recovery again

### Requirement: Reply to the discussion as inspected

`doct reply PATH ID --guard TOKEN` SHALL accept only local Markdown or HTML files and require `--revision` and the inspected whole-thread guard. At publication verify the original review, source revision and guarded thread state. Require exactly one of `--body` or `--body-stdin`; stdin requires both guards. Never refresh guards or retry automatically. Preserve unguarded replies.

#### Scenario: Change the conversation without editing Markdown

- **GIVEN** two reviewers inspected the same thread and source
- **WHEN** one replies and the other submits a guarded reply from the earlier view
- **THEN** the second submission fails with empty stdout and a diagnostic on stderr, preserving only the first reply
- **AND** a correction followed by undo, reattachment or replacement review reusing the thread ID also invalidates the earlier guard

#### Scenario: Limit the guard to the inspected target and revision

- **WHEN** another thread receives a reply without changing the inspected discussion or source
- **THEN** the guarded reply can still succeed and both contributions survive
- **AND** changing only the source revision instead prevents the guarded reply even if the passage remains attached

#### Scenario: Reject ambiguous or incomplete intent

- **WHEN** a caller supplies two body sources, blank or invalid UTF-8 input, stdin without a guard, a guard without a revision or a guard for a different thread
- **THEN** doct exits nonzero with a diagnostic on stderr, no stdout and no change to either file

#### Scenario: Reply to a submitted HTML discussion from its local path

- **GIVEN** a reviewer sent an HTML passage comment in a live review, and an authorized local contributor inspected its thread, revision, and guard
- **WHEN** the contributor runs `doct reply PATH THREAD_ID --revision REV --guard TOKEN --body-stdin` with the exact reply on stdin
- **THEN** other clients see the reply under that thread ID, not as another delivery, and the HTML source bytes remain unchanged
- **AND** the local path does not select or bind a presentation ID

### Requirement: Inspect a local reference without opening another review

`doct reference PATH THREAD_ID` SHALL print only the selected reference and a newline. `doct follow PATH REF` SHALL show the matching current discussion as for `doct thread`, including `--json` support. Use only the chosen local Markdown file and its valid initialized adjacent review. Neither command SHALL initialize, modify or search for a review. On failure exit nonzero with a safe diagnostic on stderr and empty stdout.

#### Scenario: Follow on a separate authorized copy

- **WHEN** a reviewer follows a reference on an independently obtained matching pair at a different location with `--json`
- **THEN** the result identifies the supplied local path, document ID, source revision and selected visible thread with its current placement and controls
- **AND** a reference alone cannot authorize a reply

#### Scenario: No alternative file or partial result

- **WHEN** the chosen review is missing, unreadable, invalid or unsupported, or the reference no longer matches it
- **THEN** the command fails without printing a reference or discussion, opening another review or changing either file

### Requirement: Validate address evidence and applied results

Address metadata and `applied_revision` SHALL require v7 or later. An address SHALL be immutable typed evidence naming an earlier comment, ordinary reply or request in its own thread, with a valid digest, revision and at most one link. `applied_revision` SHALL occur only on accepted suggestions. Validate visible, saved and retired records within existing limits before using or publishing a review.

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

### Requirement: Keep the submitted answer on its opening message

A design answer SHALL require v8. Store `answer` on the opening message of its submitted text thread. Bind it to the original question and delivery item across reattachment, moderation and purge. Preserve existing discussion, ownership, history, guards, decisions and delivery identities across upgrade.

#### Scenario: Upgrade only on the first committed answer

- **GIVEN** reviews in v1 through v7, including prior artifact submissions, queued replies, address evidence and applied revisions where supported
- **WHEN** a reviewer discovers questions, saves a private draft, cancels or tries an invalid batch
- **THEN** none upgrades the review; operations without answers still require only their previous minimum versions
- **WHEN** the first answer commits alone or in a mixed batch
- **THEN** the same replacement writes v8; a v0.20.0 reader refuses review access and writes without changing the file, and the Markdown stays independently readable
- **AND** later actions and purge retain v8; answer-free records and requests keep their prior encodings and digest inputs, and earlier deliveries still replay with their original results

#### Scenario: Bind each answer to its own delivery item

- **WHEN** an answer commits
- **THEN** the delivery retains the reviewed revision and original start, the thread retains the exact fence in `original_quote` and the opening message and thread share the reviewer and creation time
- **AND** its delivery item adds `answer_digest`, never `target_digest`: `sha256:` plus 64 lowercase hexadecimal digits of SHA-256 binding the reviewed revision, start, exact quote and typed answer to this opener
- **AND** delivery history does not duplicate the answer, explanation, summary, definition or quote
- **AND** validation binds the thread and message IDs to that digest and the original delivery slot, including review, submission, request digest, cursor, item position, revision and byte start; replacing an opener or swapping bindings fails even after the answer payload has been purged
- **AND** edits to the body do not change the binding, and no receipt, visible thread, event or diagnostic exposes `answer_digest`

#### Scenario: Reject inconsistent history before use

- **WHEN** answer data occurs below v8, a v8 file lacks answer delivery evidence, or an answer lacks exactly one matching attributed opener and delivery item, or the opener has agent attribution or protected ownership
- **THEN** review reads, replay and writes fail without repair, disclosure or receipt; a reply, artifact, request, response, address or withdrawn slot cannot carry `answer`
- **AND** reject missing, misplaced or inconsistent `answer_digest`, duplicate answers to a question within a submission, conflicting prior values, substituted references and malformed visible, saved, prior or retired evidence, even if hidden from ordinary readers

#### Scenario: Validate the original rather than today's question

- **WHEN** the original source is unavailable during merge or the question has since changed or disappeared
- **THEN** validate every surviving answer against the exact original fence, including its ID, digest, kind and allowed value, and verify the delivery binding without opening any referenced file
- **AND** on a complete scan of the reviewed Markdown revision, also require the original range and unique question to agree with that source; a later revision or unavailable inventory makes the answer stale, not corrupt

### Requirement: Manage the explanation without rewriting the decision

An answer opener SHALL follow ordinary text discussion and guarded message management rules. Include the typed answer in message and thread guards, history, address evidence fingerprints and current visible record comparisons. Never derive a choice from the body or change the submitted choice by editing, reattaching, replying, resolving or reporting feedback addressed.

#### Scenario: Correct an explanation and move the discussion

- **WHEN** a moderator edits the explanation or generated summary with a fresh guard, then reattaches the thread to another passage
- **THEN** the body and edit attribution reflect the correction, the old guards fail and an address on that message becomes stale
- **AND** only the discussion anchor moves; the answer retains its original block, coordinates, revision and value and does not count against the new target
- **AND** even when placement is ambiguous or detached, an authorized ordinary reply can continue the open discussion by ID without changing the answer

#### Scenario: Withdraw and restore independently

- **WHEN** a reviewer withdraws the opener, hides the eligible thread and restores the thread
- **THEN** the restored discussion retains the original quote and surviving replies, but the withdrawn slot has `deleted: true`, an empty body and no `answer`; its address evidence reports unavailable
- **AND** only authorized undo of that withdrawal with a fresh guard and matching action ID restores the exact prior answer and body in place; undoing a body edit restores only the previous wording, never a new delivery

#### Scenario: Purge without reconstructing the answer

- **WHEN** a trusted local reviewer confirms purge of a withdrawn answer or a hidden thread
- **THEN** the selected recovery data, including every retained copy of the answer and its bodies, disappears; a purged hidden thread also loses its quote and anchor
- **AND** retain only required non-content evidence for those removals alongside independent visible discussion, permanent notes and delivery boundaries; no undo, replay, earlier checkpoint, comparison, pass, diagnostic or trash view can recover the removed answer or its superseded bodies
- **AND** purging prior edits of a still-visible answer preserves its current body and typed choice

### Requirement: Carry submitted answers without importing old choices

Merge, sync, promotion, migration and sharing SHALL preserve compatible answer and delivery evidence by identity, never by author name, timestamp or question ID alone. Keep the original binding even when the source changes. Respect current visibility and existing redactions. Never treat portable evidence as authorization.

#### Scenario: Merge independent answers and replies

- **WHEN** branches extend separate presentations of one document with different answers to the same question or add compatible replies and explanation corrections to a shared answer
- **THEN** either merge direction retains v8 and preserves each contribution once in deterministic order with its own IDs and delivery position, without source access or a chosen winner
- **AND** rewriting a base answer, binding or delivery even identically on both branches, claiming an existing message, competing actions or incompatible histories conflicts without replacing inputs; a compatible older copy cannot revive stripped or purged payloads

#### Scenario: Return an offline reply to a moderated review

- **WHEN** a checkout adds an ordinary reply while the hub withdraws an answer on that open thread and submits another answer
- **THEN** reconciliation keeps v8, the reply and the new hub answer once with the earlier slot withdrawn; neither preview, refreshed checkout nor new common state restores removed values, and the hub keeps its own unpurged recovery
- **AND** an introduced or changed offline answer or delivery, or a reply to a now-hidden thread, blocks publication without disclosing removed alternatives

#### Scenario: Move or share a moderated discussion

- **WHEN** a review with visible, withdrawn and hidden answers is promoted or moved between supported stores
- **THEN** the complete valid sidecar survives, including its original delivery and management evidence
- **WHEN** a reviewer packs with discussions or exports an offline reading copy
- **THEN** the editable copy keeps visible structured answers, original evidence and delivery history without undo payloads or session authority; the reading copy identifies current visible choices and their original questions as passive feedback, not controls, approval of a review request or authority to implement
- **AND** neither copy contains withdrawn or hidden answer payloads, superseded bodies, drafts or credentials, even in embedded data; sharing without discussions includes no review answers, and sharing leaves local recovery untouched

### Requirement: Inspect exact placement candidates without writing

For one visible text thread, `doct reattach-candidates PATH ID [--json]` SHALL inspect a local file or supported session URL using existing read access. It SHALL report the current revision and exact, case-sensitive occurrences of the latest anchor quote in source order, including overlaps, with zero-based UTF-8 byte starts and exclusive ends. It SHALL NOT write, infer a workspace, attach by uniqueness, or change existing selection errors.

#### Scenario: Continue across overlapping occurrences

- **GIVEN** a multibyte quote with more than sixteen overlapping copies
- **WHEN** a reader requests JSON and follows the indicated continuation on the same revision
- **THEN** the pages identify every exact range once, with bounded context and no second document payload
- **AND** reattachment without a required start still reports at most eight starts

#### Scenario: Continue only the inspected selection

- **GIVEN** a page with `next_start`, `revision`, and an opaque `next_cursor`
- **WHEN** the reader continues with `--start`, `--revision`, and `--cursor`
- **THEN** the command checks the page boundary, review, session, thread ID, exact stored selection, and current revision before returning more matches
- **AND** if someone reattaches the thread to different text that also matches at that byte, the command rejects the continuation without output and directs the reader to start again
- **AND** a reply alone does not invalidate the continuation

#### Scenario: The last copy might be unrelated

- **GIVEN** only one copy survives and the original placement is uncertain
- **WHEN** a reviewer inspects the thread
- **THEN** that copy is a candidate and the thread remains unplaced
- **AND** reattaching with the reviewed revision after a source edit fails even if those bytes still match

#### Scenario: Replacement or unsupported target

- **WHEN** the quote is absent
- **THEN** inspection reports no candidates and directs the reader to choose replacement text manually
- **AND** an artifact or unavailable thread yields an error instead of a text search

### Requirement: Opt into human placement evidence from the CLI

`doct reattach-candidates PATH ID --format human` SHALL present existing candidate evidence for reading without changing selection, permissions, or files. It SHALL retain exact byte ranges, revision and continuation. It SHALL not add terminal control sequences or prompt, and `--json` and `--format human` SHALL not be combined.

#### Scenario: Inspect human and machine views of the same quote

- **WHEN** a reviewer uses default text, JSON, and explicit human output against the same review snapshot
- **THEN** default text and JSON remain compatible with previously valid invocations
- **AND** the human view makes the read-only outcome and surrounding evidence clear for both populated and empty results
