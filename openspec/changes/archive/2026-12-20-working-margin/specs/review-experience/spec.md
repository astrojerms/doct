## ADDED Requirements

### Requirement: Keep reading primary in the browser and terminal

The browser and terminal reader SHALL distinguish document, active discussion, and surrounding controls. The current thread and draft safety SHALL remain understandable without color. Changing viewport, theme, or pane SHALL NOT change the source target or private draft.

#### Scenario: Follow a passage in a compact review

- **WHEN** a reviewer follows a marked passage, opens its discussion, and changes viewport or pane
- **THEN** the same thread and its draft remain available and existing keyboard paths still work
- **AND** document content, thread status, and draft state remain distinct with or without color
