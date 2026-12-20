## ADDED Requirements

### Requirement: Page through terminal review without losing your place

The ordinary terminal review SHALL use Page Up and Page Down to move by the current viewport in the focused document or discussion. During multiline composition, these keys SHALL instead move the caret by the draft viewport's display rows without editing, sending or retargeting the draft. Resizing or switching panes SHALL preserve the reading positions, selected thread, draft text and caret across reflow.

#### Scenario: Read both panes at a compact size

- **GIVEN** a document and a discussion with replies that each extend past the screen
- **WHEN** a reviewer pages down and back up in each focused pane, resizes between 52×16 and 80×24 and switches panes with Tab
- **THEN** paging moves in both directions, each pane retains its own place and the same thread remains selected
- **AND** paging doesn't modify the document or review records

#### Scenario: Edit a long reply across reflow

- **GIVEN** a reply draft containing hard line breaks and wrapped lines
- **WHEN** a reviewer pages in both directions through the draft and resizes or switches panes
- **THEN** the draft text, caret and target survive and text typed next goes at that caret
- **AND** paging, resizing and switching panes do not publish the draft

### Requirement: Discover terminal review controls and preferences

The ordinary review SHALL show paging, command palette and quit hints in compact normal mode, and draft-navigation hints during multiline composition, without relying on color. The existing command palette SHALL match `settings` and `preferences` as aliases for available preference actions without changing their labels, effects or eligibility.

#### Scenario: Find and apply a preference in monochrome

- **WHEN** a reviewer at 52×16 or 80×24 with `NO_COLOR` follows the command palette hint and searches for `settings`
- **THEN** the existing actionable view, density and theme choices appear and the reviewer can apply one without leaving the review
- **AND** quit and paging remain discoverable in normal mode and paging is discoverable in a multiline reply draft
