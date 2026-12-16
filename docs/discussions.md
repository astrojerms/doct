# Discussions

## Find a discussion

Search one local file or a live session. For example, find every occurrence
of a phrase, then narrow the discussion to open questions assigned to `sam`:

```sh
doct search plan.md --query 'database'
doct search plan.md --assignee sam --status open
doct search http://127.0.0.1:7331 --author Jo --query 'writes' --json
```

A query matches **literal text**, ignoring case, in the original source
(including Markdown syntax), current and original quotes, and visible
messages. It doesn't search withdrawn bodies, old edits or deleted threads.
Whitespace counts. Matches don't overlap or normalize accents. Combine
filters to require **all** of them. Names are case-sensitive. Author
matches the thread creator or an author of a current message, not
necessarily the message matching the query. Assignee is the current
assignment, not an `@mention`. Any discussion filter excludes standalone
source hits. Omit the query or pass `--query ''` to browse discussions
without source hits. `doct search plan.md` lists all visible discussions.

Read a result with `doct thread PATH ID` or `doct thread URL ID`. A quote
can match even when the thread is [detached](cli.md#selecting-and-finding-a-passage).
It isn't evidence that the same words elsewhere are the intended target.
For Markdown, `doct outline PATH` or `doct outline URL` lists sections in order.
See [search results and MCP tools](agent-review.md#read-less-and-follow-changes).

### Track unread discussions

Only the [browser](browser.md) and [terminal](terminal.md) track unread
discussions and offer a command palette. Visiting a thread in one profile doesn't mark it read in another.
A new reply brings it back, even when it was still selected. Opening a
page or refreshing the list is not a visit. Local and open reviews keep
visits on this device, separate by review and author; protected reviews
forget visits at session end. Searching, reading and saving personal
preferences never create or upgrade a sidecar or change the source file.

## Manage a discussion

Choose what should change. None of these actions edits Markdown or HTML.

Use Markdown such as `**important**` or inline code in comments and replies.
The browser and terminal format messages without executing HTML or loading
remote images. Editing a message starts with the original markup. CLI and
MCP results keep the Markdown body, not rendered HTML.

| To… | Choose | What stays |
| --- | --- | --- |
| Correct a message | **Edit** | Its ID, original author, time and position. The editor and edit time appear separately. |
| Withdraw just one body | **Delete comment** or **Delete reply** | A deletion marker and all other messages, even replies to the opener. Deleting the last message leaves the thread. |
| Clear one mark | **Remove highlight** | The discussion, quote, assignment, links and placement. An open thread still accepts replies. |
| Close a discussion | **Resolve** | A readable thread that can be reopened. |
| Hide the entire conversation | **Delete thread** | A recoverable entry in **Trash**. The thread disappears from lists, inbox, highlights and links and can't receive replies. |

[Review requests and responses](agent-review.md#requests-and-responses)
are permanent parts of their discussion. Unlike ordinary messages, they
can't be individually edited or withdrawn. Post a new request to change
the question. You can still hide, restore or purge the entire thread.

A pending [suggestion](agent-review.md#proposals-and-decisions) blocks
thread deletion. Review it separately. Removing a highlight doesn't retarget
a proposal or prevent the passage from being located. Undo restores a mark
only where placement is safe. Reattach explicitly to choose a new passage.

### Correct a reply and undo a withdrawal

Use `doct thread PATH THREAD_ID` to find the **message ID** and its
**guard**. A guard identifies the state you inspected, not just the source
revision. Here's a disposable Bash example with `doct` on `PATH` and `jq`:

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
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

Jo's corrected reply returns **before** Sam's later reply. Undo names the
latest reversible action on one target, not the most recent change to the
file. It works after restart, once. It isn't redo or an older edit stack.
For a deleted thread use `doct trash PATH` to get its ID, guard and undo
action ID. Restoring the thread doesn't restore separately withdrawn messages.
If you removed a highlight before deleting the thread, the restored thread
stays unmarked. The restore used the thread's one undo; use `doct reattach`
or the browser's **Reattach** to choose a passage and mark it again.

If someone changes that target, inspect it again. A reply, reattachment or
proposal can invalidate a whole-thread confirmation even if the source is
unchanged. Don't retry automatically or substitute a fresh guard for a stale
one. `--revision` checks source bytes separately.

### Link to a message

Use **Copy link** or `doct link URL MESSAGE_ID` for a live link. Without
clipboard access, select the displayed text. For a file, use
`doct link PATH MESSAGE_ID` for a portable `#message?…` fragment. Append it to the base
URL serving the same review. It identifies the document, thread and message,
not the wording or position. It survives edits, moves and resolution, but
won't select a neighbor if the message is withdrawn or missing. Protected
links still require login. Use the base URL, not the fragment, for CLI writes.

### Remember a display name

`doct author --set 'Jo'` saves or changes the CLI and terminal default.
`doct author` shows it; `doct author --clear` removes it. The setting lives
in your user configuration directory under `doct/author` (on Linux,
`$XDG_CONFIG_HOME` or `~/.config`). The order is `--author`, `DOCT_AUTHOR`,
saved name, then `local`. The open browser has its own **Save name** and
**Clear** beside **Author**, for that origin only. The preference
is private to the client; the name you post under is shared.

### Who can change a discussion?

| Where you're reviewing | Who can edit, withdraw and undo | Whole-thread actions | Purge |
| --- | --- | --- | --- |
| CLI or TUI on a local file | Anyone with write access | Yes | Yes |
| Open loopback session, including browser and URL clients | Anyone who can reach the port | Yes | No |
| Protected HTTPS humans | Commenters for verified own ordinary messages and actions; editors for any ordinary message | Editors only | No |
| Remote agents, including remote MCP | No one | No | No |
| Local MCP | Editors only | Editors only | No |

Readers can inspect and link, not change discussion. A matching label isn't
proof, including a [fixed MCP handle](agent-review.md#connect-an-mcp-client).
Protected sessions use the signed-in account. A commenter can't undo someone
else's moderation or delete a thread by owning the opener. See
[ownership and credential changes](sharing.md#set-up-access).

### Purge retained content

**Delete hides; it does not erase.** The raw `.doct.json` can contain
withdrawn text, previous edits and deleted threads. Even older edits that
can't be undone can remain there. To remove retained copies, use a trusted
**local file path**, not a URL, browser or MCP tool.

1. Choose one message ID in a visible thread, or one deleted thread ID from
   `doct trash PATH`. `doct purge PATH ID` previews that scope without
   printing retained text or writing. A message purge removes all its
   retained versions, **not** a live body. A deleted-thread purge includes
   all messages and their histories.
2. **This stops undo for that scope.** It doesn't erase Git history, other
   branches, backups, old exports, archives or recipients' copies. It isn't
   secure disk erasure and won't remove matching text elsewhere.
3. Only if that's intended, run `doct purge PATH ID --confirm GUARD` with
   the **preview's** guard, not the ordinary message or trash guard. It
   covers the scope, target state and source revision. A stale confirmation
   fails. Inspect again before deciding.

Unrelated actions remain recoverable. IDs, timestamps, digests and decision
evidence can remain to guard against [resurrection on merge](sharing.md#merge-sidecars-with-git).
Purging a discussion doesn't remove a [submitted cover note](present.md#send-a-review)
or the record that feedback was sent. It doesn't erase
[private Markdown checkpoints](revision-history.md#keep-or-remove-history).
