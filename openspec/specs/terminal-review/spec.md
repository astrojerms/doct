# terminal-review Specification

## Purpose

Let reviewers navigate Markdown and manage messages, highlights and threads from the keyboard, offline or in a live session. Keep the discussion current, guard drafts and confirmations against stale submissions and respect protected identities. Reserve irreversible purge for a local path.

## Requirements

### Requirement: Review a path or session from the keyboard

`doct tui PATH|URL [--author NAME]` SHALL open an interactive review of one local Markdown file without a server or of one HTTP or HTTPS session. It SHALL show the document and discussion in separate panes, identify the document, view mode and focus, and provide keyboard help and a way to quit. Opening and navigating SHALL NOT modify either file or initialize a review.

#### Scenario: Read locally before commenting

- **GIVEN** a local `plan.md` without a sidecar
- **WHEN** a reader opens `doct tui plan.md`, uses `?` for help, navigates the rendered text, switches to raw source with `t` and quits with `q` in normal mode
- **THEN** the raw view exposes the Markdown syntax and the reader returns to the shell with `plan.md` unchanged and no sidecar

#### Scenario: Reserve interactive output for a terminal

- **WHEN** a user redirects the input or output of `doct tui plan.md` to a pipe
- **THEN** the command reports that a terminal is required and exits unsuccessfully without emitting an interactive display

#### Scenario: Follow a discussion in a smaller window

- **GIVEN** a live review with a document and discussion longer than the screen
- **WHEN** a reviewer opens the session URL in the terminal, changes the window size and uses `Tab` to focus and scroll the discussion
- **THEN** the reviewer can read later messages and return focus to the document without restarting the review

### Requirement: Select exact Markdown through terminal cells

The terminal SHALL support visual selection with `v` in both views. It SHALL include both endpoint cells in either direction, use the exact source bytes between their outer boundaries on the displayed revision and supply the zero-based byte start. It SHALL distinguish grapheme clusters and tabs from screen columns and decline uncertain boundaries rather than rounding or searching for similar text.

#### Scenario: Pick the second occurrence in reverse

- **GIVEN** the source `é go *go*`
- **WHEN** the reader selects from the last rendered `o` back to its `g`, presses `c`, types a question and presses Enter
- **THEN** the new thread quotes `go` at byte 7, not the first occurrence or the surrounding emphasis markers
- **AND** the question appears on the selected occurrence under the configured display author

#### Scenario: Cross a wrap and a real line ending

- **GIVEN** a passage with a wide glyph, a combining sequence, a tab, emphasis and a CRLF line ending
- **WHEN** a reviewer selects across those elements and a soft wrap and presses `H`
- **THEN** the open highlight has no messages and its exact quote includes the tab, intervening syntax and CRLF but no extra newline at the wrap
- **AND** movement over a wide glyph or combining sequence does not select a partial grapheme

#### Scenario: Reject a decoration as a boundary

- **WHEN** a selection endpoint has no reliable source mapping, such as a generated list marker
- **THEN** the terminal does not create a thread at a guessed location
- **AND** the reader can switch to raw mode to select source syntax directly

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

### Requirement: Recover fresh state without replaying stale intent

The terminal SHALL refresh after local file or review changes and after live notifications and reconnection. Each write SHALL use the displayed Markdown revision and, for a URL, the displayed server instance. A stale target or submission error SHALL NOT silently lose the draft or retarget it. The client SHALL NOT automatically retry a mutation.

#### Scenario: Receive a reply while composing

- **GIVEN** a terminal reviewer is drafting a reply
- **WHEN** a CLI user replies to the same thread without editing the Markdown
- **THEN** the new message appears once and the unsent text remains available for the original thread

#### Scenario: Edit the document during a comment

- **WHEN** a local editor changes the Markdown while a reviewer drafts a comment, even if the selected words still occur
- **THEN** the terminal does not post the comment against the new revision using the old selection
- **AND** the reviewer can recover the text after explicitly selecting a passage again

#### Scenario: A replacement server serves identical text

- **GIVEN** a reviewer has a draft and the server restarts at the same URL with byte-identical Markdown
- **WHEN** the terminal reconnects
- **THEN** it refreshes the current review including changes missed during the interruption
- **AND** posting the preserved draft requires explicitly choosing the target again even though the Markdown revision matches

#### Scenario: Lose a response after posting

- **WHEN** the server saves a reply but the connection fails before the terminal receives confirmation
- **THEN** the terminal reports the failure and keeps the text available without submitting it again on reconnect

### Requirement: Keep terminal output and editor handoff safe

The terminal SHALL neutralize untrusted control sequences in document text, discussion, labels and diagnostics. `e` SHALL invoke the configured local editor at the relevant source line for paths only, without shell evaluation, and return control to the review even on editor failure.

#### Scenario: Display untrusted data

- **WHEN** Markdown, a filename, a message, an author or a server error contains a terminal escape sequence
- **THEN** displaying it in the terminal does not execute that sequence, including in raw mode

#### Scenario: Edit a local passage

- **GIVEN** a local path containing spaces and an editor accepting `+LINE` and a file argument
- **WHEN** a reviewer presses `e` at a passage, saves an edit and exits the editor
- **THEN** the editor receives the passage's source line and the path as one file argument and the terminal shows the changed document

#### Scenario: Decline remote editing and recover from failure

- **WHEN** a reviewer presses `e` for a URL or the configured local editor fails to start
- **THEN** the terminal indicates the problem and remains usable without opening a server-supplied path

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
