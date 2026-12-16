# offline-sync Specification

## Purpose

Take a trusted Markdown file and its discussion offline in a private working directory. Return to the original authorized review to preview changes, defer or resolve disagreements and recover interrupted work without overwriting a newer save.

## Requirements

### Requirement: Take one initialized review offline

`doct sync checkout HUB DIR` SHALL create a new private working directory for one trusted local Markdown file and its initialized adjacent review. Print both file paths, the shared document ID and how to review and reconnect. Explain what can return and what the plaintext copy retains. Never initialize the original, replace an existing destination or connect to a session.

#### Scenario: Leave with a usable review

- **WHEN** Ada runs `doct sync checkout team/plan.md ada`
- **THEN** she can open `ada/plan.md` with `doct tui`, inspect the existing discussion and use the printed paths for reconnect
- **AND** the hub files are unchanged and the instructions distinguish Markdown corrections and ordinary discussion from decisions reserved for the hub

#### Scenario: Work while the original is unavailable

- **WHEN** the team directory goes offline and Ada edits the Markdown, highlights a passage, starts a thread and replies by ID on her copy
- **THEN** she can close and reopen her work with ordinary local commands without the original, an account or a listener
- **AND** making the hub available again publishes nothing by itself

#### Scenario: Choose a new directory and a real pair

- **WHEN** someone selects an existing destination, uninitialized document, HTML file, project store, managed presentation or session URL
- **THEN** checkout fails without creating a working copy, changing existing files, contacting a server or discovering a different review

### Requirement: Reconnect only to the original hub

Every reconnect operation SHALL require both the working Markdown path and the original hub path. Check current file authority, checkout and review identity at both ends before revealing differences and again before publishing. Refuse a different hub even with matching source and discussion. Neither a plan nor an online role grants file access.

#### Scenario: Return with a private checkout

- **WHEN** Ada takes her complete private directory to another machine, works there and returns it under `returned/` on the original host
- **THEN** `doct sync preview returned/plan.md team/plan.md` recognizes her work against the same authorized hub
- **AND** a bare pair, unpacked archive or another checkout used as the hub cannot substitute for the required endpoints

#### Scenario: Wait for the original instead of switching copies

- **WHEN** the hub is missing, access is revoked or a replacement directory or review appears in its place
- **THEN** reconnect refuses without disclosing alternatives, publishing work, recreating the hub or adopting the replacement
- **AND** restoring the original directory, review and authority allows a fresh preview; ordinary edits there are included

### Requirement: Inspect the whole exchange before writing

`doct sync preview WORK HUB` SHALL show the proposed changes in each direction, all resolvable conflicts with distinct IDs and labeled alternatives in context, and the next commands. Give one plan ID for those exact inputs and checkout. Identify an up-to-date review distinctly. Preview SHALL NOT change files, save alternatives, record history or post work.

#### Scenario: See compatible work alongside disagreements

- **GIVEN** different rewrites of one passage, competing assignments and independent replies on the same thread
- **WHEN** the reviewer previews twice without edits
- **THEN** the same plan identifies both conflicts, which version is work or hub, the passage and thread concerned and the replies that will survive either choice
- **AND** neither source or discussion has changed and no markers appear in Markdown

#### Scenario: Keep unsupported work available

- **WHEN** a reviewer has also decided a suggestion or moderated a message offline
- **THEN** reconnect explains the unsupported change and how to preserve this copy, take a fresh checkout and reapply supported work deliberately
- **AND** it offers no plan to import those actions or silently omit part of the work

### Requirement: Defer without choosing a winner

`doct sync defer WORK HUB --plan ID` SHALL privately mark a current conflicting plan as deferred without recording conflict content, publishing even compatible changes or advancing the shared starting point. Preview SHALL distinguish a still-current deferral from one made against older inputs. Never apply a deferred choice automatically.

#### Scenario: Reconsider tomorrow

- **WHEN** Ada defers competing edits and reopens preview the next day
- **THEN** she sees the deferral and can still inspect and choose between the same alternatives with her unrelated work intact
- **AND** applying the plan successfully clears that reminder

#### Scenario: Continue working after deferral

