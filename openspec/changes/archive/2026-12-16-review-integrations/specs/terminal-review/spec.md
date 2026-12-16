## MODIFIED Requirements

### Requirement: Keep terminal output and editor handoff safe

The terminal SHALL neutralize untrusted control sequences in document text, discussion, labels and diagnostics. `e` SHALL invoke the configured local editor at the relevant source line for paths only, without shell evaluation, and return control to the review even on editor failure. Vim discussion navigation remains a separate opt-in action. The handoff SHALL NOT pass discussion text, drafts, credentials or commands from a review to the editor.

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

#### Scenario: Return from a Vim discussion

- **GIVEN** a local terminal review with Vim configured as the external editor and the integration installed
- **WHEN** the reviewer presses `e`, explicitly opens the discussion in Vim, replies, returns to the passage and quits Vim
- **THEN** the terminal resumes on the original file and shows the new reply once without a Markdown save or checkpoint
