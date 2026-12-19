# offline-reconciliation Specification

## Purpose

Compare offline and shared work with their last common version. Keep independent edits and replies once with their authors and targets, show conflicting choices in context and respect withdrawals, purges and existing decisions.

## Requirements

### Requirement: Compare both reviews with their last common state

Reconnect SHALL compare the authorized hub and working copy with their checkout state or last completed synchronization. Keep supported one-sided changes and count identical changes once. Reconcile independent changes together, never choosing a winner by arrival order, timestamp or which copy is local. A successful exchange SHALL leave both sides with the same Markdown and shared discussion, not necessarily the same private recovery data.

#### Scenario: Bring two checkouts up to date

- **GIVEN** Ada and Bo check out the same review, correct different paragraphs and each add a thread and a reply offline
- **WHEN** Ada reconnects, Bo reconnects and Ada reconnects again
- **THEN** both files and the hub show both corrections and all four contributions once, with their original authors and selections
- **AND** repeating the exchange adds nothing; returning those independent contributions in the opposite order yields the same shared result

#### Scenario: Start the next round from the agreed result

- **GIVEN** both sides synchronized a change from `draft` to `ready`
- **WHEN** only the working copy changes that line back to `draft` and reconnects
- **THEN** the hub gets the deliberate reversal without a conflict or replay of `ready`

### Requirement: Reconcile exact Markdown lines

Reconnect SHALL combine edits to distinct base lines, including adjacent replacements, and independent insertions and deletions. Preserve exact UTF-8, whitespace, line endings and final newline choices. Treat different changes to the same line, overlapping replacements or deletions and competing insertions at one gap as choices over the affected passage. Never guess correspondence between repeated lines or put conflict markers in the source.

#### Scenario: Preserve adjacent corrections and a shared edit

- **GIVEN** a CRLF design ending without a newline, with both sides making the same title change
- **WHEN** the hub also corrects `Café` on one line and the working copy corrects the next line, inserts a later paragraph and removes the final line
- **THEN** the result contains the title once and all four independent edits with untouched bytes preserved

#### Scenario: Choose between deletion and replacement

- **WHEN** one reviewer removes two lines and another rewrites the second
- **THEN** preview offers the complete affected passage as it stands on each side, including an explicit empty alternative for deletion
- **AND** choosing the rewrite keeps the first line; choosing deletion removes both

#### Scenario: Distinguish a gap from a line

- **WHEN** both sides insert different paragraphs at the same gap and change different words of another single line
- **THEN** preview offers two independent decisions, not a concatenation, a word-level guess or one whole-file choice
- **AND** identical insertions at the same gap instead appear once

#### Scenario: Decline an uncertain match

- **GIVEN** two adjacent identical lines, one removed on the hub and the first rewritten offline
- **WHEN** either occurrence could have been removed
- **THEN** doct does not silently combine the edits as if the second occurrence had been removed
- **AND** both variants remain available for deliberate reconciliation

### Requirement: Preserve discussion identity and order

Reconnect SHALL retain new highlights, ordinary text and artifact comments and replies by stable ID, including on the same thread. Preserve authorship, times, parentage, original selection evidence, existing order and each contributor's posting order. Order otherwise independent additions deterministically in either direction. Recompute placement against the resulting Markdown without moving a selection to make it fit or using it as a file grant.

#### Scenario: Separate duplicate prose from duplicate delivery

- **GIVEN** both reviewers post `Agreed` under distinct IDs on the same thread, then each posts a follow-up
- **WHEN** they synchronize and later reconnect with a reply already present under the same ID and evidence
- **THEN** each distinct reply appears once, each follow-up after its author's first reply, with the same order on both sides
- **AND** matching author, time and body alone never collapse two posts

#### Scenario: Keep a discussion of the alternative not chosen

- **GIVEN** a reviewer highlights one passage without a comment and comments on another newly written line offline
- **WHEN** the reviewer chooses the hub wording that omits the new line
- **THEN** the empty highlight survives and the comment remains readable by ID with its exact original quote, revision and byte start but no guessed mark

#### Scenario: Keep selections distinct on identical bytes

- **WHEN** reviewers bring back comments on two edges from the same diagram statement and replies to a region thread without the image
- **THEN** both edge identities and original anchors survive separately and the replies stay on the original region
- **AND** the region remains unverified without a grant; reconnect neither opens nor copies the image

### Requirement: Reconcile discussion decisions independently

