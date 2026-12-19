## ADDED Requirements

### Requirement: Deliver a design answer in its original submission

The `present --wait` and `resume --wait` streams, `doct feedback` and local `--review` MCP `feedback` SHALL project a visible submitted answer as a `comments` entry with `answer`, `current_revision` and `location` in addition to the usual opener fields. Use the same `stale` test as `questions`. Keep the reviewed revision on the event. Never copy an opener's answer onto a reply.

#### Scenario: Replay a mixed submission

- **GIVEN** a reviewer sends an answer without explanation, a reply, a passage comment and a cover note together
- **WHEN** the host waits, polls and replays that presentation with equivalent access and unchanged evidence
- **THEN** all identify one submission and cursor with the note, the answer first in `comments` with its readable body, exact fence and opener IDs, the reply at `index: 1` and the passage comment second in `comments`
- **AND** human output distinguishes the typed choice from its editable body, the reply and the passage comment in that order, without interpreting supplied control characters

#### Scenario: Reopen and replay after the discussion changes

- **WHEN** the host promotes or resumes a review with a submitted answer, then polls after a correction and a source change
- **THEN** the same event retains the original choice, range, quote and reviewed revision with only the latest visible body, current placement and `stale: true`
- **WHEN** the opener is withdrawn or the discussion hidden, then restored or purged
- **THEN** replay omits the entire invisible item, recomputes visible reply indices and retains the submission and shared note even if no items remain; a separately visible submitted reply survives opener withdrawal
- **AND** restoration returns only visible items to their relative positions, purge cannot revive an answer, and none of these actions advances delivery or changes finish