- **WHEN** either reviewer changes a file or adds a reply after deferral
- **THEN** a fresh preview identifies the previous deferral as stale and reflects the new work
- **AND** the old plan can neither update the reminder nor authorize a write

### Requirement: Confirm the reviewed plan and each choice

`doct sync apply WORK HUB --plan ID` SHALL publish compatible changes and require exactly one `--resolve CONFLICT=work` or `--resolve CONFLICT=hub` per conflict. Each choice applies only to its named disagreement. Reject missing, duplicate, unknown or stale choices and changed inputs without publishing any part. Never force a write or automatically retry against newer evidence.

#### Scenario: Decide different conflicts differently

- **WHEN** Ada keeps her passage with `--resolve PASSAGE=work` and the team's assignment with `--resolve ASSIGNMENT=hub` on the same plan
- **THEN** both files show her wording and both reviews show the team's choice and both independent replies
- **AND** omitting either choice, repeating it or adding an unrelated ID instead would leave both pairs untouched

#### Scenario: Someone saves after preview

- **WHEN** another editor replaces a Markdown file, even with identical bytes, or someone replies, withdraws or purges without changing Markdown
- **THEN** applying the old plan fails without overwriting the newer state or exposing superseded discussion
- **AND** the reviewer can preview again and decide on the new evidence rather than replaying the old command

### Requirement: Catch up more than once

Successful reconciliation SHALL leave the same Markdown and shared discussion at both ends and establish that result for the checkout's next exchange. Preserve each endpoint's private history separately. A fresh reconnect with no changes SHALL report agreement without replacing files, duplicating contributions or adding checkpoints.

#### Scenario: Return in turn

- **GIVEN** Ada and Bo check out the same hub separately, edit different lines offline and reply to the same question
- **WHEN** Ada previews and applies, Bo previews and applies, then Ada previews and applies again
- **THEN** all three pairs show both edits and each reply once with its original author, ID and target; starting with Bo works too
- **AND** another preview on either copy reports no outstanding change

#### Scenario: Build on a resolution

- **WHEN** the team edits a previously resolved passage again while Ada adds another thread
- **THEN** the next plan includes the new edit and thread without asking Ada to resolve the old disagreement again

### Requirement: Resume an interrupted exchange deliberately

When a publication is incomplete, doct SHALL direct the owner to `doct sync recover WORK HUB`. Resume only verified remaining work with current authority, never replay contributions or roll back over a later save. Distinguish a completed exchange from one requiring a new preview. Keep outgoing Markdown privately inspectable wherever it was replaced.

#### Scenario: Resume after the first pair changed

- **WHEN** publication stops after updating just one pair and the owner reconnects with unchanged evidence
- **THEN** the owner sees how to recover and can finish the exchange once, inspect the outgoing Markdown with `doct history` and check both endpoints again
- **AND** losing the final success output does not require submitting any reply or resolving any conflict twice

#### Scenario: Find an external save during recovery

- **WHEN** the same review has a newer external Markdown save during an interrupted exchange and all other recovery evidence checks out
- **THEN** recovery preserves that file, explains that synchronization is incomplete and enables a fresh preview from the last common state
- **AND** the reviewer can inspect outstanding work and decide again without editing private records or guessing which edits succeeded

### Requirement: Give people and scripts the same decisions

Each sync command SHALL offer terminal-safe instructions and a noninteractive `--json` result naming `work`, `hub`, `document_id` and `state`. Preview SHALL provide the full plan and conflict IDs needed for the next command. Invalid, denied or stale operations SHALL exit nonzero with a safe diagnostic on stderr and no success output. Do not expose credentials, personal drafts or private discussion recovery.

#### Scenario: Use the printed endpoints and choices

- **WHEN** a script uses the paths from checkout JSON and runs preview with `--json` on a disagreement
- **THEN** it receives a successful preview with both alternatives and usable identifiers, not a partial write or a generic failure
- **AND** it can defer or apply using just the returned paths, plan and any required choices without reading private files

#### Scenario: Keep hostile text inert

- **WHEN** a file, author or passage contains shell syntax or terminal controls
- **THEN** human output and next steps cannot execute the text or change the command's target, and JSON preserves the exact authorized values
