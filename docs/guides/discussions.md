# Discussions

A **thread** collects messages about a passage or
[artifact](diagrams-and-images.md#choose-a-target). Removing its highlight,
withdrawing one message, and deleting the thread have different effects.
Use [Manage a discussion](#manage-a-discussion) to choose the right action
or [try undo in a disposable review](#correct-a-reply-and-undo-a-withdrawal).

## Find a discussion

To search a local review, run these commands beside your `plan.md` file.
The first finds `database` in the file and its discussions. The second
lists all open threads assigned to `sam`, regardless of wording.

```sh
doct search plan.md --query 'database'
doct search plan.md --assignee sam --status open
```

For a [live review](browser.md), substitute the printed base URL for the
example address. This search finds threads involving Jo that match `writes`:

```sh
doct search http://127.0.0.1:7331 --author Jo --query 'writes' --json
```

Use `doct thread PATH ID` or `doct thread URL ID` to read a result. For a
section list in document order, use `doct outline PATH` or `doct outline URL`
on Markdown. See [search results and MCP tools](../reference/review-commands.md#read-less-and-follow-changes)
for automation.

### Understand search results

- **Text:** The query matches literal text, ignoring case, in the source
  (including Markdown syntax), current and original quotes, and visible
  messages. Whitespace counts. Matches don't overlap or normalize accents.
  Search excludes withdrawn bodies, old edits, and deleted threads.
- **Quotes:** A [detached discussion](../reference/cli.md#selecting-and-finding-a-passage)
  can match its original quote. Don't assume the same words elsewhere
  identify the intended passage.
- **People:** Names are case-sensitive. Author matches the thread creator or
  an author of a current message, not necessarily the matching message.
  Assignee means the current assignment, not an `@mention`.
- **Filters:** All filters must match. Any discussion filter excludes
  standalone source hits. Omit the query or pass `--query ''` to browse
  discussions without source hits. `doct search plan.md` lists all visible
  threads.

### Track unread discussions

Press `u` in the [browser](browser.md#browser-shortcuts-and-search) or `z`
in the [terminal](terminal.md#find-unread-discussions) to visit the next
unread thread. Only these clients track unread discussions and offer a
command palette. Opening a page or refreshing the list doesn't count as a
visit. A new reply makes the thread unread again, even if it's selected.

In a [presentation](../getting-started/working-with-agents.md#find-the-answer),
you also get an alert for new replies from others on threads you've
participated in. Use **Go to reply** in the browser or `J` in the terminal
to visit the message. This doesn't require joining presence.

A visit in one profile doesn't count in another. Local and open reviews
keep visits on this device, separately by review and author. Protected
reviews forget visits at session end. Searching, reading, and saving personal
preferences never create or upgrade the review file (sidecar) or change
the document.

## Manage a discussion

These actions change the discussion, not the Markdown or HTML document.
[Check your permissions](#who-can-change-a-discussion) first. **Deleting
doesn't erase retained text.** See [Purge retained content](#purge-retained-content)
before sharing a raw review file.

| To… | Choose | What stays |
| --- | --- | --- |
| Correct a message | **Edit** | Its ID, original author, time and position. The editor and edit time appear separately. |
| Withdraw just one body | **Delete comment** or **Delete reply** | A deletion marker and all other messages, even replies to the opener. Deleting the last message leaves the thread. |
| Clear one mark | **Remove highlight** | The discussion, quote, assignment, links and placement. An open thread still accepts replies. |
| Close a discussion | **Resolve** | A readable thread that can be reopened. |
| Hide the entire conversation | **Delete thread** | A recoverable entry in **Trash**. The thread disappears from lists, inbox, highlights and links and can't receive replies. |

Use Markdown such as `**important**` or inline code in comments and replies.
The browser and terminal format messages without executing HTML or loading
remote images. Editing starts with the original markup. CLI and MCP results
keep the Markdown body, not rendered HTML.

For a [design answer](questions.md#revisit-a-decision), **Edit** changes
the explanation or generated summary, never the choice. To change a choice,
submit a new answer in an open presentation. **Delete comment** on the
original opener withdraws its answer and body, not the replies. Undoing
the withdrawal restores both while retained. Restoring a hidden thread
alone doesn't reverse a separate withdrawal. Reattachment moves only the
discussion, not the question the reviewer answered.

[Review requests and responses](../reference/review-commands.md#requests-and-responses)
are permanent parts of their discussion. Unlike ordinary messages, they
can't be individually edited or withdrawn. Post a new request to change
the question. You can still hide, restore or purge the entire thread.

A pending [suggestion](../reference/review-commands.md#proposals-and-decisions) blocks
thread deletion. Review it separately. Removing a highlight doesn't retarget
a proposal or prevent the passage from being located. Undo restores a mark
only where placement is safe. Reattach explicitly to choose a new passage.

### Correct a reply and undo a withdrawal

With `doct` and `jq` on your `PATH`, run this Bash example. It creates a
review in a temporary directory, corrects Jo's reply, withdraws it, and
restores it after Sam adds another reply.

For your own review, use `doct thread PATH THREAD_ID` to find the **message
ID** and its **guard**. A guard identifies the state you inspected, not just
the source revision. After each change, read the new state before deciding
what to do next.

<!-- doct-example: undo -->
```bash
(
  set -euo pipefail
  work=$(mktemp -d "${TMPDIR:-/tmp}/doct.XXXXXXXX")
  cd -P "$work"
  printf 'Use one database per worker.\n' > plan.md
  thread=$(doct comment plan.md --quote 'one database' --body 'Shared?' \
    --author Sam --json | jq -er .thread.id)
  view=$(doct reply plan.md "$thread" --body 'One per task.' --author Jo --json)
  msg=$(jq -er '.thread.messages[-1].id' <<<"$view")
  control() { jq -ec --arg id "$msg" '.thread.controls[] | select(.id == $id)'; }

  guard=$(control <<<"$view" | jq -er .guard)
  doct edit plan.md "$msg" --guard "$guard" --body 'One per worker.'
  doct link plan.md "$msg"

  view=$(doct thread plan.md "$thread" --json)
  guard=$(control <<<"$view" | jq -er .guard)
  doct delete plan.md "$msg" --guard "$guard"
  doct reply plan.md "$thread" --author Sam --body 'Thanks!'

  action=$(doct thread plan.md "$thread" --json | control)
  doct undo plan.md "$msg" --guard "$(jq -er .guard <<<"$action")" \
    --undo "$(jq -er .undo <<<"$action")"
  doct thread plan.md "$thread"
)
```

In the final output, look for “One per worker.” before “Thanks!”
Undo restores Jo's corrected reply in its original position. It reverses
the latest reversible action on one target, not the last change to the file.
Undo works once, even after a restart. There's no redo or older edit stack.

### Restore a deleted thread

1. Run `doct trash PATH` to find the thread ID, guard, and undo action ID.
2. Inspect the entry, then run
   `doct undo PATH THREAD_ID --guard GUARD --undo ACTION_ID` with those values.
3. Check the restored thread with `doct thread PATH THREAD_ID`. Separately
   withdrawn messages stay withdrawn. If you removed the highlight before
   deleting the thread, it stays unmarked. Restoring used the thread's one
   undo. Use `doct reattach` or the browser's **Reattach** to choose a text
   passage and mark it again.

If someone changes that target, inspect it again. A reply, reattachment or
proposal can invalidate a whole-thread confirmation even if the source is
unchanged. Don't retry automatically or substitute a fresh guard for a stale
one. `--revision` checks source bytes separately.

### Link to a message

- **Live review:** Choose **Copy link** or run `doct link URL MESSAGE_ID`.
  Without clipboard access, select the displayed text.
- **Local file:** Run `doct link PATH MESSAGE_ID` for a portable `#message?…`
  fragment. Append it to the base URL serving the same review.

A link identifies the document, thread, and message, not its wording or
position. It survives edits, moves, and resolution, but won't select a
neighbor if the message is withdrawn or missing. Protected links still
require login. Use the base URL without the fragment for CLI writes.

### Remember a display name

The preference is private to the client. The name you post under is shared.

- **CLI and terminal:** Run `doct author --set 'Jo'` to set the default,
  `doct author` to show it, or `doct author --clear` to remove it. The
  first available value wins: `--author`, `DOCT_AUTHOR`, saved name, then
  `local`. The saved name lives in `doct/author` under your
  [user configuration directory](../reference/configuration.md#terminal-and-server-settings).
- **Open browser review:** Use **Save name** or **Clear** beside **Author**.
  The preference applies only to this origin.
- **Protected review:** Your signed-in identity takes precedence.

### Who can change a discussion?

| Where you're reviewing | Who can edit, withdraw and undo | Whole-thread actions | Purge |
| --- | --- | --- | --- |
| CLI or TUI on a local file | Anyone with write access | Yes | Yes |
| Open loopback session, including browser and URL clients | Anyone who can reach the port | Yes | No |
| Protected HTTPS humans | Commenters for verified own ordinary messages and actions; editors for any ordinary message | Editors only | No |
| Remote agents, including remote MCP | No one | No | No |
| Local MCP | Editors only | Editors only | No |

Readers can inspect and link, not change discussion. A matching label isn't
proof, including a [fixed MCP handle](../reference/mcp.md#connect-an-mcp-client).
Protected sessions use the signed-in account. A commenter can't undo someone
else's moderation or delete a thread by owning the opener. See
[ownership and credential changes](sharing.md#set-up-access).

### Purge retained content

**Delete hides; it does not erase.** The raw `.doct.json` can contain
withdrawn text, previous edits and deleted threads. Even older edits that
can't be undone can remain there. To remove retained copies, use a trusted
**local file path**, not a URL, browser or MCP tool.

**Purge prevents undo for the selected content.** It doesn't erase Git
history, other branches, backups, old exports, archives, or recipients'
copies. It isn't secure disk erasure and won't remove matching text elsewhere.

1. Choose one message ID in a visible thread, or one deleted thread ID from
   `doct trash PATH`.
2. Run `doct purge PATH ID` to preview the scope without printing retained
   text or writing. A message purge removes all retained versions, **not**
   a live body. A deleted-thread purge includes all messages and histories.
3. Only if that scope is correct, run `doct purge PATH ID --confirm GUARD`
   with the **preview's** guard, not the ordinary message or trash guard.
   It covers the scope, target state, and source revision. If confirmation
   fails because the preview is stale, inspect again before deciding.

Unrelated actions remain recoverable. IDs, timestamps, digests and decision
evidence can remain to guard against [resurrection on merge](sharing.md#merge-sidecars-with-git).
Purging a discussion doesn't remove a [submitted cover note](../getting-started/working-with-agents.md#send-a-review)
or the record that feedback was sent. Purging a withdrawn answer removes
the retained value and bodies; purging edits of a **visible** answer keeps
its current value and body. Neither erases
[private Markdown checkpoints](revision-history.md#keep-or-remove-history).
