# Answer a design question in its own discussion

An agent asks where to store claims. Jo chooses the log instead of the recommended database, explains why and questions a line about copying claims. One send gives the agent both pieces of feedback in order, each with a thread to reply to. Lee can disagree later without erasing Jo’s choice. If the author changes the migration plan, readers can still see what each reviewer actually saw.

## Ask in context

Use ordinary fenced code. In a plain Markdown reader, each block still shows the prompt, the choices or constraints, and any recommendation. This example asks seven questions about one migration. No answers belong in the document.

````markdown
## Preserve the queue during migration

Workers currently share a log. We need a durable record of each claim.

```doct-question
version: 1
id: storage
kind: single
prompt: Where should we keep claims?
option: sqlite One SQLite database per queue
option: log The existing append-only log
recommend: sqlite
```

```doct-question
version: 1
id: evidence
kind: multiple
prompt: Which checks should gate the switch?
option: replay Replay a copy of the old log
option: crash Restart a worker during a write
option: load Measure peak write latency
recommend: replay, crash
```

```doct-question
version: 1
id: priorities
kind: rank
prompt: Rank these goals, most important first.
option: speed Low write latency
option: safety No lost claims
option: cost Low storage cost
recommend: safety, speed, cost
```

We'll copy existing claims before stopping the old writer.

```doct-question
version: 1
id: cutover
kind: approve
prompt: Is the proposed migration sequence acceptable?
recommend: no
```

```doct-question
version: 1
id: retries
kind: parameter
prompt: How many times should a worker retry a lock conflict?
type: integer
min: 0
max: 10
recommend: 3
```

```doct-question
version: 1
id: verified
kind: checklist
prompt: Which results have you verified?
option: counts Claim counts match
option: rollback The old writer can resume
```

```doct-question
version: 1
id: recovery
kind: clarify
prompt: What should happen to writes received during the copy?
```
````

For an editable text parameter, use `type: text` without `min` or `max`. For example, ask `prompt: What should we call the queue?` and suggest `recommend: incoming`.

One possible set of JSON `value` fields, in order: `"log"`, `["replay","load"]`, `["safety","cost","speed"]`, `false`, `0`, `[]`, and `"Pause the writer before copying."` These are seven explicit answers. A reviewer could instead skip any question and comment on the copying step.

## Keep the author’s question separate from review data

Use a fenced block, not hidden comments, embedded forms or a new document format. An ordinary Markdown reader can display the complete question without a renderer extension. A short, ordered field grammar has one interpretation across clients and needs no YAML parser, tag resolution or implicit scalar conversions. Only the author writes the IDs. They are local to the document or option list, not durable review identifiers, anchors or grants.

Use the existing Markdown parse and exact fence boundaries to build one question inventory for a snapshot. Admit only closed top-level blocks with the exact info string. Preserve ordinary code artifact discovery and text selection independently. Never infer a question from HTML, a rendered label, an example inside another fence, a discussion or a comparison overlay. An unknown or invalid field disables the block, not the underlying Markdown.

Collect ID claims even after errors and on malformed candidates. A relaxed match can disqualify an ID but never create a question. A first-match rule would let a duplicate farther down the file redirect an answer. Apply the interactive-questions limits before publishing any entries: 16 MiB of source, 64 candidates, 8 KiB per candidate, 128 KiB combined and at most 32 options per question. Too many options invalidates that block. If a scan limit or missing boundary prevents checking uniqueness, return `question_scan: incomplete` and `questions: []`. Non-Markdown input is `unsupported`; a finished scan with no valid blocks is `complete` with `[]`.

Keep the source-ordered definition and its evidence together. The snapshot supplies `revision`; each question has `version`, `id`, `kind`, `prompt`, any applicable `options`, `type`, `min`, `max` and `recommend`, plus `start`, `end`, `quote` and `digest`. Hash the literal UTF-8 slice with SHA-256, not the rendered content or a re-encoded definition. Preserve interior CRLF and closing whitespace. The final line separator is outside the slice. Even if the digest survives a move or an edit elsewhere, the document revision changes.

## Compose privately in either client

Browser snapshots include the inventory even when article markup is unchanged. Terminal and agent source clients request `Doct-Questions: 1` with `Doct-View: source`, including on refresh and preflight. Keep `Doct-Work: 1` independent: request each header once, and derive work from visible discussions if an older listener omits it. Only the rendered view includes `summary`. Check binding, source bytes, inventory and visible answer evidence before use. Without the extension an old listener still supports ordinary review, not new answers or a claim that no questions exist. Keep old source response shapes for unnegotiated, answer-free reviews. Never suppress visible typed answers to appease an older reader.

