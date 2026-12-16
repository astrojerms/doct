# Present a Markdown answer

On a trusted Linux or macOS machine, use [the installed binary](../README.md#install-or-upgrade)
or replace `doct` with `go run ./cmd/doct` from the repository root in each
terminal. No agent or account is required.

```sh
printf '# Storage\n\nUse one database per worker.\n\nReplay the journal after a crash.\n' |
  doct present --title 'Worker storage' --author Ada
```

Keep this process running. Open the printed URL or run the printed terminal
command on the same machine.
This is **unauthenticated loopback**. Anyone who can reach the port can
read the whole document, change the discussion, send or finish under any
name, but not edit the source. Don't forward the port.

Piped Markdown gets a temporary copy outside your project. To work on an
existing `.md` or `.markdown` file and its adjacent discussion instead,
use `doct present plan.md`. It initializes a missing review. Add
`--temporary` for an independent copy of just the Markdown. Neither option
rewrites your original text. The default title is the filename or
`Markdown review` for stdin. The default presenting author is `Presenter`.

## Send a review

Choose your own reviewer name, not necessarily the presenter Ada. Ask
“Who coordinates writes?” on **one database per worker** and “What if
replay fails?” on **Replay the journal**. Use either the [browser](browser.md) or the [terminal](terminal.md):

| Step | Browser | Terminal |
| --- | --- | --- |
| Start | Enter `Jo` in **Reviewer**. | Add `--author Jo` to the printed command, or press `A` before drafting to change your name for this run only. |
| Queue each question | Select text → **Comment**, or `/` to search → source result → **Comment on match**. Type and choose **Queue comment**. | Move to the first character, press `v`, move to the last, press `c`, type and press Enter. |
| Inspect the unsent review | **Preview review** → **Edit** or **Remove**. Optionally add a **Cover note**. | `V` opens the preview. `n`/`p` choose an item, `j`/`k` scroll, `e` edits, `d` then `y` removes. `N` edits the note; Enter saves it. |
| Send review | Check the quotes and note, then **Send review**. | Check the preview and press `s`. |
| Finish review | **Finish review** → **Confirm finish**. | `V` then `f`, then `y` to confirm or Esc to cancel. |

**Before sending:** a cover note becomes permanent shared history, not a
message you can withdraw. A note alone is enough. Esc leaves the preview
without sending. Your unsent review stays only in this tab or terminal's
memory, not [saved drafts](preferences.md#resume-a-draft). Reloading or quitting can lose it.
Replies, highlights and other actions outside the queue take effect immediately.
In a live `present` or `resume` review you can queue
[artifact comments](workflows.md#discuss-an-artifact) alongside passage comments.

### Check the submission

A send publishes all questions together, one thread each. Check each
target as well as the quote: two arrows can share a line of source.

- **Text changed?** Reselect each stale passage (**Reselect** then **Use
  selection** or **Use match**; in the terminal preview, `r` then select
  again with `v`, movement and `c`). Choose stale artifacts again too,
  even if they look unchanged. Check the note against the new text
  too: choose **Use latest revision for note** or press `N` then Enter.
- **Send or finish not confirmed?** Inspect the result first. Use **Retry
  submission** or `s` in the preview to retry that *same* operation.
  Don't recreate the batch. Unsent work can't transfer to another reviewer
  or a restarted server.

## Finish or reopen the review

Read replies here and send another round. Send or remove any unsent work
before choosing **Finish review** separately. You can finish without any
feedback. It ends new batches for everyone in this presentation, not
discussion. It doesn't approve edits or delete anything. In this example
the server stays up after finish. Ctrl-C in the serving terminal stops it
without recording a finish.

Use `doct sessions` to find the review ID and `doct resume REVIEW_ID` to
reopen it. Temporary doesn't mean auto-deleted. [Keep or remove a review](conversational-reviews.md#retention-and-compatibility)
explicitly. To try the other side, [wait or poll for feedback](agent-review.md#receive-a-review).
The host, not doct, resumes the task. See the [optional skill](../skills/doct/SKILL.md)
and [two-round example](conversational-reviews.md#try-two-rounds).
