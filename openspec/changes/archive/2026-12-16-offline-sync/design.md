# Two offline copies, one original review

## Choose the boundary first

The hub is one trusted local Markdown path with its initialized adjacent review. The working file is an ordinary Markdown file with its own adjacent review, not a branch in a service. Check out once per reviewer. Each exchange affects exactly one checkout and the hub; another reviewer catches up by reconnecting separately. No discovery, background copying, remote sync endpoint, Git dependency or peer protocol. Presence is a separate opt-in for people using an existing live session.

This is a **file-owner operation**. Use only directories and returned work trusted as fully as the original pair. Return the complete private checkout through a trusted channel to a machine with access to the same original file location. Don't accept uploads, point sync at a stranger's files or distribute the checkout to an audience with lesser access. Validation can reject unsafe paths and inconsistent history; it cannot authenticate authors or a coherent fabrication by someone controlling the files. IDs, digests, display names, possession of a checkout and HTTPS roles are not file authority.

Use the local revision boundary on Linux and macOS: UTF-8 `.md` or `.markdown`, a valid adjacent v1–5 review, each at most 16 MiB including after publication. Require checked physical paths, ordinary single-link files and supported local locking and replacement. No symlink components, special files, endpoint aliases, project stores, managed copies, private doct stores as documents, workspace selectors, sessions or URLs. A single-file command doesn't inspect a project manifest. For a new review, explicitly `doct init` first; for project storage, move back to adjacent storage first. A user with only online access should use the ordinary authorized session, not this workflow.

## Take a copy, return and catch up

```sh
doct sync checkout team/plan.md ada
doct sync checkout team/plan.md bo
# No connection to team/ needed on either copy:
doct tui ada/plan.md
doct edit bo/plan.md
doct threads bo/plan.md --json
doct reply bo/plan.md THREAD_ID --author Bo --body 'What if it retries?'

# Back at the original hub:
doct sync preview ada/plan.md team/plan.md
doct sync apply ada/plan.md team/plan.md --plan ADA_PLAN
doct sync preview bo/plan.md team/plan.md --json
doct sync apply bo/plan.md team/plan.md --plan BO_PLAN
# Preview and apply on Ada's copy again to pick up Bo's work.
```

Print the actual paths at checkout, including the source basename under the new directory. Help and checkout should say what can come back: edit Markdown with doct or another editor, highlight, comment on a passage or artifact, reply, assign or unassign, resolve or reopen. These are ordinary local operations. Working offline neither tests for nor writes to the hub. `THREAD_ID` above is from the current thread list. Plan and conflict names below stand for complete IDs printed by that preview, not values a user must calculate.

```text
doct sync checkout HUB DIR
doct sync preview WORK HUB
doct sync defer WORK HUB --plan ID
doct sync apply WORK HUB --plan ID [--resolve CONFLICT=work|hub ...]
doct sync recover WORK HUB
```

Use `--json` on any operation for a single object. Give `work` and `hub` as unambiguous Markdown paths, `document_id`, `state` and both current revisions. Distinguish checkout, ready, conflicts, unchanged, deferred, applied, recovered and needs-new-preview outcomes. Ready and conflict previews give `plan`, changes in both directions and `conflicts` with `id`, kind, target context and exact `work` and `hub` alternatives. Distinguish no deferral, current and stale. Never require someone to parse terminal escape sequences, derive IDs from positions or inspect hidden files. Print safe next steps using the actual endpoints and full IDs; quote shell arguments safely. Errors use stderr, nonzero status and no successful JSON. A valid preview with conflicts is a result, not an error. An incomplete write isn't a successful sync.

### Inspect and decide

