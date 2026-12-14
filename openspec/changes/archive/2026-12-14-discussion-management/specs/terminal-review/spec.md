## MODIFIED Requirements

### Requirement: Follow and update threads

The terminal SHALL let reviewers cycle through visible threads, follow attached passages, read quotes, authors, messages, status and placement and, where permitted, reply to open threads, resolve and reopen. Use authenticated server identity and permissions. Local and open reviews SHALL use `--author`, then `DOCT_AUTHOR`, then a saved default, then `local`. Unplaced and deliberately unmarked threads SHALL remain readable without highlights.

#### Scenario: Discuss a highlight across clients

- **GIVEN** a browser reviewer highlighted a passage
- **WHEN** a terminal reviewer finds the thread with `[` or `]`, presses `r`, edits a UTF-8 reply containing spaces with Backspace, submits with Enter and presses `x`
- **THEN** the terminal shows the linked passage and the CLI reports the same thread ID, one reply and resolved status
- **AND** pressing `x` again reopens that discussion without changing its messages

#### Scenario: Keep a discussion after a deletion

- **WHEN** an editor removes the entire selected passage while the terminal is open
- **THEN** the terminal refreshes the document and shows the detached thread without highlighting unrelated text
- **AND** a reviewer can still read its messages and reply if it is open

#### Scenario: Join as a commenter

- **GIVEN** a trusted HTTPS origin and a token for a commenter named Jo
- **WHEN** a reviewer opens `doct tui URL --author Sam`, replies and tries to resolve the thread
- **THEN** the terminal identifies Jo and the commenter role, the saved reply is attributed to Jo and the thread remains open

#### Scenario: Lose the authenticated identity

- **GIVEN** an authenticated terminal session
- **WHEN** the server rejects the credentials or reports a different actor or role after reconnection
- **THEN** the terminal ends the review rather than continue to display its content or submit a previous draft under different authority

#### Scenario: Manage a terminal display preference

- **WHEN** a local reviewer sets a saved author from the keyboard, restarts, changes it and clears it
- **THEN** the TUI and CLI use the same default unless explicitly overridden and clearing restores the fallback
- **AND** neither the setting nor a matching name authorizes protected actions

## ADDED Requirements

### Requirement: Manage individual discussions from the keyboard

On a path or URL the terminal SHALL offer permitted keyboard actions on the selection: edit, **Delete comment** or **Delete reply**, **Remove highlight**, **Delete thread**, targeted undo, trash recovery and a copyable message link. Identify the target, explain retention and distinguish deletions from resolution. Allow cancellation without writing. Show edited state, modification time and editor separately from authorship and neutralize terminal controls.

#### Scenario: Change the second identical reply

- **WHEN** a reviewer selects the second of two identical replies, obtains its link and edits it
- **THEN** the copyable text identifies that reply by document, thread and message with a session base only for a URL
- **AND** the terminal shows the edit on that reply only, and deleting and restoring it leaves the opener and other reply intact

#### Scenario: Distinguish a mark from its thread

- **WHEN** a reviewer removes one overlapping mark, opens Delete thread, reads the warning identifying the thread and all affected messages and cancels
- **THEN** the unmarked thread remains accessible and the other mark survives
- **AND** confirming deletion separately hides the discussion until the reviewer restores it from trash, still unmarked

#### Scenario: Refresh during an edit or confirmation

- **GIVEN** a keyboard reviewer is editing or confirming a deletion
- **WHEN** another client changes the target without editing the source or the terminal reconnects after a missed change
- **THEN** the refreshed discussion reflects current visibility, mark and undo state without retargeting the pending action or silently replacing its guard
- **AND** stale intent cannot save, unsent edits remain recoverable within the same authorized session and external undo is visible on refresh

### Requirement: Separate irreversible local purge from recovery

Only on a path SHALL the terminal offer a content-free preview of the exact message history or deleted thread and descendants to be purged. Identify the stable target, warn about loss of undo and the continued existence of Git history, other branches, backups, archives, old exports and recipients' copies, then require a distinct irreversible confirmation bound to that scope and state.

#### Scenario: Reconsider after preview

- **WHEN** a reviewer cancels purge or someone restores the previewed target before confirmation
- **THEN** no payload is purged by that confirmation and another scope requires a fresh choice

#### Scenario: Limit purge to a trusted file

- **WHEN** a reviewer confirms the previewed local purge and reopens the review
- **THEN** the targeted recovery is unavailable and unrelated undo remains usable
- **AND** neither an open URL nor an authenticated editor session offers preview or purge
