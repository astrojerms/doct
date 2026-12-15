## 1. Find the next discussion (#43)

- [x] 1.1 Implement current-only source and discussion search with combined filters, ordering, placement and exact coordinate tests.
- [x] 1.2 Expose search through CLI text and JSON for paths and sessions and a read-only local MCP tool. Exercise outline, roles, stale data, protected access and non-mutation with real clients.
- [x] 1.3 Add browser and terminal result, heading and unread navigation. Test independent profiles, selection through refresh and a new reply after reading.

## 2. Read and act by keyboard (#44)

- [x] 2.1 Align browser discussions, handle overlapping marks and collapse cards or the margin without losing work. Cover mobile, labels, contrast and focus.
- [x] 2.2 Offer discoverable shortcuts and command palettes in both interactive clients. Exercise narrow terminal and keyboard-only journeys including cancellation.
- [x] 2.3 Run the real core journey in Chromium, Firefox and WebKit without dropping existing coverage. Bound dependency setup and document separate Safari steps and actual test status.

## 3. Resume safely (#45)

- [x] 3.1 Add user settings and reading controls. Test precedence, themes, resolved visibility, mandatory confirmations and safe server defaults.
- [x] 3.2 Persist and deliberately restore unfinished local/open comments and replies in browser and terminal where applicable. Test stale targets, failed sends, account changes, protected memory-only handling and storage isolation.
- [x] 3.3 Render current discussion Markdown through passive browser and terminal views. Verify hostile input, edits, withdrawals and exact source round trips.
- [x] 3.4 Carry `expected_document_id` through interactive posts and check under lock. Test omitted, empty, matching and stale expectations including reused thread IDs.

## 4. Integrate

- [x] 4.1 Document commands, settings, storage boundaries, recovery, shortcuts, permissions and client differences with examples.
- [x] 4.2 Verify version 1 and 2 compatibility, cross-client flows, focused regressions, strict specs and project checks. Sync and archive accepted behavior.
