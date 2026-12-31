# Present an answer for live review

The app that runs your agent (the **host**) needs [doct](installation.md)
on its own `PATH` and permission to keep a local process running. To review
a sample without setting up an agent, [try `doct demo`](first-review.md).

Use **v0.19.0 or later** for queued replies, draft recovery, and live
agent activity. To try automatic answers without a chat app or skill,
[run the local Python agent](../integrations/agent-hosts.md#run-the-local-agent).

For a chat app, check the executable and skill in the host's environment:

- **Codex:** `doct doctor --host codex`
- **Claude Code:** `doct doctor --host claude`

If the path is right and the skill is `absent` or `outdated`, run
`doct setup install` with the same `--host` option. Check again for
`current`. That checks the files, not whether the host loaded them.
Reload the host's skills and select doct for the task. For another host,
a project directory, or a manual installation, see [Install the skill](../integrations/agent-hosts.md#install-the-skill).
Installing the skill doesn't start a worker or schedule another turn.

## Ask for a review

For the default local workflow, use a trusted Linux or macOS machine where
you and the agent can reach the same loopback address. **The open review has
no login.** Anyone who can reach the port can read the whole document, change
discussions, send feedback, or finish under any name. The listener doesn't
allow source edits. Don't expose or forward the port. Even temporary reviews
stay on disk.

To review from a phone instead, ask the host to [start a protected
presentation over your configured tailnet](../guides/phone-review.md).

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

### Review an interview report in HTML

Ask the agent to present a passive HTML report instead of Markdown. For
example, after an interview about a project, try:

> Use the interview answers to write `report.html`. Put a short summary
> first, then group questions and answers by topic. Omit private notes and
> personal details. Present it in doct and reply to my comments in their
> threads. Don't edit the report without asking.

Use a build that supports HTML presentations. The agent writes a new UTF-8
file in the approved location and starts `doct present report.html --wait --json`.
Open the actual `url` from `review.ready`. For an open local review, you
can also run the `tui` command the host shares. Protected presentations
use the browser only. Use a file for your own HTML; stdin remains Markdown.
For a built-in practice report, [run `doct demo --html`](first-review.md#try-the-html-sample).

The browser shows a passive preview: use headings, paragraphs, lists, and
emphasis, not scripts, widgets, or authored CSS. HTML presentations don't
take assets or support design questions or structured targets. **Live
reviewers can see the entire HTML source**, even parts omitted from the
preview. Don't authorize presenting or copying sensitive material that
reviewers shouldn't see.

[Queue and send a passage comment](../guides/browser.md#review-an-html-presentation).
The browser opens the document without the discussion panel. Use **Outline**
to jump to a section and **Comments** to open the discussion when you're
ready. If the same phrase appears twice, select the intended occurrence
and inspect **Selection details** before sending. Feedback preserves the
source quote, including any markup between the endpoints, the reviewed
revision, the UTF-8 byte range, and the thread ID. The agent uses that ID
to inspect the exact passage and reply in the same discussion. It should
report an ambiguous or detached selection rather than guess or change
the source.

### Ask the agent to include decisions

With doct v0.21.0 or later, try this instead:

> Present a migration plan in doct. Use `doct-question` blocks to ask
> where to store claims and whether the cutover is safe. Include your
> recommendations. Discuss my answers in their own threads. Don't
> implement them.

[Inspect the choices](../guides/questions.md) and queue only the answers
you want to send. A recommendation isn't your answer. Even a Yes is
feedback, not approval of a named review request or permission to act.

## Send a review

In an open presentation, queue new comments, design answers, and replies in any order.
**Only this tab or terminal sees your draft.** By default, reloading or
quitting loses it. To come back later, [enable recovery](#save-a-private-round)
before leaving. A **sent** cover note becomes permanent shared history.
You can't withdraw it.

[Upgrade everyone sharing the review](installation.md#upgrade-a-shared-review),
including servers, agents, and Git merge drivers. A queued reply requires
v0.19.0 or later (format 6). **A design answer requires v0.21.0 or later
(format 8)**, even without an explanation. Older clients can't reopen it.

In an open presentation, highlights and other independent discussion
actions still take effect immediately. So do comments and replies in
ordinary `doct serve`, `doct tui FILE`, workspaces, and the CLI. They
don't submit feedback. A [protected presentation](../guides/phone-review.md#send-feedback-and-read-the-reply)
doesn't allow immediate remote discussion changes.

### In the browser

1. Select **one database per worker** and choose **Comment**. Alternatively,
   press `/`, choose a source result, and select **Comment on match**.
2. Type `Who coordinates writes?` and choose **Queue comment**. On an
   existing open discussion, choose **Reply**, type your follow-up, and
   choose **Queue reply**. If this is the first question, try that after
   sending it and getting an answer.
3. Choose **Preview review**. Check your name, the order, each quote and
   location, and the discussion each reply belongs to. If two targets look
   alike, expand **Selection details** to tell them apart. Use **Edit** or
   **Remove** to make corrections. Use Tab and Enter to operate buttons.
4. Optional: Expand **Cover note** to add a note. You can send a note by
   itself.
5. Choose **Send review**. To leave the preview without sending, press Esc.

### In the terminal

1. Move to the first character of **one database per worker**, press `v`,
   extend the selection through the final `r`, and press `c`.
2. Type `Who coordinates writes?` and press Enter to queue it. To add a
   follow-up, use `[` or `]` to visit an existing open discussion, press
   `r`, type your reply, and press Enter. Ctrl-J inserts a line break.
3. Press `V` to preview. Check the order and targets. Use `n` and
   `p` to switch items, `j` and `k` to scroll, `e` to edit, or `d` then `y`
   to remove an item.
4. Optional: Press `N` to edit a cover note and Enter to save it.
5. Press `s` to send, or Esc to leave the preview without sending.

### Check the submission

One send publishes all the new threads, replies on existing threads, and
the note together, or none of them. Try a second round: reply to the first
answer with `What happens after a crash?` and queue a new question on
the replay passage. Check both items before sending once.

- **Answer marked stale?** Inspect each question on the new revision,
  even if the edit was elsewhere. Reselect an unchanged question or
  start over if it changed. See [browser](../guides/browser.md#answer-a-design-question)
  and [terminal](../guides/terminal.md#answer-a-design-question) controls.
- **Text changed?** Reselect each stale passage. In the browser, choose
  **Reselect**, then **Use selection** or **Use match**. In the terminal
  preview, press `r`, then select again with `v`, movement, and `c`.
  Choose stale [diagram or image targets](../guides/workflows.md#discuss-an-artifact)
  again too. Check the target, not just the quote: two arrows can share a
  source line. Recheck the note and choose **Use latest revision for note**
  or press `N` then Enter.
- **Discussion changed?** For each affected reply, choose **Inspect thread**
  or press `r` on it in the terminal preview. Read the current discussion
  and verify its placement before choosing **Use current thread** or
  pressing `y`. Remove the reply if the thread is no longer open, visible,
  or attached. Changing the body doesn't accept a changed target.
- **Send or finish not confirmed?** [Check the original operation](#recover-a-send-or-finish).
  Don't send a new copy.

### Find the answer

Watch the activity for your round. A worker **waiting** for feedback
might not have picked up your latest send. **Reviewing** means it has
received a round. **Responding** means it's working on an answer. A status
for an earlier round doesn't confirm pickup of a later one.

- **Live worker:** No chat reminder is needed.
- **Manual or disconnected host:** Return to the original chat task and
  say **Check my doct review**. Don't paste the questions or submit again.
  If you're running the Python agent, [restart the worker](../integrations/agent-hosts.md#restart-the-agent-or-listener).
- **Client offline:** Restore your own connection first. Missing live
  updates don't tell you whether the worker stopped.

Even without a worker, when someone replies on a thread you've participated
in, the browser announces the reply and flags the tab title. Tab to **Go to
reply** and press Enter. In the terminal, look for the banner and press
`J` outside text entry. An alert doesn't move your cursor or mark the
thread read. Display names don't prove who answered.

## Save a private round

Choose recovery separately for **each** draft, including an empty one
before finishing. Use a trusted page, terminal, and profile. Encryption
protects the saved copy, not an unlocked session, a compromised page,
or the open server. Keep the random code separately, for example in a
password manager. Don't put it in chat, a command, or a URL. doct doesn't
save it or send it to the host.

1. **Enable recovery.** In the browser, open **Preview review** or
   **Finish review**. Expand **Local recovery** and choose **Protect
   draft**. In the terminal, press `V`, then `K`, or press Ctrl-K while
   composing. Keep the displayed code and confirm when prompted (`y` in
   the terminal).
2. **Wait for a local save** before leaving. Recovery includes unfinished
   answers, edits, the ordered preview, targets, and note. In the terminal,
   use `q` outside text entry or Ctrl-C and confirm the exit. A crash can
   lose unsaved changes. If saving fails or another copy changed, keep
   this client open and [check storage](../troubleshooting.md#a-draft-is-stale-or-missing).
   Local saving doesn't publish anything.
3. **Reopen the same review** with exactly the same name, including case.
   Use the same terminal profile or the same browser profile and origin
   (scheme, host, and port). A browser draft stays in that origin's
   IndexedDB. It can't move to another port or the terminal. Losing the
   code, clearing the profile, or browser eviction can prevent recovery.
4. **Unlock one draft.** In **Preview review**, expand **Local recovery**.
   Enter the **Recovery code** and choose **Restore draft**. Close the
   preview to continue composing.
   In the terminal, press `V`, then `u`, enter the code, and press Enter.
   If the listener restarted, first [verify the new destination](#finish-or-reopen-the-review).
   Choose **Use this session** or press `y` only if you trust the new
   listener. A familiar URL alone isn't enough.
5. [Check every item](#check-the-submission) before sending. To delete
   this unsent draft instead, choose **Discard draft**, then **Confirm
   discard**, or press `V`, `D`, then `y` in the terminal. This doesn't
   delete a different draft or a shared message.

## Recover a send or finish

With recovery enabled, doct saves the exact operation before sending it.
If that save fails, nothing goes out. If the result is uncertain, keep
the original client open or unlock the saved draft. Inspect the pending
operation and the discussion. **Don't edit or recreate the submission.**
Use **Retry submission** or press `s` in the terminal preview to retry
that same operation, including a finish.

If it already committed, doct returns the original receipt without
publishing again. Otherwise the original checks still apply. A newer
reply, an error, or even a finished review doesn't settle whose operation
succeeded. Only a matching receipt confirms it, and only a verified
rejection releases uncertain work for editing. Without the original
operation, ask the host to [inspect feedback](../troubleshooting.md#the-agent-hasnt-responded-to-my-review)
before doing anything else.

## Finish or reopen the review

**Finish review** closes submissions for everyone in this presentation.
It doesn't send drafts, approve edits, delete discussions, or prevent
replies. Check with other reviewers first. Send or remove your unsent work,
then finish separately, even if you have no feedback:

- **Browser:** Choose **Finish review**, then **Confirm finish**.
- **Terminal:** Press `V`, then `f`. Press `y` to confirm or Esc to cancel.

Finish doesn't mean the agent has answered everything. After finish, new
replies in open presentations post immediately. A protected reviewer can
still read published replies but can't post directly, and only a designated
commenter can finish. If someone finishes while you're drafting, your work
isn't sent or converted into an immediate post.

Closing the page or stopping the server doesn't record a finish. Ask the
host to resume the original review. On the host, `doct sessions` lists the
IDs. Use `doct resume REVIEW_ID --addr HOST:PORT` with the original address
(for example, `127.0.0.1:51342`) for browser draft recovery. With the
[Python agent](../integrations/agent-hosts.md#restart-the-agent-or-listener),
use its `resume` command instead. Open the newly printed destination.
**A finished review stays finished**, even after resume.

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

- `doct present plan.md` and `doct present report.html` use the file in
  place and open or create its adjacent discussion without rewriting the
  source. The supported extensions are `.md`, `.markdown`, `.html`, and
  `.htm`, case-insensitively.
- For either format, `--temporary` copies just the source, without the
  original discussion. Only in-place Markdown supports `--asset`.

The default title is the filename or `Markdown review` for piped text.
The default presenter is `Presenter`. To handle feedback yourself, see
[how to receive a review](../integrations/agents.md#receive-a-review) or
[run two automatic rounds](../integrations/agent-hosts.md#run-the-local-agent).
