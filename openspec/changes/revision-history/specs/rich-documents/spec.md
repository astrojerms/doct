## ADDED Requirements

### Requirement: Compare visual designs offline

A standalone HTML comparison SHALL show the two selected designs with their own supported drawings, source and captured images. Identify additions, removals, changes and unavailable evidence without guessing a match. Keep descriptions and source accessible when graphics fail. Apply the same passive, bounded preview rules on each side. Terminal comparisons SHALL identify visual changes through source and image evidence without requiring graphics.

#### Scenario: Review a rerouted diagram

- **GIVEN** a named flowchart with two steps labeled Run
- **WHEN** the author redirects a branch from one step to the other and a reviewer opens the comparison offline
- **THEN** the two drawings show the distinct destinations, and the reader can inspect the corresponding old and new statements by keyboard
- **AND** the terminal identifies the changed connection even though the displayed labels match

#### Scenario: Compare different images under the same name

- **GIVEN** two checkpoints of identical Markdown captured different versions of the referenced panel image
- **WHEN** the reviewer removes the working image and compares those checkpoints
- **THEN** the browser still shows the two distinct panels and the terminal identifies which image changed despite no source difference
- **AND** a third checkpoint without that image shows it as unavailable rather than borrowing either panel or treating missing evidence as unchanged bytes

#### Scenario: Read a broken revision safely

- **WHEN** one side replaces a valid drawing with unsupported directives, hostile markup and a remote image reference
- **THEN** the good drawing remains readable, the unsupported diagram appears as source and opening the report runs no supplied code or external requests
