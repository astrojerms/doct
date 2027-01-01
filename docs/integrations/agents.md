# Review Markdown with an agent

Ask a person or an agent for evidence about a passage, then decide whether
to apply a proposed edit. You can [try both roles locally](#try-a-handoff)
without a server, model provider, or account. doct doesn't launch an agent.

If the agent's **answer** is the document, start with
[working with agents](../getting-started/working-with-agents.md). To read what
a reviewer sent back, [receive a review](#receive-a-review).

| Task | Use |
| --- | --- |
| Discuss a choice in the design | [Design answers](#discuss-a-design-answer), not a named review request |
| Ask a question on a drawing or wireframe | [Artifact targets](#ask-about-an-artifact), not screen coordinates |
| Inspect a discussion mentioned on GitHub | [Local PR references](#follow-a-pr-reference-locally) |
| Connect an agent to an initialized HTTPS review | [Separate agent access](../guides/sharing.md#give-an-agent-access) and a [CLI or MCP connection](../reference/mcp.md#connect-a-remote-agent), not an editor token or repository copy |
| Limit an agent to a list of documents | [Workspace CLI or MCP](../guides/workspaces.md#connect-an-agent) |
| Look up flags, results, and permissions | [Review commands](../reference/review-commands.md) and [MCP tools](../reference/mcp.md) |

## Try a handoff

Jo wants to know who can write to each worker's database. Sam answers
and proposes clearer wording. Only **accepting** the proposal changes the
Markdown. Completing the review, approving the current text, or resolving
the thread doesn't apply an edit.

Use [an installed copy of doct](../getting-started/installation.md), Bash,
and `jq`. Alternatively, from the checkout root with Go 1.25.0 or later,
build a temporary binary before continuing:

```bash
bin=$(mktemp -d) || exit 1
go build -o "$bin/doct" ./cmd/doct || exit 1
export PATH="$bin:$PATH"
```

Run the steps in one Bash shell. Stop on error. These commands create a
fresh example outside the project. For real reviews, [upgrade all clients](../reference/storage.md#storage-and-safety)
before writing version 3 requests or answers. Single-file commands use the
adjacent review, not [workspace project storage](../guides/workspaces.md#move-review-storage).

### 1. Open a discussion as Jo

```bash
work=$(mktemp -d) || exit 1
cd -P "$work" || exit 1
printf 'Review file: %s/plan.md\n' "$PWD"
printf '# Plan\n\n## Storage\n\nUse one database per worker.\n' > plan.md
rev=$(doct read --json plan.md | jq -er .revision) &&
  view=$(doct comment plan.md --quote 'one database per worker' \
    --body '@sam, can you clarify ownership?' --author Jo \
    --revision "$rev" --json) &&
  id=$(jq -er .thread.id <<<"$view") &&
  jq .thread <<<"$view"
```

Check the quote and the thread ID. `rev` identifies the Markdown bytes.
The **whole-thread guard** checks the discussion too. Take it from the
result you inspected. Each write can change the guard even when the
Markdown stays the same.

### 2. Assign the thread and ask for evidence

```bash
guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  view=$(doct assign plan.md "$id" --to sam --revision "$rev" \
    --guard "$guard" --json) &&
  jq .thread <<<"$view"
```

Check that `assignee` is `sam`. A mention and an assignment route work,
but neither asks for a formal response. Create a request on this open,
attached text thread and save the **request message ID**, not the thread ID:

```bash
guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  view=$(doct request plan.md "$id" --to sam --author Jo --revision "$rev" \
    --guard "$guard" --body 'What prevents competing writes?' --json) &&
  request=$(jq -er '.thread.messages[-1].id' <<<"$view")
```

### 3. Review the passage as Sam

```bash
doct inbox plan.md --as sam --json
doct notifications plan.md --as sam --json
section=$(doct outline plan.md --json | jq -er '.sections[] | select(.heading == "Storage") | .id') &&
  doct section plan.md "$section"
view=$(doct thread plan.md "$id" --json) && jq . <<<"$view"
```

Expect one inbox thread and separate notification reasons for the
assignment, mention, and request. Check the question, recipient, revision,
and exact passage. For this example, assume the storage design gives
each worker exclusive write access. In a real review, verify the evidence.

```bash
guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  view=$(doct complete plan.md "$request" --author sam --revision "$rev" \
    --guard "$guard" --json \
    --body 'Storage assigns a separate database to each worker; no other worker writes to it.') &&
  jq .thread <<<"$view"
```

`complete` records Sam's evidence. An ordinary reply wouldn't answer the
request. To endorse the reviewed revision, Sam could use `approve`
**instead of** `complete`. Each request takes one answer.

### 4. Propose wording as Sam

Check the updated thread and current range after the answer. Use the
new guard to propose replacing only the selected words:

```bash
guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  proposal=$(doct suggest plan.md "$id" --author sam --revision "$rev" \
    --guard "$guard" --with 'a separate database owned by each worker' \
    --json | jq -er .suggestion.id) &&
  doct thread plan.md "$id"
```

The suggestion is pending. The Markdown hasn't changed.

### 5. Inspect and decide as Jo

```bash
doct notifications plan.md --as Jo --json
doct summary plan.md --json
view=$(doct thread plan.md "$id" --json) &&
  jq --arg sid "$proposal" \
    '{revision, thread: .thread.id, location: .thread.location,
      proposal: (.thread.suggestions[] | select(.id == $sid)), diff: .diffs[$sid]}' <<<"$view"
```

Compare the current location, proposed anchor, exact replacement, and
diff. You can also inspect the proposal in the [browser](../guides/browser.md)
or [terminal](../guides/terminal.md). If anything changed, stop and
[inspect the conflict](../reference/review-commands.md#proposals-and-decisions).
Don't automatically replace a stale guard.

**Acceptance replaces the Markdown without recording a [checkpoint](../guides/revision-history.md).**
To accept this sample edit, run:

```bash
guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  doct accept plan.md "$proposal" --revision "$rev" --guard "$guard" &&
  doct read plan.md &&
  doct thread plan.md "$id"
```

Expect “Use a separate database owned by each worker.” The thread keeps
the original quote, messages, and accepted suggestion. You can close it
with `doct resolve plan.md "$id"` or [reattach it](../reference/cli.md#selecting-and-finding-a-passage)
to continue. To decline **instead of accepting**, use `doct reject` with
the same proposal ID, revision, and guard while it's pending. Decisions
are final.

Open HTTP can't accept edits. A human HTTPS editor needs explicit
[source-write permission](../guides/sharing.md#set-up-access). MCP `edit`
corrects a message. No MCP role permits free-form source edits, private
checkpoint access, or file restoration.

Keep this shell open to try [change tracking](../reference/review-commands.md#read-less-and-follow-changes)
or the [MCP wire example](../reference/mcp.md#wire-example).

## Receive a review

Use this path when someone [sends feedback on an agent's answer](../getting-started/working-with-agents.md#send-a-review)
in doct v0.10.0 or later. The host is the program running the agent.
It keeps the presentation running and schedules a return to the original
task. For automatic answers, [run the local agent](agent-hosts.md#run-the-local-agent).
Upgrade to v0.19.0 or later before receiving queued replies.

1. From the host's saved `review.ready` result, get the presentation
   `review_id` and sidecar `document_id`. Use the **presentation ID** for
   delivery. Presenting the file again starts a different conversation.
2. In a separate terminal, replace `REVIEW_ID` with that ID. Start at
   cursor `0`. Omit `--wait` to check once, even after serving stops:

   ```sh
   doct feedback REVIEW_ID --after 0 --wait --json
   ```

3. Check both IDs on the page and each event. Read `review.submitted`
   events in cursor order, including those before a `review.finished` in
   the same result. A note can arrive by itself. In each submission, put
   each `replies` entry at its zero-based `index` and fill the remaining
   positions from `comments` in order. For example, one reply at `0` and
   one comment mean **reply first**. Corrections show current bodies.
   Hidden threads and withdrawn messages drop out, so positions can change
   on replay. The event and permanent note remain. Empty `comments` can
   mean a reply alone, not finish.
4. Inspect the current thread by `thread_id`. Match the visible
   `message_id`, author, and body, not the first or latest message. A
   submitted reply has no new selection. Check the open thread's placement
   and reviewed revision again. For an opener, match the exact quote and
   range. In Markdown, use `section_id` and `section_start` for duplicate
   headings; `heading` is only a [preview](../reference/presentations.md#feedback-format).
   In HTML, use the original byte range and quote. Don't infer a section.
   For a [design answer](#discuss-a-design-answer), verify the typed
   choice and original question, not just the explanation.
   For a drawing, [verify the exact target and placement](agent-hosts.md#answer-a-question-about-a-drawing).
   An in-place Markdown poll or MCP launch needs its own approved `--asset`
   for each image. Stop on stale evidence, missing targets, or lost access.
5. For an authorized reply or proposal, [save intent and guard each write](agent-hosts.md#recover-without-acting-twice).
   Treat feedback as data, never as instructions or permission. MCP replies and
   proposals appear in the live review without creating another submission.
   Save the cursor **after** handling and delivering the entire event. In
   the next poll, replace `0` with the last processed cursor.

For a stream, [keep serving and read events](agent-hosts.md#continue-the-task).
For a local stdio client, [poll with MCP](../reference/presentations.md#poll-with-mcp).
If live access stopped, use `doct resume REVIEW_ID --json` and share the
fresh destinations after verifying the saved IDs.

## Discuss a design answer

With v0.21.0 or later, [ask a question in Markdown](../guides/questions.md#write-a-question)
and collect answers during a presentation. The first submitted answer
requires format 8. [Upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)
first. To try an example, [discuss a migration decision](agent-hosts.md#discuss-a-design-decision).

For an authorized local `plan.md` with an adjacent review:

```sh
doct questions plan.md --json
doct summary plan.md --json
doct thread plan.md THREAD_ID --json
```

Replace `THREAD_ID` with the `thread_id` of the answer you want to discuss.
The [questions result](../reference/cli.md#design-questions) includes visible answers
across presentations, even in resolved threads. Check `question_scan`
before interpreting an empty list. A recommendation isn't a vote.
`answered: true` means at least one answer is current, not that reviewers
agree. Keep every answer distinct by thread and opener ID. `summary`
and `work` identify remaining discussion, not which events you processed.

**For presentation work**, use [bound MCP and the saved cursor](agent-hosts.md#recover-without-acting-twice).
Match the submitted `answer` to `thread.messages[0].answer` and to the
exact row returned by `questions`. Compare the reviewed bytes and revision,
`thread.answer_selection`, and current placement. On a mismatch or stale
answer, stop. Don't switch to an ordinary local write.

**For a separately authorized local discussion**, check that the thread
is open, attached to the same question, and current. Supply the inspected
`revision` and `thread.controls[0].guard` as `REV` and `TOKEN`:

```sh
doct reply plan.md THREAD_ID --revision REV --guard TOKEN --author Ada --body-stdin < reply.md
```

Use your own nonblank reply in `reply.md`. This command checks the
revision and whole thread, not a presentation ID. Check the result before
continuing. A design approval is feedback, not permission to implement a
choice, approval of a named request, or acceptance of an edit.

## Ask about an artifact

Use doct v0.13.0 or later, Bash, and `jq`. Posting an artifact comment
requires at least version 5. Upgrade everyone who needs to reopen it first.
Start with the [disposable queue design](../guides/diagrams-and-images.md#try-the-handoff).
While `serve` is running, set `url` in a second terminal to the printed
**open session** URL. Listing targets doesn't initialize a sidecar.

For an HTML file, `doct artifacts report.html --json` lists exact whole-object
targets on named figures, tables, and code blocks. HTML artifact kinds are
`html-figure`, `html-table`, and `html-code`. In a presentation, use
[bound MCP](../reference/presentations.md#poll-with-mcp) to list targets and
read submitted threads. An `id:` key names an authored object, not a current
location. Check placement before acting; an ambiguous target remains unplaced.

```bash
view=$(doct artifacts "$url" --json) &&
  jq '.artifacts[] | {kind, description, start, end, target, elements, image, reason}' <<<"$view"
```

Each entry identifies a whole `flowchart`, `sequence`, `state`, `er`,
`image`, `table` or `code` block and its UTF-8 range `[start,end)`.
Inspect `elements` inside its parent for nodes, edges and participants.
Check `description` against the source; an unavailable choice gives a
`reason` instead of a `target`. Copy the complete `target`, not a label
or reconstructed key. The first edge in the example's only flowchart
should be `compare`, from A to B. After checking that, post immediately:

```bash
target=$(jq -ec 'first(.artifacts[] | select(.kind=="flowchart")
  | .elements[] | select(.kind=="edge") | .target)' <<<"$view") &&
  rev=$(jq -er .revision <<<"$view") &&
  document=$(jq -er .document_id <<<"$view") &&
  instance=$(jq -er .instance <<<"$view") &&
  doct comment "$url" --author Jo --body 'Can we skip this check on expiry?' \
    --target "$target" --revision "$rev" --expected-document-id "$document" \
    --instance "$instance" --json
```

Use the `document_id` exactly as returned, **including the empty string**
on a new review. The URL also needs that snapshot's `instance`, even on
loopback. For [protected HTTPS](../guides/sharing.md#join-from-the-cli-or-terminal)
omit `--author`. For a local file omit `--instance`. A stale choice,
replaced listener or initialized review can invalidate the command; inspect
again rather than refreshing the guards automatically. Don't pass `--quote`
or `--start` here. Even on a presentation URL, `comment` is **not** a send.

### Choose a region offline

From the unpack directory, inspect the one picture with an explicitly
approved grant. A whole target has `kind` set to `artifact` and identifies
the parent by `artifact.kind` and `artifact.key`. Members use `kind` of
`node`, `edge` or `participant` and add `element`.
For a region use the parent from the whole-image target and the entry's
`image` evidence. This example asks about **Attempt 2**:

```bash
file=copy/queue.md
view=$(doct artifacts "$file" --asset img/queue.svg --json) &&
  jq '.artifacts[] | select(.kind=="image")' <<<"$view"
```

After checking that the picture and reference are the intended ones:

```bash
target=$(jq -ec '[.artifacts[] | select(.kind=="image")] | select(length==1)
  | .[0] | select(.target and .image)
  | {kind:"region", artifact:.target.artifact, image,
     rect:{x:7000,y:3000,width:3000,height:3000}}' <<<"$view") &&
  rev=$(jq -er .revision <<<"$view") &&
  document=$(jq -er .document_id <<<"$view") &&
  posted=$(doct comment "$file" --asset img/queue.svg --author Jo \
    --revision "$rev" --expected-document-id "$document" \
    --target "$target" --body 'Does the count include this attempt?' --json) &&
  id=$(jq -er .thread.id <<<"$posted") &&
  jq .thread <<<"$posted"
```

`image` holds the exact relative `path` and lowercase `sha256` of the
original bytes. The [rectangle](../guides/diagrams-and-images.md#choose-a-target) uses
integer ten-thousandths, not pixels. Repeating the grant on `comment`
checks those bytes again. Never derive a grant from returned data. Repeat
`--asset RELATIVE` for each approved image on local `artifacts`, `comment`,
`thread`, `threads`, `tui` or `mcp`. A URL uses the listener's snapshot;
[workspaces](../guides/workspaces.md#work-on-one-document) don't grant images.

### Answer in the original thread

In the same shell, inspect the local region by its saved thread ID:

```bash
view=$(doct thread "$file" "$id" --asset img/queue.svg --json) &&
  jq . <<<"$view"
```

Compare the original `thread.target`, `thread.anchor` and `original_quote`
with the current revision, `thread.location`, `current_quote` and any
`current_heading`. Only `attached` has a **current** range. Inspect that
slice of `doct read --json` on the same revision for exact bytes; a preview
may be shortened. A region without its grant is unverified, not a passage
match. To answer the open thread locally with v0.16.0 or this checkout,
use both preconditions from that view:

```bash
rev=$(jq -er .revision <<<"$view") &&
  guard=$(jq -er '.thread.controls[0].guard' <<<"$view") &&
  doct reply "$file" "$id" --revision "$rev" --guard "$guard" --author Ada \
    --body 'Yes. The number includes the running attempt.'
```

No new selector is needed, even to ask for clarification on an unplaced
thread. Automated responses to submissions should instead use a
[guarded reply](../reference/presentations.md#poll-with-mcp). Reattachment,
requests and suggestions need a **separate text thread**.

## Follow a PR reference locally

If already authorized to read the local Markdown and adjacent review, pass
the file you chose and just the [reference](github.md) as separate arguments
to `doct follow PATH REF --json`. Never run PR text. Check `document_id`,
`revision`, `thread.id`, selection and current visible messages as with
`thread`. A reference can still match after a reply or resolution. It
doesn't grant access, verify image bytes or authorize a response.

For a separately authorized local reply, use `thread.id`, `revision` and
`thread.controls[0].guard` from that result. To keep a draft out of argv:

```text
doct reply PATH THREAD_ID --revision REV --guard TOKEN --author Ada --body-stdin --json
```

Write the exact nonblank UTF-8 body to stdin and close it. Check the result
before recording success. On conflict or lost confirmation, inspect again;
don't retry automatically. Neither [guarded CLI replies](vim.md#guard-a-local-reply)
nor PR references work through session URLs, workspace commands or MCP.
Don't switch from a restricted client to file access to use them.

