## ADDED Requirements

### Requirement: Compare and confirm a browser reattachment choice

The reattachment preview SHALL present each candidate context as a choice. Choosing a candidate SHALL NOT write. The editor SHALL explicitly confirm one choice to use the existing guarded reattachment operation. The preview SHALL keep Cancel and confirmation reachable while its content scrolls.

#### Scenario: Change selection or cancel

- **WHEN** an editor chooses one candidate, chooses another, or cancels the preview
- **THEN** the browser has not changed the thread or its mark
- **AND** changing pages clears the previous choice and canceling restores focus to the opener when available

#### Scenario: Confirm an exact match on a narrow screen

- **GIVEN** a keyboard user reviews two matches, one with no rendered highlight
- **WHEN** the user selects the source-only match and confirms
- **THEN** the preview identifies the source-only consequence before the write
- **AND** the existing revision and thread guards protect the chosen source range
