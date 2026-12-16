# Review workflows

Each example stands on its own. To start with a scratch file and follow a
thread through an edit, [try a review in Bash](cli.md#try-a-review).

- **Discuss:** [Vim or GitHub](#follow-a-discussion-from-vim-or-github) ·
  [Diagrams, code, tables and images](#discuss-an-artifact) · [Agent review](#agent-review)
- **Edit:** [Compare designs](#edit-markdown-and-compare-designs) ·
  [Review several documents](#review-several-documents)
- **Share:** [Bring back an offline checkout](#bring-an-offline-review-back) ·
  [Send an archive or reading copy](#share-a-review)

## Follow a discussion from Vim or GitHub

Start with a saved local Markdown file and its adjacent `.doct.json`.

- **In Vim**, [load the plugin](editor.md#load-the-plugin) and run
  `:DoctThreads`. Choose an open discussion, use `:DoctReply` to draft and
  `:DoctSend` to post. `:DoctReturn` takes you to the verified passage.
  If the file or target changed, inspect again rather than guessing a jump.
- **On a pull request**, [share just a reference](github.md). Pick an ID
  from `doct threads plan.md` and run `doct reference plan.md THREAD_ID`.
  Inspect the `doct:v1:` line and the PR's audience before pasting it.
  The digests can link copies or confirm guesses. doct never posts it.
- **Receiving one?** Pass only that token as `REF` to `doct follow PATH REF`
  with your own authorized local file. It shows your copy's current replies
  and status, but requires the same review, Markdown revision and selection.
  A reference neither grants access nor fetches files. Never run PR text.

## Discuss an artifact

Try the [worked design](rich-documents.md#try-the-handoff). Choose a
whole Mermaid drawing, fenced code block, pipe table or local image
reference. Or ask about one node, edge, participant or image region.

- **Browser:** choose **Artifacts** and find the target by name and
  description. You can also click an unmarked node or arrow, or drag over
  a granted image and check the rectangle before choosing **Use region**.
- **Terminal:** `Y` opens targets; `n`/`p` step through them, Enter starts
  a comment. On a verified image press `R` and enter `5000,0,5000,5000`
  for the upper-right quarter. Press Enter to use it.
- **CLI or agent:** inspect `doct artifacts PATH --json` or the MCP
  `artifacts` tool. [Copy the target and guards](agent-review.md#ask-about-an-artifact)
  to `comment`. Use `thread` and `reply` with the resulting thread ID.

Moving a drawing or resizing an image doesn't move the question to a
different step or region. A missing or ambiguous target stays readable
**without a guessed mark**. You can still reply to an open thread. A
region needs [explicit image access](rich-documents.md#choose-the-images-readers-can-see)
to verify it, even if the Markdown hasn't changed.

To discuss the **wording** instead, select text in the source. Only text
threads support reattachment, requests for review and proposed edits.
Neither kind of comment changes the document.

## Edit Markdown and compare designs

On Linux or macOS, start with a trusted local `.md` or `.markdown` file.
Run `doct init plan.md` first for a new review. Already using workspace
project storage? [Move the review back](workspaces.md#move-review-storage)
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

[Compare two illustrated designs](revision-history.md) offline,
[handle a competing save](revision-history.md#if-someone-else-saves)
or [preview a restore](revision-history.md#restore-only-the-markdown).
`doct restore plan.md ID` writes nothing until you run a separate
confirmation. It restores **only Markdown**, not pictures or review state.

## Bring an offline review back

On Linux or macOS, use a trusted local Markdown file with an initialized
adjacent review. Only take or accept a checkout from someone you trust with
the files themselves. For a reviewer with less access, [invite them over
HTTPS](sharing.md#invite-reviewers-over-https) instead.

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
Each reviewer reconnects again for later changes. [Try two reviewers](offline-sync.md#try-two-reviewers),
[resolve conflicts](offline-sync.md#decide-or-defer-a-conflict) or
[recover an interrupted exchange](offline-sync.md#recover-after-interruption).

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

The [workspace guide](workspaces.md) shows how to build this checkout,
follow a link between discussions, bookmark a passage, limit each
[person and agent](workspaces.md#choose-who-can-read-and-write)
to particular documents and optionally
[move discussions into the project](workspaces.md#move-review-storage).
Commands without `workspace` never discover project settings.

## Agent review

**Ask for evidence before changing the text.** Assignment routes work;
`@sam` gets attention. A request records the exact passage and revision.
A reply is conversation, `complete` records work done and `approve` endorses
that revision. None accepts a proposal or resolves the thread.

Try both sides locally in Bash with `doct` on `PATH`, `jq` and a `plan.md`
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
without sharing your account, give it a [document-scoped HTTPS grant](sharing.md#give-an-agent-access).
Remote MCP accepts agent credentials only. A remote **proposer** can suggest,
never decide. See the [agent review guide](agent-review.md) for a complete
handoff, JSON fields, cursor examples, MCP roles and a runnable protocol exchange.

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
It doesn't grant permission to display it. Choose [images to show](rich-documents.md#choose-the-images-readers-can-see)
with a fresh `--asset` per file on local `tui`, `serve`, in-place `present`
or `resume`, or HTML export. Remove sensitive metadata before sharing.
Unpacking requires Linux or macOS. Export a standalone HTML page with
discussions to browse threads and highlighted passages without a server.

See [sharing](sharing.md) for limits and examples, including how to
[configure `doct merge BASE OURS THEIRS` in Git](sharing.md#merge-sidecars-with-git)
to combine independent replies and report conflicting decisions.
