# Request a review and decide an exact change

## Why

A reviewer can assign a discussion and an agent can suggest a change, but the reviewer has to leave the browser to decide it. A reply saying “done” doesn't say which revision was reviewed. Sharing a person's editor credential with an agent would give it powers unrelated to the request.

## What Changes

- **#46:** Bring assignments, mentions, inbox, proposals and inline diffs to the browser and terminal. Confirm a specific decision or hand it off to an authorized editor. Refuse acceptance after a move, even between identical quotes on unchanged source.
- **#47:** Ask a named reviewer for evidence in a discussion. Record one explicit completion or approval for that request and revision. Derive notifications and summaries from current visible messages and proposals, not a second history.
- **#48:** Allow separate, revocable agent credentials for one initialized review over HTTPS. Limit both discovery and use by document and role. Keep source writing off over HTTP by default; only a named human HTTPS editor can be explicitly opted in.

## Capabilities

### New Capabilities

- `agent-collaboration`: Revision-bound requests and responses, current review summaries and notifications, and interactive proposal review.

### Modified Capabilities

- `local-review`: Preserve older reviews and validate version 3 message metadata.
- `sharing`: Preserve compatible review evidence in shared copies and Git merges; reject conflicting outcomes.
- `agent-review`: Expose the workflow to CLI and MCP clients and require current placement for acceptance.
- `live-review`: Guard collaboration operations, separate human and agent credentials and enforce live revocation and explicit source-write authority.

## Impact

Upgrade review clients before writing version 3. Only typed requests, responses or agent attribution need the new format; ordinary local assignments, suggestions and replies do not. **Behavior change:** an old proposal still names its original bytes after reattachment, but cannot be applied while the discussion points elsewhere. Reject it and propose again. No provider integration, hosted queue, executable document instructions, cross-document workspace or automatic source edits.
