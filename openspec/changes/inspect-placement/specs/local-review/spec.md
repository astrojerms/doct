## ADDED Requirements

### Requirement: Inspect exact placement candidates without writing

For one visible text thread, `doct reattach-candidates PATH ID [--json]` SHALL inspect a local file or supported session URL using existing read access. It SHALL report the current revision and exact, case-sensitive occurrences of the latest anchor quote in source order, including overlaps, with zero-based UTF-8 byte starts and exclusive ends. It SHALL NOT write, infer a workspace, attach by uniqueness, or change existing selection errors.

#### Scenario: Continue across overlapping occurrences

- **GIVEN** a multibyte quote with more than sixteen overlapping copies
- **WHEN** a reader requests JSON and follows the indicated continuation on the same revision
- **THEN** the pages identify every exact range once, with bounded context and no second document payload
- **AND** reattachment without a required start still reports at most eight starts

#### Scenario: Continue only the inspected selection

- **GIVEN** a page with `next_start`, `revision`, and an opaque `next_cursor`
- **WHEN** the reader continues with `--start`, `--revision`, and `--cursor`
- **THEN** the command checks the page boundary, review, session, thread ID, exact stored selection, and current revision before returning more matches
- **AND** if someone reattaches the thread to different text that also matches at that byte, the command rejects the continuation without output and directs the reader to start again
- **AND** a reply alone does not invalidate the continuation

#### Scenario: The last copy might be unrelated

- **GIVEN** only one copy survives and the original placement is uncertain
- **WHEN** a reviewer inspects the thread
- **THEN** that copy is a candidate and the thread remains unplaced
- **AND** reattaching with the reviewed revision after a source edit fails even if those bytes still match

#### Scenario: Replacement or unsupported target

- **WHEN** the quote is absent
- **THEN** inspection reports no candidates and directs the reader to choose replacement text manually
- **AND** an artifact or unavailable thread yields an error instead of a text search
