## ADDED Requirements

### Requirement: Use exactly one configured workspace store

Workspace reviews SHALL use `PATH.doct.json` by default or `.doct/reviews/KEY.doct.json` under the root with `storage: "project"`. `KEY` is the lowercase hex SHA-256 digest of the exact case-sensitive document ID. Use the same stem with `.doct.txn` for recovery. Check both locations. Require one initialized review with the configured ID in the selected store. Preserve review format and upgrade rules.

#### Scenario: Keep equal basenames and equal content distinct

- **GIVEN** two sources named `notes.md` with identical bytes, different IDs and independent discussions in project storage
- **WHEN** a reviewer replies to a thread in one and reads both again
- **THEN** only the selected review changes, in its own project file, without an adjacent review or source edit
- **AND** moving its source and updating only the configured path with the same ID preserves the discussion on reopen

#### Scenario: Refuse split histories

- **WHEN** the configured review is absent, unreadable, malformed, too large, for a different document or present in both locations, even byte-identically
- **THEN** ordinary workspace operations cannot expose or update that document, create a review or choose a copy by age
- **AND** a local owner can diagnose the storage problem without a remote caller learning private paths

### Requirement: Move a review without rewriting its history

`doct workspace ROOT migrate ID --to project|adjacent` SHALL be local and match the configured destination, which need not exist. Under ordered directory locks validate source, binding, review ID, both locations and absence of pending transactions. Publish a private copy exclusively and durably. Recheck both copies before removing the unchanged original. Never overwrite conflicting data or edit source, JSON or configuration.

#### Scenario: Move out and back

- **GIVEN** several adjacent reviews, including one with retained history, a typed request and a pending proposal
- **WHEN** the owner sets project storage, migrates each ID, sets adjacent storage again and migrates each back
- **THEN** each move preserves every review byte, source byte and ID, touches no other review and leaves only the intended copy after success
- **AND** the existing Git driver can merge independent contributions and refuse conflicting histories in project storage, and single-file review and sharing work again in adjacent storage

#### Scenario: Resume at a safe boundary

- **WHEN** the destination already contains the same valid bytes as the original after interrupted publication
- **THEN** another explicit move can verify both and finish removing just the original
- **AND** if only the valid destination remains, repeating the move succeeds without rewriting it

#### Scenario: Never choose between conflicting copies

- **WHEN** a move finds no review, different bytes in the two locations, a wrong ID, invalid or unsafe input, either transaction marker, a changed binding or a direction contrary to configuration
- **THEN** it fails without replacing or deleting either copy or disturbing pending recovery
- **AND** an interrupted or competing publication cannot remove the last verified copy or replace a newly arrived destination

### Requirement: Serialize workspace decisions and preserve recovery

Workspace writes and moves SHALL share locks with adjacent writers. Lock distinct directories once in stable order. Recheck ID, bindings, authority and preconditions under lock. Validate size and format of inputs and outputs before publication. Stage privately in each destination directory, preserve source permissions and replace atomically per file. Only explicit exact acceptance may edit source. Retain journal and verified recovery rules across directories.

#### Scenario: Coordinate writers across locations

- **WHEN** two replies race or a move races a cooperating update
- **THEN** successful contributions survive exactly once in the authoritative history, or a stale operation fails without creating a competing review
- **AND** if the proposed review or replacement source would exceed workspace limits, neither file changes

#### Scenario: Lose authority around acceptance

- **WHEN** permission or the inspected target changes before committing an acceptance
- **THEN** the stale action cannot publish an edit
- **AND** once source publication commits the decision, subsequent login expiry does not prevent recording it in the selected review or entitle the expired caller to the result

#### Scenario: Recover only a proven acceptance

- **GIVEN** source publication succeeded but recording the decision in project storage was interrupted
- **WHEN** another operation attempts an unrelated mutation or migration
- **THEN** it cannot alter the review, move it or discard the journal
- **AND** an authorized retry of the same acceptance with verified files and journal finishes without changing source twice; corrupted, conflicting or alternate-location evidence cannot authorize recovery
