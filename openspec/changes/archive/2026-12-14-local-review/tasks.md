# Tasks

## 1. Local review

- [x] 1.1 Model and validate versioned reviews, stable identities, messages, status and explicit reattachment; cover invariants with unit tests.
- [x] 1.2 Load and safely update adjacent JSON, including concurrent writers, invalid data and stale source checks; exercise failure paths.
- [x] 1.3 Implement review commands, help, revision guards, human output, JSON and diagnostics; cover command behavior with unit tests.

## 2. Acceptance

- [x] 2.1 Exercise the real CLI across invocations, external edits, ambiguous or lost passages, manual repair and rejected updates.
- [x] 2.2 Document a local review, command and JSON contracts, storage limits and remaining work.
- [x] 2.3 Validate the combined change with Go checks, end-to-end tests and strict OpenSpec validation.
