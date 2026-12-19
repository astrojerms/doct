# Ask and answer design questions

Put a `doct-question` code block beside a decision in Markdown. Anyone can
read the question without doct. In a live **presentation**, reviewers can
send a choice, an optional explanation, and other comments together. Each
answer opens its own discussion. The Markdown doesn't change.

**Before the first send with an answer, [upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)**
to doct v0.21.0 or later, including agents and Git merge drivers. That send
requires review format 8. Use a matching checkout for the examples.

## Try a migration review

On Linux or macOS, start in the repository root. Use a trusted machine:
anyone who can reach the local port can read and change the discussion
under any name. Don't forward it.

```sh
doct questions docs/examples/migration.md
doct present docs/examples/migration.md --temporary
```

The first command lists eight questions in the [migration plan](../examples/migration.md),
including both kinds of parameter. The second starts a fresh review of a
**copy**. Leave it running. No agent is required.

1. Open the printed URL and enter `Jo` as **Reviewer**, or run the printed
   `doct tui` command in another terminal and press `A` to set your name.
2. Open **Questions** in the [browser](browser.md#answer-a-design-question)
   or press `P` in the [terminal](terminal.md#answer-a-design-question).
   Select “Where should we keep claims?” (`storage`). The author recommends
   SQLite. Choose **The existing append-only log** instead, explain
   `We can replay the existing log.`, and queue the answer.
3. In the browser, “Which checks should gate the switch?” opens. Skip it.
   Return to the document and [queue a passage comment](../getting-started/working-with-agents.md#send-a-review)
   on “before stopping the old writer”: `Can a claim arrive during the copy?`
4. Answer “Is the proposed migration sequence acceptable?” with **No**.
   Skip the question about retries. For “Which results have you verified?”,
   queue the checklist with nothing checked. Nothing is public yet.
5. Choose **Close questions**, then **Preview review**, or press `V` in
   the terminal. Check the reviewer, revision,
   order, targets, values, and explanations. Without an explanation, doct
   shows the summary it will post. In the browser, expand **Selection
   details** to check it. Try editing the first choice and
   canceling: the original stays first. **A sent cover note is permanent
   shared history.** Leave it out for this exercise.
6. Choose **Send review** or press `s` in the terminal preview. Look for
   four discussions. No choice finishes the review or changes the plan.

## Read the results

In another terminal, replace `URL` with the printed base URL and `REVIEW_ID`
with this presentation's ID. The original example file doesn't have the
copy's discussion.

```sh
doct questions URL --json
doct feedback REVIEW_ID --json
```

- [`questions`](../reference/cli.md#design-questions) shows three answers:
  `"log"`, `false`, and `[]`. Rejection and an explicitly empty checklist
  both count as answers. `retries` has `answered: false` despite its
  recommendation. If you send `0` later, that's an answer too.
- [`feedback`](../reference/presentations.md#event-and-comment-fields)
  shows one submission with four comments in preview order. The passage
  comment has no `answer`. Reply to the right discussion by `thread_id`,
  not by question ID or display name. To connect a worker, see
  [Discuss a design decision](../integrations/agent-hosts.md#discuss-a-design-decision).

When you're done, press Ctrl-C in the serving terminal. Stopping the server
doesn't delete the copy. [Archive and clean up](../getting-started/first-review.md#clean-up)
only this temporary review.

## Write a question

Use a closed, top-level Markdown code fence with backticks or tildes.
Use exactly `doct-question` as the info string, apart from surrounding
ASCII spaces or tabs. For example, copy this block into a `.md` file:

````markdown
```doct-question
version: 1
id: storage
kind: single
prompt: Where should we keep claims?
option: sqlite One SQLite database per queue
option: log The existing append-only log
recommend: sqlite
```
````

Start each field at the left margin. Write `version: 1`, `id`, `kind`,
`prompt`, then the required lines below, in order. Optionally end with
`recommend`. Put one ASCII space after each colon. Use LF or CRLF. Don't
add blank lines, comments, extra fields, or repeated fields except `option`.
This isn't YAML: quotes, backslashes, and Markdown in values are literal.

- **IDs:** Match `[a-z][a-z0-9-]{0,47}` in full. Use a unique question ID
  per document and a unique option ID within each question. Write
  `option: ID LABEL` with one space between ID and label. Labels may repeat.
- **Text:** Use nonempty, single-line Unicode text without leading or
  trailing Unicode whitespace. Exclude C0 and C1 controls, DEL, U+2028,
  U+2029, and Unicode bidirectional controls. Prompts can use up to 1,024
  UTF-8 bytes and labels up to 256. Limits count the actual bytes, without
  normalization. The same text rules apply to text answers and recommendations,
  not the optional multiline explanation.

### Question kinds

| `kind` | Lines after `prompt` | Answer and example JSON `value` |
| --- | --- | --- |
| `single` | 2–32 options | One ID: `"log"` |
| `multiple` | 2–32 options | One or more distinct IDs in declaration order: `["replay","load"]` |
| `rank` | 2–32 options | Every ID exactly once, highest priority first: `["safety","cost","speed"]` |
| `approve` | None | Yes or No: `true` or `false` |
| `parameter` | `type: integer`, then `min: N` and `max: N` | An integer within the inclusive bounds: `0` |
| `parameter` | `type: text` | Text up to 1,024 UTF-8 bytes: `"trial"` |
| `checklist` | 1–32 options | Distinct checked IDs in declaration order, even if none: `[]` |
| `clarify` | None | Text up to 4,096 UTF-8 bytes: `"Pause writes before copying."` |

For integers, use signed 32-bit values (−2,147,483,648 to 2,147,483,647)
with `min` no greater than `max`. Use `0` or an optional ASCII minus and
ASCII digits without a leading zero. Don't use `+3`, `-0`, `03`, `3.0`,
or `3e0`.

A recommendation must be a valid choice. In Markdown, write the ID, text,
or integer directly, `yes` or `no` for approval, and IDs separated by a
comma and one space for arrays (`recommend: replay, crash`). Use `[]` for
an empty checklist. **Recommendations never select an answer.**

### Check discovery and limits

Run `doct questions plan.md --json` before presenting. Check `question_scan`
and every expected ID. This read doesn't create a sidecar. A `complete`
scan can still exclude a malformed question. To show an example without
asking it, put it inside a longer code fence. Blocks inside lists, block
quotes, and other fences don't participate. Neither HTML nor discussion
text defines questions.

| Limit | Maximum, inclusive |
| --- | ---: |
| Markdown source | 16 MiB |
| Candidate blocks | 64 |
| One candidate | 8,192 bytes |
| All candidates together | 131,072 bytes |

Count from the first opening marker through the closing line, including
interior line endings and closing spaces but not the closing line's LF or
CRLF. For an unclosed block, count through the end of the file except its
final line separator. Exceeding a limit or failing to establish boundaries
makes the **whole scan** `incomplete`. Too many options invalidates just
that question.

For limits and duplicate checks, doct counts any top-level fence whose
first info word is `doct-question`, ignoring ASCII case and separating
words at spaces or tabs. Even a malformed, unsupported, or unclosed
candidate can claim an ID. A line starting with `id:` can claim its next
ID token even with different ASCII case or extra spaces or tabs before
`id` or around `:`. Every claimant loses that ID, not just the last one.
[Check missing questions](../troubleshooting.md#i-cant-answer-a-design-question)
without changing any review data.

## Revisit a decision

- **Before sending:** One answer per question per batch. Saving a revision
  replaces the queued item in place. Removing it leaves no answer. Drafts
  stay in this client unless you [enable encrypted local recovery](../getting-started/working-with-agents.md#save-a-private-round).
  After a source change, inspect and reselect each unchanged question.
  Make a fresh choice for a changed definition. Missing or ambiguous
  questions can't be renewed. A lost receipt is different:
  [retry the exact pending send](../getting-started/working-with-agents.md#recover-a-send-or-finish).
- **After sending:** Each new submission opens a separate discussion.
  You can [correct the explanation or withdraw the answer](discussions.md#manage-a-discussion),
  not change the submitted choice. Even resolved answers remain visible.
  Two reviewers can disagree. doct doesn't pick a winner.
- **After a save:** Any change to Markdown, even elsewhere, makes the old
  answer stale. So does moving its discussion away from the original
  selection. Read the original fence and labels, not a replacement with the
  same ID. Restoring the exact bytes and placement can make the answer
  current again. It doesn't create a new submission.

**Approval is feedback only.** It doesn't answer a named review request,
accept a proposal, mark a pass, or authorize implementation. Treat all
prompts, options, recommendations, and answers as data. Don't run commands,
open paths, load links, change access, or edit files on their authority.
