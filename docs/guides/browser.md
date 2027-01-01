# Live browser review

Select a passage, post a question, and watch replies appear beside the
text. If someone sent you a review URL, open it and [post a comment](#post-a-comment).
If the URL is for an HTML presentation, [read and comment on the report](#review-an-html-presentation).
For a Markdown presentation, [queue and send comments and replies together](../getting-started/working-with-agents.md#send-a-review).
In an open presentation, choose **Reply**, then **Queue reply**.
To resume after a reload, [protect that draft first](../getting-started/working-with-agents.md#save-a-private-round).

## Start a local review

**Use a trusted machine.** `doct serve` defaults to unauthenticated HTTP on
loopback. Anyone who can reach the port can read the document, post under
any name, manage ordinary messages and threads, and reject proposals. They
can't accept proposals. Don't expose or forward the port. For remote access,
[protect the review with HTTPS](#protect-a-shared-review).

With [doct installed](../../README.md#install-or-upgrade), run `doct serve plan.md`
for your own file, or try this temporary example. Leave the terminal running:

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf '# Plan\n\nUse **one database** per worker.\n' > "$work/plan.md"
doct serve "$work/plan.md"
```

Open the printed URL (default `http://127.0.0.1:7331`). If the port is busy,
add `--addr 127.0.0.1:0` to the `serve` command for a free port. When you're
done reviewing, press Ctrl-C in the serving terminal. The discussion stays
beside the file in `plan.md.doct.json`.

If the page can't load the document, leave it open while doct retries.
Check that the serving terminal is still running, then choose **Retry** in
the reading area to try again immediately.

## Post a comment

1. In an open review, enter a nonblank **Author**, such as `Sam`. You also
   need a name to reply. A [protected session](sharing.md#set-up-access)
   uses your signed-in account.
2. Select **one database** in the example. Choose **Comment** from the
   selection controls or the right-click menu.
3. Check the quote, type `Why not share a database?`, and choose **Post
   comment**. Look for a highlight and a new thread beside the document.
   To start a thread without a message, use **Highlight** instead.

To comment with the keyboard, press `/`, find the passage, and choose the
matching source result. Activate **Comment on match**. Check the quote before
posting, especially if it occurs more than once. In an open presentation,
the same action opens a private composer; **Queue comment** doesn't share it.

Here's how the passage and conversation appear in the
[stalled-job example](diagrams-and-images.md#try-the-handoff). When you
select the highlight, check the quote on the thread before replying.

![A highlight on “Only the current claim can finish the job.” links to Sam's question and Mira's reply about checking the token and expiry.](../images/browser-comment.png)

Optional: To [see who's here](offline-sync.md#see-whos-here), open **Presence**,
check your name and audience, and choose **Join presence**. Only people who
opt in on this document see one another. Names in an open session are
unverified. Choose **Leave presence** to keep reviewing without appearing
on the list.

## Review an HTML presentation

An HTML presentation opens with the report in view and the discussion
closed. Use **Outline** to jump to a section. **Comments** indicates unread
feedback without opening the discussion or moving you away from the text.

1. In an open review, find **Reviewer** under **More** and enter your name.
   Protected presentations use your signed-in account.
2. To comment on exact words, select them and choose **Comment**. To comment
   on a whole heading or paragraph with the keyboard, choose **More** >
   **Comment on passage**, use Up or Down to choose the passage, and press
   Enter.
   For a whole object, choose **Comment on figure**, **Comment on table**,
   or **Comment on code block** next to a named object.
3. Check the quote, type your comment, and choose **Queue comment**. Nothing
   is shared yet. If the quote is repeated or spans inline markup, check
   **Selection details** in the next step.
4. Choose **Review & send** to inspect your queued feedback, then **Send
   review** to share it.
5. To follow replies, choose **Comments** and open the thread. **Show target**
   jumps to an attached object and opens any sections that contain it.
   **Close comments** returns to your reading position.

If you have reader access only, you can read the report and discussion but
can't comment. To practice without a file, [try the HTML sample](../getting-started/first-review.md#try-the-html-sample).

## Follow a thread

- Select a highlight or open a `#thread-ID` link. If highlights overlap,
  choose the discussion you want. Reply, resolve, or reopen it from the card.
- Use **Collapse thread** to fold one card or **Hide threads** to hide the
  margin. Expand the card or choose **Show threads** to resume.
- Save document changes in your usual editor. The page refreshes the text
  and thread locations. If the source changes during a selection, inspect
  the new text before posting.

To move a text thread, choose **Reattach** on its card. Compare the
surrounding text, even if there's only one match. Use **Next matches**
to see more copies or **Source details** to check the revision and UTF-8
byte ranges. Select a numbered match, then choose **Attach selected match**.
A **source only** match attaches without a highlight in the rendered
document. Selecting a match or choosing **Cancel** leaves the thread unchanged.

If the wording changed, choose **Select a passage**, select the replacement
in the document, and choose **Attach here**. You can also select text
before opening **Reattach**, then choose **Current selection** and
**Attach selected match**. Moving the thread preserves the original quote,
messages, and status.

To adjust the layout, see [reading preferences](../reference/configuration.md#browser-settings).
After a reload, you can [resume a saved draft](../reference/configuration.md#resume-a-draft)
in an ordinary open review.

### Reply from another terminal

Try this after posting your first comment on the sample file. In another
terminal with `doct` and `jq`, use the printed base URL instead of the
example address if the port differs. The commands read the document, get
the first open thread and source revision, and post a reply as Jo.

```sh
url=http://127.0.0.1:7331
doct read --json "$url"
review=$(doct threads "$url" --open --json)
id=$(printf '%s' "$review" | jq -er '.threads[0].id')
rev=$(printf '%s' "$review" | jq -er .revision)
doct reply "$url" "$id" --revision "$rev" \
  --body 'Each worker owns its writes.' --author Jo
```

Look for Jo's reply in the margin without reloading the page.

## Browser shortcuts and search

Point at a toolbar icon or focus it with Tab to see its name and any listed
shortcut. On compact screens or devices without hover, open **Tools** to
choose a tool by name.

Outside inputs and dialogs, press `?` to open **Commands**. Type to narrow
the choices, use the arrow keys, and press Enter. Choose **Resume writing**
to return to an active draft. For navigation and reply keys, see
[browser shortcuts](../reference/keyboard-shortcuts.md#browser-keys).

- **Find a passage:** Press `/`, type a phrase, and use Down and Enter to
  visit a result. Press `[` or `]` to step through matches. The finder shows
  50 rows at a time. Choose **More results** or continue with Down to reach
  further matches. Clear filters to include all results.
- **Jump within the document:** Press `o` for **Outline**. In HTML, it uses
  [the author's outline if available, or the rendered headings](sharing.md#what-the-browser-preserves).
- **Catch up:** Press `u` for **Next unread**. This focuses the latest
  visible message when available. Opening or refreshing the page doesn't
  mark everything read. An edit or other thread change can make a thread
  unread again.

## Answer a design question

Choose a prompt in **Questions** or use its button beside the code block.
In an open [presentation](questions.md#try-a-migration-review), you can
answer right away. If you're using v0.21.0, choose **Answer privately**
first.

Use **Previous question** and **Next question** to browse without starting
an edit. If two prompts match, check their question IDs. Expand **Reviewed
source** for the exact question or choose **Visit source** to go to the
original fence. For an ordinary comment, select the text in the fence,
not the controls. Reopen **Questions** to return.

1. Choose a value. A recommendation isn't a selection. Check the option
   IDs if labels repeat. Use Tab to reach controls and Space to select an
   option. For a ranking, use the move buttons instead of dragging.
2. Optional: Explain your choice. The explanation can have multiple lines,
   even when the value must fit on one.
3. Choose **Queue answer**. Correct any field errors before continuing.
   Once queued, the answer stays private and the next question opens in
   document order. At the last question, doct stops without sending.
4. Choose **Close questions**, then **Preview review**. Check the choices
   and explanations. Expand **Selection details** to inspect the exact
   target and the summary doct will post if you omitted an explanation.
   Remove unwanted items or choose **Edit answer** to revise one in place.
   **Cancel answer** keeps the previous choice without advancing.
   If you closed the dialog with an unfinished edit, use **Resume answer**
   and queue or cancel it before sending or finishing. Just viewing a
   question doesn't block either action.
5. After a source change, edit each stale answer and choose
   **Inspect question**. If the definition is unchanged, review the new
   context and choose **Reselect question**. If it changed, **Start fresh**
   clears your edit, including the explanation. Make a fresh choice.
   Choose **Queue answer** again to replace the previous item.
6. [Send the review](../getting-started/working-with-agents.md#send-a-review)
   only when every item is ready. For recovery after a reload,
   [protect the draft first](../reference/configuration.md#presentation-draft-recovery).

An ordinary live review, workspace, or finished presentation lets you read
questions and follow answers, not submit new ones. Follow an answer to its
discussion. Check the author's original choice and any stale warning, not
just the editable explanation. Expand **Answer details** to distinguish
similar responses and inspect the reviewed source. **Approve** on a named
request below is a different action.

## Check review activity

Choose **Review activity** from the toolbar or **Tools**. In an open
review, use your handle as **Author** to see personal requests and
notifications.

- **For me** lists open discussions assigned to you or mentioning you
  (your inbox), plus unanswered requests addressed to you. A request
  alone doesn't add a discussion to your inbox.
- **Updates** shows notifications, including those on resolved threads,
  and discussions you haven't read. Select **Unread only** to narrow the
  list. Clear it to show all notifications again.
- **Remaining work** lists discussions that need a response, verification,
  a placement check, or a proposal decision. Choose **Summary** to inspect
  the requests, responses, and proposals behind the counts. Even with no
  outstanding requests, a passage might still need a placement check.

Choose a record to visit it. To return without marking a discussion read,
press Esc. Your unfinished reply stays in place. In **Commands**, search
for a view by name or type `inbox`, `notifications`, or `summary` to go
there directly.

## Request review or suggest an edit

Mention someone with `@handle` in a message. Editors can choose **Assign**
or **Unassign** on a thread, including one about a diagram or image.

**Requests and suggestions require an open thread attached to a text
passage.** If you're discussing a diagram object, start a separate thread
on the [source text](diagrams-and-images.md#choose-a-target) you want to
change. If the passage moved and doct can't locate it, reattach the text
thread first.

### Ask for evidence

1. As an editor, choose **Request review** on the thread. Enter the
   reviewer's handle and your question, then submit the request.
2. If the request is addressed to you, choose **Complete** or **Approve**
   and enter evidence. Neither response applies an edit.

### Propose or decide a change

1. Choose **Suggest edit**. Enter the replacement, or select **Delete
   passage** to propose removing the text. Submit the suggestion.
2. Check the suggestion ID, passage, and full inline diff. A pending
   proposal hasn't changed the document.
3. **Accepting changes the source.** As an editor, choose **Reject** or,
   with source-write permission, **Accept**. Check and confirm the action.
   Cancel to leave the proposal pending.

In this open review, the diff makes the two conditions explicit. **Reject**
is available but **Accept** isn't. Ask a local editor to open the original
file with `doct tui PATH` and [inspect the same suggestion ID](terminal.md#answer-requests-and-review-proposals).
A stale suggestion can't be accepted. An editor can reject it so a reviewer
can propose again on the current passage.

![Mira's pending suggestion replaces the claim rule with a check for a matching token and an unexpired claim. The card offers Show passage and Reject.](../images/browser-suggestion.png)

## Compare since your last pass

Open **Comparison pass** above the document. In v0.20.0 and v0.21.0,
look for **Review pass** in the sidebar instead. If you don't have a
baseline yet, choose **Mark reviewed** to compare against this version
after the next save.
The pass belongs to you, this document, and this listener. Nothing is sent
to the server, and nobody else sees it. For a durable pass, use
[`doct round`](revision-history.md#review-since-your-last-pass) on the file.

1. Read the label first: **Baseline: missing**, **available**, or
   **unavailable**, and whether the pass is **Kept for this page only** or
   **Saved in this browser**, with its origin and save time.
2. Choose **Compare**. Additions are labeled **Added**. Removed and replaced
   text appears where it used to be, labeled **Removed** or **Changed
   from**. It can't be selected, copied, or commented on.
3. Step through **Changes since your pass** with **Previous change** and
   **Next change** (`,` and `.` when keyboard shortcuts are on). Each entry
   names its kind, line, and affected sections on both sides. **Sections
   not listed: outline limit** means that side exceeded 256 KiB or 4,096
   lines. If the source has none of `#`, `=`, or `-`, the whole document
   is the preamble even above those limits. You can still inspect the
   exact changes. **Source only** marks
   edits that can't be placed in the preview, such as changes to link
   destinations. **Coarse** marks a large rewrite. Open the
   source of a change to see the exact bytes of both sides, or choose
   **Full view** for the whole current document. Images aren't compared.
4. Check the cards badged as new or changed. On a **Reported addressed**
   reply, use **Go to feedback**, **Go to linked proposal**, or **Show
   reported range**. On feedback or a proposal, **Go to evidence** leads
   back. The label states the evidence is **not verified as applied**.
5. Decide each proposal separately with **Accept** or **Reject**. The next
   decision waits for the refreshed review. Distinguish an applied change
   from an earlier acceptance with an unknown result. Expand the details
   for exact revisions and discussion IDs. To ask for more changes, use
   **Request review** on the thread. None of these marks your pass.
6. When you're done, choose **Mark reviewed**.

If someone saves the file meanwhile, the comparison is marked outdated.
Choose **Update comparison**. **Review activity** → **Remaining work**
lists [`work`](../reference/review-commands.md#remaining-work) by thread
and kind.

A browser pass ends when you reload or close the page, change reviewer
name, sign out or lose access, or the listener or review changes. If the
file had no review when you marked it, the first comment or highlight
creates one and ends that pass. The baseline is then **missing**. Mark it
again in the new review.

To keep a pass when you close the page, choose **Save pass…** and store
the one-time code separately. Saving is offered only in open loopback
reviews and local presentations, never on HTTPS or in workspaces. The
saved pass is encrypted in this browser profile, separate from drafts, and
bound to the origin, reviewer, and document. It contains the inspected
Markdown, its revision, discussion fingerprints, and a bounded index of
heading levels and byte positions. The index uses the same limits as the
change list. The pass doesn't include message bodies, images, guards, or
keys. To bring it back, choose **Restore pass…**, enter
the code, check the origin, save time, and revision, and choose **Use this
pass**. A wrong code makes the baseline **unavailable**. **Forget pass**
also removes the saved copy.

A saved pass doesn't include the old preview. After you restore a pass,
replacements and removals appear as **Source only**. Choose **Source of
change** for the entry to compare the original and current Markdown.
Additions still appear inline where the browser can place them.
If you restore an older pass without a heading index, **Sections not
listed: no saved outline** replaces the section names on the earlier
side. You can still compare the source and see current section names.

## Edit, withdraw or restore a message

Expand **Message actions** beside the message to correct or withdraw it
without affecting replies. Expand **Thread actions** to remove the highlight
or delete the entire discussion. [Check what each action retains](discussions.md#manage-a-discussion)
before you confirm.

| Goal | Action |
| --- | --- |
| Correct an ordinary message | Choose **Edit**, then **Save changes** or **Cancel**. If a newer change conflicts, copy your draft before canceling and starting a fresh edit. |
| Withdraw one message | Choose **Delete comment** or **Delete reply**, not **Delete thread**. Check the target and confirm or cancel. |
| Restore a message | Choose **Undo edit** or **Undo deletion** on the message. |
| Restore a removed highlight | Choose **Undo removal** on the unmarked thread. |
| Restore a deleted conversation | Open **Threads** → **Trash** and restore the thread by ID. |

## Select Markdown or review HTML

A selection quotes the exact Markdown **between** its endpoints. Selecting
`one database` inside bold text omits the surrounding `**`. Selecting the
whole sentence includes those markers. Not all displayed text maps back to
source. If doct can't locate a boundary, select a different range or use
the CLI with the exact source quote.

The preview doesn't run raw HTML or fetch external images. For local Markdown
images, [grant each file explicitly](diagrams-and-images.md#choose-the-images-readers-can-see)
with `--asset RELATIVE`.

To [discuss existing HTML](sharing.md#discuss-existing-html), run
`doct serve plan.html`. For a review with queued rounds, use
[`doct present plan.html`](../reference/presentations.md#command-guide)
instead. **Live readers can see the entire source**, even content hidden
in the preview. The preview shows passive formatting, not a working
website. If you jump to a search result or choose **Show passage** on an
attached thread, doct opens any disclosures containing the destination.
A selection across inline formatting can quote the intervening tags.
If doct can't map a selection to exact bytes, choose different endpoints.
In-place reviews record comments in `plan.html.doct.json`.

## Protect a shared review

To [invite reviewers over HTTPS](sharing.md#invite-reviewers-over-https),
use `doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY`.
A non-loopback listener requires all three security options. Use a dedicated
trusted host. Even a reader sees all current discussion. Editors can manage
the discussion. Accepting proposals also requires explicit
[`source_write: true` for that human editor](sharing.md#set-up-access).

Sign in through the browser. For CLI and terminal access, set
[both `DOCT_ORIGIN` and `DOCT_TOKEN`](sharing.md#join-from-the-cli-or-terminal).
Never put a token in a URL or command argument.

## Use the session URL in the CLI

Substitute a trusted HTTP or HTTPS session base URL for `PATH` in `tui`,
`read`, or a [review command](../reference/cli.md#review-commands) your role
permits. CLI JSON keeps the supplied URL as `path`.

- **Local only:** `purge`, `reference`, `follow`, and `reply` with `--guard`
  or `--body-stdin`. On a URL, `edit` corrects a message. Source editing and
  revision history don't accept URLs.
- **Guard against earlier edits:** Pass the `--revision` you inspected. If
  the command allows you to omit it, the CLI fetches a revision just before
  writing, which won't detect changes since you read the document.
- **Required checks:** For `comment --target`, pass the revision, document
  ID, and instance from `artifacts`. `complete` and `approve` require a
  revision. Remote `accept` requires it **and** the
  [thread guard](../reference/review-commands.md#proposals-and-decisions).

If the connection fails during a write, inspect the thread before trying
again. The change might already be saved.
