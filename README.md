# doct

doct is a local-first tool for Markdown discussions between humans and agents.

Highlight a passage, discuss it and follow the thread across edits. doct
keeps the review in a separate JSON file, beside your Markdown by default.
Use the [interactive terminal](#terminal-review) or CLI offline, join
a [live browser review](#live-browser-review), [find](#find-a-discussion)
or [manage a discussion](#manage-a-discussion),
[review proposed edits with an agent](#agent-review) or [share a copy](#share-a-review).
To compare several documents, [open a workspace](#review-several-documents).

[Review in Vim](docs/editor.md) or [follow a discussion from a GitHub pull
request](docs/github.md). Both work offline with your own Markdown and its
adjacent review. [Install on a Mac](docs/installation.md) without building doct.

[Review an agent's answer in place](#present-a-markdown-answer). Read a design,
send several questions together and get replies on the same passages.

[Trace a stalled job in the terminal](docs/rich-documents.md#try-the-terminal).
Follow the arrows, compare the Go code and ask about either of two steps
labeled **Check** or part of a wireframe.
[Find the same target](#discuss-an-artifact) in the browser, terminal,
CLI or MCP, even after the drawing moves.

[Edit Markdown and compare designs](#edit-markdown-and-compare-designs)
on a local file. Keep private checkpoints and bring back earlier wording
without rolling back the discussion.

[Bring an offline review back](#bring-an-offline-review-back) to combine
two people's edits and replies. In a live review, [see who's here](docs/offline-sync.md#see-whos-here)
without sharing drafts or keystrokes.

## Install or upgrade

**macOS 15, Apple silicon or Intel:** [verify and install a prebuilt
release](docs/installation.md) directly or through a local Homebrew tap.
Starting with v0.16.0, check the release checksums before using the archive
or formula. No Go toolchain or GitHub account is needed.

**With Go 1.25 or later**, install the latest [published release](https://github.com/astrojerms/doct/releases)
or replace `@latest` with a specific tag:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
```

The Vim, GitHub and guarded reply examples need v0.16.0 or later. For the
new terminal views and previews, use **v0.17.0 or this checkout**.
To install from source before a tag is available, run `go install ./cmd/doct`
at the repository root. Whichever method you use, check which copy runs:

```sh
command -v doct
doct version
```

For a Go install, if `doct` is missing or stale, put Go's install directory
first on `PATH`.
If `go env GOBIN` prints nothing, Go uses `bin` under the first `GOPATH`
entry. In a Unix shell:

```sh
doct_bin=$(go env GOBIN)
if [ -z "$doct_bin" ]; then
  go_path=$(go env GOPATH)
  doct_bin="${go_path%%:*}/bin"
fi
export PATH="$doct_bin:$PATH"
command -v doct
doct version
```

To keep the change, put that directory first on `PATH` in your shell's
startup file. Restart any running doct servers and MCP sessions to use
the new binary.

**Upgrade everyone sharing a review**, including servers, MCP clients and
Git merge drivers. History changes and verified human messages need at least
[version 2](#storage-and-safety). Explicit review requests, responses and
remote agent contributions need version 3; doct v0.7.0 can't open them.
**Send review** and **Finish review** require at least version 4, which
v0.9.0 can't open. **Posting or sending an artifact comment requires
version 5** (v0.13.0 or later). Even v0.12.0 can't open that review.
Listing targets, following references and drafting comments don't upgrade it.

`doct version` and `doct --version` work offline. Both print `doct` followed
by the version Go embedded in the binary, including the leading `v` on a
release tag. A checkout build may show a pseudo-version or a `+dirty` suffix.
Without version information, as when building from a source ZIP, you'll see
`doct devel`.

## Present a Markdown answer

On a trusted Linux or macOS machine, use [the installed binary](#install-or-upgrade)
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

### Send a review

Choose your own reviewer name, not necessarily the presenter Ada. Ask
“Who coordinates writes?” on **one database per worker** and “What if
replay fails?” on **Replay the journal**. Use either client:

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
memory, not [saved drafts](#resume-a-draft). Reloading or quitting can lose it.
Replies, highlights and other actions outside the queue take effect immediately.
In a live `present` or `resume` review you can queue
[artifact comments](#discuss-an-artifact) alongside passage comments.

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

Read replies here and send another round. Send or remove any unsent work
before choosing **Finish review** separately. You can finish without any
feedback. It ends new batches for everyone in this presentation, not
discussion. It doesn't approve edits or delete anything. In this example
the server stays up after finish. Ctrl-C in the serving terminal stops it
without recording a finish.

Use `doct sessions` to find the review ID and `doct resume REVIEW_ID` to
reopen it. Temporary doesn't mean auto-deleted. [Keep or remove a review](docs/conversational-reviews.md#retention-and-compatibility)
explicitly. To try the other side, [wait or poll for feedback](docs/agent-review.md#receive-a-review).
The host, not doct, resumes the task. See the [optional skill](skills/doct/SKILL.md)
and [two-round example](docs/conversational-reviews.md#try-two-rounds).

## Try a review

Run this Bash example with [doct](#install-or-upgrade) and `jq` on `PATH`.
It creates a sample document in a new temporary directory on a
[supported system](#storage-and-safety).

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  work=$(cd "$work" && pwd -P)
  printf 'Review files: %s\n' "$work"
  cd "$work"
  printf 'Use one database per worker.\n' > plan.md

  rev=$(doct read --json plan.md | jq -er .revision)
  id=$(doct comment plan.md --quote 'one database per worker' \
    --body 'Who coordinates writes?' --author Sam --revision "$rev" \
    --json | jq -er .thread.id)
  doct reply plan.md "$id" --body 'Each worker owns its writes.' --author Jo
  doct threads plan.md --open

  # Simulate an editor replacing the passage.
  printf 'Each worker owns a separate database.\n' > plan.md
  doct thread plan.md "$id"
  doct reattach plan.md "$id" --quote 'Each worker owns a separate database'
  doct resolve plan.md "$id" --json
)
```

After the edit the thread is `detached`, not deleted. Reattaching selects a
new passage while keeping the first quote and both messages in `plan.md.doct.json`.

## Follow a discussion from Vim or GitHub

Start with a saved local Markdown file and its adjacent `.doct.json`.

- **In Vim**, [load the plugin](docs/editor.md#load-the-plugin) and run
  `:DoctThreads`. Choose an open discussion, use `:DoctReply` to draft and
  `:DoctSend` to post. `:DoctReturn` takes you to the verified passage.
  If the file or target changed, inspect again rather than guessing a jump.
- **On a pull request**, [share just a reference](docs/github.md). Pick an ID
  from `doct threads plan.md` and run `doct reference plan.md THREAD_ID`.
  Inspect the `doct:v1:` line and the PR's audience before pasting it.
  The digests can link copies or confirm guesses. doct never posts it.
- **Receiving one?** Pass only that token as `REF` to `doct follow PATH REF`
  with your own authorized local file. It shows your copy's current replies
  and status, but requires the same review, Markdown revision and selection.
  A reference neither grants access nor fetches files. Never run PR text.

## Discuss an artifact

Try the [worked design](docs/rich-documents.md#try-the-handoff). Choose a
whole Mermaid drawing, fenced code block, pipe table or local image
reference. Or ask about one node, edge, participant or image region.

- **Browser:** choose **Artifacts** and find the target by name and
  description. You can also click an unmarked node or arrow, or drag over
  a granted image and check the rectangle before choosing **Use region**.
- **Terminal:** `Y` opens targets; `n`/`p` step through them, Enter starts
  a comment. On a verified image press `R` and enter `5000,0,5000,5000`
  for the upper-right quarter. Press Enter to use it.
- **CLI or agent:** inspect `doct artifacts PATH --json` or the MCP
  `artifacts` tool. [Copy the target and guards](docs/agent-review.md#ask-about-an-artifact)
  to `comment`. Use `thread` and `reply` with the resulting thread ID.

Moving a drawing or resizing an image doesn't move the question to a
different step or region. A missing or ambiguous target stays readable
**without a guessed mark**. You can still reply to an open thread. A
region needs [explicit image access](docs/rich-documents.md#choose-the-images-readers-can-see)
to verify it, even if the Markdown hasn't changed.

To discuss the **wording** instead, select text in the source. Only text
threads support reattachment, requests for review and proposed edits.
Neither kind of comment changes the document.

## Edit Markdown and compare designs

On Linux or macOS, start with a trusted local `.md` or `.markdown` file.
Run `doct init plan.md` first for a new review. Already using workspace
project storage? [Move the review back](docs/workspaces.md#move-review-storage)
instead. Then try:

```sh
doct edit plan.md
doct history plan.md
```

Correct a sentence. Ctrl-D compares disk with your draft; Esc returns.
Ctrl-S saves ordinary Markdown and keeps both versions privately.
Ctrl-Q quits. Open `plan.md` in your usual editor and save another change.
Pick a full ID from `history` and run `doct compare plan.md ID current`.
`current` means the file on disk. Use `doct checkpoint plan.md` to keep
that external edit before it changes again.

[Compare two illustrated designs](docs/revision-history.md) offline,
[handle a competing save](docs/revision-history.md#if-someone-else-saves)
or [preview a restore](docs/revision-history.md#restore-only-the-markdown).
`doct restore plan.md ID` writes nothing until you run a separate
confirmation. It restores **only Markdown**, not pictures or review state.

## Bring an offline review back

On Linux or macOS, use a trusted local Markdown file with an initialized
adjacent review. Only take or accept a checkout from someone you trust with
the files themselves. For a reviewer with less access, [invite them over
HTTPS](docs/sharing.md#invite-reviewers-over-https) instead.

```sh
doct sync checkout plan.md ada
doct tui ada/plan.md --author Ada
doct sync preview ada/plan.md plan.md
```

Use a **new** directory per reviewer. While away, edit the working Markdown,
highlight, comment, reply, assign or resolve. Keep moderation, requests and
proposal decisions on the original. Bring the **whole private directory**
back, including hidden files. It's plaintext, not an archive for sharing.

Preview shows changes in both directions without publishing. Inspect them,
then use the printed `doct sync apply` command with that plan's ID. Choose
`work` or `hub` separately for each disagreement, or defer the whole plan.
Each reviewer reconnects again for later changes. [Try two reviewers](docs/offline-sync.md#try-two-reviewers),
[resolve conflicts](docs/offline-sync.md#decide-or-defer-a-conflict) or
[recover an interrupted exchange](docs/offline-sync.md#recover-after-interruption).

## Review several documents

Choose which Markdown or HTML files to review together.
For example, with two initialized reviews in a trusted directory:

```sh
doct workspace . init proposal.md design/notes.md
doct workspace . list
doct workspace . search --query 'worker'
doct workspace . inbox --as sam
doct workspace . tui --author sam
```

Use `doct init PATH` first for a file without a review. Workspace `init`
creates `doct.workspace.json`, not new discussions. Check the list before
starting `doct workspace . serve` and opening the printed URL. The default
server is **unauthenticated loopback**. Don't expose or forward it.

The [workspace guide](docs/workspaces.md) shows how to build this checkout,
follow a link between discussions, bookmark a passage, limit each
[person and agent](docs/workspaces.md#choose-who-can-read-and-write)
to particular documents and optionally
[move discussions into the project](docs/workspaces.md#move-review-storage).
Commands without `workspace` never discover project settings.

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
can match even when the thread is [detached](#selecting-and-finding-a-passage).
It isn't evidence that the same words elsewhere are the intended target.
For Markdown, `doct outline PATH` or `doct outline URL` lists sections in order.
See [search results and MCP tools](docs/agent-review.md#read-less-and-follow-changes).

Only interactive clients track unread discussions and offer a command
palette. Visiting a thread in one profile doesn't mark it read in another.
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

[Review requests and responses](docs/agent-review.md#requests-and-responses)
are permanent parts of their discussion. Unlike ordinary messages, they
can't be individually edited or withdrawn. Post a new request to change
the question. You can still hide, restore or purge the entire thread.

A pending [suggestion](docs/agent-review.md#proposals-and-decisions) blocks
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
  printf 'Use one database per worker.\\n' > plan.md
  thread=$(doct comment plan.md --quote 'one database' --body 'Shared?' \\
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
  doct undo plan.md "$msg" --guard "$(jq -er .guard <<<"$action")" \\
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

| Where you're reviewing | Who can edit, withdraw and undo | Whole-thread actions | Purge |
| --- | --- | --- | --- |
| CLI or TUI on a local file | Anyone with write access | Yes | Yes |
| Open loopback session, including browser and URL clients | Anyone who can reach the port | Yes | No |
| Protected HTTPS humans | Commenters for verified own ordinary messages and actions; editors for any ordinary message | Editors only | No |
| Remote agents, including remote MCP | No one | No | No |
| Local MCP | Editors only | Editors only | No |

Readers can inspect and link, not change discussion. A matching label isn't
proof, including a [fixed MCP handle](docs/agent-review.md#connect-an-mcp-client).
Protected sessions use the signed-in account. A commenter can't undo someone
else's moderation or delete a thread by owning the opener. See
[ownership and credential changes](docs/sharing.md#set-up-access).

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
evidence can remain to guard against [resurrection on merge](docs/sharing.md#merge-sidecars-with-git).
Purging a discussion doesn't remove a [submitted cover note](#send-a-review)
or the record that feedback was sent. It doesn't erase
[private Markdown checkpoints](docs/revision-history.md#keep-or-remove-history).

## Agent review

**Ask for evidence before changing the text.** Assignment routes work;
`@sam` gets attention. A request records the exact passage and revision.
A reply is conversation, `complete` records work done and `approve` endorses
that revision. None accepts a proposal or resolves the thread.

Try both sides locally with `doct` on `PATH`, `jq` and a `plan.md`
containing `one database per worker` once. No agent is launched:

```bash
rev=$(doct read --json plan.md | jq -er .revision)
id=$(doct comment plan.md --quote 'one database per worker' \
  --body '@sam, please clarify ownership.' --revision "$rev" --json | jq -er .thread.id)
doct assign plan.md "$id" --to sam
request=$(doct request plan.md "$id" --author Jo --to sam --revision "$rev" \
  --body 'Who owns the writes?' --json | jq -er '.thread.messages[-1].id')
doct notifications plan.md --as sam
doct complete plan.md "$request" --author sam --revision "$rev" \
  --body 'Each worker writes only to its own database.'
doct suggest plan.md "$id" --author sam --revision "$rev" \
  --with 'a separate database owned by each worker'
doct summary plan.md
doct thread plan.md "$id"
```

Use the **suggestion ID**, not the thread ID, with `doct accept plan.md ID`
or `doct reject plan.md ID`. Only acceptance applies the proposal. An edit
elsewhere in the file or moving the discussion to an identical passage
makes the proposal stale. To propose a deletion, pass `--with ''` explicitly.

`doct outline plan.md` lists section IDs for `doct section plan.md ID`.
Use `doct changes plan.md --json` to get a snapshot and cursor, or
`doct watch plan.md --json` for one JSON object per update. An MCP client
can launch `doct mcp plan.md --as sam` for read-only access over stdio.
Add `--role commenter` to allow proposals without allowing acceptance.

Use a session URL instead of the path for live review. To invite an agent
without sharing your account, give it a [document-scoped HTTPS grant](docs/sharing.md#give-an-agent-access).
Remote MCP accepts agent credentials only. A remote **proposer** can suggest,
never decide. See the [agent review guide](docs/agent-review.md) for a complete
handoff, JSON fields, cursor examples, MCP roles and a runnable protocol exchange.

## Reading preferences

The browser and terminal have **separate** preferences. Neither looks in
the document for settings. A protected account always takes precedence
over [display names](#remember-a-display-name).

**Browser:** open **Settings**. Choices save automatically for this
browser profile and origin. Choose **System** (default, follows your device,
otherwise light), **Light** or **Dark**. Text size and reading width start
at medium. Show resolved threads is on; choose an explicit status in
search to override it. Confirm status changes is off; turn it on for an
extra prompt before resolving or reopening. Turn off **Single-key
shortcuts** if they conflict with assistive technology. The **Commands**
button and Ctrl-K (Command-K on Mac) still work.

**Terminal and server:** optionally create `doct/settings.json` under
your user configuration directory (`$XDG_CONFIG_HOME` or `~/.config` on
Linux; `~/Library/Application Support` on macOS). This example uses
`density`, introduced in v0.11.0. **Omit that line if you also run
v0.10.0**: older versions reject unknown keys.

```json
{
  "theme": "dark",
  "density": "comfortable",
  "width": 60,
  "hide_resolved": true,
  "confirm": true,
  "addr": "127.0.0.1:0"
}
```

- `theme` is `dark` **by default**, even if you saved other preferences
  but no theme. Set `"theme": "system"` to keep the terminal's foreground
  and background. `light` and `dark` set both. Change font size in your
  terminal.
- **Color support takes precedence.** A nonempty `NO_COLOR`, an unset
  `TERM` or `TERM` set to `dumb`, `linux`, `vt100` or `ansi` keeps the
  display monochrome even after a theme change. Otherwise doct looks for
  `256color` or `-direct` in `TERM`, or `truecolor` or `24bit` in
  `COLORTERM`. With fewer colors or in System, doct uses text attributes,
  spacing and symbols instead of setting colors. Diagrams still work;
  image thumbnails need color.
- `density` is `automatic` (default), `comfortable` or `compact`.
  Automatic gives paragraphs and sections more space in a roomy window
  and switches to compact spacing in a small one. Pick either spacing
  explicitly to keep it as you resize.
- `width` limits the reading column to `20`–`240` columns or `0` for
  automatic (default). Automatic keeps prose from stretching across a
  wide terminal. Narrower panes wrap to fit.
- `hide_resolved` and `confirm` default to `false`. With `hide_resolved`,
  start with open discussions; `s` changes status, `C` resets to your
  default. With `confirm`, Enter on an ordinary comment or reply prompts for `y`
  to send or Esc to go back. Neither client lets you disable required
  destructive confirmations. CLI writes still don't prompt.
- `doct serve` uses explicit `--addr`, then saved `addr`, then
  `127.0.0.1:7331`. Only a loopback IP or `localhost` with port `0`–`65535`
  can be saved; `0` chooses a free port. Use explicit flags for a protected
  listener. Never store credentials here.
- Use a regular file (not a symlink), at most 16 KiB of JSON. All keys
  are optional. Don't use unknown or duplicate keys, uppercase keys or
  `null`. Invalid settings stop `tui` and `serve`; an explicit `--addr`
  skips the file for `serve`. Remove the file to reset these defaults.
  `doct author` remains separate.

## Resume a draft

An ordinary comment or reply can survive reopening a local file or open
HTTP review. **Saved drafts are plaintext on your device.** Use a trusted
profile. [Queued presentation feedback](#send-a-review) is memory-only.
An open review must still be running at the same address in the same
server instance. Restarting a server, even on the same file and port,
doesn't restore drafts. Use the same file, review and display name.
A name separates drafts, not access to the device.

- **Browser:** re-enter your name if you didn't save it. Find **Saved
  drafts** in the threads pane. Choose **Restore draft** to resume or
  **Discard draft** to remove it. Posting is a separate step. **Cancel**
  in the composer discards the draft. Changing **Author** closes the
  editor; return to the original name to recover saved work. For stale
  drafts, choose **View text** to copy rather than restore them.
- **Terminal:** Ctrl-C exits with unfinished work. Reopen with `doct tui`
  and press `B`. Use `n`/`p` to choose a draft, `r` to restore, `d` to
  discard or Esc to go back. Check the target and press Enter to send.
  Esc in an ordinary composer cancels the draft. The terminal only offers
  drafts with a matching revision and valid target for restoration.
  If you edit the same draft in two terminals, divergent versions are
  saved separately. Saving requires directory `flock` on the same
  [supported systems and filesystems](#storage-and-safety) as local review
  writes. **Memory only** means storage is unavailable or the saved record
  (including selection and metadata) would exceed 8 MiB.
- **Protected HTTPS and edits of posted messages:** no persistent drafts.
  Protected visits also stay in memory. Reloading, quitting or losing
  access can lose unfinished work. A replacement login can't recover it.

Restoring checks the source and selection or reply target. If text
changed, choose a fresh target rather than trusting a repeated phrase.
A region draft also needs the original image bytes, not just the same path.
A closed or missing thread can't receive a reply. If a send wasn't
confirmed, inspect the discussion **before** sending again. A saved draft
from before the review was initialized won't be offered once the review
has an ID. A new comment still being typed on the same selection in the
same live session can continue through that first initialization. In the
terminal, further typing saves the live draft under the new review ID.
If storage is unavailable, don't count on recovery after exit.

To clear local drafts and visits, close the review and clear that origin's
browser site data (also resets preferences) or remove `doct/terminal`
under your user configuration directory. The terminal keeps
[workspace profiles](docs/workspaces.md#navigate-and-bookmark) separately.
This doesn't erase posted messages. Personal state isn't part of a sidecar,
archive or HTML export.

## Terminal review

Open `doct tui plan.md` to read offline. Try the
[stalled-job design](docs/rich-documents.md#try-the-terminal) for a tour
of the drawings, table, code and optional image preview. Or try the
multiline editor with just [doct](#install-or-upgrade) on `PATH`:

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
printf 'Use **one database** per worker.\n' > "$work/plan.md"
doct tui "$work/plan.md" --author Sam
```

Move to the `o` in **one**. Press `v`, then `l` twice to select **one**,
including the character under the cursor. Press `c`, type a question and
press Enter. If you've enabled confirmations, press `y` after Enter for
each message. Press `r`, type a reply, press **Ctrl-J** for a new line
and continue typing. Press Tab to check the passage or discussion, then
Enter to send the reply. Quit with `q` and
inspect the result with `doct threads "$work/plan.md" --json`.

To join a [live review](#live-browser-review) instead, use its printed base
URL, for example `doct tui http://127.0.0.1:7331 --author Jo`.
For a local file or an open session, `doct tui PATH|URL [--author NAME]`
uses `DOCT_AUTHOR`, the [saved default](#remember-a-display-name), then
`local` if you omit `--author`. A [protected session](docs/sharing.md#join-from-the-cli-or-terminal)
uses your authenticated name and role instead.

If the URL came from `present` or `resume`, use the [Send review keys](#send-a-review)
for new passage and artifact comments. The posting and draft recovery instructions below
describe ordinary messages.

`tui` needs a terminal for both input and output. For scripts or pipes,
use [`read`](#read-a-document) and the [review commands](#review-commands).

### Choose a reading view

**Ctrl-L** cycles through these views, even while selecting or drafting:

- **Review** is the default. At 128×44 the document and discussion sit
  side by side; at 80×24 only the active pane appears. Press Tab to switch
  panes. The status bar shows focus, connection and relevant keys.
- **Focus** gives the whole reading area to the discussion.
- **Reader** shows only the document. Tab switches between Reader and
  Focus, regardless of window size.

Press `:` and type `View` to jump directly to **View: Reader**, for
example. Try **Density: comfortable** or **Theme: light** the same way.
`*` marks the current choice. These choices last for this session only;
set [reading preferences](#reading-preferences) to save a density or theme.

Use `o` to jump between headings. Rendered Markdown shows the heading
labels without `#` markers, indents lists and sets off quotes and links.
Tables line up under their headers or reflow by row and column. Code
panels keep indentation and blank lines, with language labels and
[syntax highlighting](docs/rich-documents.md#compare-code-and-tables).

Follow Mermaid flowcharts, sequences, states and entity relationships
as Unicode drawings, offline or live. Press `t` on a drawing to inspect
its fence and `t` again to return. Use `v` on the source for exact wording,
`Y` for the [object or arrow](#discuss-an-artifact). If a drawing won't
fit, try Reader or read the source shown instead.

With a local file, `doct tui plan.md --asset img/panel.png` also opts into
a [thumbnail](docs/rich-documents.md#terminal-image-previews) of that image
in light or dark on a Unicode terminal with 256 colors or truecolor.
Without a grant or on a URL, you get the description and status, not
a download.

Use `[` and `]` to follow discussions, even when two marks overlap. In
the document margin, `│` marks a highlighted passage and `›` the active
one. If someone removes the mark or doct can't place it reliably, the
discussion card still shows the quote and placement status. Each message
shows who wrote it and when (UTC), separately from later edits and
your unsent draft. Press `m` for **Thread details and messages** to check
full IDs and timestamps. Even a highlight with no messages has a thread
ID. Use `n` and `p` to compare replies, then Esc to return.

### Terminal keys

On Windows, if a shortcut can't open a text field, commands pause so the
text you type won't trigger another action. Press Esc to resume or Ctrl-C to quit.

| Keys | Action |
| --- | --- |
| `?` / `q` | Show help / quit in normal mode; Ctrl-C requests exit from any mode |
| `:` | Commands: type to narrow the list, use arrows and Enter, Esc to dismiss |
| `:` with a local image grant | Search for `image previews` to hide or show thumbnails for this session |
| `:` on a live URL | [Join presence](docs/offline-sync.md#see-whos-here) (Enter to check your name and audience, then `y` to join), Live participants or Leave presence |
| `F8` on a live URL | Leave presence, even while saving or waiting for a refresh |
| `/`, then Enter | Search source and discussion; `n` / `N` for next / previous result |
| `f` / `a` | Filter by author / assignee. Use Ctrl-U to clear a field, Enter to apply. |
| `s` / `w` / `C` | Cycle status (any, open, resolved) / toggle unread / clear search and filters |
| `o` | Markdown outline: choose with arrows or `j` / `k`, then Enter |
| `z` | Next unread discussion |
| `B` | [Resume a saved comment or reply](#resume-a-draft) |
| `R` | Read or copy drafts kept with Esc in this session, including edits. Use `j`/`k` to scroll, `g`/`G` for top/end and `n`/`p` to switch drafts. |
| `h` `j` `k` `l` or arrows | Move left, down, up, right |
| `g` / `G`, `0` / `$` | Go to top / bottom, start / end of row |
| `t` | Switch between rendered Markdown and raw source, including the current drawing's fence |
| `v`, then movement | Select a passage in either direction |
| `c` / `H` | Comment on the selection / highlight it without a message |
| `Y` | Browse [artifact targets](#discuss-an-artifact), including image regions |
| `[` / `]` | Visit the previous / next thread and follow its target when attached |
| Ctrl-L / Tab | Cycle Review → Focus → Reader → Review / switch panes, including during selection or composition |
| `r` / `x` | Reply to an open thread / resolve or reopen the current thread |
| `i` / `I` / `S` | Inbox / notifications / review summary |
| `=` / `-` | Assign a handle / clear the assignment |
| `Q` | Request review: enter the handle, then the question, pressing Enter after each |
| `c` / `a` on a request in messages | Complete / approve with evidence |
| `+` | Suggest replacement text; for deletion leave empty, press Enter, then `y` |
| `p` in normal mode | Review proposals on the current thread |
| `m` / `T` | Open thread details and messages / open trash. Use `n` and `p` to choose next and previous, `j` and `k` to scroll. |
| In messages: `E` / `d` / `L` | Edit the selected message (Ctrl-U clears the text) / withdraw it / show a copyable link |
| `U` / `D` in normal mode | Remove the current highlight / delete the entire thread |
| `u` | Undo on the current thread, selected message or trash entry, depending on the view |
| `P` in messages or trash | Preview [purge](#purge-retained-content) on a local path only |
| `A` | Save a display name with Enter; submit empty to clear it. Presentation: change reviewer for this run only. Not in protected sessions. |
| Ctrl-J in a message | Insert a newline **without sending** |
| Left / Right, Ctrl-P / Ctrl-N in a message | Move by character, or to the previous / next line |
| Backspace / Ctrl-U | Delete the previous character (join lines at the start of a line) / clear the draft |
| Up / Down, Home / End while typing | Scroll the discussion by line or jump to its start / end without moving the insertion point |
| Enter / Esc | Take the indicated step (send, queue, save or prompt for confirmation) / cancel or go back. Esc also cancels a selection. |
| `e` | Open the local file in `$EDITOR` at the passage |

For example, press `a`, type `sam`, press Enter, cycle `s` to open
threads and press `z` for next unread. To mark a thread read, visit it
with `[` or `]`, enter the discussion with Tab in normal mode, open its
messages or navigate to it from search. Filtering, resizing, changing
density or theme, cycling views with Ctrl-L and using Tab while selecting
or typing a draft don't count as visits. Search visits each matching
discussion once, not each occurrence in its messages.
Press `m` for controls on the first matching message. A source hit in
hidden syntax or a text thread inside a drawing reveals the original
passage in raw mode. Press `t` to return. If the outline becomes stale,
press Esc and reopen it with `o`.

Use `@handle` in a message to mention someone. In inbox, notifications,
summary and proposals, use `n`/`p` for next/previous, `j`/`k` to scroll
and Space to page through. Enter visits the discussion or, on a pending
proposal in the summary, opens its diff. To answer a request, open `m`,
select it with `n`/`p`, then use `c` or `a` and enter evidence.

Check the proposal ID, target and **entire** `-`/`+` diff. Quoted text
shows escapes such as `\n`, `\r` and Unicode escapes. Page through with
Space. When permitted, press `a` to accept or `r` to reject. Check the
action, then press `y` to confirm or Esc to cancel. **On Windows**, type
the six digits shown instead of `y` (no Enter). If you mistype the code
or resize the terminal, press Esc and reopen the proposal to try again.
If you need a local editor, open the actual file with `doct tui PATH` and
inspect the proposal there. If the action is stale, reopen the discussion
and check what changed before deciding.

Read the target and scroll to the end of the warning (`G` on a small
screen). Press `y` for deletion, mark removal or undo; only uppercase `Y`
confirms irreversible purge. Esc cancels or goes back. If a message changes
while you're editing, press Esc to keep your work in memory. Press `R`
to read or copy it in this session. Use `j`/`k` to scroll and `n`/`p` to
switch drafts. This view can't send changes. After withdrawal or purge,
you can recover your own input, not the withdrawn text that filled the
editor. If the message is still available and editable, use `m`, select
that same message and press `E` to retry. If the original text changed,
only your input returns. Compare with the current message before saving.
**Edits to existing messages** are memory-only.

Selections include the exact Markdown **between** the first and last
selected characters, including intervening markup and original line endings.
A tab, wide character or letter with a combining accent takes one cursor
step. Wraps, gutter marks and table padding add no bytes. Generated
labels, drawing cells and thumbnails can't start or end a selection.
Try selecting the second `one database per worker` in
`Café one database per worker; one database per worker.` Resize, change
density with `:` and return to the document. On unchanged Markdown the
selection still starts at UTF-8 byte 31 (counting from zero), even if
it now spans two rows.
If a rendered boundary can't be mapped to source, cancel the selection
with Esc, press `t` and select in raw mode. Use the browser or
`doct reattach` to move a text thread.

### Keep writing while you read

When someone replies to the thread you're answering, the discussion
scrolls to the latest message. Tab and Ctrl-L keep your draft, insertion
point and original target. Typing still goes into the draft, not to the
pane you're looking at. In terminals with bracketed paste, pasting multiple
lines inserts text without running shortcuts or submitting. Only actual
line breaks, not screen wraps, become part of the message.

The terminal follows saved edits and discussion changes and reconnects
after a live session is interrupted. If the Markdown changes or an open
server restarts while you type **in the same review**, inspect the new
snapshot. Press Esc to leave the stale draft, then select again and press
`c`, or choose the same thread and press `r`, to recover the text. Check
the target before pressing Enter.
If a thread closes or disappears, press Esc in the stale reply, then
`R` to read or copy the full text without sending it. This also works
during the same protected login.

If the **review itself disappears or is replaced** while you type, Esc
opens your typed text read-only. Scroll with `j`/`k` or jump to the top
or end with `g`/`G`. **Copy it before pressing Esc again** to dismiss it.
The replacement review can't restore or send that draft, even if it uses
the same thread IDs. Text you already kept with Esc remains readable with
`R` under the same author and session, without the original targets or
message prefills. A change of protected login ends the review.

If a comment or reply is **unconfirmed**, pressing Enter again won't resend
it. Press Esc to keep the text and inspect the discussion. Use `[` and `]`
to visit threads and `G` to see the latest message. In the same review,
select a passage with `v` and press `c`, or return to the same thread
and press `r`.
If the message was saved, press Esc in the recovered draft to discard the
copy. Only press Enter if you're sure the message is missing.

For local editing, set `EDITOR` to a program that accepts `+LINE` and an
absolute path, for example `export EDITOR=vi`. Arguments are split on
whitespace without shell expansion. Save and exit the editor to return to
the review. If the rendered row has no known source line, press `t`
and move to the line in raw mode. URL sessions never open a local editor.
This handoff doesn't record checkpoints or open discussions. If you use
Vim, invoke [the plugin](docs/editor.md) explicitly inside the editor.
For the built-in source editor, run
[`doct edit PATH`](#edit-markdown-and-compare-designs) separately.

## Live browser review

With [doct](#install-or-upgrade) on `PATH`, start a review of a sample file.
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
[queue and send passage and artifact comments together](#send-a-review).

To [see who's here](docs/offline-sync.md#see-whos-here), open **Presence**,
check your name and audience and choose **Join presence**. Only people who
opt in on this document see one another. Open names are unverified. Choose
**Leave presence** to keep reviewing without appearing on the list.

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

Choose between discussions where highlights overlap. **Collapse thread**
folds one card; **Hide threads** hides the margin. Expand it or choose
**Show threads** to resume. Opening or refreshing the page alone doesn't
mark everything read. Use [reading preferences](#reading-preferences)
to adjust the layout and [resume a draft](#resume-a-draft) after a reload.

In another terminal, use the printed URL and `jq`
to reply to the first open thread. If your [server settings](#reading-preferences)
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

Choose **Edit** on a message and **Save changes** or **Cancel**. If a newer
change conflicts, copy your draft before cancelling and starting a fresh
edit. Use **Delete comment** or **Delete reply** on one message, not
**Delete thread** on the card. Confirm the intended target or cancel.
Use **Undo edit** or **Undo deletion** on the message, **Undo removal**
on an unmarked thread, or **Threads** → **Trash** to restore a deleted
thread by ID. See [what each action retains](#manage-a-discussion).

Browser selections refer to the exact Markdown **between** their endpoints.
Selecting just `one database` inside the bold text omits the surrounding
`**`; selecting the whole sentence includes them. Not all displayed text
maps back to source. If a boundary is unsupported, select a different range
or use the CLI with the exact source quote. The preview does not run raw
HTML or fetch external images.

To [discuss existing HTML](docs/sharing.md#discuss-existing-html), run
`doct serve plan.html`. The preview shows passive formatting, not a working
website. Comments anchor the original source in `plan.html.doct.json`.
Live readers can see the entire file, even content hidden in the preview.

`doct serve PATH [--asset RELATIVE ...] [--addr ADDRESS]` defaults to
**unauthenticated loopback HTTP**. Use `--addr 127.0.0.1:0` for a free port.
Anyone who can reach the port can read, post under any name, manage
ordinary messages and threads and reject proposals, but not accept them.
Use a trusted machine and don't expose or forward the port.
Press Ctrl-C to stop; the discussion remains beside the document.

To [invite reviewers over HTTPS](docs/sharing.md#invite-reviewers-over-https),
use `doct serve PATH --addr HOST:PORT --access FILE --cert CERT --key KEY`.
A non-loopback listener requires all three security options. Use a dedicated
trusted host. Even a reader sees all current discussion. An editor can
manage the discussion; accepting proposals also requires explicit
[`source_write: true` for that human editor](docs/sharing.md#set-up-access).
Sign in through the browser or
set [both `DOCT_ORIGIN` and `DOCT_TOKEN`](docs/sharing.md#join-from-the-cli-or-terminal)
for CLI and terminal access. Never put a token in a URL or command argument.

Use a trusted HTTP or HTTPS session base URL instead of `PATH` in `tui`,
`read` or any [review command](#review-commands) your role permits except
`purge`, `reference`, `follow` and `reply` with `--guard` or `--body-stdin`.
These are local only. `edit` here means correcting a **message**. Neither
source editing nor revision history accepts URLs. CLI JSON keeps the
supplied URL as `path`.
For URL writes that allow omitting `--revision`, the CLI fetches a revision
just before writing. Pass the revision you inspected to guard against earlier
edits. For `comment --target` pass the revision, document ID and instance
from `artifacts`. `complete` and `approve` require a revision; remote `accept`
requires it **and** the [thread guard](docs/agent-review.md#proposals-and-decisions).
If the connection fails during a write, inspect the thread before trying
again: the change may already be saved.

## Share a review

To send an editable copy or a page someone can read offline, use new output
paths. For a reviewed `plan.md` containing `![Delivery area](img/map.png)`
and an approved image at that path:

```sh
doct pack plan.md -o plan.doct --asset img/map.png --with-discussions
doct unpack plan.doct -o copy
doct export copy/plan.md --html -o plan.html --asset img/map.png
```

`pack` and `export` **omit discussions by default**. Add `--with-discussions`
to include them, even resolved threads and quotes from deleted passages.
Both omit recovery payloads. An archive is editable but doesn't preserve
previous undo actions; a reading copy is read-only.
Neither can reconnect to the original like a [private checkout](#bring-an-offline-review-back).
Packing a v4 or v5 review **with discussions** includes submitted cover
notes and delivery history, even for threads no longer visible. Region
discussions disclose the original path, image digest and rectangle even
when you omit the image.

`pack --asset` sends the original file, relative to the document directory.
It doesn't grant permission to display it. Choose [images to show](docs/rich-documents.md#choose-the-images-readers-can-see)
with a fresh `--asset` per file on local `tui`, `serve`, in-place `present`
or `resume`, or HTML export. Remove sensitive metadata before sharing.
Unpacking requires Linux or macOS. Export a standalone HTML page with
discussions to browse threads and highlighted passages without a server.

See [sharing](docs/sharing.md) for limits and examples, including how to
[configure `doct merge BASE OURS THEIRS` in Git](docs/sharing.md#merge-sidecars-with-git)
to combine independent replies and report conflicting decisions.

## Read a document

For a local file named `README.md`:

```sh
doct read README.md
doct read --json README.md
```

`doct read [--json] PATH` takes one local UTF-8 file or session URL. It prints the
original bytes, preserving line endings and any missing final newline. Use
`--json` to get one object with three fields:

| Field | Meaning |
| --- | --- |
| `path` | The path exactly as supplied |
| `revision` | `sha256:` followed by the lowercase hexadecimal SHA-256 digest of the file bytes |
| `markdown` | The original text |

Compare revisions to check whether the content changed. Identical files have
the same revision, so don't use it as a document ID.

The command doesn't modify the file, create a sidecar or read from stdin.
On bad arguments, an unreadable file or invalid UTF-8, it writes a diagnostic
to stderr, leaves stdout empty and exits nonzero.

## Review commands

Run `doct --help` for usage. All commands below except `reference` accept
`--json`. Writes accept `--revision REV` to require the source revision
from `doct read --json PATH`.
This checks the source, not whether someone else has replied. Use the
[target guard](#correct-a-reply-and-undo-a-withdrawal) where shown.
See [agent review commands](docs/agent-review.md#commands-and-json) for
assignment, review requests, responses, notifications and proposal decisions.
[Presentation and feedback commands](docs/conversational-reviews.md#command-guide)
are separate; `doct comment` always posts immediately.
For `edit PATH` without a message ID, `checkpoint`, `history`, `show`,
`compare` and `restore`, see [local Markdown commands](docs/revision-history.md#command-reference).
[Sync commands](docs/offline-sync.md#command-reference) are local only and
guard both file pairs with a plan rather than `--revision`.

```text
doct init PATH
doct artifacts PATH [--asset RELATIVE ...]
doct highlight PATH --quote TEXT [--start N] [--author NAME]
doct comment PATH --quote TEXT [--start N] --body TEXT [--author NAME]
doct comment PATH --target JSON --revision REV --expected-document-id ID [--instance INSTANCE] --body TEXT [--author NAME] [--asset RELATIVE ...]
doct search PATH [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved]
doct threads PATH [--open|--resolved] [--asset RELATIVE ...]
doct thread PATH ID [--asset RELATIVE ...]
doct reference PATH THREAD_ID
doct follow PATH REF
doct reply PATH ID --body TEXT [--author NAME]
doct reply PATH ID --revision REV --guard TOKEN (--body TEXT | --body-stdin) [--author NAME]
doct resolve PATH ID
doct reopen PATH ID
doct reattach PATH ID --quote TEXT [--start N]
doct link PATH MESSAGE_ID
doct edit PATH MESSAGE_ID --body TEXT --guard TOKEN
doct delete PATH MESSAGE_ID --guard TOKEN
doct unhighlight PATH THREAD_ID --guard TOKEN
doct delete-thread PATH THREAD_ID --guard TOKEN
doct trash PATH
doct undo PATH ID --guard TOKEN --undo ACTION_ID
doct purge PATH ID [--confirm GUARD]
```

- `init` is optional. It starts an empty review or keeps the existing one.
  The first successful `highlight` or `comment` also initializes a review.
- [`artifacts`](docs/agent-review.md#ask-about-an-artifact) lists choices
  without initializing a review. For `--target` copy the same snapshot's
  `revision`, `document_id` (even `""`) and, **required on URLs**, `instance`.
  Don't supply `--quote` or `--start`. Use `--asset` only for a local file,
  never a URL or workspace.
- `highlight` opens a thread without a message. `comment` opens one with a
  message. `reply` adds to any open thread, including a highlight. Bodies
  must not be blank. [Display defaults](#remember-a-display-name) never
  override authenticated authorship.
- [`search`](#find-a-discussion) reads one current snapshot. Use a local
  path or a session URL. Even a protected reader can search.
- `threads` lists visible threads in creation order unless filtered by status.
  Use the thread ID with `thread` to see the whole discussion. `resolve` and
  `reopen` set status; repeating either is safe. Reopen before replying to a
  resolved thread.
- [`reference` and `follow`](#follow-a-discussion-from-vim-or-github) and
  guarded replies require a local `.md` or `.markdown` path (case-insensitive,
  no `://`) and its initialized adjacent review. Use `./` before a filename
  starting with `-`. Pass thread IDs verbatim; these commands reject IDs
  starting with `-`. `reference` prints just the token and a newline.
  This isn't a [message link](#link-to-a-message) or a
  [workspace fragment](docs/workspaces.md#link-to-a-passage-or-discussion).
- For a [guarded local reply](docs/editor.md#guard-a-local-reply), take
  `revision` and `thread.controls[0].guard` from the **same** inspected
  `thread` or `follow` JSON result. The guard checks the whole discussion,
  not just the passage. Only this form accepts `--body-stdin` for exact
  nonblank UTF-8 text, including line endings. Don't also pass `--body`.
- `reattach` changes a text selection and restores a removed mark, even on a
  resolved text thread. It does not change the thread's ID, original quote,
  messages, status or suggestion targets.
- `delete` and `delete-thread` are different [recoverable actions](#manage-a-discussion).
  Check the ID before submitting; a CLI write doesn't prompt.
  [Purge](#purge-retained-content) needs a separate preview and confirmation.

### Selecting and finding a passage

Quote the **exact source**, including syntax, whitespace and line
endings. If the text occurs more than once, doct reports candidate starts.
Choose one with `--start N`, a zero-based UTF-8 byte offset, not a character
count or screen column. For example, in `éaaa` the two starts for `aa` are
2 and 3. A supplied start must match the quote.

An `attached` thread has a current byte range, end exclusive. After an edit,
multiple exact matches are `ambiguous`. A single match needs matching saved
context to attach; otherwise the thread is `detached`, as it is when the
quote disappears. A quote originally repeated has no such context evidence.
Check the passage before acting: nearby edits can prevent a match, and
identical wording and surroundings cannot prove identity. Use `reattach`
to choose explicitly.

### JSON for scripts

Review commands return one object with the current source `revision`, an
opaque `document_id` and `path` (omitted for a local link). `init` returns
just these fields. `threads` adds a `threads` array; without a review it
returns `[]` and an empty `document_id` without creating files. `thread`,
`follow` and writes to a single visible thread (except purge) return `thread`.
Don't expect the hidden thread back after `delete-thread`.

- `search` adds `source` and `threads` arrays. [Search hits](docs/agent-review.md#read-less-and-follow-changes)
  contain snippets and matching messages, not the full controls below.
- `link` adds `link`; `trash` adds `trash` controls without discussion text.
- `purge` identifies `id`, `scope` (`message` or `thread`) and, for a
  message, `thread_id`. Preview includes `warning` and `guard`; success
  after confirmation reports `purged: true`.
- The separate preference command `doct author --json` returns `author`,
  empty when unset.

| Thread field | Meaning |
| --- | --- |
| `id`, `author`, `created_at` | Stable thread ID, creator and RFC 3339 UTC timestamp |
| `status`, `original_quote` | `open` or `resolved`, and the first selected text |
| `anchor` | Latest explicit selection: `revision`, `start`, `quote` and optional context evidence |
| `target` | Only for [artifact discussions](#discuss-an-artifact): original structured selection alongside the immutable `anchor` |
| `location` | Current `state`; only `attached` includes `start` and `end`. Unplaced artifacts have a `reason`. |
| `current_quote`, `current_heading` | Current source previews for attached artifacts, when available; use `location` on this revision for exact bytes |
| `messages` | Ordered array of objects with `id`, `author`, `created_at` and `body`; `[]` for a new highlight |
| `unhighlighted` | True when the mark was deliberately removed, independent of `location` |
| `controls` | Thread then message controls. Match by `id`; use `guard` and applicable `manage`, `undo` (action ID) and `purge` fields. |
| `assignee` | Optional handle of the current assignee |
| `suggestions` | Optional array of [proposals and decisions](docs/agent-review.md#proposals-and-decisions), each with its own anchor |

A message can also have `edited_at` and `edited_by`. The editor is `local`
for direct file edits, `open` on open loopback, the account name on HTTPS
or the launch handle for MCP. It doesn't replace the original author.
A withdrawn message has `deleted: true` and an empty `body`. Don't treat
it as a missing thread.
[Review messages](docs/agent-review.md#requests-and-responses) can include
`request` or `response`. `agent: true` marks a remote agent's contribution
on a message or suggestion, not the whole thread.

When a single-thread result includes suggestions, it also has a top-level
`diffs` object keyed by suggestion ID.

Use `location`, not `anchor.start`, for current offsets. Argument, input
and stale revision errors exit nonzero with diagnostics on stderr and no
stdout, including with `--json`. If output delivery fails after a write,
inspect the review before retrying: the change may already be saved.

## Storage and safety

The rules below cover individual files. For a workspace, check the
[additional filesystem and size limits](docs/workspaces.md#choose-the-documents).
Single-file commands look for adjacent reviews even when the project uses
a separate review directory. Move the review back before using those commands
or you could start a second discussion history.

- For a local file, doct appends `.doct.json` to name the sidecar.
  Move both files to carry a private discussion. Share just the source to omit
  discussions. The raw sidecar can reveal **deleted passages, withdrawn
  messages and earlier edits**, names, assignments, proposals and hashes. Treat both
  files as untrusted; plain `read` and `section` output raw bytes, including
  terminal controls.
- Ordinary review writes support Linux, macOS, FreeBSD, OpenBSD, NetBSD and DragonFly BSD
  on local filesystems with directory `flock` and atomic rename. The directory
  must be readable, writable and searchable. Reads do not need locking.
  Use a regular sidecar file, not a symlink. doct refuses to overwrite
  corrupt or unsupported reviews.
- [Local Markdown editing and history](docs/revision-history.md#files-and-permissions)
  require Linux or macOS and an initialized adjacent review. They don't
  upgrade or rewrite it. Checkpoints can contain removed source and original
  images in plaintext. [Inspect and remove them](docs/revision-history.md#keep-or-remove-history)
  separately, preferably before moving the file.
- [Presentations](docs/conversational-reviews.md#permissions-and-limits)
  require Linux or macOS. Use regular files without hard links or symlinks
  in the path. Extensions `.md` and `.markdown` are case-insensitive.
  Allow up to 16 MiB each for UTF-8 Markdown and the review, 256 bytes for
  `document_id` and 4,096 UTF-8 bytes each for nonblank title and presenter.
- For presentations, you must own your [configuration directory](#reading-preferences)
  and its `doct` directory. Neither may be group- or world-writable (`0775` fails,
  for example). Keep `doct/sessions` private (`0700`). On Linux, choose a
  private `XDG_CONFIG_HOME` you own rather than using `sudo` or changing
  permissions recursively. Use the same directory for later session commands.
- Keep in-place files and promotion destinations **outside** `doct/sessions`.
  To save a temporary pair, stop serving and use `doct promote REVIEW_ID NEW_DIR`
  rather than moving the files yourself.
- Reading, presenting and drafting don't upgrade a review. The first message edit,
  withdrawal, reattachment, mark removal, thread deletion or verified protected
  human message needs at least version 2. An explicit review request,
  response or remote agent message or suggestion needs at least version 3.
  The first submitted batch or explicit finish (even without comments)
  requires at least version 4. The first artifact comment, immediate or
  submitted, creates or upgrades to version 5 in that write. Ordinary local
  assignments and proposals don't require an upgrade. Undo and purge never
  downgrade. v0.5.1 rejects v2; v0.7.0 rejects v3; v0.9.0 rejects v4;
  v0.12.0 rejects v5. Don't change the version by hand.
  All versions use exact, case-sensitive field names and reject unknown or
  duplicate keys, `null` and malformed Unicode. Times use RFC 3339 UTC
  with at most nine fractional digits. Older strict readers can also reject
  `assignee` and `suggestions` in v1.
- Cooperating doct writers serialize updates in the same directory and
  recheck the Markdown before publishing. This cannot lock out editors or
  make two files change atomically. Avoid concurrent manual sidecar edits;
  don't rely on this coordination on network filesystems.
- Acceptance replaces a regular, non-symlink Markdown file and then records
  the decision in the sidecar. `PATH.doct.txn` is reserved for recovery.
  For interrupted acceptance, [inspect both files before retrying](docs/agent-review.md#interrupted-acceptance).
  A **pending sync** uses the same marker name but needs
  [`doct sync recover WORK HUB`](docs/offline-sync.md#recover-after-interruption),
  not `accept`. Don't move files or delete markers during recovery.

See [Contributing](CONTRIBUTING.md) for development and testing instructions.
