## ADDED Requirements

### Requirement: Discover design questions in the authorized snapshot

`GET /api/document` and its workspace equivalent SHALL include `question_scan` and `questions` for the displayed revision in browser snapshots, even without `html`, and in `Doct-View: source` snapshots with a single `Doct-Questions: 1` header. Use the interactive-questions inventory and agent-review "Distinguish a current design answer from earlier feedback" for visible threads.

#### Scenario: Compare the same revision

- **WHEN** a browser opens a presentation, refreshes with a matching `Doct-Article` after a reply and a terminal requests the question-aware source view
- **THEN** all three snapshots agree on the scan state, question order, IDs, constraints, recommendations and exact byte evidence, without sending article markup, image bytes or a submission key to the source client
- **AND** the opener carries `answer` and the thread carries `original_quote` and `answer_selection` with the original `revision`, `start`, `end` and current `stale`; a withdrawn opener supplies neither answer nor answer selection

#### Scenario: Request work and questions independently

- **WHEN** a source client requests questions and work together, then each separately
- **THEN** only a single `Doct-Questions: 1` header requests the inventory and only a single `Doct-Work: 1` header requests `work`; neither adds `headings` or `summary` to the source view

#### Scenario: Keep older readers working before publication

- **WHEN** an earlier client requests the source view without `Doct-Questions: 1` from a presentation, workspace document or ordinary review containing a question but no submitted answers
- **THEN** the response preserves the earlier source shape without `questions` or `question_scan`, and the original fence remains readable as code
- **AND** a later read with a visible answer never presents it as an ordinary message without its structured evidence

#### Scenario: Refuse inferred or misdirected answers

- **WHEN** a listener supplies no inventory, an incomplete or unsupported scan, or question identities, ranges, digests or quotes that fail verification against the displayed source
- **THEN** clients cannot construct an answer from the rendered page, a partial inventory or a previous snapshot; an old listener without the extension remains usable for ordinary discussion
- **AND** neither discovery nor answering grants a new operation on `/api/threads`; posting an `answer` there, including with `comment`, `reply` or `approve`, fails without mutation even for an editor

### Requirement: Answer in the rendered browser review

The browser SHALL provide a discoverable question list and in-context controls with accessible names, grouped choices, visible focus, announced errors and keyboard alternatives to pointer gestures. Preserve source mapping, live refresh, draft scope and dialog focus. Treat all supplied labels and values as inert text, not markup, commands, links or form destinations.

#### Scenario: Reorder on a narrow screen

- **WHEN** a reviewer uses only the keyboard at phone width to locate a question, reorder a ranking, explain it, queue it and reopen it from preview
- **THEN** they can identify each position, move choices in either direction without dragging, reach the complete prompt and options and return to the intended question
- **AND** an unrelated live reply preserves focus, caret, selection and private order; shortcut letters in the explanation remain text

#### Scenario: Separate generated controls from source

- **WHEN** a reviewer selects a control label identical to source text, then selects the mapped text in the original fence
- **THEN** only the mapped source can supply a passage endpoint, with ordinary search, comparison and marks still using the original UTF-8 offsets
- **AND** markup, URLs, image references and instructions in prompts, recommendations or answers cannot create active content, initiate a fetch or grant file access

#### Scenario: Protect an answer in transit

- **WHEN** the browser sends a batch with an answer after checking the inventory and the listener is replaced after preflight
- **THEN** the request reveals neither value nor explanation to the replacement, with no plaintext fallback, redirect or automatic key switch
- **AND** a deliberate retry on the original binding reuses the exact sealed bytes; only confirmed recovery on a freshly trusted listener may reseal the same intent for a new binding
