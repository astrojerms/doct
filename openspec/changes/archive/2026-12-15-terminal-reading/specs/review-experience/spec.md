## ADDED Requirements

### Requirement: Adjust terminal reading without changing the review

The terminal SHALL offer density, theme and view controls in the `:` command palette and explain the keys in `?` help. The optional `density` in personal `settings.json` accepts only `automatic`, `comfortable` or `compact`. In-session choices SHALL NOT rewrite settings or change review data.

#### Scenario: Start without a profile

- **WHEN** a reader opens a Markdown file with no settings or sidecar
- **THEN** the terminal starts in rendered Review with automatic width and density and the system theme, respecting the terminal's foreground and background
- **AND** automatic density uses comfortable spacing with room and compact spacing in a small window, without creating a review

#### Scenario: Compare settings on the same selection

- **GIVEN** saved reading width, theme, resolved visibility and confirmation preferences with no density specified
- **WHEN** the reader selects a passage and uses the palette to cycle density and light, dark and system appearance
- **THEN** the active choices are identifiable, explicit density survives resizing and the same selection remains actionable on return to the document
- **AND** reopening uses the saved settings, defaulting only missing density to automatic; an invalid density is a settings error

### Requirement: Keep the passage and conversation through terminal view changes

`Ctrl+L` SHALL cycle Review, Focus, Reader and back to Review while reading, selecting or composing. `Tab` SHALL switch active panes in Review, including when collapsed, and switch between Reader and Focus otherwise. Indicate the view, visible focus and how to return. Changing layout alone SHALL NOT acknowledge unread messages or move a pending action.

#### Scenario: Leave a selection and come back

- **WHEN** a reviewer selects a repeated phrase in reverse, switches to the discussion, cycles views and returns to the document on the same revision
- **THEN** the cursor and fixed endpoint still identify the same occurrence and the reviewer can extend the selection in the original direction or comment on it

#### Scenario: Reopen a collapsed discussion while typing

- **GIVEN** a multiline reply with the caret in the middle of a line
- **WHEN** the reviewer cycles all views, narrows Review to one pane, uses `Tab` to hide and reopen the discussion, receives another reply and widens the window
- **THEN** the original passage, thread and reading position remain reachable, the incoming reply appears once and the composer keeps its text, insertion point and original target
- **AND** typing continues in the editor, not as commands against the visible pane; no switch sends, queues or cancels work

### Requirement: Read terminal conversations before inspecting IDs

The terminal SHALL distinguish the quote, status, placement and successive messages without requiring color or displaying technical identifiers in the ordinary conversation. Show each message's author and creation time separately from edit attribution, withdrawal and review outcomes. Keep exact identities available for inspection and guarded actions.

#### Scenario: Identify the second reply

- **WHEN** a reader follows a marked passage with two similar replies from different authors at different times and one reply has been edited
- **THEN** the discussion shows who wrote each reply and when, and which was edited, without using IDs as labels
- **AND** `m` opens details, `n` and `p` distinguish the actual messages by full thread and message IDs and timestamps, and `Esc` returns to the same thread and pane

#### Scenario: Inspect a highlight without write permission

- **WHEN** a protected reader selects a highlight with no messages and opens details with `m` or the palette
- **THEN** the full thread ID is readable even in a narrow window, without a fabricated message, a write action or access to private history

### Requirement: Edit multiline terminal drafts deliberately

The terminal SHALL show the insertion point and distinguish `Ctrl+J` (insert newline) from `Enter` (the indicated send, save, queue or confirmation step) in multiline editors. Keep existing cancellation, confirmation, recovery and access rules. Text entry and modal prompts SHALL take precedence over ordinary shortcuts.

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
