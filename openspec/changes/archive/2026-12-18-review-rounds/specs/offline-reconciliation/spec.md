## MODIFIED Requirements

### Requirement: Keep unsafe changes out of the choice list

Only authorized current content SHALL be offered for reconciliation. Preserve valid hub history, attribution, typed evidence, proposals, decisions and deliveries without downgrading the hub. Refuse inconsistent identity, unsafe history or unsupported offline operations without publishing even a partial result. Explain the blocked operation and how to retain the private work and proceed safely. Never expose removed or private content as an alternative or offer a force overwrite.

#### Scenario: Preserve hub decisions without replaying them

- **GIVEN** a pending suggestion and a request on a thread with an offline reply
- **WHEN** the hub records an answer and rejects the suggestion before reconnect
- **THEN** the answer, rejection and reply survive once with their original identities; the suggestion is neither reopened nor applied
- **AND** an address and an acceptance with its applied revision recorded on the hub survive unchanged, without the working copy's older version downgrading the hub

#### Scenario: Decline fabricated continuity

- **WHEN** an input reuses an ID for different additions, changes a message's parent or author, rewrites an artifact target or final decision, or loses required history
- **THEN** reconnect stops without treating the inconsistency as an ordinary choice, renumbering anything or changing either review

#### Scenario: Avoid stale disclosure

- **WHEN** an offline correction competes with a hub withdrawal or a new reply targets a discussion deleted or purged on the hub
- **THEN** neither preview nor attempted resolution reveals the removed content, publishes the stale work or restores even a hidden copy on the hub
- **AND** the reviewer can keep the existing private working copy without overwriting the hub

#### Scenario: Recover work outside the supported set

- **WHEN** the working copy introduces message management, mark removal, reattachment, undo, purge, requests, answers, address evidence, proposals, decisions or applied revisions, new agent or protected attribution or presentation deliveries
- **THEN** doct identifies the unsupported change without exposing private history and leaves both pairs intact
- **AND** it directs the reviewer to keep the private copy, check out the current hub separately, reapply supported edits there and perform any still-wanted special actions afresh on the authorized hub
