# Roadmap

**Current slice:** [local review](../README.md#try-a-review). Read Markdown, highlight or comment on exact source, inspect and reply to threads, resolve or reopen them, and reattach them after edits. The CLI offers JSON for scripts. Reading alone creates no review data.

## Selections and relocation

The [source experiments](decisions/0002-source-anchors.md) led to UTF-8 byte ranges and exact quotes with bounded context. Keep measuring correct, wrong, ambiguous and lost placements separately as the examples grow. A surviving match alone is not proof of identity.

The [rendered coordinate experiments](decisions/0003-rendered-coordinates.md) use labeled examples, not a live renderer. Before supporting rendered selections, test real DOM offsets and terminal cells against source bytes. Require exact round trips for supported selections; decline ambiguous boundaries rather than silently rounding them.

## Candidate increments

These are candidates for incremental OpenSpec changes, not a release schedule or guaranteed interfaces.

1. **Live browser review.** Serve a document locally over HTTP. Select rendered text, review threads in the margin, and see another client's reply or an external save via SSE. Exercise reconnects and stale writes.
2. **Terminal review.** Navigate and reply from the keyboard, both offline and connected to the server. Review an actual doct proposal across browser and TUI to check selection agreement.
3. **Agent suggestions.** Propose a revision-bound edit via JSON. Let a reviewer inspect, accept, or reject it; demonstrate that a concurrent human edit survives a stale acceptance.
4. **Sharing.** Export standalone sanitized HTML with explicit control over inclusion of discussions. Explore annotating existing HTML separately: its source mapping and trust boundaries differ from Markdown's.
