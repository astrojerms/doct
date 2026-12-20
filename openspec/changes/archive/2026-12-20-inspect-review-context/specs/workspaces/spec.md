## ADDED Requirements

### Requirement: Inspect the exact target of an ordinary browser workspace result

The browser workspace tree, search, and inbox SHALL lead with path and readable context. Keyboard-accessible inspection SHALL expose the authorized row's exact path, document ID, revision, and applicable thread ID, message ID, or zero-based, end-exclusive UTF-8 byte range. Displayed paths and IDs SHALL be reversible. Inspection SHALL NOT open or change the target, update a link or bookmark, or request additional evidence.

#### Scenario: Distinguish repeated source and discussion matches

- **GIVEN** two documents with the same filename and repeated matching text after a multibyte character
- **WHEN** a reviewer searches the workspace
- **THEN** each result leads with the relative path, target kind and available snippet without showing raw IDs, revision or offsets
- **AND** the reviewer can use the keyboard to open and close target details without changing the URL, then activate the original result to reach the exact occurrence or discussion
- **AND** paths or IDs that look alike can be distinguished in the exact details

#### Scenario: Inspect only current authorized evidence

- **GIVEN** a protected reviewer who can see only some workspace documents
- **WHEN** the reviewer opens target details on a visible document or result, or the workspace revalidates the row
- **THEN** the details show only the evidence already returned for that authorized row and are removed when that row is no longer authorized
- **AND** existing links, bookmarks and machine-readable results are unchanged
