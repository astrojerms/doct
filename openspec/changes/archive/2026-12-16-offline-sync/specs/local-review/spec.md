## MODIFIED Requirements

### Requirement: Keep a separate local review

Only acceptance, local save, confirmed restore or explicit sync SHALL edit source. `doct init PATH` or first highlight/comment SHALL create missing readable `PATH.doct.json` with stable opaque `document_id` and `threads` in creation order. Start v1; upgrade atomically as needed: v2+ for history or verified ownership, v3+ for requests, responses or agent attribution, v4+ for deliveries, v5 for artifact targets. Read v1–5 without migration. Never downgrade.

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

## ADDED Requirements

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
