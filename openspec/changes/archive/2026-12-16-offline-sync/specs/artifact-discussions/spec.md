## ADDED Requirements

### Requirement: Revisit the selected artifact after reconnect

Sync SHALL preserve visible artifact targets, original source evidence and discussion identities independently of placement. Reopen against the reconciled Markdown using only the evidence available to that reader. Do not fetch, transfer or grant images, substitute a similar target or turn an unplaced artifact discussion into a text selection.

#### Scenario: Follow a moved drawing

- **GIVEN** a reviewer comments offline on one edge of a named diagram and another moves the drawing on the hub
- **WHEN** they synchronize and reopen both files
- **THEN** the same edge discussion points into the moved diagram with its original statement and reviewed revision intact
- **AND** duplicating the named diagram instead leaves the discussion ambiguous without choosing either drawing

#### Scenario: Reply without the pixels

- **GIVEN** a hub has two region discussions on the same image reference
- **WHEN** a reviewer takes the design offline without the image, replies to one region by thread ID and reconnects
- **THEN** the reply follows only that rectangle and both selections retain their original image evidence without reading an image file
- **AND** both remain unverified without a separate matching grant, even if a file of the same name exists beside the checkout
