## MODIFIED Requirements

### Requirement: Ask a named reviewer about one passage

An authorized reviewer SHALL be able to request a review on an open attached text discussion. Append a discussion message with a nonblank question as its body, a stable message ID as the request ID and `request` metadata containing `to`, `revision`, UTF-8 byte `start` and exact `quote` from the current placement. Use case-sensitive assignment handles. Keep the request distinct from assignment, mention, ordinary reply, thread resolution and proposal status. None of these grants permission.

#### Scenario: Address a question without routing by prose

- **GIVEN** a discussion assigned to `lee` with a mention of `@sam` and a pending suggestion
- **WHEN** an editor requests evidence from `sam` about the second of two identical passages
- **THEN** the new message identifies Sam's handle, that occurrence's exact start and quote and the source revision
- **AND** the earlier mention was not a request, the assignment remains Lee's and neither the proposal nor source changes

#### Scenario: Decline an uncertain question

- **WHEN** a caller supplies a blank question, invalid recipient, stale revision or a hidden, missing, resolved, ambiguous or detached thread
- **THEN** the request fails without adding a message, initializing a review or changing either file

#### Scenario: Discuss a target without requesting a source decision

- **GIVEN** an editor assigns a discussion about a diagram node to `sam` and mentions `@lee`
- **WHEN** Sam follows the inbox entry and Lee follows the notification after the node disappears
- **THEN** both reach the original unplaced discussion and can reply there with comment permission
- **AND** neither client offers a passage request on that thread and even a guarded request while the node was attached would be refused
