## MODIFIED Requirements

### Requirement: Deliberately resume unfinished comments and replies

Browser and terminal SHALL privately persist ordinary local/open immediate drafts across reopening. Bind reviewer, review ID if available, revision and exact text selection, typed target or reply thread. Recheck identity, session, permissions and source before recovery and posting. Require separate, deliberate restore and send. Never auto-retry or transfer between logins. Keep protected drafts in memory only. Exclude presentation feedback from ordinary draft storage and recovery.

#### Scenario: Reopen before posting

- **WHEN** a reviewer reopens the same local path or ordinary open session under the same identity with an unfinished comment on the second occurrence of a phrase or a reply to a specific thread
- **THEN** they can restore that exact work or discard it, with neither choice posting a message
- **AND** successful submission clears the matching draft without clearing unrelated work

#### Scenario: Detect changed evidence

- **WHEN** the source changes but the words still occur, a reply target vanishes or becomes ineligible, or an open server restarts at the same address
- **THEN** stale work cannot be sent to the old coordinates, another thread or a replacement instance by restoring it
- **AND** a still-open editor retaining text requires explicit fresh targeting before posting, never a silent rebase

#### Scenario: Reopen after an open server restarts

- **WHEN** a reviewer returns after restart to the same ordinary open session URL, review ID, author and source bytes
- **THEN** the replacement instance cannot offer the previous instance's persisted immediate draft, even for the same thread

#### Scenario: Isolate identical documents and names

- **WHEN** a different path reuses the same review and thread IDs with identical bytes and basename, a sidecar is replaced with a different review ID or the current reviewer changes
- **THEN** the previous persisted work is not offered to the new context and no draft is posted

#### Scenario: Keep protected work out of storage

- **WHEN** a protected reviewer composes a reply, loses the login and another session starts even with the same display name
- **THEN** no protected draft text, selection or credential is written to personal storage and the replacement session cannot recover the prior work

#### Scenario: Recover from unavailable storage or an uncertain write

- **WHEN** personal storage is unavailable or an immediate post loses its response
- **THEN** the reviewer can still access the unsent text in the current authorized session, sees the limitation and can inspect the review before deciding what to do

#### Scenario: Recover the intended region, not just its source

- **GIVEN** two unfinished immediate comments on different regions of one image
- **WHEN** the reviewer reopens with matching identity and evidence and restores one
- **THEN** the selected rectangle and body belong together and posting it does not discard the other draft
- **AND** replacing the granted image without editing the Markdown blocks posting the old selection on the new image
- **AND** unsent presentation queue items are never offered as ordinary saved drafts

#### Scenario: Keep two replies to the same discussion separate

- **GIVEN** an ordinary immediate reply draft and an unsent presentation reply to the same thread under the same name
- **WHEN** the reviewer enables encrypted recovery for the presentation, then reopens the ordinary review
- **THEN** ordinary recovery offers only the immediate draft; posting or discarding it neither unlocks nor clears the presentation reply
- **AND** unlocking or discarding the presentation draft cannot import, publish or discard the immediate draft

### Requirement: Edit multiline terminal drafts deliberately

The terminal SHALL show the insertion point and distinguish `Ctrl+J` (insert newline) from `Enter` (the indicated send, save, queue or confirmation step) in multiline discussion drafts. Keep existing cancellation, confirmation, recovery and access rules. Text entry and modal prompts SHALL take precedence over ordinary shortcuts. In the separate Markdown editor, `Enter` inserts a line break rather than submitting work.

#### Scenario: Correct an earlier line before sending

- **WHEN** a reviewer types a comment or reply, inserts a newline with `Ctrl+J`, then uses `Ctrl+P` and `Ctrl+N` to move between lines and Left, Right and Backspace to edit around a combined character and a wide glyph
- **THEN** the caret stays visible across wraps, motion and deletion respect whole graphemes, Backspace at the start of a line removes the preceding newline and `Ctrl+U` clears the draft
- **AND** Up, Down, Home and End still scroll the discussion without editing; only deliberate submission posts the resulting Markdown with real newlines, never soft wraps

#### Scenario: Paste text rather than commands

- **WHEN** a reviewer inserts a bracketed paste containing multiple lines, shortcut letters and control characters at the caret
- **THEN** the paste is inert text, never a command, view change, confirmation or submission, and surrounding draft text is preserved
- **AND** `Enter` with optional confirmation enabled on an ordinary reply still requires a separate confirmation; `Esc` at that prompt returns to the draft

#### Scenario: Respect the original action and authority

- **WHEN** a reviewer switches views while composing private presentation feedback or a proposed replacement
- **THEN** presentation feedback, including replies, stays private and in memory unless the reviewer enabled encrypted local recovery for that draft; neither sending a review nor deciding a proposal can bypass its preview and confirmation
- **AND** a stale target or loss of access cannot be undone by switching back, substituting another target or retrying automatically

#### Scenario: Queue a reply from the keyboard

- **WHEN** a reviewer uses `r` on an eligible thread in an open presentation, writes two lines and chooses the indicated queue action with `Enter`
- **THEN** the terminal adds the reply to the private preview, not the shared discussion, even with optional confirmations disabled
- **AND** changing panes or cancelling an edit cannot turn the reply into an immediate post or retarget it to the newly selected thread

#### Scenario: Withdraw a message during a correction

- **WHEN** a reviewer inserts text in the middle of a multiline edit and another client withdraws the message while the discussion is hidden
- **THEN** returning cannot save the stale edit or reveal the withdrawn original through the composer or kept drafts; the reviewer's own unsent input remains recoverable within the same authorized session
