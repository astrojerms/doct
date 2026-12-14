# Tasks

## 1. Local collaboration

- [x] 1.1 Extend strict version 1 reviews with optional assignments and immutable suggestion targets. Test validation, diffs, mentions, open inbox filtering and retained history.
- [x] 1.2 Apply accepted replacements and deletions under the review lock. Test conflicts, competing decisions, unsafe destinations and recovery after interrupted publication.
- [x] 1.3 Add the local commands, structured results, thread detail, revision guards and help. Keep HTTP writes restricted to existing operations.

## 2. Focused reads and agent tools

- [x] 2.1 Parse heading boundaries and read exact sections. Test duplicate headings, nested sections, code fences and unheaded text.
- [x] 2.2 Compare snapshots with portable cursors and stream changes as NDJSON. Test discussion-only updates, removals, malformed cursors and reconnection.
- [x] 2.3 Expose role-limited MCP tools over stdio. Test protocol exchange, schema checks and path, identity and permission boundaries.

## 3. Acceptance

- [x] 3.1 Add real-binary scenarios for proposals, concurrent human edits, inboxes, section reads, resumed change streams and MCP conversations.
- [x] 3.2 Document CLI and protocol examples, compatibility, storage recovery and security limits.
- [x] 3.3 Validate the combined change with Go checks, end-to-end tests and strict OpenSpec validation before archiving.