Both clients navigate questions in document order and return to the mapped fence. Distinguish repeated labels by ID. Show recommendations as advice, never checked inputs. Offer answer controls only in a presentation accepting new feedback. Use accessible groups, explicit rank moves and keyboard actions beside the browser source, outside selectable spans. In the terminal, use help and the command palette to open a scrollable editor. Keep focus, caret, draft and rank order across unrelated refreshes and resizing. Form restoration, a paste, a shortcut typed in an editor or leaving a question must not queue or send work.

Validate the original input without truncation. For sets, construct the submitted array in source order; for rankings, preserve the reviewer’s explicit order. Show skipped, declined, zero and reviewed-with-no-checks as different states. Require an explicit queue action even for a complete ranking or empty checklist. An explanation can be multiline; the typed text value is one line. Revising replaces the item in place. Cancelling restores the previous item, not a partial edit. Preview the value, explanation or generated summary, target, reviewer, mixed item order and permanent-note disclosure before **Send review**. Never send behind an unfinished edit. Finish remains a separate action.

On a source change, retain private input and block a new send. Require explicit inspection and reselection of each unchanged question on the new revision. A changed definition needs a fresh choice. A missing, ambiguous or unverifiable question cannot be renewed. Do not silently rebase, substitute an ordinary comment, or discard another stale item.

## Preserve the draft and the exact attempt

Keep answers in the existing private draft scoped to reviewer, presentation, document and listener. No typing, selection, value or draft reaches presence, a pass, another tab, the host, normal checkpoints or a server autosave. Warn before voluntary loss where possible. Only explicit encrypted recovery for this draft may save it locally. Preserve the existing eligibility, size, binding and competing-save checks and keep recovery codes out of saved records.

Extend both checkpoint readers and writers. Distinguish unfinished input, including invalid intermediate text, from the queued value it would replace. Preserve stale flags, original evidence and preview positions. On unlock, validate the saved state before use. Recheck current eligibility for new work, not to rewrite a pending operation. Keep older answer-free drafts and pending operations readable.

Freeze the reviewed revision, exact ordered payload, guards, submission ID and original cursor floor before transmission. With recovery enabled, save the pending operation first and recheck the generation before posting. The browser pins the original submission key and reuses the exact sealed bytes on deliberate retry. The terminal checks and sends on one connection per attempt. Neither follows redirects, automatically retries nor switches listeners. Only deliberate recovery on a freshly trusted resumed listener can rebind the instance and reseal the same intent. Save that binding first.

A lost receipt is uncertainty, not rejection. Keep the attempt frozen through source changes, moderation and finish. A matching receipt clears only the confirmed work. Only checked nonpublication can release an uncertain attempt for editing. A failed preflight or a listener that cannot decrypt the request cannot establish nonpublication.

## Publish one batch

An answer is an optional `answer` object on one opening text comment, never an artifact `target`, reply, special finish or separate operation. For the approval above, the comment carries the exact `start` and `quote` and an `answer` with `question_id: cutover`, the block `digest`, `kind: approve` and `value: false`. The batch carries the reviewed revision. A supplied nonblank `body` is the explanation. Omit `body` for a deterministic summary, for example ``Answer to `cutover` (approve): `false` ``. Use compact JSON for the value, escaping backticks and `@` in strings as `\u0060` and `\u0040` to prevent closing the code span or creating a mention. Explicit blank or null is invalid.

1. Under the write lock check authority, binding, strict request shape and stored evidence. Reconcile a committed submission ID before testing today’s revision, questions, guards or finish. Include the typed intent, position, original selection and explanation presence in the request digest. Exclude the listener instance. Supplying the generated summary is not the same intent as omitting the explanation.
2. For a new send, check all items against one pre-send view. Require the current reviewed revision and a complete scan of the actual source for answers. Match start, full quote, ID, digest, kind and allowed typed value. Reject a second answer to the same question within one submission. A later submission creates a distinct discussion. Keep ordinary comments possible without an eligible inventory.
3. Stage all new openers, queued replies, note, delivery and any format upgrade. Preserve combined reply indices and comment order. Keep the existing 100-item, 1 MiB JSON, 1 MiB plus 93-byte sealed, 16 MiB presentation review and 32,768 array-entry limits. Include answer arrays and recovery records. Recheck the source before the one atomic sidecar replacement. A bad item or over-limit result publishes nothing.
4. Return the existing receipt with one cursor, ordered thread IDs and any reply IDs. Return no answer payload or separate answer IDs. Do not finish, decide a proposal, advance a pass or edit Markdown.

## Retain evidence, not a second copy of the answer

| Evidence | Meaning |
| --- | --- |
| `messages[0].answer` | Immutable typed choice while the opener is visible. Its body is editable; never parse the body to reconstruct a choice. |
| Delivery revision, original start and thread `original_quote` | Exact question seen at submission, independent of the current discussion anchor. |
| `answer.digest` | Fingerprint of that fence, not of the surrounding document or the reviewer. |
| Delivery item `answer_digest` | SHA-256 binding of the opener, original selection and typed answer, distinct from the artifact `target_digest` and request digest. |
| Derived `answer_selection` | Original revision and byte range plus current staleness, projected only for a visible answer. |

