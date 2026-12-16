# Bring an offline review back

Use `doct sync` when you trust both reviewers with the **files themselves**.
Each reviewer takes a separate checkout of the original Markdown and
adjacent discussion (the **hub**). On return, preview and apply both
people's changes together. There's no server, background upload or automatic
winner. [Seeing who's here in a live review](#see-whos-here) is separate.

[Install doct v0.15.0 or later](../README.md#install-or-upgrade) for everyone involved.
Use Linux or macOS. For someone with less access, use a [protected live
review](sharing.md#invite-reviewers-over-https) or [send an independent
copy](sharing.md#pack-an-editable-copy) instead.

## Before leaving

- Use a trusted local filesystem with directory locks, atomic replacement
  and directory sync. Use actual physical paths (`/private/tmp` rather than
  `/tmp` on macOS), regular single-link files and no symlinks, even in
  parent directories. You'll need read and write access to both pairs and
  read, write and search access to their directories on return.
  Own the working directory (`0700`) and both working files (`0600`).
  If an editor resets permissions on save, verify the file and restore its
  mode, for example `chmod 600 ada/plan.md`. Don't change modes recursively.
- Both hub files need owner read and write bits, even if you write through
  a team group. Sync replaces changed files as **your** user, keeping each
  file's ordinary permission bits and, for any group or other access, its
  original group. This applies even in a setgid directory. If you can't
  preserve that group, apply stops before starting the exchange. Use a
  trusted account with the right access rather than widening permissions.
  Don't use sync where files or directories depend on extended ACLs,
  inherited metadata, keeping a different account as owner or special file
  modes. Remember that the hub sidecar can include private discussion history.
- Choose one UTF-8 `.md` or `.markdown` file and its adjacent
  `PATH.doct.json` (v1–5), **16 MiB each** at most, including the merged
  result. For a new review, run `doct init PATH` first. For project storage,
  [move back to adjacent storage](workspaces.md#move-review-storage) instead.
  Sync doesn't discover workspace settings or accept workspace selectors,
  managed presentations, private doct stores, HTML, session URLs or another
  checkout as the hub.
- Use only trusted machines, directories and return channels. A checkout
  isn't signed or encrypted. Someone who controls the files can falsify
  history. Never accept an untrusted upload. A matching name, ID, plan,
  login or even permission to accept proposals online isn't file authority.
  An offline author name doesn't confer verified ownership or agent status.
- **What can come back:** Markdown edits with `doct edit PATH` or another
  editor, new highlights, passage and [artifact](rich-documents.md) comments,
  ordinary replies, assignment or unassignment, resolve and reopen.
- **Keep on the hub:** correcting or withdrawing messages, removing marks,
  reattaching, deleting, undo, purge, requests, answers, proposals and
  decisions, protected or agent contributions and presentation submissions.
  A checkout is an ordinary review, so local commands may still let you do
  these. They can [block the whole exchange](#if-preview-refuses-the-work).
  Choosing Markdown never counts as accepting a suggestion or approving work.

## Try two reviewers

In Bash with `doct` and `jq` on `PATH`, start in a **new, empty, private**
directory. Here one person plays all three roles. Keep this shell open.

```bash
umask 077
mkdir team
printf '# Storage\n\nUse a journal.\n\nRetry twice.\n\nKeep logs.\n' > team/plan.md
doct init team/plan.md
thread=$(doct comment team/plan.md --quote 'Use a journal.' --author Lee \
  --body 'What happens after a crash?' --json | jq -er .thread.id)
doct sync checkout team/plan.md ada
doct sync checkout team/plan.md bo
```

Checkout needs a **new** directory under an existing parent. It prints the
working Markdown and original hub paths. The hub stays unchanged. Neither
reviewer needs `team/` for the next steps. `doct tui ada/plan.md --author Ada`
opens the review offline; `doct threads ada/plan.md` finds IDs again.
For this example, simulate two external saves on the sample files only:

```bash
printf '# Storage\n\nUse a journal.\n\nRetry once.\n\nKeep logs.\n' > ada/plan.md
doct reply ada/plan.md "$thread" --author Ada --body 'Replay the journal.'
printf '# Storage\n\nUse a journal.\n\nRetry twice.\n\nKeep logs for a day.\n' > bo/plan.md
doct reply bo/plan.md "$thread" --author Bo --body 'Check the last entry first.'
```

Back at the original hub, run **one line at a time**. After each `ready`
preview, inspect what each side will receive, then run that preview's
printed `doct sync apply … --plan …` command **before** the next preview.
Use the full IDs, not a Markdown revision. Stop if anything differs.

```bash
doct sync preview ada/plan.md team/plan.md
doct sync preview bo/plan.md team/plan.md
doct sync preview ada/plan.md team/plan.md
```

Ada publishes first. Bo picks up Ada's work while publishing his own.
Ada's second trip picks up Bo's changes. Starting with Bo works too. Check:

```bash
for file in team/plan.md ada/plan.md bo/plan.md; do
  doct read "$file"
  doct thread "$file" "$thread"
done
doct sync preview ada/plan.md team/plan.md
doct sync preview bo/plan.md team/plan.md
```

Expect **Retry once.** and **Keep logs for a day.** everywhere, with both
replies once on Lee's question and both previews `unchanged`. There's
nothing to publish. Work is compared with checkout or **the last completed
exchange**, not the newest timestamp. A later change back to **Retry twice.**
on just one side is a new edit. If both sides independently reached the same
new result, apply the `ready` plan to record that new starting point.

## Decide or defer a conflict

Continue on these sample files. Give the document two endings and one thread
two different assignees:

```bash
printf 'Notify the operator.\n' >> ada/plan.md
printf 'Notify the owner.\n' >> team/plan.md
doct assign ada/plan.md "$thread" --to ada
doct assign team/plan.md "$thread" --to bo
doct sync preview ada/plan.md team/plan.md
```

`work` is Ada's copy; `hub` is the original. Check the surrounding lines
and the thread ID and quote, not just similar wording. Preview writes
nothing. You can stop now or use the printed `defer` command to remember
this disagreement privately. Below, replace `PLAN`, `PASSAGE` and `OWNER`
with the full plan, source conflict and assignment conflict IDs respectively.

```bash
doct sync defer ada/plan.md team/plan.md --plan PLAN
doct sync preview ada/plan.md team/plan.md
```

Deferral saves only the plan ID, not choices or copies of the alternatives.
It publishes **nothing**, even compatible replies. Check whether the reminder
is `current` or `stale`. To keep Ada's ending and the team's assignee, use
the current preview's apply command, replacing each `CHOOSE` separately:

```bash
doct sync apply ada/plan.md team/plan.md --plan PLAN \
  --resolve PASSAGE=work --resolve OWNER=hub
doct thread team/plan.md "$thread"
doct sync preview ada/plan.md team/plan.md
```

Each choice affects just one disagreement. Both files now end with
**Notify the operator.** and the thread is assigned to `bo`. Applying clears
the reminder. Bo still needs a fresh preview and apply to see the result.

- **Markdown:** independent lines combine, including adjacent edits. The
  same change counts once. If you each replace a different line with `Done`,
  both lines say `Done`, even if you also added the same title and footer.
  If a rewrite adds or removes lines and the same words could be a shared
  insertion instead, choose between the two versions of the passage.
  Different words on one line, overlapping changes, competing insertions
  at a gap and ambiguous repeated lines can also require decisions.
  Choose a whole affected passage, not a whole file. Deletion is
  different from a blank line. Spaces, CRLF and missing final newlines count.
  No conflict markers are inserted. For different wording, edit deliberately
  and preview again.
- **Threads:** status and assignment combine separately. Clearing an
  assignment can conflict with giving it to someone new. Independent replies
  survive even with identical names and text: identity comes from IDs, not
  prose. Posting order and original selections survive. A comment on wording
  you didn't keep can remain readable without a mark. A region still needs
  [matching image access](rich-documents.md#choose-the-images-readers-can-see).
- **Stale plan:** even a reply, purge, move or save by replacement with
  identical bytes can invalidate it. Preview and decide again. Don't
  automatically refresh IDs and replay old choices. Missing, duplicate or
  unrelated choices don't apply a partial plan.

## Travel and retire a checkout

Between completed operations, stop writers and transfer **the complete
private checkout directory**, including hidden files, through a trusted
channel. Keep the basename, owner-only directories (`0700`) and private
files (`0600`). Use one working copy per checkout. Don't carry just the
Markdown and sidecar, use `pack` as transport or make two branches from a
copy. Start each independent reviewer with `sync checkout`.

Return the directory to the original host. Its own location can change.
For example, if Ada's directory is now named `returned`, run:

```sh
doct sync preview returned/plan.md team/plan.md
```

The hub must still have the original path, containing directory and review
ID. Wait for the real directory and authorized access to return. Don't
initialize a replacement or point to a lookalike. An ordinary editor save
in the original directory is fine before a fresh preview. **Don't move
either end during an interrupted exchange.**

The working pair and its private common version are **plaintext**, including
paths, names, earlier Markdown, quotes, image evidence and shared notes.
Withdrawal, purge and access revocation can't recall copies already delivered.
The checkout excludes the hub's private undo payloads; local use can create
new private data. Sync doesn't move pictures, image grants, credentials,
preferences, drafts, visits, attendance or private checkpoints. Don't put
unrelated files in the directory you're transporting or commit it to Git.

Run `doct history ada/plan.md` **before moving or deleting** it. Private
history stays with each user and location; [clean it up separately](revision-history.md#keep-or-remove-history).
After recovery and after keeping wanted work, stop writers and remove only
the inactive checkout directory. Protect old copies and backups too. This
isn't secure erasure.

## If preview refuses the work

The hub keeps its corrections, withdrawals, hidden or purged discussions,
requests and decisions. A new reply on a still-visible thread can survive a
withdrawal; a reply to a now-deleted thread can't restore it. Unsafe history,
conflicting IDs and unsupported offline changes aren't choices. There's no
force option. Large or complex changes can also exceed comparison or storage
limits; doct won't silently truncate them.
When both sides change the Markdown differently, allow at most 262,144
lines per input and 96 million line comparison cells per side. Extensive
or repetitive edits can exceed that budget. Identical or one-sided edits
don't need that analysis. The 16 MiB file limits still apply.

One preview can have at most 1,024 conflicts and 64 MiB of content before
formatting or JSON escaping. That includes repeated context and a 256-byte
allowance per record. All choices must fit in one apply command. If you hit
a limit, keep the original checkout private and reconcile smaller groups of
edits on a fresh one.

For a **non-pending** blocked checkout, keep the old directory private.
Restore access first. With the current authorized hub, take a new checkout:

```sh
doct sync checkout team/plan.md ada-new
doct threads ada-new/plan.md
doct edit ada-new/plan.md
doct sync preview ada-new/plan.md team/plan.md
```

Bring over only wanted supported work, checking current targets before
posting. Never transplant the old sidecar. Perform special actions afresh
on the hub with current permissions and guards. A new checkout **cannot**
finish a pending publication.

## Recover after interruption

Take turns saving. doct coordinates with other doct writers, but can't stop
an external editor after the last check. Each file is replaced separately;
readers can see intermediate results. On an uncertain result:

1. Stop writers and preserve both pairs, the complete checkout and private
   history. At the **same locations**, run
   `doct sync preview ada/plan.md team/plan.md`. If already `unchanged`,
   inspect the result; don't post replies again. If it reports pending sync,
   run `doct sync recover ada/plan.md team/plan.md`. Use the actual working
   file and hub every time, including after a second interruption. Don't use
   `accept`, move history aside or remove markers to unblock writes.
2. `recovered` finishes verified outstanding work. Preview again. If an
   external Markdown save intervened but the other evidence still checks out,
   `needs-new-preview` **isn't success**: that save stays in place. Run
   preview again from the last completed agreement. Inspect what already
   landed and make new choices; never roll back over the save.
3. If access, bindings, reviews or recovery evidence no longer check out,
   stop. If doct stopped just after replacing Markdown but before recording
   that step, it must still be able to identify the file it published.
   Another replacement can prevent that check, as can an in-place edit on
   a filesystem that doesn't report file creation times. Matching text
   alone isn't proof. Preserve the newer work and restore the original
   access or verified files before retrying recovery. Keep private records
   intact. An interrupted **proposal acceptance** instead needs
   [its own recovery](agent-review.md#interrupted-acceptance).

Inspect both histories with `doct history ada/plan.md` and
`doct history team/plan.md`. Use `doct compare ada/plan.md ID current`
with an earlier entry from Ada's list; repeat with the hub's path and ID.
Each replaced source keeps its outgoing Markdown and result locally, without
images. Make [room for both](revision-history.md#keep-or-remove-history)
before applying. Discussion-only changes, checkout, preview, deferral and
unchanged reconnects add no checkpoints.

## Command reference

```text
doct sync checkout HUB DIR
doct sync preview WORK HUB
doct sync defer WORK HUB --plan ID
doct sync apply WORK HUB --plan ID [--resolve CONFLICT=work|hub ...]
doct sync recover WORK HUB
```

Append `--json` to any command for one object. Use the returned absolute
`work` and `hub` Markdown paths as separate arguments, not shell code.
Check `document_id`, `work_revision`, `hub_revision` and `state`. Errors
exit nonzero with a diagnostic on stderr and no success output. Protect
previews and logs: even safely quoted text may be private.

- `checkout` identifies the new pair. `preview` reports `ready`, `conflicts`
  (a successful preview) or `unchanged`. Check `deferral` (`none`, `current`
  or `stale`). Pass `plan` unchanged to defer a conflicting plan (`deferred`)
  or apply (`applied` or `unchanged`). Recovery outcomes are described above.
- `changes` describe compatible work by `direction` (`work-to-hub`,
  `hub-to-work` or `both`) and `kind`. Inspect `conflicts` by `id` and `kind`.
  For `source`, `start_line` is one-based, `line_count` is zero at a gap,
  `base` is the affected original text and `before` and `after` give context.
  For `assignment`, inspect `thread_id` and `quote`.
- Conflict `work` and `hub` are **values**, not paths. Empty means deletion
  or unassignment. Pass one `--resolve ID=work` or `--resolve ID=hub` per
  conflict, none for a clean plan. Never pass the replacement text itself.

## See who's here

No checkout needed. Try an initialized file with `doct serve team/plan.md`.
Keep the server running, open the printed URL in a browser and run
`doct tui URL --author Jo` with that same URL in another terminal. Default
loopback is **unauthenticated**: anyone reaching the port can read, change
discussion or join under any name. Don't forward it. For remote participants
use [protected HTTPS](sharing.md#invite-reviewers-over-https).

1. **Browser:** enter `Sam` as **Author** on loopback. Choose **Presence**
   or open **Commands** with Ctrl-K (Command-K on Mac), type `presence` and
   press Enter. Check the name and audience. Choose **Join presence**.
   **Current participants** marks **You**. Esc closes without leaving.
2. **Live terminal:** press `:`, type `Join presence` and press Enter.
   Check the name and audience, then press `y` to join or Esc to cancel.
   Repeating Enter won't join, and neither will pasting `y` in terminals
   with bracketed paste. Scroll **Live participants** with `j`/`k` or
   arrows. Esc returns to the review.
   Use `:Live participants` then Enter to look again. `?` shows help.
3. Look for Sam and Jo, not Lee just because Lee posted. Open **Presence**
   again and choose **Leave presence**. Jo can see Sam leave on the next
   refresh. In the terminal, Esc out of the list, then `:Leave presence`
   and Enter. **F8** also leaves, even while saving or waiting for a
   refresh. If you're joined after a successful post, **Leave presence** is
   the only command in `:` until the review reloads. Leaving stops renewal locally
   even if the server can't confirm it. Don't post the message again.
   Normal quit also tries to leave. You can still read and discuss without
   joining.

Joining is optional **per client and live document**. Only joined clients
see the list. Open names are unverified; two clients named Jo appear
separately. Protected human readers, commenters and editors use their
signed-in names. One account appears once until its last joined client
leaves. Joining doesn't grant permission to post or edit. Agent credentials,
MCP, noninteractive CLI and local file or local workspace views don't join.

On a live workspace, open one authorized document first. Switching away
ends participation; returning doesn't rejoin. In `present` or `resume`,
use **Reviewer** instead of **Author**. Joining doesn't send queued work,
finish a review or wake a waiting host.

An unavailable list doesn't mean nobody is here. A brief interruption can
recover automatically while still joined. A disconnected client disappears
within **60 seconds** of last successful contact, even if leaving couldn't
reach the server. Join deliberately after expiry, reload, name or login
change, first review initialization, document switch or server restart.
Known access loss ends participation. If the list is full, keep reviewing
and try joining later.

Names indicate recent participation, not attention, authorship or approval.
Presence refreshes on a timer. It shares no keystrokes, drafts, selections,
reading position or actions. It doesn't mark anything read, initialize a
review or record attendance. Other participants can of course remember a
name they saw. This isn't simultaneous editing.
