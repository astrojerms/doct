# Recover one conversation without widening access

Jo asks who coordinates writes. The host answers on the passage. Jo follows up on that thread, asks about crash recovery on a second passage, and sends both questions with a note. Losing the send receipt must not create a second round. Losing the host's result must not create a second answer either. These failures need different evidence.

## Separate the records

| Record | Where it lives | What it establishes |
| --- | --- | --- |
| Draft and pending intent | Client memory or one explicitly enabled encrypted local checkpoint | What this reviewer composed and might have sent |
| Delivery | Existing sidecar, scoped by `review_id` within `document_id` | What committed together, at which cursor, including explicit finish |
| Task and pending action | Private host state | Which task processes that review, how far it got, and what it might already have written |
| Activity | Short-lived, listener-specific evidence | What a connected worker is doing now, not which writes committed |

Keep the registry responsible for locating the source and sidecar. A revision identifies bytes, not a review. An `instance` identifies a listener, not the task. A display name authenticates nobody. Do not put draft or task state in the registry, review, Markdown, readiness, feedback, or live event feed. Do not infer a delivery from a snapshot difference: refreshes can coalesce, and ordinary answers change the discussion too.

## Extend one send, not the discussion API

An open presentation's Reply action adds to the same preview as a passage or artifact comment. Keep `POST /api/threads` immediate, including ordinary replies by agents. Separate finish closes new submissions, not discussion. Leave ordinary local, workspace, protected, and open review workflows alone.

Keep `comments` in opener order. Append optional `replies` to the existing submission encoding. For example, the preview **reply to T, passage, reply to T, edge** sends the passage and edge as `comments` and two `{index,thread_id,guard,body}` entries at 0 and 2. A reply claims no new selection. Require explicit integer indices, strictly increasing in the combined range, in HTTP and stored data. Fill unclaimed positions from the other list. Apply the existing 100-item and 1 MiB limits once, not per kind. Do not change the sealed envelope limit or the overall sidecar byte and record limits.

Keep the existing digest field order and normalization, excluding the live instance as before. Append the ordered replies including indices and guards, omitted when empty. Sorting by thread, hashing each list without the positions, or switching to a new union for openers would lose preview order or break v4 and v5 replay. Return `thread_ids` for new threads, even when empty, plus `reply_ids` only for submitted replies, in reply order. These are **message** IDs, not the IDs of their parent threads.

## Commit or reconcile under one lock

1. Strictly decode, check authority and live binding, and open the actual source and review under the existing cooperating lock. Check the stored history and the request shape. Look up `(review_id, submission_id)` **before** testing new-work preconditions. A changed digest conflicts. An identical one must also agree with the referenced contributions. Return the original result in the current authorized instance without writing. The send itself changed its thread guards.
2. For new work require an unfinished presentation and the reviewed revision. Validate every new selection and every reply against the **same pre-batch** snapshot. Check the visible open thread, the whole-thread guard a peer sees, and attached placement using this launch's evidence. In particular, matching Markdown doesn't verify changed image bytes. Immediate replies by ID remain possible under their existing rules, including on unplaced discussions.
3. Stage ordinary replies in preview order on independent touched threads and message slices. A shallow copy of the review alone aliases existing discussions. Reuse one staged target for repeated replies, rather than checking the second guard against the first new message. Add openers and one delivery. Validate the result and capacity, recheck the source, and publish with the existing single sidecar rename. A failure before publication exposes none of the candidate, including a version bump. Failure to confirm a possible publication is uncertainty, not rollback.

A text or note submission or finish still needs only v4; publishing an artifact still needs v5. Only the first committed queued reply requires v6. Keep `items` and its original section and selection evidence. Add only `{index,thread_id,message_id}` per reply. Preserve opener order and uniqueness. A thread can occur again, even across presentations, but each submitted message belongs to only one delivery. Validate the reply's actual parent, attributed author, ordinary origin, and lack of protected ownership against current, saved, or retired evidence. Do not assume it shares its thread's author, time, or first message position.

For replay, use the original body when unchanged, the first management step's `Before` fingerprint after an edit or withdrawal, or the retired `Current` fingerprint when only that remains. Compare using the submitted text and **message** creation time. Never restore removed text. Digests can confirm guesses; they do not hide predictable content or authenticate the author. If evidence cannot confirm the result, do not acknowledge it or assert nonpublication.

Keep these references through promotion, storage moves, sharing with discussion, and purge. Strip recovery data from sharing copies. Compare the full delivery including positions in Git and offline history checks. A new opener requires a new thread; a new reply can name a base thread but cannot claim a base message. Preserve compatible extensions, reject divergent histories, and keep offline introduction of deliveries unsupported. Old readers must refuse v6, not drop unfamiliar fields.

## Project current feedback once

Use one projection for `feedback`, `present --wait`, `resume --wait`, and local `mcp --review`. Keep the forward scan for openers. For replies, index visible messages by ID when needed: a later round can return to an earlier thread multiple times. Walk the combined order, omit hidden threads and withdrawn messages, and use current bodies. Assign reply indices **after** filtering. If the passage above disappears, the second visible reply moves from index 2 to 1. The stored indices, cursor, and receipt do not change.

Return only `{index,thread_id,message_id,body,stale}` for each visible reply. Repeating a large thread quote for every reply could multiply the result size. Flag a changed revision or unverified placement. A reply points to a discussion, not an immutable new occurrence: inspect the exact message and current thread before acting. Use each reader's own grants. Keep `comments: []` when necessary and omit `replies` when none are visible. Preserve the event and permanent note even then. Merge the lists for terminal-safe human output. Do not add a tool, mutation, role, path override, or HTTP feedback endpoint.

