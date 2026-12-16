## ADDED Requirements

### Requirement: Limit presence to the active live document

Workspace browser and terminal clients SHALL offer presence only within a selected, authorized live document. Never disclose names, counts or participation through the tree, search, inbox, links or inaccessible documents. On switching away, leave the old document's presence, clear its list and ignore late results. Neither opening nor returning to a document joins it.

#### Scenario: Switch between matching documents

- **GIVEN** A and B with identical source and different joined participants
- **WHEN** a reviewer joined to A follows a link to B while A's list is in flight
- **THEN** A's reply cannot populate B, A stops renewing and the reviewer must join B explicitly to see only B's participants
- **AND** returning through recent documents does not rejoin A

#### Scenario: Lose one binding

- **WHEN** a joined document becomes inaccessible or its review ID no longer matches the workspace
- **THEN** its list disappears and access to presence fails without revealing a replacement or affecting other authorized documents
- **AND** a request outside the caller's document grants reveals no more about participants than a nonexistent document would
