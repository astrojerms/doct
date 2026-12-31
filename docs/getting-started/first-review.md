# Post your first comment

Try a review with [doct v0.18.0 or later](installation.md) on Linux or
macOS. You don't need a project, an account, or an agent. To review your
own file without a server, [use the terminal offline](../guides/terminal.md).

## Create a sample

**Use a trusted machine.** Anyone who can reach the local server can read
the document, change the discussion, send feedback, or finish the review
under any name. Don't forward the port.

```sh
doct demo
```

Leave this terminal running. Note the **Review** ID. Each run creates a
new **Try doct** sample outside your project. Choose the [browser](#comment-in-the-browser)
or [terminal](#comment-in-the-terminal). Your question stays private in
that client until you send it. Don't reload or quit with unsent work.

## Comment in the browser

1. Open the printed URL. Enter `Sam` in **Reviewer**.
2. In “Retry failed jobs after 30 seconds.” select **30 seconds** and
   choose **Comment**.
3. Type `Why wait that long?` and choose **Queue comment**.
4. Choose **Preview review**, check the quote and question, and choose
   **Send review**. Look for your question beside the passage, then
   [check the saved comment](#check-the-saved-comment).

## Comment in the terminal

1. In another terminal, run the printed `doct tui` command with its URL.
   Press `A`, then Ctrl-U to clear the name. Type `Sam` and press Enter.
2. Use the arrow keys to move to the `3` in **30 seconds**. Press `v`
   and extend the selection through the final `s`, without the period.
3. Press `c`, type `Why wait that long?`, and press Enter to queue it.
4. Press `V` to preview. Check the quote and question, then press `s` to
   send. Look for **Review sent** and press `q` to quit.

## Try the HTML sample

Use a build that supports `doct demo --html`. The same local-access warning
applies: anyone who can reach the loopback port can participate. Don't
forward it.

```sh
doct demo --html
```

1. Open the printed browser URL. The document opens without the discussion
   panel. Expand **How to leave feedback** for the walkthrough.
2. Open **More**, enter `Sam` in **Reviewer**, then use **Outline** to
   jump to **Retry policy**.
3. In “Retry failed jobs after 30 seconds.” select only **30 seconds** and
   choose **Comment**. Type `Why wait that long?` and choose **Queue comment**.
4. Choose **Review & send**, check the quote and question, then choose
   **Send review**. Open **Comments** to see the thread and **Close comments**
   to return to the document.

[Check the saved comment](#check-the-saved-comment) and
[clean up the sample](#clean-up) using the ID printed by this run.

## Check the saved comment

Press Ctrl-C in the terminal running `doct demo`. Stopping the server
keeps the sample and discussion. Replace `REVIEW_ID` with the full ID
from that run:

```sh
doct feedback REVIEW_ID --json
```

Look for `review.submitted`, Sam's name, the quote `30 seconds`, and the
question. No agent is connected to answer it. To reopen this sample, run
`doct resume REVIEW_ID` and use the new URL.

With v0.19.0 or later, try a follow-up. Choose **Reply**, type your
message, and choose **Queue reply**. In the terminal, visit the thread
with `]`, press `r`, type, and press Enter. Preview and send as before,
using **Review & send** in the HTML browser view. Look for a second
submission with a reply on the same thread.
You can also [save one round locally](working-with-agents.md#save-a-private-round)
before quitting. Stop the resumed server before cleanup.

## Clean up

**Cleanup permanently deletes this sample and its discussion.** Stop the
server first. Use the two commands printed by `doct demo` for this exact
ID, checking the session between them:

1. Run `doct archive REVIEW_ID`. Archiving alone keeps the files.
2. Run `doct sessions --json` privately. Match `review_id` and check that
   both `temporary` and `archived` are `true`.
3. Run `doct cleanup REVIEW_ID`. Check `doct sessions` again. Only this
   sample should be gone.

## Optional: Try a scripted reply

Use Bash with `doct` and `jq` installed. Start in **a new, empty temporary
directory** (`work=$(mktemp -d) && cd -P "$work" && pwd`).
This standalone example creates a fresh plan and uses the new thread's ID
so Jo's reply goes to Sam's question.

<!-- doct-example: first-review -->
```bash
(
  set -euo pipefail
  shopt -s nullglob dotglob
  files=(*)
  if (( ${#files[@]} )); then
    printf 'Start in an empty temporary directory.\n' >&2
    exit 1
  fi
  printf 'Use one database per worker.\n' > plan.md
  id=$(doct comment plan.md --quote 'one database per worker' \
    --author Sam --body 'Who coordinates writes?' --json | jq -er .thread.id)
  doct reply plan.md "$id" --author Jo --body 'Each worker owns its writes.'
  doct thread plan.md "$id"
)
```

Expect one open thread with both messages in order. The discussion lives
in `plan.md.doct.json`, a separate file called a **sidecar**. To discard
this example, remove only `plan.md` and its sidecar from that temporary
directory, then remove the empty directory. On your own documents, keep
the two files together to keep the discussion.
