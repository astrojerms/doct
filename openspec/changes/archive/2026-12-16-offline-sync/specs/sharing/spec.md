## ADDED Requirements

### Requirement: Take only an authorized working copy

Checkout and reconnect SHALL exchange only the selected Markdown and current shareable review with the evidence needed to reconcile it. Keep private recovery, source history, assets, credentials, drafts and personal state out of the exchange. Keep checkout evidence private and separate from ordinary sharing. Explain the trust required for plaintext copies, including earlier visible content that later withdrawal, purge or revocation cannot recall.

#### Scenario: Leave private data behind

- **GIVEN** a review with edited messages, withdrawals, a hidden thread, protected contributions, a private draft and illustrated checkpoints
- **WHEN** the owner inspects a new checkout including its private starting state
- **THEN** the visible review retains stable identities, attribution and current bodies but no superseded or hidden payloads, undo access to the originals, drafts, credentials, saved versions or image files
- **AND** the hub still has its own undo choices and the reviewer knows to protect the entire working directory

#### Scenario: Keep sync separate from ordinary sharing

- **WHEN** the reviewer packs a checkout with discussions or exports a reading copy
- **THEN** neither output includes the hub binding, comparison base, deferred choice or pending recovery data
- **AND** an unpacked review is not a checkout and a matching document ID alone cannot authorize reconnect

#### Scenario: Keep file trust distinct from session roles

- **WHEN** a reviewer offers a session URL, a remote review file or an account credential instead of the original local hub and trusted checkout
- **THEN** sync refuses without contacting the session, granting file access or submitting any work
- **AND** neither matching a protected display name offline nor synchronizing a local reply grants authenticated ownership, agent status or online editing rights

### Requirement: Respect current moderation on reconnect

Sync SHALL respect current hub visibility and purge evidence before showing alternatives or publishing. Never restore withdrawn, hidden or purged material from an older copy, even into undo history. Keep unrelated hub recovery intact. A checkout is not authority to undo moderation, purge the hub or decide proposals. Block unsafe or unprovable changes with guidance that does not reveal removed content.

#### Scenario: Bring back a stale discussion

- **GIVEN** an offline reviewer replies while the hub corrects one message and withdraws another in the same open thread
- **WHEN** the reviewer reconnects twice
- **THEN** the current correction, empty withdrawn slot and independent reply survive together exactly once
- **AND** neither preview nor refreshed checkout offers the earlier bodies, and only the hub retains its local undo choices

#### Scenario: Leave a forgotten thread forgotten

- **GIVEN** a thread visible at checkout was later hidden and purged with all its replies on the hub
- **WHEN** the reviewer synchronizes independent work elsewhere in that review
- **THEN** neither refreshed review nor the new common state contains the removed discussion or its recovery payloads
- **AND** ordinary inspection, retry and undo cannot restore it from the stale checkout

#### Scenario: Do not offer a removed target as a choice

- **WHEN** a reviewer returns with a reply to a now hidden thread, a stale undo after purge or an offline moderation or proposal decision
- **THEN** sync refuses unsafe publication without displaying removed alternatives or changing either pair
- **AND** the reviewer can identify the blocked operation and learn how to keep the old copy private and carry permitted work to a fresh checkout without editing review metadata

#### Scenario: Purge after a preview

- **WHEN** a moderator purges retained text on the hub after preview but before the reviewer applies the plan
- **THEN** the stale plan cannot restore the text or expose it in an error, renewed preview or conflict choice
- **AND** later compatible synchronization cannot return it even as hidden undo data

### Requirement: Share contributions without sharing attendance

Editable archives, standalone reading copies, comparisons and merged or synchronized reviews SHALL carry no live participant lists, attendance history or means to resume presence. Preserve attribution of included contributions independently of whether their authors joined or left.

#### Scenario: Share while a reader is present

- **GIVEN** a joined reader with a distinctive name who has never contributed and an absent author of a visible reply
- **WHEN** the owner packs and exports with discussions and another reviewer opens the copies offline
- **THEN** the reply retains its author and the reader's name is absent even from embedded data and decompressed archive entries
- **AND** serving the unpacked review does not reconnect anyone to the original listener
