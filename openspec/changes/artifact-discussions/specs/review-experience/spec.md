## MODIFIED Requirements

### Requirement: Deliberately resume unfinished comments and replies

Browser and terminal SHALL privately save immediate local/open drafts across reopening. Bind each to the reviewer, review ID if available, revision and exact text selection, typed target or reply thread. Recheck identity, session, permissions and source before recovery and posting. Require deliberate recovery and a separate send. Never auto-send, auto-retry or transfer drafts between logins. Keep protected drafts in volatile memory only.

#### Scenario: Reopen before posting

- **WHEN** a reviewer reopens the same local path or open session under the same identity with an unfinished comment on the second occurrence of a phrase or a reply to a specific thread
- **THEN** they can restore that exact work or discard it, with neither choice posting a message
- **AND** successful submission clears the matching draft without clearing unrelated work

#### Scenario: Detect changed evidence

- **WHEN** the source changes but the words still occur, a reply target vanishes or becomes ineligible, or an open server restarts at the same address
- **THEN** stale work cannot be sent to the old coordinates, another thread or a replacement instance by restoring it
- **AND** a still-open editor retaining text requires explicit fresh targeting before posting, never a silent rebase

#### Scenario: Reopen after an open server restarts

- **WHEN** a reviewer returns after restart to the same URL, review ID, author and source bytes
- **THEN** the replacement instance cannot offer the previous instance's persisted draft, even for the same thread

#### Scenario: Isolate identical documents and names

- **WHEN** a different path reuses the same review and thread IDs with identical bytes and basename, a sidecar is replaced with a different review ID or the current reviewer changes
- **THEN** the previous persisted work is not offered to the new context and no draft is posted

#### Scenario: Keep protected work out of storage

- **WHEN** a protected reviewer composes a reply, loses the login and another session starts even with the same display name
- **THEN** no protected draft text, selection or credential is written to personal storage and the replacement session cannot recover the prior work

#### Scenario: Recover from unavailable storage or an uncertain write

- **WHEN** personal storage is unavailable or a submission loses its response
- **THEN** the reviewer can still access the unsent text in the current authorized session, sees the limitation and can inspect the review before deciding what to do

#### Scenario: Recover the intended region, not just its source

- **GIVEN** two unfinished immediate comments on different regions of one image
- **WHEN** the reviewer reopens with matching identity and evidence and restores one
- **THEN** the selected rectangle and body belong together and posting it does not discard the other draft
- **AND** replacing the granted image without editing the Markdown blocks posting the old selection on the new image
- **AND** unsent presentation queue items are never offered as saved drafts

## ADDED Requirements

### Requirement: Inspect and revisit an artifact discussion

Browser and terminal SHALL distinguish typed threads from text threads, provide the artifact and target identity, original revision, exact quote and range, current revision and placement, and let readers inspect surrounding source when placed. Explain uncertainty without navigating to guessed coordinates. Keep these details and permitted actions accessible by keyboard through refresh, filtering and layout changes.

#### Scenario: Reach an unplaced discussion without a highlight

- **WHEN** a reviewer follows a search result or next unread after an element is duplicated
- **THEN** the same discussion shows its original target, context and ambiguity, with no active mark on either candidate
- **AND** navigating away and back does not relocate it by quote

#### Scenario: Avoid silently reselecting a pending target

- **GIVEN** an immediate composer or queued comment pointing to a diagram member
- **WHEN** the source changes while the reviewer is typing and another member now occupies its place
- **THEN** the authorized reviewer can recover the body but must choose a fresh target on the displayed revision before posting or sending
- **AND** a changed binding never inherits the selection
