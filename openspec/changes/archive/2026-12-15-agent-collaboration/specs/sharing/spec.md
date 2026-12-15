## ADDED Requirements

### Requirement: Preserve review requests without manufacturing decisions

Git merge SHALL preserve valid request and response annotations by message identity, retain the required review version and reject conflicting outcomes or rewrites of immutable evidence. Sharing with discussion SHALL retain current review relationships without reintroducing stripped recovery data or granting access to the original session.

#### Scenario: Extend an older review on two branches

- **GIVEN** an older common review, one branch adding a request and its response and another adding an ordinary reply
- **WHEN** the driver reconciles the branches in either order
- **THEN** the valid version 3 result preserves the original document ID, the request before its response, the outcome and the independent reply exactly once
- **AND** merging a shared response present on both branches does not duplicate it

#### Scenario: Refuse competing answers

- **GIVEN** a base request and two branches each adding a different response to it, even if both report completion
- **WHEN** either side is chosen as the merge destination
- **THEN** the driver reports a conflict without replacing any input or selecting a winner by timestamp
- **AND** rewriting the recipient, reviewed revision, request reference or outcome of an existing message also fails, even if both branches agree on the rewrite

#### Scenario: Share only current evidence

- **GIVEN** a review with a visible request and answer, superseded text, withdrawn messages and a hidden thread
- **WHEN** a reviewer packs it with discussions and another unpacks and inspects it
- **THEN** visible identities, revision and outcome survive, but no retained body, undo payload, access credential or private notification history travels with it
- **AND** the recipient cannot append a second answer to an already answered request or revive stripped text by merging an otherwise compatible earlier copy

#### Scenario: Recognize evidence in a reading copy

- **WHEN** a reviewer exports a standalone HTML copy with discussions including a request, agent answer and proposed replacement
- **THEN** the visible question, outcome and agent attribution remain distinguishable in passive content without live actions, private history or credentials
- **AND** exporting without discussions omits that data
