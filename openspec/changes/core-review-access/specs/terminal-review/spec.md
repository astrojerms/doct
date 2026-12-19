## ADDED Requirements

### Requirement: Warn before quitting with an unrecoverable draft

The terminal SHALL distinguish recoverable ordinary comment and reply drafts
from drafts kept only in memory. A keyboard exit that would lose nonempty,
unrecoverable input SHALL require explicit confirmation. Canceling SHALL
resume the same draft without changing its target, text, or insertion point.
Do not relax storage checks or write discussion on exit.

#### Scenario: Cancel or confirm loss of a memory-only draft

- **GIVEN** an unfinished ordinary comment or reply in a terminal without usable draft storage
- **WHEN** the reviewer presses Ctrl+C
- **THEN** the terminal warns that exiting discards the draft and lets the reviewer return to it unchanged or explicitly discard it and exit
- **AND** keyboard help does not promise recovery in this state

#### Scenario: Exit with nothing to lose

- **WHEN** the reviewer exits with an empty draft or exits with a durably saved ordinary draft
- **THEN** the terminal exits without a discard prompt
- **AND** the durably saved draft is available through existing recovery for that review and reviewer
