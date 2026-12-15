## 1. Read a long design

- [ ] 1.1 Give rendered headings distinct levels, separate blocks and pad the reading column. Wrap prose by word and handle long tokens, nested lists, quotes, sparse tables and indented code at wide and narrow widths. Test measured widths, grapheme boundaries and original raw lines.
- [ ] 1.2 Implement Reader, Review and Focus with automatic collapse and return to the split. Test focus, scroll position, selection and active discussion through resize and view changes.
- [ ] 1.3 Support automatic, comfortable and compact density alongside existing reading settings. Test defaults, explicit choices, invalid settings and legible non-color cues in system, dark and light appearance.

## 2. Follow the passage

- [ ] 2.1 Project gutter marks from exact placements and distinguish the active passage. Test overlap, removed marks, unplaced and partial-grapheme ranges, raw syntax and movement after reflow.
- [ ] 2.2 Preserve exact selection endpoints and direction across changes in width, view and density. Check repeated text, hidden markup, CRLF, tabs, wide and combined graphemes, table padding and uncertain boundaries.
- [ ] 2.3 Present the quote, author, time, status and successive replies clearly. Make technical details available without crowding ordinary reading or obscuring guarded targets. Test edited and withdrawn messages, long labels and hostile input.

## 3. Compose without losing context

- [ ] 3.1 Expose keyboard controls in help and the command palette. Support view switching during composition, multiline editing and safe paste. Test cursor movement, narrow input, explicit newline versus send, cancellation, scrolling and confirmations.
- [ ] 3.2 Exercise draft recovery and stale-target rejection through resize, live updates and reconnects. Preserve protected-session privacy, presentation queues, workspace isolation, editor handoff and proposal inspection safeguards.

## 4. Demonstrate the journey

- [ ] 4.1 Exercise the real binary in a Linux PTY at wide and narrow sizes. Change density during a wrapped selection, post it, follow its gutter mark, switch views while drafting, collapse and reopen the discussion and send a multiline reply. Compare exact bytes, position and body with CLI output.
- [ ] 4.2 Update terminal examples and settings guidance. Run focused regressions and the project checks in CONTRIBUTING, including existing PTY journeys. Validate OpenSpec strictly, reconcile the acceptance scenarios, sync the accepted specifications and archive the completed change.
