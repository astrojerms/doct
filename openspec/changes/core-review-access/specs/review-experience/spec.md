## ADDED Requirements

### Requirement: Comment on an exact browser search match by keyboard

An authorized reviewer SHALL be able to compose on a mapped source match
in both an ordinary browser review and a presentation accepting feedback.
The action SHALL preserve the exact selected occurrence and existing write
checks. Canceling SHALL leave usable focus at the reviewed context.

#### Scenario: Start a comment on a repeated passage

- **WHEN** a reviewer navigates by keyboard to a mapped match and chooses Comment on match
- **THEN** the composer opens on the exact reviewed occurrence
- **AND** Post writes the ordinary comment once, while Queue in a presentation shares nothing until an explicit send

#### Scenario: Cancel after the source match is redrawn

- **WHEN** the reviewer opens a match composer and switches from comparison to full view without editing the source
- **THEN** canceling restores the exact match's reading context even if the browser showed it in a source excerpt before the switch

### Requirement: Recover from a first browser read failure in context

A failed first document read SHALL replace the loading indication in the
reading area with a visible failure and an accessible retry action. Manual
and automatic retry SHALL share the existing read path. Access failures that
require sign-in or leaving an unavailable workspace retain those paths.

#### Scenario: Retry a temporary read failure

- **WHEN** the first document read returns a temporary failure
- **THEN** the reading area explains that the document could not load and offers retry
- **AND** manual retry or automatic recovery replaces the failure with the document without reloading the page
