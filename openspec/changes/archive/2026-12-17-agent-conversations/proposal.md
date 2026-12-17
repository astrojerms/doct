# Keep a review going across sends and interruptions

## Why

A reviewer can send several passage questions together, but a follow-up reply posts immediately. Closing the client loses the queue. Even after a successful send, the reviewer might not know whether an agent has picked it up or needs a reminder in chat. [#91](https://github.com/astrojerms/doct/issues/91) calls for one conversation the reviewer and host can resume independently.

## What Changes

- Preview, edit, and send new comments, replies, and a cover note as one round in the browser or live terminal. Keep ordinary discussion immediate and finish separate.
- Keep drafts in memory by default. Let the reviewer enable encrypted recovery for one draft, keep its code separately, and deliberately restore or discard it. Recheck targets and reconcile uncertain sends without posting twice.
- Include submitted replies in the existing feedback stream, CLI pages, and bound MCP poll. Preserve order and respect current visibility, even on replay.
- Support automatic continuation with an opt-in local Python host that answers questions from the document. Show evidence of activity and notify reviewers of new replies. Give a manual next step when the host can't continue.

## Capabilities

### Modified Capabilities

- `conversational-reviews`: Publish mixed rounds atomically, recognize retries, and deliver visible feedback in order.
- `presentations`: Open, save, and recover private presentation work and opt into host activity at launch.
- `review-experience`: Keep immediate drafts and presentation work distinct in both clients.
- `agent-handoff`: Resume the same task, report live activity, and handle interruptions without expanding permissions.

## Impact

Extend `POST /api/review`, receipts, feedback, and presentation snapshots. Only committing a queued reply requires sidecar v6. Upgrade all readers and writers before that send. Keep existing opener, note, and finish encodings, local file workflows, and unbound MCP unchanged. No new service, model dependency, remote grant, source write, or command runner. Retain the existing six-file Linux and macOS release process.
