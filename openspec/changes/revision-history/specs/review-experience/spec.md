## MODIFIED Requirements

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
- **THEN** private feedback remains memory-only and separate from immediate replies, and neither sending a review nor deciding a proposal can bypass its preview and confirmation
- **AND** a stale target or loss of access cannot be undone by switching back, substituting another target or retrying automatically

#### Scenario: Withdraw a message during a correction

- **WHEN** a reviewer inserts text in the middle of a multiline edit and another client withdraws the message while the discussion is hidden
- **THEN** returning cannot save the stale edit or reveal the withdrawn original through the composer or kept drafts; the reviewer's own unsent input remains recoverable within the same authorized session

## ADDED Requirements

### Requirement: Read a comparison before choosing what to do

The terminal and standalone browser comparison SHALL identify both sides in the chosen order, distinguish additions and removals without color alone and show where prose and diagram source changed. Make long changes reachable by keyboard. Distinguish the current review's placement on each side from historical discussion. Explain how to inspect either source and continue locally without treating comparison as permission to restore.

#### Scenario: Read the change in either direction

- **WHEN** a reviewer compares two checkpoints in a terminal and opens the corresponding HTML offline in a narrow browser
- **THEN** both show the same paragraph replacement and changed arrow in context, including the end of a long statement
- **AND** reversing the choices reverses the additions and removals and the reader can identify which version to open next

#### Scenario: Reconsider a restore

- **GIVEN** a reviewer has disabled optional confirmations and previewed an earlier design
- **WHEN** the reviewer stops at the preview or cancels instead of explicitly confirming
- **THEN** the source, discussion and history remain unchanged
- **AND** the preview distinguishes replacing Markdown from recovering an image or undoing review decisions

#### Scenario: Review a stale restore

- **WHEN** an external save prevents a previewed restore
- **THEN** the refusal tells the reviewer how to compare the current file with the intended checkpoint and obtain a fresh preview for that file
- **AND** merely inspecting the differences cannot confirm the restore
