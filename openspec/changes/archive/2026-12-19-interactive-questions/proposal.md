# Collect design decisions alongside comments

## Why

An agent can ask a reviewer to choose a storage model, but an ordinary comment doesn't distinguish a vote against the proposal from no vote. Reusing a label after an edit can also make an earlier answer look current. [#93](https://github.com/astrojerms/doct/issues/93) asks for explicit questions in the design, private answers alongside comments and structured feedback the agent can discuss on the exact reviewed revision.

## What Changes

- Recognize a small, versioned `doct-question` grammar inside ordinary Markdown code fences. Support single and multiple choice, ranking, approval, editable text or integer parameters, checklists and clarification. Keep recommendations separate from answers and every block readable as source.
- Let a reviewer use the browser or keyboard-only terminal to answer, explain, revise and preview privately. Send answers and comments in the same presentation batch. Start a discussion for each answer without changing the Markdown.
- Give readers `doct questions` and an MCP `questions` tool. Show every visible answer in its original context, distinguish current, stale and unanswered questions, and let an authorized agent reply to the right thread. Do not choose between reviewers.
- Treat prompts and decisions as data. No scripts, resource loads, implied grants, automatic edits or permission to implement a choice. Approval here is feedback, not an approval of a named review request or a proposal decision.

## Capabilities

### New Capabilities

- `interactive-questions`: Define the Markdown grammar, discovery bounds, exact selection, question and answer representations and passive fallback.

### Modified Capabilities

- `review-experience`: Find and answer questions, revise the private preview, recover interrupted work and revisit visible decisions across clients.
- `live-review`: Supply a question inventory in authorized snapshots and accessible controls in browser presentations.
- `terminal-review`: Navigate, edit and submit answers using the keyboard.
- `conversational-reviews`: Validate and publish answers atomically with other feedback and reconcile deliberate retries.
- `local-review`: Validate and preserve answer evidence through discussion management, merge, sharing and offline sync.
- `agent-review`: Read the current inventory and visible results by CLI or MCP within existing access limits.
- `presentations`: Include visible answers in the existing feedback stream and replay, with their original targets.
- `agent-handoff`: Continue the saved task using typed decisions and guarded replies without treating content as instructions.

## Impact

The first committed answer requires sidecar v8. Upgrade all readers and writers before sending one. Reading, drafting and answer-free operations retain their prior format rules. Keep existing Markdown, code artifact discovery, `doct read`, discussion writes, presentation receipts, cursors, recovery and access boundaries. Author-defined question and option IDs are document content, never review markers inserted by doct. No new service, dependency, answer endpoint or MCP write. Plan v0.21.0 against verified public v0.20.0 packages on all four native targets.
