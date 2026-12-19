# Review a revised document since your own last pass

## Why

doct keeps one discussion while a document changes, but a returning reviewer can't easily tell what changed since they last looked, which feedback was answered, and what's still waiting on them. Comparison and checkpoints exist, but they aren't tied to a reviewer. An agent can only reply to say it addressed feedback, so that claim is just text. Clients don't show whether an accepted edit actually landed. [#92](https://github.com/astrojerms/doct/issues/92) asks for a review across successive revisions that traces each change back to its feedback.

## What Changes

- Give each reviewer an independent, private **review pass**. Only a deliberate **Mark reviewed** advances it, and only to the exact inspected state. It isn't an approval, delivery or shared read cursor. Local CLI and terminal passes reuse the private revision ledger. Browser and connected terminal passes stay in the open client unless the reviewer explicitly saves them with encryption in a separate recovery namespace.
- Add `doct round PATH --as HANDLE`, which summarizes changed sections, new and changed feedback, and all remaining work from one coherent, bounded observation. It shows missing or unavailable baselines explicitly, never as "everything changed". It also supports `--json` and private offline HTML.
- Show inline additions, changes and deletions in the rendered browser and terminal views. Keep the full view and original source. Removed text appears as inert old runs, separate from selectable current source.
- Add explicit, durable **address evidence** linking a reply to the feedback it addresses and optionally to a proposal or current range. It is labeled *reported addressed* and resolves nothing. Accepting a proposal records the revision that acceptance produced.
- Share the same remaining-work projection across the CLI, MCP and both clients, including stale and detached work. Keep accepting and rejecting separate, and let any participant request another guarded round.

## Capabilities

### New Capabilities

- `review-rounds`: What a review pass means, how a round summary is built and bounded, which remaining work every client shows, and how applied changes, proposals and reports differ. It also defines the cross-client acceptance journey.

### Modified Capabilities

- `revision-history`: Mark and store a durable personal pass privately. Describe source changes as inline edits and write a private round report.
- `review-experience`: Keep a live comparison pass in the open client and save it only on explicit request, separately from draft recovery.
- `live-review`: Compare revisions in the rendered browser, follow evidence, and decide or request another round. Guard `address` like other collaboration writes.
- `terminal-review`: Compare revisions in a terminal panel, follow evidence, and decide or request another round from the keyboard.
- `agent-collaboration`: Report addressed feedback with explicit evidence, follow evidence in either direction, record the applied revision, decide each proposal separately, and request another round without reopening the previous one.
- `agent-review`: Expose `address` and the applied result to agents without granting decisions.
- `agent-handoff`: Resume an agent from the shared remaining work.
- `local-review`: Validate v7 address evidence and applied revisions and upgrade only on first use.
- `sharing`: Preserve address evidence and decisions through merge, packing and export.
- `offline-reconciliation`: Reject offline introduction of address evidence and decisions.

## Impact

Add `doct round` and `doct address` to the CLI, and an `address` tool for commenter-level MCP roles. Add `work` beside the unchanged `summary` in the CLI, MCP and browser snapshots. Only the first committed address evidence or newly recorded applied revision upgrades a sidecar to v7. All readers and writers must be upgraded before then. Old pending journals still recover. Personal passes add a private `rounds` directory beside the revision ledger and a separate encrypted client namespace. Passes are never sent over HTTP or MCP, and they don't use workspaces, URLs or managed presentations. Existing decision and resolution authority stays the same. Nothing is automatically rebased, resolved or granted. No new service or dependency. Keep v0.19.0 as the verified upgrade baseline, along with the existing Linux and macOS staging, immutable publication and public verification gates. No v0.21+ work.