Use separate digest domains for the answer binding and the opening message identity. Bind the slot to its immutable delivery, thread, author, creation time and original answer evidence. Preserve enough identity and original message fingerprints to check even a retired slot. Validate one matching submitted opener per answer. Check retained values against the standalone original fence even without its original file. If the reviewed source is available, also verify the exact occurrence and unique question in the complete document. A newer source is not evidence of corruption. Bound the extra nesting for arrays in saved or prior messages without relaxing record budgets or accepting arbitrary fields.

Reconcile retries against original creation evidence and the frozen request, not the current explanation or a regenerated definition. A different intent conflicts. Inconsistent evidence cannot produce a receipt or prove rejection. An exact committed retry returns the original result for the active instance without another delivery, even after purge. Hashes can confirm guesses about predictable values; they are neither encryption nor authentication.

Include the answer in guards, address fingerprints, visible change detection and review-pass comparisons. Editing the explanation can stale a report on it. Reattachment moves the discussion only. Withdrawal clears the body and answer from the visible slot; hiding removes the thread. Only authorized undo restores retained content. Purging removes the selected recovery payloads, not the permanent delivery boundaries, cover note, independent replies or opaque evidence. Raw sidecars can contain undo data. Independent quotations, private offline copies and previously shared files are not recalled.

Merge compatible histories by identity, never by display name, question ID or timestamp. Refuse rewritten bindings and conflicting actions. Preserve compatible offline replies without permitting offline introduction or substitution of answers or deliveries. Promotion and migration keep valid evidence. Editable sharing copies omit undo payloads. Passive exports with discussions include only visible feedback. Sharing without discussions sends no answers. History, comparisons, sync, passes, notifications, replay and diagnostics must not reintroduce removed content.

## Continue with the answers

`doct questions PATH|URL [--json]`, workspace `doc ID questions` and MCP `questions` read one authorized snapshot, not a delivery log. Use the reader role and existing path, document and grant checks. A workspace call requires its document ID. Do not accept an alternate path or write arguments. Return the scan and current questions with `answered`, plus visible `answers` in review order, including resolved threads. Bound the aggregate to 32,768 answer rows and array elements combined and 16 MiB of decoded answer-row strings as defined in agent-review. Fail rather than truncate. Keep `read` unchanged.

An answer is current only on the reviewed revision with a complete scan, matching question evidence and the discussion still anchored and attached to that selection. A changed label, an unrelated save or reattachment elsewhere makes it stale. Keep stale choices tied to the original labels and range. Restoring exact evidence permits verification again. `answered` means at least one current visible answer, even `false` or `[]`. Report every conflict without choosing a winner. An unsupported or incomplete scan leaves visible historical answers stale, not lost.

Wait streams, `doct feedback` and local `--review` MCP `feedback` keep the original presentation, submission and cursor. Project the current visible opener with its answer, reviewed selection, current revision, location and stale state. Recompute visible reply indices after moderation. Never move the answer to a surviving reply. Keep `summary` and `work` for discussion state and follow the thread by ID; neither replaces a delivery cursor.

The continuation host matches the saved task, presentation, document, exact opener and submitted choice before replying. Inspect the current `thread` and use its revision and whole-thread guard for an authorized reply. Reconcile lost confirmations by stable IDs and fresh evidence. Stop affected work on stale, changed, hidden, conflicting or unverifiable evidence instead of redirecting a reply or skipping a cursor. A local CLI reply is separately authorized, not a fallback for a failed bound write. Display names never establish identity.

## Keep decisions declarative

All supplied text is untrusted. Render labels and values literally, escape output for each client and keep terminal controls inert. Never open named files, fetch resources, run instructions, evaluate templates, introduce forms from supplied markup or treat a choice as authorization. No answer writes through MCP or ordinary live discussion operations. Approval does not answer a named request, accept a proposal, implement a choice or finish the presentation.

## Compatibility and acceptance

Upgrade readers and writers before the first answer. That publication alone introduces the v8 requirement. Reading, starting a presentation, saving a draft and failed sends never upgrade. Preserve v1–7 encodings and digest inputs when new fields are absent, including earlier deliveries, reply validation on every supporting version, old pending journals and draft retries. Validate retained history in v8 and never downgrade, even after purge. A v0.20.0 reader must refuse v8 review access without modifying either file. Use the verified public v0.20.0 release for native upgrade checks, not a source rebuild.

Use the sample above for the four #93 scenarios. Prove the full workflow with the real listener, browser, keyboard-only terminal in a PTY, CLI and bound stdio MCP. Inspect network and local retention before send, independent reads and the original bytes after send, and deliberate retry after a lost receipt. Include malformed, stale, hostile, rejected and moderated cases. Record checks and release evidence separately from these proposed outcomes.
