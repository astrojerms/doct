# Post your first comment

With [doct installed](installation.md), try a review on a new file. You
don't need a repository, an agent, or an account. Use a terminal on a
[supported local filesystem](../reference/storage.md#supported-systems-and-permissions).

## Create a sample

In a Unix shell, create a private temporary directory and a one-line plan:

```sh
work=$(mktemp -d) && cd -P "$work" && pwd &&
  printf 'Use one database per worker.\n' > plan.md
```

Note the printed directory for cleanup. If setup fails, stop. Otherwise,
stay in that directory and choose **one** way to comment.

## Comment in the terminal

1. Run `doct tui plan.md --author Sam`. This works offline.
2. Move to the `o` in `one` with the arrow keys. Press `v`, then move to
   the last `r` in `worker` to select **one database per worker**.
3. Press `c`, type `Who coordinates writes?`, and press Enter. If prompted,
   press `y` to confirm. Press Tab to switch between the text and discussion.
4. Press `q` to quit. [Check the saved comment](#check-the-saved-comment).

## Comment in the browser

**Use a trusted machine.** The local server doesn't require a login. Anyone
who can reach it can read and change the discussion. Don't forward the port.

1. Run `doct serve plan.md --addr 127.0.0.1:0` and open the printed URL.
2. Enter `Sam` in **Author**. Select **one database per worker** and
   choose **Comment**.
3. Type `Who coordinates writes?` and choose **Post comment**. Look for
   the question beside the passage.
4. Return to the serving terminal and press Ctrl-C to stop the server.

## Check the saved comment

In the same directory, run:

```sh
doct threads plan.md --json
doct read plan.md
```

Look for Sam's question and the selected quote in the first result. The
second prints only `Use one database per worker.` The discussion lives in
`plan.md.doct.json`, a separate file called a **sidecar**. Reopen `plan.md`
with either client to continue the same conversation.

## Optional: Try a scripted reply

Use Bash with `doct` and `jq` installed. Start in **another new, empty
temporary directory** (`work=$(mktemp -d) && cd -P "$work" && pwd`).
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

Expect one open thread with both messages in order.

## Clean up

Close any open reviews. In each temporary directory you noted, remove only
`plan.md` and `plan.md.doct.json`, then remove the empty directory. On your
own documents, keep the two files together to keep the discussion.
