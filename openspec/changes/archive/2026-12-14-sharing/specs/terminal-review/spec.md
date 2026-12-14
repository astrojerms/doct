## MODIFIED Requirements

### Requirement: Follow and update threads

The terminal SHALL let reviewers cycle through threads, follow attached passages, read quotes, authors, messages, status and placement and, where permitted, reply to open threads, resolve and reopen. Use the existing review operations and the server's identity and permissions when authenticated. Local and open reviews SHALL use `--author`, then `DOCT_AUTHOR`, then `local`. Unplaced threads SHALL remain readable without a guessed highlight.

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
