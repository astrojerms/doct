# Design

## Context

A browser selection belongs to the source that produced its DOM. A local editor and offline CLI need not consult the server before saving. Neither a rendered string nor the Markdown revision alone describes the current review.

## Decisions

- Keep one session interface for local and HTTP operations. Compute locations from a snapshot and apply actions through the same locked sidecar update as local writers. Do not introduce a server database, a second placement algorithm or an in-memory write queue. The plain local reader still needs no review.
- Render Markdown with Goldmark on the server, retaining byte starts for visible runs that reproduce source exactly. Map DOM node offsets through UTF-8 prefix lengths, not flattened text search. Slice the original snapshot between endpoints so intervening syntax and line endings survive. Project attached ranges back onto visible runs. Decline uncertain endpoints (ADR 0003).
- Serve embedded assets and one document on loopback. Restrict host and browser origin, limit JSON input and use a restrictive content security policy. Do not trust author labels, Markdown HTML, URLs or discussion text. Loopback is a machine boundary, not authentication.
- Use SSE for invalidations, not replicated operations. Detect changes in both files, including replacements by other processes. Notify on every connection so a full refresh recovers missed changes without an event log. Retain local drafts separately from snapshots. Require the selected revision on HTTP writes; never silently replay a rejected or uncertain submission.

## Risks / Trade-offs

A refresh can skip intermediate states and costs a full snapshot. Source and sidecar reads cannot form an atomic pair. A Markdown revision cannot detect a concurrent reply, so update validation still uses the latest locked sidecar. Some rendered text cannot identify a source range; the CLI can select exact bytes directly. Local processes with access to the port can read sensitive discussions and write as any display name.
