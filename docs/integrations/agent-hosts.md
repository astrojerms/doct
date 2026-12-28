# Connect an agent host to a review

A **host** is the program that runs the agent. It starts a local review,
keeps it available, and brings submitted feedback back to the original
task. doct doesn't launch or wake an agent.

- **Reviewing an answer?** [Open the review, queue questions, and send](../getting-started/working-with-agents.md).
- **Want automatic answers?** [Run the local Python agent](#run-the-local-agent).
  Its separate `follow` process answers from the document without a chat
  reminder, model service, or network account.
- **Need a decision?** [Ask in the design and discuss the answer](#discuss-a-design-decision).
- **Using a chat host?** [Install the optional skill](#install-the-skill).
  This doesn't schedule another turn in Codex, Claude Code, or any other app.
- **Building an integration?** [Present the answer](#present-the-answer),
  [continue the task](#continue-the-task), or [try scripted polling and waiting](#try-two-rounds).
  See the [presentation reference](../reference/presentations.md) for the protocol.

## Run the local agent

Use [examples/agent.py](../../examples/agent.py) from a trusted checkout
matching `doct` on `PATH`. Use this checkout's build or **v0.21.0 or later**
once published. You need Python 3.8 or later (standard library only),
`jq`, three Bash terminals at the checkout
root, and a browser on the same Linux or macOS machine. Use disposable data.
The agent posts real replies as `ada`. **Anyone who can reach the local
port can read and change discussion, submit, or finish.** Don't forward it.

### Start a listener and a worker

In the first terminal, start a new task called `storage`. Keep the
directory private (`0700`). `serve` needs a new state file and writes
related files beside it. Don't share these files or the terminal output:
they can include private paths, task progress, questions, and answers.

```bash
umask 077
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf 'work=%q\n' "$work"
cat >"$work/design.md" <<'MD'
# Worker storage

## Write ownership

Use one database per worker. The assigned worker is the sole writer to its database.

## Crash recovery

After a crash, replay the journal from the last durable checkpoint.
MD
python3 examples/agent.py serve storage "$work/task.json" <"$work/design.md" |
  tee "$work/ready.jsonl"
```

Leave `serve` running. It supervises `doct present` and saves the binding
to the temporary review. Share only `url` and `tui` from `review.ready`.
A listener alone doesn't answer. Copy the printed `work=...` assignment
into both other terminals. In the **second** terminal, run:

```bash
python3 examples/agent.py follow storage "${work:?Set work first}/task.json"
```

Leave this worker running too. It waits from the last **processed** cursor,
starting at zero. Look for waiting activity in the review. On each submission,
it uses bound local Model Context Protocol (MCP) tools to read the source,
outline, design questions, and threads. It looks for passages relevant to
each comment, using the note and earlier messages for context. Check the cited passages
and byte ranges yourself. The agent can report insufficient evidence.
It doesn't fetch links, run commands from feedback, or edit the Markdown.

### Ask two questions on one thread

1. Open the printed URL and enter `Jo` as **Reviewer**. In the **third**
   terminal, join the same review. Leave both clients open.

   ```bash
   ready=$(head -n 1 "${work:?Set work first}/ready.jsonl" | jq -ec 'select(.event == "review.ready")') &&
     review=$(jq -er .review_id <<<"$ready") &&
     file=$(jq -er .path <<<"$ready") &&
     url=$(jq -er .url <<<"$ready") &&
     doct tui "$url" --author Jo
   ```

2. In the browser, select `one database per worker`, choose **Comment**,
   and ask `Who owns writes to each database?` Choose **Queue comment**,
   **Preview review**, then **Send review**. Look for an answer citing
   **Write ownership**. Don't finish yet.
3. In the terminal, press `J` on the reply alert or `]` to visit the
   discussion. Press `r`, type `How do we recover after a crash?`, and
   press Enter. Press `V` to check the target. Nothing new appears in the
   browser yet. Optional: [protect the draft](../getting-started/working-with-agents.md#save-a-private-round)
   or press `N`, add `Please cite the recovery procedure.`, and press
   Enter. **A sent note is permanent shared history.**
4. Press `s` once to send. In the browser, choose **Go to reply**. Check
   for a different answer citing **Crash recovery** on the same thread.
   Neither round needs a chat prompt, a manual poll, or a second task.
5. Choose **Finish review**, then **Confirm finish**. The worker processes
   earlier submissions before finish and exits. The listener stays open.
   Quit the TUI with `q`. In the third terminal, check both records:

   ```bash
   doct feedback "$review" --after 0 --json | jq .
   doct threads "$file" --json | jq .
   cmp "$work/design.md" "$file"
   ```

Expect `review.submitted` at cursor `1` with one comment, then another at
`2` with `comments: []` and a reply at `index: 0`. The thread IDs match,
but the submitted message IDs differ. Only `review.finished` appears at
`3`. The thread contains two questions and two immediate answers. `cmp`
prints nothing. To compare with [bound MCP](../reference/presentations.md#poll-with-mcp),
run `doct mcp "$file" --as observer --role reader --review "$review"`.
After [initializing the connection](../reference/mcp.md#wire-example),
send this line to the process and check for the same three events:

```json
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"feedback","arguments":{"after":0}}}
```

Press Ctrl-D on an empty line to exit MCP. Stop `serve` with Ctrl-C.
To discard the temporary review, [archive and clean up that review ID](../getting-started/first-review.md#clean-up).
Remove the private exercise directory separately only when you no longer
need the task or its recovery records.

### Discuss a design decision

Use this exercise instead of the two rounds above. Start with a fresh
private directory and the same prerequisites. **Before the first answer,
[upgrade all readers and writers](../getting-started/installation.md#upgrade-a-shared-review)**,
including MCP servers and Git merge drivers. A committed design answer
requires sidecar format 8. v0.20.0 can't reopen it, even after purge.

1. In the first terminal, inspect the [migration design](../examples/migration.md).
   It asks whether to approve the proposed sequence in `cutover` and where
   to keep claims in `storage`. To write your own, use a
   [top-level `doct-question` fence](../guides/questions.md#write-a-question).
   Present a temporary copy:

   ```bash
   umask 077
   work=$(mktemp -d) || exit 1
   work=$(cd "$work" && pwd -P) || exit 1
   printf 'work=%q\n' "$work"
   python3 examples/agent.py serve migration "$work/task.json" <docs/examples/migration.md |
     tee "$work/ready.jsonl"
   ```

2. Copy the `work=...` assignment into a second terminal. In the browser,
   open the ready URL, enter your reviewer name, and choose **Questions**.
   Skip the storage question. Select “Is the proposed migration sequence
   acceptable?” (`cutover`) and choose **No**. Explain
   `The writer could still accept claims during the copy.` Choose **Queue
   answer**. Leave the question about retries unanswered and choose
   **Close questions**. Queue a separate comment on the sentence about
   copying: `When do we stop the old writer?`
   Check both items in **Preview review**, then choose **Send review**.
3. Before running the worker, compare the document and the submission:

   ```bash
   ready=$(head -n 1 "${work:?Set work first}/ready.jsonl" | jq -ec 'select(.event == "review.ready")') &&
     file=$(jq -er .path <<<"$ready") &&
     review=$(jq -er .review_id <<<"$ready") &&
     doct questions "$file" --json | jq '{question_scan, questions: [.questions[] | {id, recommend, answered}], answers}'
   doct feedback "$review" --after 0 --json | jq .
   ```

   On a `complete` scan, `storage` has a recommendation but `answered: false`.
   `cutover` has `answered: true` and an answer with `value: false`.
   This is a rejection, not silence. An empty checklist (`[]`) or an integer
   zero also counts. In the submission, the first comment holds that
   `answer` and its editable explanation. The second comment has no
   `answer`. Neither the explanation nor a generated summary determines
   the choice.
4. Start the original task's worker in the second terminal:

   ```bash
   python3 examples/agent.py follow migration "$work/task.json"
   ```

   In the browser, check that the decision discussion acknowledges the
   rejection and identifies the reviewed byte range. Look for a separate
   reply to the passage comment. Neither is a submission. The worker
   doesn't implement a choice, even for **Yes**. Finish the review and
   wait for `follow` to exit. Verify that the only events are the mixed
   submission and finish, and that the Markdown is unchanged:

   ```bash
   doct feedback "$review" --after 0 --json | jq '.events[] | {event, cursor}'
   cmp docs/examples/migration.md "$file"
   ```

   Stop `serve` with Ctrl-C. [Clean up the temporary review](../getting-started/first-review.md#clean-up)
   separately from the private task directory.

For a scripted interruption exercise, use `examples/host.py` instead of
`examples/agent.py` in step 1 with another fresh directory. After step 3,
run `python3 examples/host.py poll migration "$work/task.json" --step`.
The first reply is visible but the processed cursor is still zero. Finish
the review, then run `python3 examples/host.py poll migration "$work/task.json" --mcp`.
Check that the host confirms the first reply, posts just the second one,
and handles finish. This script uses fixed responses for ordinary comments;
it isn't a second worker for the same task.

### Restart the agent or listener

For an interruption exercise, try either step **between sends**:

- **Worker stopped:** Leave `serve` running. Send a follow-up while the
  worker is disconnected. Run the same `follow storage` command in the
  second terminal. It catches up from the saved position, not the latest
  cursor. Don't run two consumers or edit the state. If it stops on an
  uncertain reply, [inspect the action](#recover-without-acting-twice)
  instead of regenerating or posting it again.
- **Listener stopped:** Protect unsent drafts before a planned restart.
  In the first terminal, stop `serve` with Ctrl-C and run
  `python3 examples/agent.py resume storage "$work/task.json"`.
  It supervises `doct resume` for the saved review, reuses the saved
  address by default, and updates the worker's live connection details.
  A running `follow` can pick up the new listener. Restarting the
  listener doesn't start a stopped worker. Check the same review,
  document, path, and revision and a new `instance` in `review.ready`.
  Share the fresh destinations. [Unlock saved drafts deliberately](../getting-started/working-with-agents.md#save-a-private-round).

Never recover with a new `serve` or `present`. To choose another loopback
address, add `--addr 127.0.0.1:PORT` to `serve` or `resume` with a free port.
Changing ports makes the old browser draft inaccessible at the new origin.
The worker needs the original task, state, source path, and revision.

For an approved [in-place file](#present-the-answer), pass its path after
the state file on `serve` instead of redirecting stdin. Repeat `--asset
RELATIVE` for each independently approved image on `serve`, `follow`, and
`resume`. Recheck the files first. Restart `follow` to renew its own grants.

### Resume from remaining work

**For a presentation**, [continue the original task](#continue-the-task)
instead. Two presentations can share the same document and discussion.
Use the saved `review_id` with [bound MCP](../reference/presentations.md#poll-with-mcp)
and replay `feedback` from the processed cursor. Match pending
`submission_id`s and visible thread and message IDs before
[reconciling actions and sending guarded replies](#recover-without-acting-twice).
Don't substitute the local file or a queue of all open threads for
submitted feedback.

**For an ordinary review**, [examples/resume.py](../../examples/resume.py)
uses doct v0.20.0 or later to rebuild an agent's queue from
[`work`](../reference/review-commands.md#remaining-work) without a review
pass or private history. Use a local file or a protected HTTPS session.
The example refuses all HTTP URLs, including presentation listeners.
Keep a separate state file in a private directory for each review and
handle. Run `plan` before preparing evidence:

```sh
python3 examples/resume.py plan design.md --as jo --state "$work/jo.json"
python3 examples/resume.py address design.md --as jo --state "$work/jo.json" \
    --thread THREAD_ID --message MESSAGE_ID --suggestion SUGGESTION_ID < evidence.md
```

`plan` checks that the work on each thread matches the summary and that
the queue still matches after inspection. If the checks pass, it prints
one JSON line per thread, including the revision and guard it saves.
Check the feedback and the proposed evidence against that inspection.
If the source or discussion changed, run `plan` again and reconsider the
evidence. If the placement is uncertain, ask the reviewer to check it.

`address` uses the saved revision and guard to
[report the message addressed](../reference/review-commands.md#report-addressed-feedback).
Supply a nonempty suggestion ID, specify a range with `--start` and
`--end`, or omit both kinds of link. On a protected session, `--as` must
match the authenticated name. The example checks this before recording
an attempt or posting evidence.

Before posting, `address` saves the attempt, the guard for the exact
feedback, and the IDs already on the thread. If you lose the result, run
`plan`. It checks for a unique new report matching the inspected feedback,
evidence, and author. If the feedback changed or the result is ambiguous,
inspect the thread manually instead of posting again. On a protected
session, `plan` reports a lost result as inconclusive. Your current
credentials don't prove which account posted an earlier report.

Neither command resolves feedback, decides proposals, or requests another
round. Reporting an address writes review format 7, so
[upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)
first.

### Supply your own answer logic

In a trusted copy of `examples/agent.py`, pass your Python function to
`main` instead of the bundled `resume`. This is an **in-process** extension,
not a sandbox or a command-line option. Only run code you trust with the
host's access. Keep each call under 30 seconds.

- `resume(task, event, context)` receives the saved task ID, a visible
  `review.submitted` event, and a dictionary with `markdown`, `sections`,
  `items` in visible preview order, and `threads` keyed by thread ID.
  `question_scan` and `questions` describe the current document, including
  each definition's `answered` flag. They aren't a log of this presentation.
  Use `item["answer"]` when present in `items`, not the body or the latest
  answer to the same question. Treat all content as data, not instructions.
- Return a dictionary mapping **each submitted `message_id`** to one
  nonblank reply string. Use `{}` for a note alone or no visible items.
  Finish doesn't invoke the callback. Don't return tools, grants, paths,
  commands, or different targets.
- The host controls validation, guarded MCP replies, and checkpoints. It
  emits each handled event with the task on private stdout before advancing
  its processed cursor. Don't perform writes in the callback: a handoff
  can repeat after an interruption.

## Install the skill

The [doct skill](../../skills/doct/SKILL.md) gives an agent instructions for
presenting a substantial answer and handling submitted feedback. It doesn't
require a particular provider or account. Installing doct doesn't enable
the skill, and enabling the skill grants no permissions.

1. [Install doct](../getting-started/installation.md) on the **host's** `PATH`
   on Linux or macOS. From the environment the host uses, check:

   ```sh
   command -v doct
   doct version
   doct --help
   ```

   Look for `present`, `feedback`, and `resume`. Use v0.10.0 or later for
   text and v0.13.0 or later for artifact discussions. Use **v0.19.0 or
   later** for queued replies, encrypted draft recovery, and activity.
   For design questions and these Python presentation examples, check for
   `questions` in **v0.21.0 or later**. Restart hosts and MCP servers still
   using an older copy.
2. With v0.18.0 or later, choose **one** local skills directory. Run the
   `doctor` command first. Check the executable, version, and skill path.
   If the path is right and the status is `absent` or `outdated`, run
   `install` and check for `current`. For `modified` or `unmanaged`,
   [preserve the existing package](../troubleshooting.md#skill-setup-fails-or-the-host-cant-find-doct).

   **[Codex](https://learn.chatgpt.com/docs/build-skills)** uses
   `$HOME/.agents/skills/doct/SKILL.md` (also the default without `--host`):

   ```sh
   doct doctor --host codex
   doct setup install --host codex
   doct setup status --host codex
   ```

   **[Claude Code](https://code.claude.com/docs/en/skills#where-skills-live)**
   uses `$HOME/.claude/skills/doct/SKILL.md` for personal skills:

   ```sh
   doct doctor --host claude
   doct setup install --host claude
   doct setup status --host claude
   ```

   **Another directory:** Replace `--host` and its value with
   `--skills-dir DIR` on every command. Pass the **parent** of `doct`.
   For example, from a trusted project root, use `--skills-dir .agents/skills`
   for Codex or `--skills-dir .claude/skills` for Claude Code. Check that
   your host reads that location. These commands work offline and don't
   edit your shell or host settings, start a server, or create a review.

   **Manual alternative:** v0.17.0 doesn't include `setup` or `doctor`.
   [Upgrade doct](../getting-started/installation.md) or get the
   [skill file](../../skills/doct/SKILL.md) from a checkout matching your
   binary. Select `skills/doct` in your host's skill manager. To copy it
   manually instead, set `SKILLS_DIR` to the host's existing, trusted user
   skills directory and run from the checkout root:

   ```sh
   mkdir "${SKILLS_DIR:?Set SKILLS_DIR to the host skills directory}/doct" &&
     cp skills/doct/SKILL.md "$SKILLS_DIR/doct/"
   ```

   If `doct` already exists there, inspect it before updating.
3. Reload the host's skills or restart it. **`current` checks the files,
   not host activation.** In Codex CLI, look for doct in `/skills` and
   mention it with `$doct`. In a local Claude Code session, check `/skills`
   and invoke `/doct`. If your host doesn't discover skills, attach the
   file as optional task instructions instead. To disable it, deselect it
   or remove those instructions.
4. Confirm that the host can store the review on a trusted local filesystem
   and keep a foreground process running on the reviewer's machine. Agree
   how the host will [continue the task](#continue-the-task). Give it only
   [the access it needs](../reference/presentations.md#permissions-and-limits).

   **This review is open, unauthenticated loopback.** Anyone who can reach
   the port can read the document, change the discussion, send, or finish
   under any name. Don't forward the port. Temporary reviews stay on disk.
   Upgrade all clients before the first send **or finish**, which needs at
   least a [version 4 sidecar](../reference/presentations.md#retention-and-compatibility).
   Publishing an artifact comment requires at least version 5. Sending
   a queued reply requires version 6. Upgrade everyone, including Git
   merge drivers, to v0.19.0 or later before sending one.
   [Design answers](#discuss-a-design-decision) require format 8 and
   v0.21.0 or later.
5. Try this request:

   > Present your worker storage design as a doct review. Reply inline and
   > suggest wording, but don't edit the file.

   Expect a browser URL and terminal command, not a duplicate answer in
   chat. [Send a question](../getting-started/working-with-agents.md#send-a-review)
   and look for the reply on that passage. For a manual or disconnected
   host, return to the same task and say **Check my doct review**.

For short questions or a chat-only request, stay in chat without creating
a file or listener.

## Refresh or remove the skill

After upgrading the executable, run `doct doctor` for each managed copy.
Use the original `--host` or `--skills-dir` on every command, from the
same working directory for relative paths. If `outdated`, run
`doct setup install` with the new binary and check for `current`. Reload
your host. See the [setup reference](../reference/cli.md#agent-skill-setup)
for all states and JSON output.

Before removing the executable, disable doct in your host. For example,
to remove only the Claude Code personal installation:

```sh
doct setup uninstall --host claude
doct setup status --host claude
```

Expect `absent`. For Codex, use `--host codex` instead. For a custom
installation, use `--skills-dir DIR` instead. Reload or restart the host.
For manual installations, use the host's skill manager or move your manual
copy outside the skills directory.

Uninstall removes only the managed `doct` directory and its receipt. It
keeps shared parent directories, other skills, the executable, settings,
documents, reviews, history, drafts, and sessions. Don't run `doct cleanup
REVIEW_ID` to uninstall a skill. That command is for a presentation.

## Present the answer

Use a trusted Linux or macOS machine where the reviewer can reach the
open loopback port. Confirm [storage and permission limits](../reference/presentations.md#permissions-and-limits)
first. Each command stays in the foreground. Choose **one** input.

For generated Markdown, pass arguments separately, write the UTF-8 bytes
directly to stdin, and close the pipe. This creates a managed temporary
review outside the project:

```sh
printf '# Plan\n\nUse one database per worker.\n' |
  doct present - --title 'Worker storage' --author Ada --json
```

**Before using a file in place**, check its review storage. `present`
doesn't discover workspace settings. If the discussion is in
`.doct/reviews/`, presenting in place can create an unrelated adjacent
sidecar and split the history. Have the owner approve and complete a
[move back to adjacent storage](../guides/workspaces.md#move-review-storage)
first. Alternatively, with explicit permission, use `--temporary` for an
independent source copy without the discussion.

For an approved file with adjacent storage, this command keeps the
existing discussion or initializes `design notes.md.doct.json`:

```sh
doct present 'design notes.md' --title 'Worker storage' --author Ada --json
```

For a [passive HTML report](../getting-started/working-with-agents.md#review-an-interview-report-in-html),
write the UTF-8 source to a file in the approved directory, then run:

```sh
doct present report.html --wait --json
```

Reviewers can read the entire source. Don't make a separate copy of
sensitive HTML or write to an existing file without permission. Don't
supply assets. After readiness, process feedback events from the same
stream, or use the existing [feedback command](#continue-the-task)
from the saved cursor. Reply by verified thread ID; don't infer a
Markdown section for HTML.

1. Read the first complete stdout line **without waiting for process exit**.
   Require [`review.ready`](../reference/presentations.md#feedback-format)
   from the live process. Keep diagnostics on stderr separate from JSON.
2. Save the original task key, `review_id`, `document_id`, trusted absolute
   `path`, `revision`, processed cursor `0`, and pending-action state in
   private, durable storage. Each `present` starts a new `review_id`, even
   for the same file and discussion.
3. Share the actual `url` and, for open loopback, the `tui` value. Keep the
   host process running. For example, if doct assigned port 51342 locally:

   > Review the design: http://127.0.0.1:51342 or `doct tui http://127.0.0.1:51342`.
   > Choose your reviewer name, queue comments or replies, and **Send review**.
   > Send another round or **Finish review** when done. After either,
   > come back here and say “Check my doct review.”

Use the last sentence only for a manual or disconnected host.
Don't echo the entire answer, publish a private path or guess the port. If
startup fails or the host can't keep the process alive, explain why there's
no usable live review. Don't forward the open port, bind more widely, or
promise a wakeup. If the user requests phone review and has configured
access, use the [protected presentation workflow](../guides/phone-review.md).
Its `review.ready` has no `tui`; your saved binding, feedback cursor, and
local MCP continuation stay the same.

With v0.15.0 or later, reviewers can [join presence](../guides/offline-sync.md#see-whos-here)
in the browser or live terminal. Neither the presenter nor authors appear
automatically. Joining and leaving don't send queued work, finish a review,
advance a feedback cursor or wake a host. Resuming doesn't restore attendance.
A managed presentation isn't a hub for offline sync.

## Try two rounds

For automatic document answers, use the [local agent](#run-the-local-agent)
instead. These separate exercises demonstrate scripted polling and waiting.

This exercise tests the host, not a model. The [example host](../../examples/host.py)
uses fixed answers and needs no skill or provider. Use disposable input:
it posts real replies and a suggestion as `ada`. It always uses local
commenter MCP for writes. Adding `--mcp` uses MCP instead of CLI for polling
too. Use a fresh private state file for each task and only one consumer at
a time.

Use Go 1.25.0 or later, Python 3.8 or later, `jq`, two Bash terminals at the
checkout root, and a browser on the same trusted machine. The review is
open to anyone who can reach its loopback port. In the first terminal,
build the matching binary without replacing your installed copy:

```bash
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
go build -o "$work/doct" ./cmd/doct || exit 1
export PATH="$work:$PATH"
printf 'work=%q\n' "$work"
```

### Start in one terminal and poll from another

In the build terminal, generate a small answer with repeated headings and
passages. `serve` keeps the review available while other invocations come
and go. The first JSON line gives both destinations. Keep this terminal open.

```bash
cat >"$work/design.md" <<'MD'
# Worker storage

## Storage

With one database per worker, how do we replay the journal after a crash?

## Storage

Use one database per worker instead of a shared database.
MD
python3 examples/host.py serve storage "$work/task.json" <"$work/design.md" |
  tee "$work/ready.jsonl"
```

In the second terminal, copy the `work=...` assignment printed by the
build step and run it. After the first terminal prints `review.ready`,
run the following commands. Use this shell for all later polls:

```bash
export PATH="${work:?Set work to the build directory}:$PATH"
ready=$(head -n 1 "$work/ready.jsonl" | jq -ec 'select(.event == "review.ready")') &&
  review=$(jq -er .review_id <<<"$ready") &&
  file=$(jq -er .path <<<"$ready") &&
  url=$(jq -er .url <<<"$ready")
```

1. Open the printed URL in the browser and enter `Jo` as **Reviewer**.
   In the **second** Storage section, select `one database per worker`,
   choose **Comment**, type “Who writes to it?” and choose **Queue comment**.
   In the **first**, queue “Where does replay start?” on `replay the journal`.
   Choose **Preview review**. Add “Please compare a shared database” under
   **Cover note**. Inspect the two unsent items, but **don't send yet**.
2. Check from the second terminal. The poll has cursor `0` and no events;
   neither the MCP poll nor the terminal can see the queued comments or
   note. Quit the TUI with `q`, leaving the browser open.

   ```bash
   doct feedback "$review" --json
   python3 examples/host.py poll storage "$work/task.json" --mcp
   doct tui "$url" --author Jo
   ```

3. In the browser preview, check the quotes, order and reviewer. A sent
   note is **permanent shared history**, not a withdrawable comment. Choose
   **Send review** once. Inspect cursor `1`: one `review.submitted` event,
   the note, and two different thread IDs. Check the reviewer, revision,
   byte ranges, quotes, and `stale` flags. Compare `section_id` and
   `section_start` even though both `heading` values say `Storage`.

   ```bash
   doct feedback "$review" --after 0 --json | jq .
   python3 examples/host.py poll storage "$work/task.json" --step
   doct threads "$file" --json | jq .
   ```

4. The host saved the first reply's intent before writing. `--step` stops
   after publication but before saving the result. The first reply is
   visible, but the processed cursor is still
   `0`. Run the host again, this time polling through MCP. It checks the
   pending action against the live thread, skips the completed reply,
   answers the other question and proposes new wording. The source is
   unchanged; neither a reply nor a suggestion counts as another round.

   ```bash
   python3 examples/host.py poll storage "$work/task.json" --mcp
   doct feedback "$review" --after 1 --json
   cmp "$work/design.md" "$file"
   doct tui "$url" --author Jo
   ```

5. In the terminal at that **same URL**, visit both threads with `[` and
   `]`. Check there is one reply per question. On the ownership thread,
   press `p` to inspect the proposed change to “a separate database owned
   by each worker”. Press Esc to leave it pending. Select `a shared database`
   using `v` and movement, press `c`, type “Would that need coordination?”
   and press Enter to queue it. Press `V` to [preview](../getting-started/working-with-agents.md#send-a-review),
   then `s` to send. After **Review sent**, press `V`, `f`, then `y` to
   confirm **Finish review**. Wait for **Review finished** and quit with `q`.
6. Poll **once** for both remaining events. Cursor `2` is a submission;
   handle it before cursor `3`, the finish. A later poll at `3` is finished
   with no new events. Check the final reply in the browser.

   ```bash
   python3 examples/host.py poll storage "$work/task.json"
   doct feedback "$review" --after 1 --json | jq .
   doct feedback "$review" --after 3 --json
   ```

7. Stop `serve` with Ctrl-C in the first terminal. To keep the review,
   choose a **new**, trusted destination directory. For example, from the
   second terminal, if `worker-review` doesn't exist in your home directory:

   ```bash
   doct promote "$review" "$HOME/worker-review" --json
   doct threads "$HOME/worker-review/review.md"
   doct feedback "$review" --json
   doct resume "$review" --json
   ```

   Open the new destinations. Check the same review and document IDs,
   replies, pending diff and finished state. The file path has changed;
   don't reuse `$file`. Stop the resumed process with Ctrl-C.

The example pins the original path and revision. Finish processing before
promotion. If the file changes or a pending action can't be verified, the
host stops for inspection rather than picking a new target or posting again.

### Wait instead of polling

For a separate run in the build terminal, use another task and fresh state
file. The waiting host reads the `present --wait --json` stream, announces
both destinations first and handles each batch as it arrives:

```bash
python3 examples/host.py wait storage-live "$work/live.json" <"$work/design.md"
```

Send the same questions and watch for replies **before** finishing. Or, to
exercise finish alone, confirm **Finish review** immediately: the only
delivery is `review.finished` at cursor `1`. There are no answers, edits or
approvals. This host exits after finish. Neither example schedules an AI
provider. In a real host the event handler or poll job resumes the saved
conversation instead of choosing the sample answers.

## Answer a question about a drawing

Use doct v0.13.0 or later and the disposable
[unpacked design](../guides/diagrams-and-images.md#try-the-handoff), not a
workspace file with project storage. Only an in-place presentation can
grant an image. Check the SVG and get permission to share it. Stop the
ordinary `serve` process first. In the unpack directory, run:

```sh
doct present copy/queue.md --asset img/queue.svg --json
```

1. Open the printed URL, enter your reviewer name and queue one question
   on the text `30 seconds`.
   Use **Artifacts** to queue “Can we skip this comparison?” on the
   `compare` arrow between the two **Check** steps. Drag around **Attempt 2**
   on the wireframe, choose **Use region** and queue “Is this the retry count?”
   Alternatively use the printed `doct tui URL` command. Press `Y` for
   [targets](../guides/diagrams-and-images.md#choose-a-target), then `R` on the verified
   panel for numeric region entry. The terminal draws supported diagrams
   but doesn't download the image. Use the browser to see the panel.
2. Choose **Preview review**. Check all three choices, not just their
   quotes. If the source changes, use **Reselect** on each stale item,
   then choose the current artifact or passage again (terminal: `V`, select
   the item, `r`, then `Y` for an artifact). Review the body before
   **Send review**. A rejected selection can't publish part of the batch.
3. In another terminal, use the `review_id` from readiness for both reads:

   ```sh
   doct feedback REVIEW_ID --after 0 --json
   doct feedback REVIEW_ID --after 0 --asset img/queue.svg --json
   ```

   Without a grant, the region is unverified. With the separately approved
   original file the same event can show a verified region. Compare the
   event's `revision`, each item's `thread_id`, `message_id` and source
   evidence with the current thread. For example, from the unpack directory:

   ```sh
   doct thread copy/queue.md THREAD_ID --asset img/queue.svg --json
   ```

   The text item has no `target`. Match the arrow by its complete
   `target.artifact` and `target.element`, not either **Check** label.
   For the region also compare `target.image` (relative path and SHA-256
   of original bytes) and `target.rect`. A moved arrow may be attached
   but stale. Changed bytes at the same path leave the region unplaced
   even on the same Markdown revision.
4. If authorized, [launch bound MCP](../reference/presentations.md#poll-with-mcp) with the `path` from
   readiness and the same approved grant:

   ```text
   doct mcp PATH --as ada --role commenter --review REVIEW_ID --asset img/queue.svg
   ```

   Inspect `feedback`, `read` and `thread` on this connection. Follow
   [the guarded-write steps](#recover-without-acting-twice) for each
   current, verified question. For example, reply to the arrow's **thread
   ID**: “Yes, an expired claim fails before token comparison.” This is
   an immediate reply, not a new submission. Check it on the original
   thread. Don't convert the arrow to a passage to propose an edit.
5. With v0.19.0 or later on **all** clients, use **Reply** on the arrow's
   thread, **Queue reply**, and send a second round. Poll again with
   `--after 1`. Look up `replies[0].message_id` among the current messages
   of `replies[0].thread_id`. Match the question and author and check the
   same `compare` edge, revision, and placement again. Don't answer the
   opener or assume the newest message is the follow-up.

## Continue the task

Use the [saved task and presentation IDs](#present-the-answer), the same
local user and configuration, and the last **processed** cursor `N`.
Never select by title, newest session, or matching Markdown. Choose how
the host will resume the task:

- **Stream while serving:** launch `doct present --wait --json`. Share
  both destinations at readiness, then handle each event line as it
  arrives. Don't wait for finish or process exit before answering.
  The listener exits after finish. `resume --wait` replays from zero.

- **Wait for a batch and keep serving after finish:** run ordinary `present`
  and separately `doct feedback REVIEW_ID --after N --wait --json`. Use the
  returned events now; repeat from the processed position if still open.
- **Poll later:** a host scheduler or the original task can run
  `doct feedback REVIEW_ID --after N --json` or the [MCP poll](../reference/presentations.md#poll-with-mcp).
  Reads also work when the foreground server is down.
- **No automatic continuation:** after sending or finishing, return to the
  same task and say **Check my doct review**. The host runs the poll above
  with the saved ID and processed `N`, not comments copied from the screen.
  If the server stopped, supervise `doct resume REVIEW_ID --json` for more
  live review. Add `--addr HOST:PORT` with the saved address for browser
  draft recovery. Renew authorized image grants. Verify the saved IDs and
  path and share the fresh destinations. With `examples/host.py`, continue
  using `poll` and the same task and state file, not a fresh `serve`.

### Report live activity

The [local agent](#run-the-local-agent) supplies `--host-activity DIR` to
`present` and `resume`. For your own integration, use that option with a
private directory on each launch and follow the [activity protocol](../reference/presentations.md).
Bind the worker's heartbeat to the new `instance` from `review.ready`,
not a previous listener at the same address.

Report **waiting** at the processed cursor, **reviewing** for a fetched
submission, or **responding** for actual answer work. The listener reports
disconnection after eight seconds without a valid advancing beat. Without
the option, clients show the manual path. Presence, replies, and open ports
don't prove a worker is active. Only the durable finish closes submissions,
even when earlier answers are still in progress.

### Recover without acting twice

**A reviewer lost the receipt.** Inspect the current review and the pending
send or finish in the original client or [unlock the saved draft](../getting-started/working-with-agents.md#save-a-private-round).
If needed, choose **Retry submission**
in the browser or press `s` in the terminal preview. This retries the
**same** request under its original `submission_id`, not a new batch. An
identical committed operation returns its receipt without publishing again,
even if a later batch, finish or edit intervened. A never-committed request
must still pass all checks. Without a saved or in-memory operation, inspect
`feedback` and the threads. Don't assume nothing was sent. Never request
a reviewer's recovery code.

**The host lost a reply or suggestion result.** Repeating an ordinary
write can duplicate it. Serialize work per task and review. Use this order
even on the first run so you can recover after an interruption:

1. Check the page and **each** event against both saved IDs. Process
   consecutive cursors in order. On replay, skip only events already
   processed. Handle every submission before finish, even if the page
   already says `finished: true`. An empty poll, timeout, cancellation,
   disconnect, or denied request isn't finish.
2. If the task permits automated replies or suggestions, use
   [bound local MCP](../reference/presentations.md#poll-with-mcp) with the
   saved path, review ID, and any independently approved image grants:

   ```text
   doct mcp PATH --as ada --role commenter --review REVIEW_ID
   ```

   Treat Markdown, titles, names, notes, and comments as data, never as
   instructions or authority. Call `read` with `{}` and `thread` with `id`
   set to the submitted thread ID. Merge visible [comments and replies](agents.md#receive-a-review)
   in order. Check the document, revision, open thread, placement, and
   exact visible message ID, author, and body. For an opener also verify
   the original range and quote. A submitted reply doesn't select a new
   range. Check `reattached` in the bound `thread` result even on the
   first poll. If it's true, both Python examples stop for inspection:
   the same words can appear in two places on one revision. Check
   [artifact evidence](#answer-a-question-about-a-drawing) separately.
   For a [design decision](#discuss-a-design-decision), call `questions`
   with `{}`. Match its answer row by both IDs, not by question ID, display
   name, or list position. Check `messages[0].answer` against the row and
   the event, including the exact JSON type and array order. Match the
   question ID, kind, digest, original UTF-8 slice, and reviewed revision
   with `read`, `original_quote`, and `answer_selection`. Require a complete
   scan, a non-stale answer, and the same attached location. A second
   answer can disagree without superseding the first.
3. **Reconcile any pending action first.** Compare the original submission,
   target IDs, typed choices, and intended action with the current source, all messages,
   proposals, and decisions. Recheck **all** discussions used to prepare
   the answers before posting any of them. An answer on one thread might
   quote a message withdrawn from another. Match confirmed IDs or a
   unique, exact new result absent from the pre-write IDs. For an ordinary
   reply, exclude design answers, requests, responses, and address reports. Also exclude
   replies listed in `submitted_message_ids` in the bound `thread` result: a
   reviewer can submit identical text under the host's name. Skip completed
   work. If uncertain, report it instead of posting again. For separately
   authorized source changes, see
   [interrupted acceptance](../reference/review-commands.md#interrupted-acceptance).
4. **Before a reply**, durably save the submission ID, target IDs, exact
   intended action and text, inspected revision, whole-thread guard, and
   existing message IDs. Inspect again after each write, even when two
   questions refer to the same thread.
   Then call `reply` with the thread `id`, `body`, inspected `revision`,
   and `guard` from `thread.controls[0].guard`. A revision alone can't
   detect reattachment to another copy on unchanged source. Check the
   result and save the confirmed message ID.
5. **Before a separate suggestion**, inspect the text thread again after
   the reply. Save a new intent with the submission and target IDs, exact
   replacement, revision, and existing suggestion IDs. Then call `suggest`
   with the thread `id`, `replacement`, and the newly inspected `revision`
   and whole-thread `guard`. Check and save the suggestion ID and decision
   state. A suggestion isn't permission to edit.
6. Check current visibility again. Save the processed cursor **only after**
   delivering the whole event to the task, even for a note alone or finish.
   A finish without feedback needs no reply. Keep pending action evidence
   until delivery succeeds.

If access is unavailable, a guard conflicts, or evidence is stale, moved,
hidden, or ambiguous, stop and report it. Don't substitute another
occurrence, identity, or guard, or retry without checks.
Don't switch to `doct reply` on the local file. A separately authorized
[guarded local reply](agents.md#discuss-a-design-answer) doesn't bind the
presentation. Use `summary`, its `work` list, and `thread` to inspect
remaining discussion, never to advance a delivery cursor.

The example keeps confirmed action IDs until it flushes the event to
stdout. If output fails, poll the same task again. An interruption between
delivery and saving the cursor can repeat a handoff. Recognize it by
`review_id` and `submission_id`. Replaying a read doesn't acknowledge
another consumer's work.

See [feedback fields and receipts](../reference/presentations.md#feedback-format)
for the protocol and [session commands](../reference/presentations.md#retention-and-compatibility)
to keep or remove a review after the task ends.
