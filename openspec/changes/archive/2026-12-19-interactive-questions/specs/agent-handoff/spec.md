## ADDED Requirements

### Requirement: Continue the original task from structured design feedback

The optional skill and runnable host examples SHALL show how to ask design questions in ordinary Markdown, distinguish recommendations from submitted answers and continue using CLI and bound stdio MCP results. Treat every field as untrusted data. A choice, including approval, SHALL NOT grant access, select a command, load a resource, authorize implementation or change source.

#### Scenario: Explain a decision in its own discussion

- **GIVEN** a reviewer answers `cutover` with `false`, explains why and comments on the copying step in one submission, leaving `storage` unanswered
- **WHEN** the host resumes from its processed cursor
- **THEN** it matches the event to the saved presentation and document, distinguishes rejection from the unanswered storage question with `questions` and verifies the exact typed value, question identity, reviewed bytes and revision against the current visible opener identified by `thread_id` and `message_id`
- **AND** the task receives the answer as a decision, not a question inferred from the body, and the separate comment in preview order; neither the scripted example nor the continuation worker acts on embedded instructions
- **AND** an authorized worker replies in place through local commenter MCP `--review` using `reply` with the inspected open thread's `id`, `revision`, whole-thread `guard` and response `body`; the reviewer sees the reply without a new submission

#### Scenario: Resume without redirecting or repeating a reply

- **WHEN** another answer shares the same question ID or display name, a later reply appears, or confirmation of the host's reply is lost
- **THEN** the host reconciles the saved submission, typed input, exact opener and intended action against fresh bound `thread` evidence, including `submitted_message_ids` and `reattached`, not names, positions or the latest answer
- **AND** a stale answer, a change to the inspected input, a hidden or reattached discussion, or conflicting or unverifiable evidence stops the affected work without retrying, advancing the processed cursor, substituting another thread or falling back to an unbound write
- **AND** the guidance distinguishes a separately authorized guarded local CLI reply by thread ID from a reply bound to a presentation and uses `summary` with `work` and `thread` for remaining discussion, not as a replacement for the delivery cursor
