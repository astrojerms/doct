# Review rounds without a shared read cursor

Jo reviewed a design on Monday. Lee reviewed it on Wednesday after one rewrite. On Friday, after another rewrite, an agent answered three comments, proposed two edits and said it fixed a fourth comment by hand. Jo and Lee each need to see what changed since *their own* review, which feedback is waiting on them, and which change came from which comment. Neither person's review should move the other's starting point. Neither the agent nor a matching paragraph should declare the work done.

## Separate the records

| Record | Where it lives | What it establishes |
| --- | --- | --- |
| Durable pass | Private revision ledger, `rounds/` per binding and exact handle | Which entry and visible discussion records this reviewer deliberately marked |
| Live pass | Open browser or connected terminal memory, optionally saved encrypted on request | The same thing for one document, listener and reviewer while the client is open |
| History entry | Existing private ledger | Exact Markdown and granted images at a deliberate checkpoint |
| Address evidence | Sidecar message, v7 | That an author reports a specific earlier message is addressed, optionally by a proposal or range |
| Decision | Existing suggestion status, plus `applied_revision` on acceptance | What was accepted or rejected and which revision acceptance produced |
| Delivery | Existing #91 `review_id` and cursor | What a presentation reviewer submitted together |

A pass is an **observation**, not an approval, visit, delivery or notification read state. It is never shared and never authenticates a handle. Deliveries and cursors from #91 remain only for actual submissions. They aren't pass baselines.

## Mark only what was inspected

`doct round PATH --as HANDLE` reads. `--mark-reviewed GUARD` writes. The guard pins the exact source and images, document, visible work fingerprint, prior pass pointer and reviewer, and is rechecked under lock (revision-history "Mark a personal review pass deliberately"). Any intervening write, including the reviewer's own accept, reject, reply or request, invalidates it. Open, send, accept, refresh and exit never mark. Equal bytes or a matching revision never imply a pass.

Before marking, an unrecorded current source becomes an explicit checkpoint so that the pass refers to a selectable entry. A matching existing entry is reused. That checkpoint reuses existing limits and image grant validation, and a full history refuses the mark rather than pruning. Marking commits the checkpoint first and replaces the pass record last, so an interruption leaves a complete old or new pass. A committed checkpoint followed by an interrupted replacement is an ordinary entry, and the previous pass still applies. An interruption during staging is history's existing incomplete staging: it keeps blocking checkpoints until the reviewer recovers it, and doct never removes unverified files to let a retry succeed.

A round also works on plain Markdown without a review and creates none, even when marked. With no review there is no discussion. Initializing the review changes the binding, so an earlier guard can't mark and the new review starts with a `missing` baseline.

The pass stores only the entry ID and the sorted SHA-256 fingerprints of the records that were visible. Each fingerprint covers the ID and current state, including decision and applied revision. The pass never stores bodies, hidden discussions, image bytes, guards or keys. This is why a reply can be new while an earlier acceptance on the same thread stays unchanged, and why withdrawn or hidden content can't resurface through a pass.

Live passes follow the same meaning in the client. They clear on any change of access or scope, including a listener switch. They hold no image evidence, so image changes since a live pass are reported as unavailable, never inferred from matching Markdown. Live passes can be saved only on explicit request, through the existing encrypted recovery primitives in a namespace separate from drafts (review-experience "Save a live comparison pass only on request"). The terminal keeps saved passes in a reserved private profile tree. Saving is limited to ordinary open local or loopback reviews and trusted presentations. Protected or remote source grants are never persisted. Every view labels its lifetime, origin and whether a baseline is missing.

Each rendered snapshot includes the current document's heading levels, start offsets and label ranges from the same outline as the CLI. Apply the 256 KiB and 4,096-line limits per side before parsing. A browser keeps this numeric index or a limit indication with the inspected Markdown in the same encrypted pass. It never saves a preview or a second copy of heading text. Older passes still support source comparison without earlier section names. Source snapshots omit the index.

## One coherent observation

Build a round inside one locked observation. Read the source, granted images, review and pass together. Then compute the comparison, current placements, record classification and work from that state. Running `Compare`, `LocalView` and `Summary` one after another could pair source from one save with discussion from another. The mark guard is derived from the same observation, so a stale summary can't be marked.

Baseline states:

- `missing`: no pass exists for this binding and handle, including for a copy in another binding. Show the full current document and all work as a first pass.
- `available`: the pass entry exists in this binding's ledger. Compare it with current.
- `unavailable`: the entry is gone, or the pass is damaged, unsafe, oversized or bound to another document. Say why and show current content. Never substitute the latest entry or one with the same revision. After a lost entry, a fresh guard can mark a new pass. A damaged record is never overwritten: marking stays refused until the reviewer removes just that pass file.

## Bound the cost

