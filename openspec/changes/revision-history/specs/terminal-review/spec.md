## ADDED Requirements

### Requirement: Correct local Markdown from the keyboard

`doct edit PATH` SHALL open a keyboard source editor for a trusted local Markdown review, not a rendered view or message composer. Identify the file, insertion point and unsaved state. Explain how to move, edit, compare, save and quit. Preserve untouched bytes, including line endings. Keep pasted text inert and terminal output safe. Only an explicit save may publish edits. Require deliberate discard before abandoning unsaved work.

#### Scenario: Correct a paragraph and reopen it elsewhere

- **GIVEN** a reviewed file with tabs, CRLF, accented text, a wide glyph and no final newline
- **WHEN** the author moves to a later paragraph, corrects one word, compares the draft with the starting source and saves
- **THEN** an external editor sees only that replacement, with no review markers or other formatting changes
- **AND** the author can save there and return to the current Markdown and discussion in `doct tui`

#### Scenario: Insert real lines in a small window

- **WHEN** an author inserts a line with Enter, pastes multiline text containing shortcut keys and terminal escapes, resizes and backspaces over a combined character
- **THEN** the caret remains reachable, the character is removed as a unit and neither wrapping nor paste executes commands or saves the draft
- **AND** comparing and returning preserves the draft, including the real line breaks but no display wraps

#### Scenario: Keep or abandon a draft without saving

- **WHEN** an author starts to quit with unsaved changes and cancels the discard
- **THEN** editing can continue at the draft and deliberately discarding it later leaves the file, review and checkpoints untouched

#### Scenario: Choose the right editor

- **WHEN** the author requests a URL, redirects the interactive editor through a pipe or supplies incomplete message-edit arguments
- **THEN** the command explains the problem without opening a source editor or changing either file
- **AND** a complete message edit still changes only the message and `e` in local terminal review still hands off to the external editor

### Requirement: Compare a conflicting draft without losing it

A refused save SHALL keep unsaved Markdown available in the editor. For a newer file in the same review, let the author compare the draft with the new disk contents, return to the draft or deliberately restart from the newer source. Never retry, silently change the save base or offer a blind overwrite. Explain how to proceed if comparison or reload is unavailable.

#### Scenario: Another editor saves first

- **GIVEN** the author changes a diagram in doct and another editor rewrites a paragraph before save
- **WHEN** saving fails and the author compares disk and draft
- **THEN** the changes to both the paragraph and diagram are visible with their sides identified and leaving comparison preserves the draft
- **AND** after explicitly discarding the draft and reloading, the author can reapply the diagram edit and save without losing the new paragraph

#### Scenario: Lose access during conflict review

- **WHEN** a file becomes unavailable or the review is replaced before the author can reload
- **THEN** the editor explains why it cannot continue against that target and neither discards the draft nor applies it to another review