1. Establish both exact bindings and current local read and write authority before disclosing alternatives. Validate checkout evidence, original hub, both reviews, limits and pending operations first. Never take a destination to open from checkout metadata. If the original directory becomes unavailable, keep working privately and wait for that directory to return. Never initialize a replacement or retarget to a copy with the same ID. A fresh open can follow a normal editor's replace-on-save in the original directory.
2. Preview without writing. Compare the hub and work against their last agreed state. Show what each will receive and every disagreement. Give a deterministic, purpose-specific plan ID covering the checkout, common state, both physical bindings and exact source and discussion evidence, including replacement-sensitive file identities. Bind each conflict ID to that plan and its distinct target. Neither timestamps nor a Markdown hash alone detect a concurrent reply, withdrawal or replacement.
3. Stop without writing, or explicitly `doct sync defer ada/plan.md team/plan.md --plan ID` to remember a disagreement. Save only the revalidated plan ID in private checkout state. Don't include that reminder in plan identity. On the next preview compare it with the fresh plan and report whether it still applies. No cached alternatives or partial publication. Advancing just compatible work during deferral would require a different common ancestor for each unresolved decision.
4. For example, `doct sync apply ada/plan.md team/plan.md --plan ID --resolve PASSAGE=work --resolve OWNER=hub` keeps Ada's wording and the team's assignment. Reread everything and recompute the plan under the cooperating locks before accepting any choices. Require exactly one full current ID per disagreement, none for a clean plan. Reject empty, repeated or unrelated options. Never accept caller-supplied replacement text or an entire review as a resolution. If a file changed, run preview again; don't refresh and resubmit automatically.
5. Advance the common state only on completed publication, clearing any reminder. If both ends independently reached the same new result, agree on that as the next base without rewriting matching files. When already current, no write or checkpoint is needed. The new base matters: a deliberate later reversal isn't a delayed copy of the old change.

## What can converge

- Use bounded three-way comparison of exact lines including their terminators. Keep adjacent independent edits, deletions, insertions and identical changes once. Treat competing changes on one line, overlapping spans, ambiguous correspondence and different insertions at one gap as decisions, not a guessed merge. Show the affected range with surrounding lines and each complete alternative, distinguishing deletion from blank text. Don't normalize Unicode, CRLF, trailing spaces or a missing final newline. Fail clearly rather than silently truncate an over-budget analysis.
- Validate both discussions and their lineage against the shared starting point. Keep hub history authoritative for managed changes. Compare assignment and status independently by thread ID and current value. Show a disputed responsibility with its thread ID, visible quote, current assignee on each side or explicit unassignment. Preserve distinct additions once by ID and order them deterministically while respecting original posting order. Retain authors, attribution, times, original anchors and typed targets. Recompute current placement; never retarget a discussion to the winning passage. An image region without matching evidence remains unverified.
- Keep valid hub corrections, withdrawals, purges, decisions, requests, delivery history and their effects. Respect current visibility **before** building output, including diagnostics. An old message body never replaces a corrected or withdrawn one. A deleted thread cannot be restored from an offline reply. Don't offer unsafe history as a choice, manufacture authority or convert a source edit into proposal acceptance. Keep undo payloads local to the hub; don't merge a stripped sharing copy wholesale over its private review.
- Offline moderation, message correction, reattachment, undo, purge, requests, answers, proposals, decisions, protected or agent attribution and presentation submissions aren't returnable changes. A working pair still supports ordinary doct, so explain this before departure. Block a plan with unsupported work, conflicting IDs, invalid history or activity on a removed target. Keep the old directory private. For the same authorized hub run `doct sync checkout team/plan.md ada-new`, then `doct threads ada-new/plan.md` and `doct edit ada-new/plan.md`. Reapply only wanted supported work against current targets and preview `ada-new/plan.md` with `team/plan.md`. Perform special actions afresh on the authorized hub with current guards. Never copy the old sidecar across or treat a different review as the original.

## What stays private

Publish a complete new directory exclusively under a trusted existing parent. Keep private directories owner-only (`0700`) and private files `0600`. Include exact Markdown, a validated editable sharing projection and separate private checkout evidence: a distinct checkout identity, binding to the original physical hub path, containing directory identity and document ID, and the common Markdown and shareable review with necessary non-content lineage. Keep this bounded and validate it on use. Refresh it from the agreed result, not a log of every preview. Refuse missing, suspect or substituted evidence. The working directory can move as a unit between exchanges, not during a pending operation; a move invalidates earlier plans.