Reconnect SHALL compare assignment and open or resolved status separately by thread ID and current value against the common state. Combine compatible changes with independent replies and compatible hub corrections, even on the same thread. Offer a choice for different concurrent assignments, including clearing an assignment. Never turn an assignment, reply, resolution or source choice into a review approval or proposal decision.

#### Scenario: Retain work on a resolved thread

- **GIVEN** the hub author corrects the opener and resolves a thread while an offline reviewer assigns it to `sam` and replies
- **WHEN** they synchronize
- **THEN** the thread is resolved and assigned to `sam`, with the corrected opener, its attribution and the reply intact
- **AND** reopening offline and reconnecting changes the status back without losing either contribution

#### Scenario: Clear or redirect a responsibility

- **GIVEN** a thread assigned to `lee`, cleared offline and reassigned to `bo` on the hub, with new replies on both sides
- **WHEN** the reviewer inspects the conflict
- **THEN** the choices distinguish unassigned from `bo` on that thread; either decision keeps both replies
- **AND** if both reviewers had cleared the assignment instead, no choice would be needed

### Requirement: Inspect and decide each conflict explicitly

Preview SHALL show compatible work and every actionable conflict in stable order with distinct IDs for unchanged inputs. Identify each alternative by conflict ID and side (`work` or `hub`). Show the affected passage or visible thread, what differs and both exact choices. Allow deferring the whole plan without writing either pair. Require exactly one valid choice per conflict for the inspected plan and apply each only to its own target.

#### Scenario: Recognize similar alternatives after deferring

- **GIVEN** two separated conflicts with identical replacement text and two assignments in dispute on threads quoting the same words
- **WHEN** the reviewer previews, defers and previews again without changing either review
- **THEN** the same four IDs identify the same choices by source range and surrounding context or thread ID, quote and disputed field
- **AND** the terminal distinguishes both sides safely and JSON preserves exact replacement text including controls and line endings

#### Scenario: Mix choices without losing compatible work

- **GIVEN** conflicting wording, competing assignees, an independent section edit and replies on both sides
- **WHEN** the reviewer applies the inspected plan with `--resolve WORDING_ID=work --resolve ASSIGNMENT_ID=hub`
- **THEN** both reviews have the offline wording, hub assignee, independent edit and all replies once
- **AND** choosing the opposite sides from the original inputs instead yields the hub wording and offline assignee with the same independent work

#### Scenario: Never infer missing intent

- **WHEN** an operator omits a choice, repeats an ID even with the same side, supplies an unknown ID or side, or reuses a plan after a new reply or editor save
- **THEN** nothing is applied, neither side loses work and a fresh preview shows the decisions still needed against the current inputs

### Requirement: Keep unsafe changes out of the choice list

Only authorized current content SHALL be offered for reconciliation. Preserve valid hub history, attribution, typed evidence, proposals, decisions and deliveries without downgrading the hub. Refuse inconsistent identity, unsafe history or unsupported offline operations without publishing even a partial result. Explain the blocked operation and how to retain the private work and proceed safely. Never expose removed or private content as an alternative or offer a force overwrite.

#### Scenario: Preserve hub decisions without replaying them

- **GIVEN** a pending suggestion and a request on a thread with an offline reply
- **WHEN** the hub records an answer and rejects the suggestion before reconnect
- **THEN** the answer, rejection and reply survive once with their original identities; the suggestion is neither reopened nor applied
- **AND** an address and an acceptance with its applied revision recorded on the hub survive unchanged, without the working copy's older version downgrading the hub

#### Scenario: Decline fabricated continuity

- **WHEN** an input reuses an ID for different additions, changes a message's parent or author, rewrites an artifact target or final decision, or loses required history
- **THEN** reconnect stops without treating the inconsistency as an ordinary choice, renumbering anything or changing either review

#### Scenario: Avoid stale disclosure

- **WHEN** an offline correction competes with a hub withdrawal or a new reply targets a discussion deleted or purged on the hub
- **THEN** neither preview nor attempted resolution reveals the removed content, publishes the stale work or restores even a hidden copy on the hub
- **AND** the reviewer can keep the existing private working copy without overwriting the hub

#### Scenario: Recover work outside the supported set

- **WHEN** the working copy introduces message management, mark removal, reattachment, undo, purge, requests, answers, address evidence, proposals, decisions or applied revisions, new agent or protected attribution or presentation deliveries
- **THEN** doct identifies the unsupported change without exposing private history and leaves both pairs intact
- **AND** it directs the reviewer to keep the private copy, check out the current hub separately, reapply supported edits there and perform any still-wanted special actions afresh on the authorized hub
