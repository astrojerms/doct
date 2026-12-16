## ADDED Requirements

### Requirement: Keep terminal previews independent of discussion targets

A terminal drawing, thumbnail or fallback SHALL NOT change artifact discovery, placement or the selection sent with a comment. Identify the chosen object or member by its typed target and show its own source evidence. Neither visual position nor generated text supplies a source endpoint. A preview is neither necessary nor sufficient to verify a region.

#### Scenario: Discuss the second check and its incoming arrow

- **GIVEN** the queue example with two steps labeled Check in `verify`
- **WHEN** a reviewer uses `Y` to discuss `B` and the `compare` edge, then opens the source with `t` and selects the second `Check` as text
- **THEN** the browser, terminal and source-only clients distinguish node `B`, the arrow from `A` to `B` and the exact second source occurrence even though all three refer to one line
- **AND** neither a generated Check label nor the drawn arrow can be selected as a text boundary

#### Scenario: Change the view without changing the choice

- **GIVEN** a presentation with two messages between Worker and Queue and a private comment on the second message
- **WHEN** the terminal switches between drawing and source and resizes until the drawing no longer fits
- **THEN** the same participant and message choices remain available even in a layout fallback, with no new targets from repeated labels or lifelines
- **AND** sending the queue delivers the selected second message and its original statement, not the first message or the whole diagram

#### Scenario: Verify the panel rather than the thumbnail

- **GIVEN** the queue panel admitted with `--asset img/queue.svg` and a region discussion at `7000,3000,3000,3000`
- **WHEN** a reviewer resizes the thumbnail, disables previews and inspects the region again
- **THEN** the same original image digest and rectangle in basis points remain verified and available for discussion, independent of cell dimensions
- **AND** reopening without evidence leaves the region unverified and unavailable for new selection, but the reviewer can still discuss the reference and reply to the open region thread where permitted
