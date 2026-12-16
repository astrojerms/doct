## ADDED Requirements

### Requirement: Share a discussion reference without sharing the review

The copyable GitHub reference SHALL contain only a version and digests identifying the document, current source revision and chosen thread with its selection. No raw identifiers, paths, URLs, content, authors, other threads, guards, credentials, drafts, recovery or personal state. Explain that digests can link copies and confirm guesses, not conceal predictable data. Posting grants no access and removing local data cannot recall a posted reference.

#### Scenario: Inspect everything intended for the PR

- **GIVEN** a review with sensitive labels and opaque IDs, a private draft, hidden history and a selected region naming a local image
- **WHEN** a reviewer generates a reference to that region thread
- **THEN** the entire shareable result is one `doct:v1:` line with three lowercase 64-digit hexadecimal digests and none of the underlying fields in plaintext or reversible encoding
- **AND** changing an unrelated thread, author preference or draft does not change that line

#### Scenario: Separate access from identification

- **WHEN** someone who can read the PR but lacks the review tries to follow the posted reference
- **THEN** the reference supplies no way to download the pair, join a session, obtain a token or write a reply
- **AND** a teammate with an independently obtained matching review needs neither the sender's credentials nor a GitHub login to follow the copied reference offline
