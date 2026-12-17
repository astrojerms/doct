# Present a Markdown answer

The app that runs your agent (the **host**) needs [doct](installation.md)
on its own `PATH` and permission to keep a local process running. To review
a sample without setting up an agent, [try `doct demo`](first-review.md).

With v0.18.0 or later, check the executable and skill in the host's
environment. Choose the command for your local host:

- **Codex:** `doct doctor --host codex`
- **Claude Code:** `doct doctor --host claude`

If the path is right and the skill is `absent` or `outdated`, run
`doct setup install` with the same `--host` option. Check again for
`current`. That checks the files, not whether the host loaded them.
Reload the host's skills and select doct for the task. For another host,
a project directory, or a manual installation, see [Install the skill](../integrations/agent-hosts.md#install-the-skill).

## Ask for a review

Use a trusted Linux or macOS machine where you and the agent can reach
the same localhost address. **The review has no login.** Anyone who can reach
the port can read the whole document, change discussions, send feedback,
or finish under any name. The listener doesn't allow source edits. Don't
expose or forward the port. Even temporary reviews stay on disk.

1. Give the agent a prompt like this:

   > Present a short worker storage plan as a temporary doct review. Include
   > “Use one database per worker.” Explain how to replay the journal after
   > a crash. Give me the browser link and terminal command. Reply inline
   > and suggest wording without editing the source.

2. Open the link in your browser **or** run the supplied `doct tui` command.
   The agent starts the server for you. Check the title and presenter. Use
   the live URL, not a file path, to get **Send review**.
3. Choose a reviewer name, such as `Jo`. In the browser, enter it in
   **Reviewer**. In the terminal, press `A` before drafting to change your
   name for this run, or append `--author Jo` to the supplied command.

If the host can't keep the review running where you can reach it, ask for
Markdown instead and [review it locally](../guides/terminal.md). Local comments
won't send a round of feedback to the agent.

## Send a review

In a presentation, new comments wait in a private queue until you send
them together. **Replies to existing threads and highlights take effect
immediately.** They don't send the queue or notify the host of a new round.
Ordinary `doct serve`, `doct tui FILE`, and workspace reviews post comments
immediately too.

**Don't reload, quit, or switch names with unsent feedback.** The queue
and cover note live only in this tab or terminal. They aren't
[saved drafts](../reference/configuration.md#resume-a-draft). A sent cover
note becomes permanent shared history. You can't withdraw it.

### In the browser

1. Select **one database per worker** and choose **Comment**. Alternatively,
   press `/`, choose a source result, and select **Comment on match**.
2. Type `Who coordinates writes?` and choose **Queue comment**. Repeat on
   the passage about replay to ask `What if replay fails?`.
3. Choose **Preview review**. Check both quotes, their locations, and your
   questions. Use **Edit** or **Remove** to make corrections.
4. Optional: Add a **Cover note**. You can send a note by itself.
5. Choose **Send review**. To leave the preview without sending, press Esc.

### In the terminal

1. Move to the first character of **one database per worker**, press `v`,
   extend the selection through the final `r`, and press `c`.
2. Type `Who coordinates writes?` and press Enter to queue it. Repeat on
   the passage about replay to ask `What if replay fails?`.
3. Press `V` to preview. Check both questions and their targets. Use `n` and
   `p` to switch items, `j` and `k` to scroll, `e` to edit, or `d` then `y`
   to remove an item.
4. Optional: Press `N` to edit a cover note and Enter to save it.
5. Press `s` to send, or Esc to leave the preview without sending.

### Check the submission

Expect one new thread per comment, published together. Read replies in the
same threads and send another round if needed. **If the agent doesn't
respond**, return to the original task and say **“Check my doct review.”**
The host, not doct, decides when the agent runs again. Use the same prompt
after finishing if the host needs a reminder.

- **Text changed?** Reselect each stale passage. In the browser, choose
  **Reselect**, then **Use selection** or **Use match**. In the terminal
  preview, press `r`, then select again with `v`, movement, and `c`.
  Choose stale [diagram or image targets](../guides/workflows.md#discuss-an-artifact)
  again too. Check the target, not just the quote: two arrows can share a
  source line. Recheck the note and choose **Use latest revision for note**
  or press `N` then Enter.
- **Send or finish not confirmed?** Inspect the result before retrying.
  Use **Retry submission** or `s` in the preview for the same operation.
  Don't recreate the batch. A different reviewer or restarted server can't
  recover the queue. See [missing feedback](../troubleshooting.md#the-agent-hasnt-responded-to-my-review).

## Finish or reopen the review

**Finish review** closes submissions for everyone in this presentation.
It doesn't send drafts, approve edits, delete discussions, or prevent
replies. Check with other reviewers first. Send or remove your unsent work,
then finish separately, even if you have no feedback:

- **Browser:** Choose **Finish review**, then **Confirm finish**.
- **Terminal:** Press `V`, then `f`. Press `y` to confirm or Esc to cancel.

Closing the page or stopping the server doesn't record a finish. To return
after an interruption, ask the host to resume the original review. On the
host, `doct sessions` lists the IDs. `doct resume REVIEW_ID` starts a new
listener for that exact ID. Open its newly printed URL. **A finished review
stays finished**, even after resume.

To collect more submissions after finish, ask for a **new presentation**.
Presenting the same file in place again keeps its discussion but starts a
new review ID and feedback history. For temporary copies, see
[how to keep or remove the review](../reference/presentations.md#retention-and-compatibility).

## Try a presentation without an agent

Use [`doct demo`](first-review.md) for a built-in example. To practice
with the storage plan above instead, run this on trusted localhost:

```sh
printf '# Storage\n\nUse one database per worker.\n\nReplay the journal after a crash.\n' |
  doct present --title 'Worker storage' --author Ada
```

Keep the process running. Open the printed URL or run the printed command
in another terminal. This example keeps serving after finish. Press Ctrl-C
in the serving terminal to stop. Piped text gets a temporary copy outside
your project. No agent will answer unless you connect a host. To discard
this copy, [archive and clean up](first-review.md#clean-up) using the
review ID printed by `doct present`.

**Before presenting an existing file:** [Upgrade everyone sharing the review](installation.md#upgrade-a-shared-review).
A send or finish needs format 4 or later, and diagram or image comments
need format 5. Single-file commands ignore workspace project storage and
can start a second discussion. With the owner's approval,
[move the review back beside its file](../guides/workspaces.md#move-review-storage)
or use an explicitly authorized independent copy.

- `doct present plan.md` uses the `.md` or `.markdown` file in place and
  opens or creates its adjacent discussion without rewriting the source.
- `doct present plan.md --temporary` copies just the Markdown, without the
  original discussion.

The default title is the filename or `Markdown review` for piped text.
The default presenter is `Presenter`. To handle feedback yourself, see
[how to receive a review](../integrations/agents.md#receive-a-review) or
[try two rounds with an example host](../integrations/agent-hosts.md#try-two-rounds).
