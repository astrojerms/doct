## ADDED Requirements

### Requirement: Carry address evidence and applied results without verifying them

Git merge SHALL preserve address messages by message identity as immutable typed evidence. Treat each suggestion's `status` and `applied_revision` as one decision, separate from its immutable proposal. Retain v7 when either input requires it and never downgrade a result that adds new evidence. Sharing with discussions and reading copies SHALL keep visible address and decision evidence as passive, unverified claims. Never include guards, private review passes or other revisions.

#### Scenario: Merge independent reports and decisions

- **GIVEN** a v6 base with a pending suggestion, one branch adding an address linked to it and another accepting it with its applied revision
- **WHEN** the driver merges in either order
- **THEN** the v7 result contains the address once and the acceptance with its applied revision, the proposal's own target unchanged and no source edit
- **AND** the same inputs produce the same ordering

#### Scenario: Refuse to rewrite or upgrade a decision

- **WHEN** branches decide one suggestion differently, record different applied revisions, add an applied revision to a base acceptance that lacked one, or rewrite an existing address's target, digest, revision or link, even identically on both sides
- **THEN** the driver conflicts without replacing any input or choosing by timestamp
- **AND** a pre-v7 copy that lacks the address or applied revision cannot remove them, and a stripped or purged copy cannot reintroduce removed bodies

#### Scenario: Share and read a report as a report

- **WHEN** a reviewer packs with discussions or exports a reading copy of a review with a current address, a stale address and a legacy acceptance
- **THEN** the recipient sees the visible addresses, their targets' messages and decisions labeled as reported addressed, stale, applied at a revision or accepted with result unknown, without live actions
- **AND** neither the package nor the HTML contains guards, withdrawn or hidden bodies, pass records, comparison history or credentials, the HTML omits feedback digests, and exporting or packing without discussions omits all of it