Reuse the bounded source alignment (512 line edits, 64 MiB search budget, exact coarse replacement fallback), the image comparison limit and the existing history, file and record limits. The pass set can't exceed the review record limit. Mark limited results as limited rather than dropping them. Never diff message bodies or keep earlier ones. A changed record is identified by ID, and its current visible body is available via `thread`.

## Separate applied, proposed and reported

- **Applied source**: byte differences between the pass entry and current, regardless of cause.
- **Proposals**: pending suggestions, unchanged. Acceptance records `applied_revision`. Legacy acceptances report an unknown result. A later edit can remove accepted text, so a round never claims current source still contains an accepted change.
- **Reports**: v7 address evidence on a typed reply, labeled *reported addressed*. It targets an earlier visible message on the same open thread and is bound to that message's state and the reviewed revision. It can link a same-thread proposal or an exact current range, but not both. Editing or withdrawing the target makes it stale, and it never transfers. Nothing infers a link from text, proximity, acceptance or resolution.

## One remaining-work projection

`work` is grouped by visible thread in review order. The CLI, MCP, `doct round` and both clients use the same projection without changing `summary`. Kinds are `needs_response`, `awaiting_verification`, `placement_check` and `pending_decision`, with accepted and rejected proposals shown as decided context. Open threads stay regardless of pass, assignee or placement. Following ADR 0002, a quote relocated with matching context is still attached: an offset shift alone isn't uncertain placement. `placement_check` covers ambiguous, detached and unplaced discussions and unverified artifacts. Each request and proposal whose saved target is stale or moved is checked independently of its discussion's placement. Address evidence never removes a thread. Only a permitted resolution, withdrawal or hiding can. A resumed agent uses `work` plus its #91 delivery IDs and a fresh `thread` before retrying, without any pass or private history.

Rendered snapshots always carry `work`. Source clients send `Doct-Work: 1` to opt in so v0.19 readers with strict schemas can still inspect v1–v6 reviews. Current clients derive work from the authorized discussion even when an older listener doesn't send `work`.

For the workspace source response, allow six times the 16 MiB source limit for JSON control escapes. Standalone JSON doesn't require HTML escaping, so already encoded review strings expand at most twofold for U+2028 or U+2029. Budget seven copies of a report ID: message, control, address state, two reverse links and two work references. Reserve 1 KiB per record for projection fields, one escaped 512-byte preview per pair of records (an artifact thread requires a message), 2 KiB per inventory entry and 32 KiB for the envelope. Catalog and write limits don't change.

## Decisions and another round

Decisions stay on the existing guarded path: exact inspected proposal, complete diff, separate cancellable confirmation, and a fresh guard after each decision. Acceptance needs a local authorized editor or an HTTPS human editor with `source_write`. Rejection follows existing policy. Remote agents never decide. Nothing is rebased automatically, and an external save fails a pending confirmation. A proposal made before a writer's save stays visible as stale work. It can be rejected, but it can't be accepted. A contributor inspects the new revision and proposes afresh, and only that fresh proposal is acceptable. Another round is a new guarded `request` on a still-attached passage, or a #91 send or reply in an open presentation. Attachment to replacement text is never inferred, and a finished presentation is never reopened implicitly.

Local stdio MCP writes carry the launch name as a display name. Only an access-verified remote agent carries the `agent` marker, so a resumed local host is never presented as a verified agent.

## Clients

Both clients render inline additions and changes in the current view. Removed content appears as inert, rendered old runs or rows at the after-side insertion point, including all-deleted and end-of-file cases. They label changes with text as well as color. Ghost text never enters selectable current source, so selections and new comments still target current bytes. Hidden syntax and unmappable boundaries fall back to source explicitly. Evidence navigation goes both ways, from comment to proposal or report and back to the original quote or artifact, using stable IDs. The CLI and local terminal can also write a private offline HTML report that includes only the selected sides.

## Compatibility and acceptance

Only the first committed address evidence, or the first acceptance that records `applied_revision`, upgrades a sidecar to v7. Rejections and other writes keep the review's existing version. Upgrade all readers and writers first. Old pending journals still recover by matching the exact legacy encoding. A recovered pre-upgrade acceptance records only the legacy decision, with an unknown result and no upgrade. Inode, splice and review verification aren't relaxed. Merge, history and sync compare `(status, applied_revision)` as one decision. Offline introduction of address evidence or decisions is refused.

Acceptance runs the real binary with two reviewers, the browser, an interactive terminal, the CLI and bound stdio MCP. It covers different starting revisions, missing and unavailable baselines, rendered replacement and pure deletion, evidence followed both ways, one accepted and one rejected proposal, another requested round, a conflicting external save, an interrupted mark and a resumed agent. Executed results are recorded separately from proposed checks.

## Not in this change

No shared read cursor, approval workflow, dashboard, automatic resolution, rebase or replay. No history or passes over HTTP, MCP, workspaces, URLs or managed presentations. No implicit grants, no unbounded diffs and no v0.21+ work.
