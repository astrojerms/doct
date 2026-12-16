# Bring offline work back to a review and see who's here now

## Why

Two people can take a design away, reply to the same question and correct different parts of the Markdown. Today they must reconcile the files themselves. A newer timestamp doesn't settle a disagreement, and an old copy may still contain a withdrawn comment. Back in a live review, the names on earlier messages don't tell either person who's here now. See [#72](https://github.com/astrojerms/doct/issues/72).

## What Changes

- Check out a trusted local Markdown file and its initialized adjacent discussion into a new private directory. Review the ordinary files offline, then bring the complete checkout back to the original authorized file location.
- Preview changes in both directions. Keep compatible edits, new threads, replies, assignments and status changes. Inspect competing alternatives, defer the plan or choose separately for each disagreement. Reconnect again to catch up without duplicating work.
- Protect removed content and private data. Retain outgoing Markdown locally, refuse stale plans and recover interrupted exchanges without overwriting a later save.
- Separately, let people in a live browser or terminal review opt in to showing their name and seeing who else has joined this document. Leave, disconnect and rejoin without sharing drafts, selections or keystrokes.

## Capabilities

### New Capabilities

- `offline-sync`: Checkout, reconnect commands, guided choices and recovery.
- `offline-reconciliation`: Compare related Markdown and discussions, preserve independent contributions and distinguish conflicts from unsupported or unsafe changes.
- `presence`: Voluntary, short-lived participation in one live document.

### Modified Capabilities

- `local-review`, `revision-history`: Protect both file pairs, their identities, private checkpoints and interrupted work.
- `sharing`, `artifact-discussions`: Preserve shared review evidence without copying private recovery, presence, images or grants.
- `live-review`, `workspaces`, `presentations`: Scope live participation to the current authorized review, not a project, past session or delivery history.
- `review-experience`, `terminal-review`: Make joining, leaving and inspecting current participants accessible without interrupting review.

## Impact

Change local commands, reconciliation and file handling, live session services, browser and terminal controls, guidance and tests. Keep ordinary Markdown, existing sidecar versions, Git merge, portable archives and proposal acceptance distinct. No file synchronization through a server, workspace, managed session or MCP. No untrusted return bundles, background copying, additional remote editing permissions, participant history or simultaneous typing.