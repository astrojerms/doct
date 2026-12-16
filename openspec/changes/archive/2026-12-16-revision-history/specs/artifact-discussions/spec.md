## ADDED Requirements

### Requirement: Compare today's discussions across designs

Terminal and standalone HTML comparisons SHALL identify each currently visible discussion and show its placement independently on both sides. Distinguish moved and unchanged placements, lost and regained targets, ambiguity and detachment. Show a source range only where attached and explain uncertain placement. Use the current selection, not a guessed correspondence between revisions. Never restore marks or infer past discussion state.

#### Scenario: Separate a move from a missing target

- **GIVEN** discussions of a paragraph, a node and an edge in a named drawing
- **WHEN** a reviewer compares a design with one that moves the intact paragraph, reorders the node statement and removes the edge
- **THEN** both views distinguish the two moves from the detached edge and reversing the comparison shows the edge regaining placement
- **AND** duplicating the named drawing instead shows ambiguity, not a move to the first copy

#### Scenario: Compare one reference and two kinds of evidence

- **GIVEN** a discussion on an image reference and one on a verified region of that image
- **WHEN** the same Markdown is compared with different image bytes on the second side
- **THEN** the reference stays attached while the region loses placement with an image mismatch, distinct from missing evidence
- **AND** a restore preview checks the proposed Markdown against the available current images, not the checkpoint's historical pixels

#### Scenario: Use only the review visible today

- **WHEN** a reviewer compares two older designs after a discussion is resolved and unmarked, another is deleted and a new question is posted
- **THEN** the resolved and new discussions are identifiable on both sides even where unplaced, no removed mark returns and the deleted discussion is absent
- **AND** the report does not suggest that the new question existed when either design was saved
