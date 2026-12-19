# Review workflows

Choose a task below. If you're new to doct, [try a review in Bash](../reference/cli.md#try-a-review)
first. You'll see what happens to a discussion when its passage disappears.

The examples are independent. Unless a step creates a temporary directory,
use files you trust and have permission to change. A single-file review
pairs the source with an adjacent file such as `plan.md.doct.json`. If your
[workspace stores reviews elsewhere](workspaces.md#move-review-storage),
don't initialize another review beside the source.

- **Discuss:** [Design choices](questions.md) · [Vim or GitHub](#follow-a-discussion-from-vim-or-github) ·
  [Diagrams, code, tables and images](#discuss-an-artifact) · [Agent review](#agent-review)
- **Edit:** [Compare designs](#edit-markdown-and-compare-designs) ·
  [Review several documents](#review-several-documents)
- **Share:** [Bring back an offline checkout](#bring-an-offline-review-back) ·
  [Send an archive or reading copy](#share-a-review)

## Follow a discussion from Vim or GitHub

Use [doct v0.16.0 or later](../getting-started/installation.md), a saved local
Markdown file, and its adjacent review.

- **Reply in Vim:** [load the plugin](../integrations/vim.md#load-the-plugin),
  run `:DoctThreads`, and choose an open discussion. Use `:DoctReply` to
  draft, `:DoctSend` to post, and `:DoctReturn` to jump to the verified
  passage. If the source or discussion changed, inspect again.
- **Point to a discussion in a pull request:** pick a thread ID from
  `doct threads plan.md`. Run `doct reference plan.md THREAD_ID`, then
  [check it locally with `follow --json`](../integrations/github.md#choose-and-inspect-locally).
  Check the PR's audience before sharing only the `doct:v1:` line. The
  hashes can link copies or confirm guesses. doct never posts it.
- **Receive a reference:** [copy only the token](../integrations/github.md#follow-the-comment-on-your-copy)
  as `REF` for `doct follow PATH REF --json`. Never run PR text. You need
  your own authorized copy of the same review, Markdown revision, and
  selection. You'll see your copy's current replies and status. The
  reference doesn't grant access or fetch files.

## Discuss an artifact

Try the [illustrated design](diagrams-and-images.md#try-the-handoff).
Choose a whole Mermaid diagram, fenced code block, pipe table, or local
image reference. Or ask about one node, edge, participant, or image region.
Before posting, [upgrade everyone sharing the review](../reference/storage.md#review-format-versions)
to v0.13.0 or later. An artifact comment needs at least review format 5.

- **Browser:** choose **Artifacts** and find the target by name and
  description. You can also click an unmarked node or arrow, or drag over
  a granted image and check the rectangle before choosing **Use region**.
- **Terminal:** `Y` opens targets; `n`/`p` step through them, Enter starts
  a comment. On a verified image press `R` and enter `5000,0,5000,5000`
  for the upper-right quarter. Press Enter to use it.
- **CLI or agent:** inspect `doct artifacts PATH --json` or the MCP
  `artifacts` tool. [Copy the target and guards](../integrations/agents.md#ask-about-an-artifact)
  to `comment`. Use `thread` and `reply` with the resulting thread ID.

Moving a drawing or resizing an image doesn't move the question to a
different step or region. A missing or ambiguous target stays readable
**without a guessed mark**. You can still post an ordinary reply on an
open thread. A queued presentation reply requires verified placement. A
region needs [explicit image access](diagrams-and-images.md#choose-the-images-readers-can-see)
to verify it, even if the Markdown hasn't changed.

To discuss the **wording** instead, select text in the source. Only text
threads support reattachment, requests for review and proposed edits.
Neither kind of comment changes the document.

## Edit Markdown and compare designs

On Linux or macOS, choose a [local Markdown file](revision-history.md#files-and-permissions)
such as `plan.md`. For a new review, run `doct init plan.md` first.
Saved versions can retain removed text in private history.

1. Run `doct edit plan.md` and correct a sentence. Press Ctrl-D to
   compare your draft with the file on disk, then Esc to return.
2. Press Ctrl-S to save the Markdown and keep both versions privately.
   Press Ctrl-Q to quit.
3. Run `doct history plan.md` and choose the full ID of a saved version.
   Open `plan.md` in your usual editor and save another change.
4. Run `doct compare plan.md ID current`, replacing `ID` with the ID you
   chose. `current` means the file on disk. To keep this external edit
   before it changes again, run `doct checkpoint plan.md`.

[Compare two illustrated designs](revision-history.md) offline,
[handle a competing save](revision-history.md#if-someone-else-saves)
or [preview a restore](revision-history.md#restore-only-the-markdown).
`doct restore plan.md ID` writes nothing until you run a separate
confirmation. It restores **only Markdown**, not pictures or review state.

## Bring an offline review back

On Linux or macOS, start with [a local Markdown file and initialized review](offline-sync.md#before-leaving).
Only exchange a checkout with someone you trust with the files themselves.
For a reviewer with less access, [use HTTPS](sharing.md#invite-reviewers-over-https)
instead.

1. Run `doct sync checkout plan.md ada`. Use a **new** directory per
   reviewer. The checkout contains private plaintext, not a shareable archive.
2. Away from the original, run `doct tui ada/plan.md --author Ada` to
   highlight, comment, reply, assign, or resolve. You can edit the working
   Markdown. Keep moderation, requests, proposals, and decisions on the original.
3. Bring the **whole private directory** back, including hidden files.
   Run `doct sync preview ada/plan.md plan.md`. Check the proposed changes
   in both directions. Preview doesn't publish them.
4. Choose `work` or `hub` for each disagreement, or defer the whole plan.
   To apply, use the printed `doct sync apply` command with that plan's ID.
   Each reviewer reconnects separately for later changes.

[Try two reviewers](offline-sync.md#try-two-reviewers),
[resolve conflicts](offline-sync.md#decide-or-defer-a-conflict) or
[recover an interrupted exchange](offline-sync.md#recover-after-interruption).

## Review several documents

Start in a trusted directory with two Markdown or HTML documents and
their adjacent reviews. For a file without a review, run `doct init PATH`
first.

1. Create the workspace and check which files it includes:

   ```sh
   doct workspace . init proposal.md design/notes.md
   doct workspace . list
   ```

   Workspace `init` creates `doct.workspace.json`, not new discussions.

2. Find passages, check open work for `sam`, and start terminal review:

   ```sh
   doct workspace . search --query 'worker'
   doct workspace . inbox --as sam
   doct workspace . tui --author sam
   ```

3. Optional: To review in a browser on a trusted machine, run
   `doct workspace . serve` and open the printed URL. The default server
   uses **unauthenticated loopback**. Don't expose or forward it. Stop it
   with Ctrl-C.

The [workspace guide](workspaces.md) shows how to build this checkout,
follow a link between discussions, bookmark a passage, limit each
[person and agent](workspaces.md#choose-who-can-read-and-write)
to particular documents and optionally
[move discussions into the project](workspaces.md#move-review-storage).
Commands without `workspace` never discover project settings.

## Agent review

To ask follow-up questions on an agent's answer, [send a round of
comments and replies](../getting-started/working-with-agents.md#send-a-review).
For automatic answers from the document, [run the local Python agent](../integrations/agent-hosts.md#run-the-local-agent).
To collect comparable choices from several reviewers, [ask a design question](questions.md).
Each answer opens a separate thread. A Yes or No doesn't respond to a
named review request, decide an edit, or grant permission.

Assignment routes work. A mention such as `@sam` gets attention. To ask
for evidence about a specific passage and revision, **send a review request**.
An ordinary reply doesn't answer it. `complete` records work done;
`approve` endorses the reviewed revision. Neither applies a proposal nor
resolves the thread.

### Try both roles locally

Run this block in Bash with `doct` and `jq` on `PATH`. It creates a
disposable review in a new directory. You play both Jo and Sam. Here,
`--author` sets a display name. No agent starts and no account signs in.

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  cd -P "$work"
  printf 'Review directory: %s\n' "$PWD"
  printf 'Use one database per worker.\n' > plan.md
  rev=$(doct read --json plan.md | jq -er .revision)

  # Jo asks about the selected phrase.
  id=$(doct comment plan.md --quote 'one database per worker' --author Jo \
    --body '@sam, please clarify ownership.' --revision "$rev" --json | jq -er .thread.id)
  doct assign plan.md "$id" --to sam --revision "$rev"
  request=$(doct request plan.md "$id" --author Jo --to sam --revision "$rev" \
    --body 'Who owns the writes?' --json | jq -er '.thread.messages[-1].id')

  # Sam answers the request and suggests wording on the thread.
  doct notifications plan.md --as sam
  doct complete plan.md "$request" --author sam --revision "$rev" \
    --body 'Each worker writes only to its own database.'
  doct suggest plan.md "$id" --author sam --revision "$rev" \
    --with 'a separate database owned by each worker'
  doct summary plan.md
  doct thread plan.md "$id" --json
)
```

Look for one completion and one pending suggestion. The source still says
“one database per worker.” The block returns to your original directory.

Optional: **In the printed temporary directory**, inspect the proposed
replacement and its diff. To apply it, run `doct accept plan.md SUGGESTION_ID`.
To decline it instead, run `doct reject plan.md SUGGESTION_ID`. Use the ID
from `thread.suggestions`, not the thread or request ID. Check the result
with `doct read plan.md` and `doct summary plan.md`. Remove the temporary
directory when you're done.

Any source edit, even elsewhere in the file, or moving the thread to an
identical passage makes the proposal stale. To propose a deletion, pass
`--with ''` explicitly. See [proposals and decisions](../reference/review-commands.md#proposals-and-decisions).

### Hand off a live review

Don't replay the local example with a URL. For [protected HTTPS](sharing.md#join-from-the-cli-or-terminal),
each participant needs their **own** credentials. The server uses the
authenticated name, not `--author`. `--as` filters a feed; it doesn't
switch accounts. Keep credentials out of commands and messages.

1. **Requester:** use a human `editor` account to assign work and request
   review on an open, attached text thread. Address `--to` to the exact
   account handle, such as `sam`, without `@`.
2. **Recipient:** only the named account can answer. Use a human `commenter`
   or `editor`, or an agent with a document-specific `commenter` or
   `proposer` [grant](sharing.md#give-an-agent-access). Omit `--author`.
   Inspect the thread and source. Use the **request message ID** and the
   reviewed `--revision` with `complete` or `approve`. To suggest an edit,
   an agent needs `proposer`. Agents can't accept or reject suggestions.
3. **Decision maker:** a human `editor` can reject a suggestion. To accept
   over HTTPS, the editor must also have **`"source_write": true`**.
   On open HTTP or without this permission, send the thread and suggestion
   IDs to an authorized local editor instead.

### Accept an edit over HTTPS

Only an authorized human editor with source-write permission can use this
procedure. Start a fresh Bash shell on a trusted machine without shell
tracing. Follow the [CLI sign-in precautions](sharing.md#join-from-the-cli-or-terminal).
Replace the example URL with the exact HTTPS origin printed by the server.
Enter your token only at the hidden prompt:

```bash
export DOCT_ORIGIN=https://review.example.org:8443
IFS= read -rs -p 'Access token: ' DOCT_TOKEN &&
  printf '\n' &&
  export DOCT_TOKEN
```

Use the same shell for the following steps:

1. Inspect `doct thread "$DOCT_ORIGIN" THREAD_ID --json`, replacing
   `THREAD_ID` with the actual thread ID. Check `document_id`, the current
   selection, the pending suggestion's `anchor` and `replacement`, and
   its entry in `diffs`.
2. From **that one result**, use the chosen `thread.suggestions[].id` for
   `SUGGESTION_ID`, `revision` for `REV`, and `thread.controls[0].guard`
   for `GUARD`. This is the whole-thread guard, **not** your access token.
3. Only if you intend to change the served file, replace those three
   placeholders and run:

   ```sh
   doct accept "$DOCT_ORIGIN" SUGGESTION_ID --revision REV --guard GUARD
   ```

4. Check the suggestion's status and reread the source. If a check fails
   or the response is lost, inspect the thread again before retrying.
   Don't substitute a new guard without reviewing the changes.
5. Exit the temporary shell so later commands don't inherit your token.

For longer reviews, [read sections and track changes](../reference/review-commands.md#read-less-and-follow-changes)
with `outline`, `section`, `changes`, and `watch`. Or [connect an MCP client](../reference/mcp.md#connect-an-mcp-client).
Local `doct mcp plan.md --as sam` is read-only by default; `--role commenter`
adds proposals but not acceptance. [Remote MCP](../reference/mcp.md#connect-a-remote-agent)
accepts agent credentials only.

## Share a review

Use an archive for an editable copy or standalone HTML for read-only
browsing. Neither reconnects to the original like a [private checkout](#bring-an-offline-review-back).

**Check what you're sending first.** `pack` and `export` omit discussions
by default. `--with-discussions` can reveal resolved threads and quotes
from deleted passages. Region discussions disclose the original path,
image digest, and rectangle even without the image. Packing a review
with discussions also includes submitted cover notes and delivery history,
even for threads no longer visible. Neither format preserves undo payloads.

On Linux or macOS, use new output paths. This example assumes a reviewed
`plan.md` containing `![Delivery area](img/map.png)` and an approved image
at `img/map.png` relative to the document. Remove sensitive metadata first:
`pack --asset` includes the original file.

1. To send the editable review **with discussions**, create the archive:

   ```sh
   doct pack plan.md -o plan.doct --asset img/map.png --with-discussions
   ```

2. To inspect the copy, unpack it into a new directory. Unpacking requires
   Linux or macOS.

   ```sh
   doct unpack plan.doct -o copy
   ```

3. To make a standalone page **without discussions**, grant image access
   again and export:

   ```sh
   doct export copy/plan.md --html -o plan.html --asset img/map.png
   ```

   To browse threads and highlights offline too, add `--with-discussions`
   to the export command. Open the resulting `plan.html` without a server.

Packing an image doesn't grant permission to display it. Choose [which
images to show](diagrams-and-images.md#choose-the-images-readers-can-see)
with a fresh `--asset` per file on local `tui`, `serve`, in-place `present`
or `resume`, or HTML export.

See [sharing](sharing.md) for limits and examples, including how to
[configure `doct merge BASE OURS THEIRS` in Git](sharing.md#merge-sidecars-with-git)
to combine independent replies and report conflicting decisions.