Never import or export hidden recovery, live presence, images, credentials, preferences, drafts, checkpoints or other files through sync. An independent `pack --with-discussions` copy has no sync binding; neither unpacking it nor copying a bare pair can turn it into a returning checkout. Git's sidecar merge doesn't reconcile source or establish this relationship.

The checkout and base are **plaintext**, including old visible quotes, names, paths, shared notes and earlier Markdown. The hub cannot recall delivered bytes after revocation, withdrawal or purge. A working sidecar can acquire its own private recovery during local use. Protect all copies and backups. After completing recovery and retaining wanted work, stop writers and remove only the inactive checkout directory to retire it. Inspect `doct history WORK` before moving or retiring the checkout: private histories stay with each location and require separate [cleanup](../../../../docs/guides/revision-history.md#keep-or-remove-history). No secure erasure claim.

## Publication and interruption

- Coordinate distinct directories in stable order with ordinary writers. Preflight the complete result, authority, file modes and capacity at both ends. Refuse interrupted acceptance or conflicting recovery. Use existing private [revision limits](../../../../docs/guides/revision-history.md#keep-or-remove-history) separately per changed source. Preserve exact outgoing Markdown unless the latest checkpoint already matches including the absence of images. Record the result once per actual replacement. No images, discussion data or unrelated history in these entries. Checkout, preview, deferral, discussion-only sync and no-change reconnect add none.
- Before changing either pair, retain enough durable, private evidence to identify the operation, original and planned states and outstanding work after restart. Protect affected pairs from competing doct writes while pending. Stage locally, recheck authority and observed files before each replacement, preserve ordinary source permissions and publish complete files atomically **one at a time**. Readers may see intermediate results. Advisory locks cannot stop an independent save after the final check. Take turns saving; don't rely on network filesystems.
- After uncertainty, stop writers and `doct sync preview WORK HUB`. If pending, run `doct sync recover WORK HUB` at the same bindings. Verify actual files and prior operation evidence, not merely matching source text. Finish only outstanding steps, including history and common state, before releasing pending protection. Make recovery itself restartable. A lost success response after completion requires only inspection; don't submit another reply. Compare retained versions with `doct history WORK` and `doct compare WORK ID current`, likewise for `HUB`.
- If an external editor saved Markdown while pending but bindings, reviews and recovery evidence are intact, keep that save in place and earlier versions private. Explicit recovery releases to a **new preview**, not success or automatic rollback. Compare from the last completed common state, recognize changes already published and require fresh decisions. If the review diverged unexpectedly, evidence is damaged or the binding or permission changed, stop without disclosing alternatives or discarding evidence. Restore original access or verified files before recovery; do not move a pending checkout, clear individual records or substitute a fresh checkout to finish an interrupted operation.

## Live presence is not synchronization

Offer keyboard-accessible join and leave controls in the browser and live terminal, including presentations and the selected workspace document. Show the name and audience before joining. Only joined clients see the list. Open loopback names are unverified, with separate entries even for equal names. Protected human readers, commenters and editors use their authenticated name, shown once while any of their joined clients remains. No bearer agents, local path TUI, CLI or MCP participation. Access to presence grants no discussion or editing rights.

Use bounded, uncached JSON `POST /api/presence` and `POST /d/ID/api/presence` for join, refresh and leave, separate from document snapshots and events. Check current instance, document identity, login, origin, role and scope. Bind each client independently with private volatile evidence, never another tab's login alone. Renew on a timer, not on input. Leave ends that participation; expiry is at most 60 seconds after last successful contact. Enforce known revocation immediately. A disconnected list is unavailable, not empty. Renew only an existing opt-in; require deliberate rejoin after expiry, reload, identity change, document switch or listener replacement. No participant log, reading position, selections, private typing or document reloads from presence alone.