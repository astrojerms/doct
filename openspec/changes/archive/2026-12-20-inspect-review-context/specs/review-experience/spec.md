## ADDED Requirements

### Requirement: Explain active identity and personal settings where they apply

The browser and terminal SHALL distinguish an unauthenticated display name from a signed-in account and explain the scope of personal settings and optional confirmations in context. Guidance SHALL NOT change effective identity, precedence, persistence, required confirmations, or what a protected session discloses.

#### Scenario: Tell a display name from a signed-in account

- **WHEN** a reviewer checks their identity in an open or protected review
- **THEN** open review identifies the display name as unauthenticated and explains where a saved name applies
- **AND** protected review identifies the signed-in account without exposing an editable local identity or changing any permissions

#### Scenario: Know what an optional prompt covers

- **WHEN** a browser reviewer opens Settings or a terminal reviewer consults settings guidance at a compact width
- **THEN** the browser explains that its local preferences save automatically for this address and status confirmation applies to resolve and reopen
- **AND** the terminal distinguishes in-session appearance from saved user defaults and identifies the enabled or disabled send-confirmation setting for ordinary comments and replies
- **AND** required destructive confirmations still apply

#### Scenario: Determine the effective CLI identity without a write

- **WHEN** a reviewer needs to inspect identity or select a live target in a script
- **THEN** the guidance distinguishes a supplied flag, the environment, the saved name returned by `doct author --json`, the local fallback, and the protected actor
- **AND** it distinguishes a live command target from workspace fragments and message links without changing accepted arguments or output
