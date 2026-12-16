# Live browser review

`doct serve PATH [--asset RELATIVE ...] [--addr ADDRESS]` defaults to
**unauthenticated loopback HTTP**. Use `--addr 127.0.0.1:0` for a free port.
Anyone who can reach the port can read, post under any name, manage
ordinary messages and threads and reject proposals, but not accept them.
Use a trusted machine and don't expose or forward the port.
Press Ctrl-C to stop; the discussion remains beside the document.

With [doct](../README.md#install-or-upgrade) on `PATH`, start a review of a sample file.
Leave this terminal running:

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf '# Plan\n\nUse **one database** per worker.\n' > "$work/plan.md"
doct serve "$work/plan.md"
```

Open the printed URL (default `http://127.0.0.1:7331`) in a browser. Enter
a nonblank **Author** before starting a comment or reply in an open review.
Select **one database** and choose **Comment** from the selection controls or the
right-click menu. Enter a question and choose **Post comment**. **Highlight**
starts a thread without a message. On a `present` or `resume` URL instead,
[queue and send passage and artifact comments together](present.md#send-a-review).

To [see who's here](offline-sync.md#see-whos-here), open **Presence**,
check your name and audience and choose **Join presence**. Only people who
opt in on this document see one another. Open names are unverified. Choose
**Leave presence** to keep reviewing without appearing on the list.

## Browser shortcuts and search

Open **Commands** with `?` or Ctrl-K (Command-K on Mac) outside inputs
and dialogs. Press `/` to search, `O` for the Markdown outline or `U`
for next unread. Use arrows and Enter in the finder, `[` and `]` to
step through results, `J` and `K` for next and previous threads and `R`
to reply. In **Commands**, type to narrow choices, use arrows and press
Enter. Choose **Resume writing** to return to an active draft. Esc closes
a dialog. Clear filters when you want all results.

The finder shows 50 rows at a time. Choose **More results** or continue
with Down; stepping through matches reaches every result. **Next unread**
focuses the latest visible message when available. An edit or other change
to the thread can also bring it back to the unread list.

## Request review or suggest an edit

From **Threads** or **Commands**, open **Inbox**, **Notifications** or
**Summary**. Use your handle as **Author** in an open review. On a thread
choose **Assign**, **Unassign** or **Request review**. Mention someone
with `@handle` in the message. On a request addressed to you, choose
**Complete** or **Approve** and enter evidence. These actions don't
apply edits.

To propose a change, choose **Suggest edit** and enter the replacement
or choose **Delete passage**. Inspect the inline diff before deciding.
Confirm **Reject** or, with source-write permission, **Accept**. Cancel
to leave the proposal pending. If acceptance isn't available, ask a local
editor to inspect the same suggestion ID on the original file.

## Follow a thread

Choose between discussions where highlights overlap. **Collapse thread**
folds one card; **Hide threads** hides the margin. Expand it or choose
**Show threads** to resume. Opening or refreshing the page alone doesn't
mark everything read. Use [reading preferences](preferences.md#reading-preferences)
to adjust the layout and [resume a draft](preferences.md#resume-a-draft) after a reload.

### Reply from another terminal

In another terminal, use the printed URL and `jq`
to reply to the first open thread. If your [server settings](preferences.md#reading-preferences)
changed the port, replace the example URL with the one printed at startup:

```sh
url=http://127.0.0.1:7331
doct read --json "$url"
review=$(doct threads "$url" --open --json)
id=$(printf '%s' "$review" | jq -er '.threads[0].id')
rev=$(printf '%s' "$review" | jq -er .revision)
doct reply "$url" "$id" --revision "$rev" \
  --body 'Each worker owns its writes.' --author Jo
```

The reply appears in the margin without reloading. Use a thread link
(`#thread-ID`) to return to it, reply, resolve or reopen it. Save changes
in your usual editor: the page refreshes the text and thread locations.
To move a text thread, select the new passage and reattach it from its card.
When source changes during a selection, review the new text before posting.

## Edit, withdraw or restore a message

Choose **Edit** on a message and **Save changes** or **Cancel**. If a newer
change conflicts, copy your draft before cancelling and starting a fresh
edit. Use **Delete comment** or **Delete reply** on one message, not
**Delete thread** on the card. Confirm the intended target or cancel.
Use **Undo edit** or **Undo deletion** on the message, **Undo removal**
on an unmarked thread, or **Threads** → **Trash** to restore a deleted
thread by ID. See [what each action retains](discussions.md#manage-a-discussion).

## Select Markdown or review HTML

Browser selections refer to the exact Markdown **between** their endpoints.
Selecting just `one database` inside the bold text omits the surrounding
`**`; selecting the whole sentence includes them. Not all displayed text
maps back to source. If a boundary is unsupported, select a different range
or use the CLI with the exact source quote. The preview does not run raw
HTML or fetch external images.

To [discuss existing HTML](sharing.md#discuss-existing-html), run
`doct serve plan.html`. The preview shows passive formatting, not a working
website. Comments anchor the original source in `plan.html.doct.json`.
Live readers can see the entire file, even content hidden in the preview.

## Protect a shared review

To [invite reviewers over HTTPS](sharing.md#invite-reviewers-over-https),
use `doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY`.
A non-loopback listener requires all three security options. Use a dedicated
trusted host. Even a reader sees all current discussion. An editor can
manage the discussion; accepting proposals also requires explicit
[`source_write: true` for that human editor](sharing.md#set-up-access).
Sign in through the browser or
set [both `DOCT_ORIGIN` and `DOCT_TOKEN`](sharing.md#join-from-the-cli-or-terminal)
for CLI and terminal access. Never put a token in a URL or command argument.

## Use the session URL in the CLI

Use a trusted HTTP or HTTPS session base URL instead of `PATH` in `tui`,
`read` or any [review command](cli.md#review-commands) your role permits except
`purge`, `reference`, `follow` and `reply` with `--guard` or `--body-stdin`.
These are local only. `edit` here means correcting a **message**. Neither
source editing nor revision history accepts URLs. CLI JSON keeps the
supplied URL as `path`.
For URL writes that allow omitting `--revision`, the CLI fetches a revision
just before writing. Pass the revision you inspected to guard against earlier
edits. For `comment --target` pass the revision, document ID and instance
from `artifacts`. `complete` and `approve` require a revision; remote `accept`
requires it **and** the [thread guard](agent-review.md#proposals-and-decisions).
If the connection fails during a write, inspect the thread before trying
again: the change may already be saved.
