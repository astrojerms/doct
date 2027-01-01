## ADDED Requirements

### Requirement: Discuss whole objects in an HTML presentation

Doct SHALL admit whole visible figures, tables, and preformatted code with a unique valid `data-doct-artifact` ID as revision-bound objects. Authorized commenters SHALL be able to review them by touch and keyboard without affecting passage comments. Drafts SHALL stay private until sent. CLI feedback and bound MCP SHALL preserve kind, ID, quote, UTF-8 range, revision, and thread ID. This contract excludes SVG members, image regions, and authored code execution.

#### Scenario: Send a comment on the worker figure

- **GIVEN** a protected HTML report with a uniquely named, rendered figure in a disclosure
- **WHEN** a commenter queues a whole-figure comment using touch or keyboard and sends the review
- **THEN** the host receives the exact marked figure source, kind, ID, byte range and revision, and the thread is reachable through the browser and agent tools
- **AND** Show target expands the disclosure and returns to the figure

#### Scenario: Move a figure, then duplicate its ID

- **GIVEN** a discussion on a uniquely named figure
- **WHEN** the author moves that compatible figure to another location
- **THEN** the thread points to the new location without rewriting the original evidence
- **AND** an absent, incompatible, or duplicate ID leaves the same thread visible without a target placement

#### Scenario: Keep older readers from guessing a whole object

- **WHEN** an older reader opens a review with a visible whole HTML object discussion
- **THEN** it must not interpret or change that discussion as an ordinary text thread
- **AND** creating or reading an ordinary HTML text discussion alone does not require the newer review format