## Recover work without silently adopting a listener

Default to memory only. On explicit enrollment generate a random recovery code for the reviewer to retain separately. Use authenticated encryption with a fresh nonce and bind the format, random draft identity, generation, exact reviewer, review, and document. Keep identifying metadata inside the encrypted record or authenticated from the supplied context; use an opaque locator, not a readable draft list. Never save or transmit the key. Use an IndexedDB transaction in the same browser origin or locked, staged writes in a checked private terminal profile. Compare generations on save and removal, including after confirmation. Do not let a late callback erase another client's work.

Distinguish saving, saved, and unsaved changes. Checkpoint composition, edits, preview order, selections, bodies, note, guards, revision and stale state, not just completed queue entries. Expose failures and refuse a send or finish if its pending record cannot be saved first. A crash can lose an unsaved edit. Browser eviction, clearing the profile, or losing the code can make recovery impossible. The reviewer must trust the page and local profile; encryption at rest doesn't authenticate an open listener or protect an unlocked session. Resume on the saved `--addr` for the same browser origin. No transfer between origins or clients.

On changed binding quarantine live work. Use trusted fresh readiness, deliberate unlock and confirmation, not URL reuse or a matching title. For editable work recheck exact bytes, typed inventory, image evidence, note revision, and each thread and guard. Require explicit repair or removal of stale items. Keep work closed to publication after peer finish. Do not route these drafts through ordinary immediate checkpoints.

Freeze a send or finish with the original cursor floor, submission ID, and complete reviewed request before transmission. For an uncertain outcome, inspection is safe but editing the intent is not. Reconciliation is an explicit retry, **not** a new send against today's revision. For the same listener reuse the exact sealed browser bytes. For a deliberately confirmed resume change only `instance` in the request and reseal for the fresh key. Keep the terminal's single connection for preflight and POST on each attempt. Save the retry evidence before sending when recovery is enabled.

Match the full receipt, including ordered ID counts, distinct IDs, explicit finish flag, and cursor above the original floor. A later snapshot can be ahead of the receipt. Clear only confirmed work. If local cleanup fails, report it; a surviving pending checkpoint must still reconcile by the same ID. Only a checked `submission_rejected` establishes that an uncertain operation did not commit. An HTTP code, a refresh, or losing access cannot do so.

## Continue one supported local task

Keep a supervised foreground listener. Run a separate opt-in Python standard-library worker for a specific saved task and private state, not a daemon started by doct. Serialize consumption and use `feedback --after N --wait --json` from the last **processed** cursor. Verify task, path, review, and document. On listener restart use `resume`, renew grants explicitly, and update the live binding separately from the processed position. Do not start another presentation.

The supported worker uses bound MCP `read`, `outline`, and `thread` to answer from relevant passages. Rank evidence for the actual question, note, and prior visible discussion. Cite it or say when it is insufficient. Document an in-process `resume(task,event,context)` callback returning reply text keyed by submitted message ID. No command strings, third-party service, model tool access, or source changes. This path is distinct from the fixed-answer wait and manual poll examples. Installing a skill does not activate a worker.

Check visible evidence and persist each action, generated text, revision, guard, and prior IDs before a guarded commenter reply. Reconcile the recorded result or a unique matching new message before continuing. Never regenerate or repeat uncertain work. Stop on ambiguity. Inspect again before another write, including on the same thread. Checkpoint only after handing off the whole event, including a note alone. Process intervening rounds before explicit finish. Ordinary writes do not gain an exactly-once guarantee.

With `--host-activity DIR`, use a private, checked, atomically replaced `<review_id>.json` containing only review and document IDs, listener instance, phase, cursor, and an advancing beat. Limit input and reject unsafe files. A healthy worker beats every two seconds; expire evidence after eight monotonic seconds. Check the cursor against durable history. Publish only the phase and applicable cursor under `presentation.host`, never a public setter or task identity. Refresh on transitions and expiry, not every beat. No flag means manual; missing, invalid, or expired evidence means disconnected. Losing live reads also invalidates displayed activity.

Waiting at a processed cursor differs from a newer submission awaiting pickup. Reviewing identifies a fetched submission; responding requires actual response work. Finish comes from durable history, not a heartbeat or exit, and need not mean earlier processing is complete. Show the chat reminder only on manual or disconnected paths. Compare visible message IDs across refresh and reconnect to announce new replies on participated threads without moving focus or treating names as authenticated identities.

## Acceptance and compatibility

Use one real presentation, browser, interactive PTY, CLI, and bound stdio MCP. Verify privacy before sending and two automatic rounds using different source evidence, including a queued reply in the second. Interrupt each process independently. Drop a committed send receipt and interrupt an answer before its result checkpoint. Compare delivery cursors, message IDs, answer counts, unchanged source, and explicit finish last across readers. Repeat client recovery for both interfaces, including a lost finish receipt. Contrast with manual continuation and denied or stale operations. Record supported-host results separately from scripted fixtures.

Upgrade all readers and writers before the first v6 send. Keep v0.18.0 as the verified previous release for native upgrade checks. Preserve the existing Linux and macOS staging, immutable publication, and public verification gates. No revision comparison workflow, structured decisions, dashboard, or other later milestone work.
