## MODIFIED Requirements

### Requirement: Reply to the discussion as inspected

`doct reply PATH ID --guard TOKEN` SHALL accept only local Markdown or HTML files and require `--revision` and the inspected whole-thread guard. At publication verify the original review, source revision and guarded thread state. Require exactly one of `--body` or `--body-stdin`; stdin requires both guards. Never refresh guards or retry automatically. Preserve unguarded replies.

#### Scenario: Change the conversation without editing Markdown

- **GIVEN** two reviewers inspected the same thread and source
- **WHEN** one replies and the other submits a guarded reply from the earlier view
- **THEN** the second submission fails with empty stdout and a diagnostic on stderr, preserving only the first reply
- **AND** a correction followed by undo, reattachment or replacement review reusing the thread ID also invalidates the earlier guard

#### Scenario: Limit the guard to the inspected target and revision

- **WHEN** another thread receives a reply without changing the inspected discussion or source
- **THEN** the guarded reply can still succeed and both contributions survive
- **AND** changing only the source revision instead prevents the guarded reply even if the passage remains attached

#### Scenario: Reject ambiguous or incomplete intent

- **WHEN** a caller supplies two body sources, blank or invalid UTF-8 input, stdin without a guard, a guard without a revision or a guard for a different thread
- **THEN** doct exits nonzero with a diagnostic on stderr, no stdout and no change to either file

#### Scenario: Reply to a submitted HTML discussion from its local path

- **GIVEN** a reviewer sent an HTML passage comment in a live review, and an authorized local contributor inspected its thread, revision, and guard
- **WHEN** the contributor runs `doct reply PATH THREAD_ID --revision REV --guard TOKEN --body-stdin` with the exact reply on stdin
- **THEN** other clients see the reply under that thread ID, not as another delivery, and the HTML source bytes remain unchanged
- **AND** the local path does not select or bind a presentation ID
