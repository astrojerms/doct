# Bring an offline review back

Use `doct sync` to take one Markdown review offline and bring back changes
to the original files (the **hub**). Give each reviewer a separate private
directory (a **checkout**). On return, preview changes in both directions
and decide what to apply. There's no server, background upload, or
automatic winner.

**Only exchange files with trusted file owners.** A checkout isn't signed
or encrypted. Someone who controls the files can falsify history. Never
accept an untrusted upload. For more limited access, use a [protected live
review](sharing.md#invite-reviewers-over-https) or [send an independent
copy](sharing.md#pack-an-editable-copy).

- [Prepare the hub](#before-leaving) and [try two reviewers](#try-two-reviewers).
- [Decide a conflict](#decide-or-defer-a-conflict) or [transfer a checkout](#travel-and-retire-a-checkout).
- [Handle a blocked preview](#if-preview-refuses-the-work) or
  [recover an interrupted exchange](#recover-after-interruption).
- In a live review, [see who's here](#see-whos-here) without a checkout.

## Before leaving

1. [Install doct v0.15.0 or later](../../README.md#install-or-upgrade) on
   each Linux or macOS machine. Check [file access and limits](#files-and-permissions).
   A matching name, ID, plan, or login doesn't grant access, even if the
   account can accept proposals online.
2. Choose a UTF-8 `.md` or `.markdown` file and its adjacent review
   (`PATH.doct.json`, formats 1–8). [Upgrade both ends](../getting-started/installation.md#upgrade-a-shared-review)
   before checkout or reconnect. Format 6 needs v0.19.0 or later, format 7
   needs v0.20.0 or later, and format 8 needs v0.21.0 or later. For a new review,
   run `doct init PATH`.
   For project storage, [move the existing review back](workspaces.md#move-review-storage)
   instead. Sync doesn't read workspace settings or accept workspace
   selectors, managed presentations, private doct stores, HTML, session
   URLs, or another checkout as the hub.
3. **Before checkout or reconnect, inspect the source, discussion, and
   [submitted cover notes](sharing.md#check-what-the-recipient-can-keep).**
   A checkout includes permanent submission history and notes even after
   you withdraw messages or purge the associated threads. Reconnecting
   can deliver new notes too. For example, check the hub privately with `jq`:

   ```sh
   jq '.deliveries[]? | select(has("note")) | {author, note}' team/plan.md.doct.json
   ```

   The working files and the saved starting point are **plaintext**.
   They can reveal paths, names, earlier Markdown, quotes, and image evidence.
   Later withdrawals, purges, or access revocation can't recall those copies.
   Sync excludes private hub undo data, pictures, image grants, credentials,
   preferences, drafts, visits, attendance, and private checkpoints.
   Working locally can create new private data.

### Choose where to make changes

| Where | Actions |
| --- | --- |
| On the checkout or hub | Edit Markdown with `doct edit PATH` or another editor. Highlight, comment on a passage or [artifact](diagrams-and-images.md), post ordinary replies, assign, unassign, resolve, or reopen. |
| Only on the hub | Correct or withdraw messages, remove marks, reattach, delete, undo, purge, request or answer a review, propose or decide edits, report feedback addressed, contribute as a protected user or agent, or submit presentation feedback. |

These restrictions concern **what you can bring back**, not what you'll
receive. For example, an ordinary offline reply and a queued reply sent
on the hub can both survive. Only the hub reply belongs to that submission.
You can read a proposal offline but must decide it on the hub.
Local commands may allow unsupported actions that [block the
whole exchange](#if-preview-refuses-the-work). An offline author name
doesn't prove ownership or agent status. Choosing Markdown never counts
as accepting a suggestion or approving work.

You can read a [design answer](questions.md) offline and reply to its open
thread. Submit answers only on the hub. Introducing or replacing an answer
or delivery offline blocks the whole exchange. If the hub withdraws an
answer, an independent reply can survive without restoring it. If the hub
hides the thread, a new offline reply to it blocks publication.

### Files and permissions

- **Limits:** 16 MiB per Markdown file and per sidecar, plus
  [32,768 array entries in total](sharing.md#archive-and-review-limits)
  per sidecar, including nested history. Both limits apply to inputs and
  **merged results**. Before applying, make room in [both private histories](revision-history.md#keep-or-remove-history)
  for outgoing and resulting Markdown.
- **Filesystem:** Use trusted local storage with directory locks, atomic
  replacement, and directory sync. Use physical paths (`/private/tmp` rather
  than `/tmp` on macOS). Use regular single-link files, no symlinks even
  in parent directories. You need read and write access to both files in
  each pair and read, write, and search access to their directories. In a
  sticky directory, own the directory or both files.
- **Checkout:** Choose a new directory under an existing writable parent.
  You must own the checkout directory (`0700`) and working files (`0600`).
  If an editor resets permissions, verify the file before restoring its
  mode, for example `chmod 600 ada/plan.md`. Don't change modes recursively.
- **Hub:** Both files need owner read and write bits, even if you write
  through a team group. Sync replaces changed files as **your** user,
  keeping ordinary permission bits and, for any group or other access,
  the original group, even in a setgid directory. If you can't preserve
  the group, apply stops before the exchange. Use a trusted account with
  the right access rather than widening permissions. The sidecar can
  include private discussion history.

Don't use sync where access depends on extended ACLs, inherited metadata,
keeping a different account as owner, or special file modes.

## Try two reviewers

Play the hub owner, Ada, and Bo on one machine. Use a fresh Bash session
with `doct` and `jq` on `PATH`. Keep the shell open.

1. Make a private sample hub with one question:

   ```bash
   umask 077
   work=$(mktemp -d) || exit 1
   cd -P "$work" || exit 1
   pwd -P
   mkdir team
   printf '# Storage\n\nUse a journal.\n\nRetry twice.\n\nKeep logs.\n' > team/plan.md
   doct init team/plan.md
   thread=$(doct comment team/plan.md --quote 'Use a journal.' --author Lee \
     --body 'What happens after a crash?' --json | jq -er .thread.id)
   ```

2. Create one checkout per reviewer. Check the printed paths and shared
   `document_id`. Checkout doesn't change the hub.

   ```bash
   doct sync checkout team/plan.md ada
   doct sync checkout team/plan.md bo
   ```

3. Work without `team/`. Try `doct tui ada/plan.md --author Ada` to read
   offline or `doct threads ada/plan.md` to find IDs again. Simulate two
   editor saves **only on the sample files** and post one reply each:

   ```bash
   printf '# Storage\n\nUse a journal.\n\nRetry once.\n\nKeep logs.\n' > ada/plan.md
   doct reply ada/plan.md "$thread" --author Ada --body 'Replay the journal.'
   printf '# Storage\n\nUse a journal.\n\nRetry twice.\n\nKeep logs for a day.\n' > bo/plan.md
   doct reply bo/plan.md "$thread" --author Bo --body 'Check the last entry first.'
   ```

4. Back at the original hub, stop other writers. **Apply can replace
   files on both sides.** Readers can see intermediate states. Preview
   Ada's changes first:

   ```bash
   doct sync preview ada/plan.md team/plan.md
   ```

   Preview writes nothing. Check `work` (Ada's copy), `hub` (the original),
   and what each will receive. If `ready` and the changes are right, run
   the printed `doct sync apply` command with its full `--plan` ID, not a
   Markdown revision. Check for `applied`. Stop if anything differs.

5. Let Bo pick up Ada's work and publish his own. Preview, inspect, and
   run the new printed apply command:

   ```bash
   doct sync preview bo/plan.md team/plan.md
   ```

6. Give Ada Bo's changes. Preview, inspect, and apply one more time:

   ```bash
   doct sync preview ada/plan.md team/plan.md
   ```

7. Verify all three results:

   ```bash
   for file in team/plan.md ada/plan.md bo/plan.md; do
     doct read "$file"
     doct thread "$file" "$thread"
   done
   doct sync preview ada/plan.md team/plan.md
   doct sync preview bo/plan.md team/plan.md
   ```

   Expect **Retry once.** and **Keep logs for a day.** everywhere, both
   replies once on Lee's question, and both previews `unchanged`.

Starting with Bo works too. doct compares each side to checkout or **the
last completed exchange**, not the latest timestamp. A later change back
to **Retry twice.** on one side is a new edit. If both sides independently
reach the same new result, apply the `ready` plan to record the new starting
point.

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

1. Look for `conflicts`. Check the surrounding lines, thread ID, and
   quote, not just similar wording. `work` means Ada's copy. `hub` means
   the original. You can stop here without writing anything.
2. Optional: Run the printed `doct sync defer` command and preview again.
   Deferral saves only the plan ID privately, not choices or copies of
   alternatives. It publishes **nothing**, not even compatible replies.
   Check if the reminder is `current` or `stale`.
3. To keep Ada's ending and the team's assignee, use the latest preview's
   apply command. Replace `CHOOSE` with `work` for the source conflict and
   `hub` for the assignment conflict. The command has this form, where
   `PLAN_ID`, `PASSAGE_ID`, and `ASSIGNMENT_ID` are the full printed IDs:

   ```text
   doct sync apply ada/plan.md team/plan.md --plan PLAN_ID \
     --resolve PASSAGE_ID=work --resolve ASSIGNMENT_ID=hub
   ```

4. Check the result:

   ```bash
   doct thread team/plan.md "$thread"
   doct sync preview ada/plan.md team/plan.md
   ```

Both files now end with **Notify the operator.** and the thread is assigned
to `bo`. Applying clears the reminder. Bo still needs a new preview and
apply to see the result.

### How doct compares changes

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
  [matching image access](diagrams-and-images.md#choose-the-images-readers-can-see).
- **Stale plan:** even a reply, purge, move or save by replacement with
  identical bytes can invalidate it. Preview and decide again. Don't
  automatically refresh IDs and replay old choices. Missing, duplicate or
  unrelated choices don't apply a partial plan.

## Travel and retire a checkout

**Never move either end during an interrupted exchange.** [Recover first](#recover-after-interruption).
Between completed operations, keep one active working copy per checkout.
Don't commit it to Git, add unrelated files, or branch it for another
reviewer. Run `sync checkout` separately for each reviewer.

1. **Before moving the directory on each machine**, stop writers and run
   `doct history` at the checkout's original path on that machine. For
   example, before Ada leaves:

   ```sh
   doct history ada/plan.md
   ```

   Record the **Private history** directory and preserve wanted versions
   privately. Checkpoints stay with the user and location. A moved copy
   won't take them along.
2. Transfer **the complete private checkout directory**, including hidden
   files, through a trusted channel. Keep the Markdown basename, owner-only
   directories (`0700`), and private files (`0600`). Neither `pack` nor the
   Markdown and sidecar alone can carry a checkout.
3. After working on another machine, repeat step 1 there using the actual
   working path **before** sending the directory back to the original host.
   The checkout directory name can change. The hub must have the original
   path, containing directory, and review ID. Wait for that directory and
   authorized access to return. Don't initialize a replacement or select
   a lookalike. An ordinary editor save in the original directory is fine.
4. If Ada's directory came back as `returned/`, preview at that path.
   Inspect and apply the current plan, if needed, then preview again for
   `unchanged`:

   ```sh
   doct sync preview returned/plan.md team/plan.md
   ```

5. Before retiring the checkout, stop writers, finish recovery, and check
   both histories at the paths you just used:

   ```sh
   doct history returned/plan.md
   doct history team/plan.md
   ```

   Record the directories and keep any wanted versions. Remove only the
   inactive `returned/` checkout, **not the hub**. [Manage private histories
   separately](revision-history.md#keep-or-remove-history) at each location.
   Protect old copies and backups too. This isn't secure erasure.

## If preview refuses the work

The hub keeps its corrections, withdrawals, hidden or purged discussions,
requests and decisions. A new reply on a still-visible thread can survive a
withdrawal; a reply to a now-deleted thread can't restore it. Unsafe history,
conflicting IDs and unsupported offline changes aren't choices. There's no
force option. Large or complex changes can also exceed [comparison limits](#comparison-limits).
doct doesn't silently truncate them.

**If publication is pending, [recover it](#recover-after-interruption).**
A new checkout can't finish a pending publication. Otherwise:

1. Keep the old checkout private. Restore access to the authorized hub.
   Create a new checkout and inspect current discussions:

   ```sh
   doct sync checkout team/plan.md ada-new
   doct threads ada-new/plan.md
   ```

2. Bring over only wanted [supported changes](#choose-where-to-make-changes),
   checking current targets before posting. For example, use
   `doct edit ada-new/plan.md` to reapply a correction. **Never transplant
   the old sidecar.** Perform special actions afresh on the hub with
   current permissions and guards.
3. Run `doct sync preview ada-new/plan.md team/plan.md`. Inspect the new
   plan before applying.

### Comparison limits

When both sides change the Markdown differently, allow at most 262,144
lines per input and 96 million line comparison cells per side. Extensive
or repetitive edits can exceed that budget. Identical or one-sided edits
skip this analysis. The [file and record limits](#files-and-permissions)
still apply.

One preview can contain up to 1,024 conflicts and 64 MiB of content before
formatting or JSON escaping. That includes repeated context and a 256-byte
allowance per record. All choices must fit in one apply command. If you
reach a limit, preserve the original checkout privately and reconcile
smaller groups of edits on a fresh one.

## Recover after interruption

Take turns saving. doct coordinates with other doct writers, but can't stop
an external editor after the last check. Each file is replaced separately;
readers can see intermediate results. The examples below use `ada/plan.md`.
If you applied from `returned/plan.md`, use that path instead throughout.
On an uncertain result:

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
   [its own recovery](../reference/review-commands.md#interrupted-acceptance).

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

Printed commands use Bash or Zsh quoting. Prefix local paths that start
with `-` with `./`. Supply the working file first for every reconnect.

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
  A visible design answer from the hub has `answer` alongside its original
  fence in `quote` and current body in `value`. Check `kind` for `answer`,
  `edit`, or `restore`. Recheck staleness against the resulting Markdown
  with `doct questions PATH` after sync.
- Conflict `work` and `hub` are **values**, not paths. Empty means deletion
  or unassignment. Pass one `--resolve ID=work` or `--resolve ID=hub` per
  conflict, none for a clean plan. Never pass the replacement text itself.

## See who's here

No checkout needed. Joining presence shares your name with others who
join on the same live document. It's optional. Default loopback is
**unauthenticated**: anyone reaching the port can read, change discussion,
or join under any name. Don't forward it. For remote participants use
[protected HTTPS](sharing.md#invite-reviewers-over-https).

Try an initialized file with `doct serve team/plan.md`. Keep the server
running, open the printed URL in a browser, and run `doct tui URL --author Jo`
in another terminal, replacing `URL` with the printed URL.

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

Stop the sample server with Ctrl-C when finished.

### Who appears on the list

Joining is optional **per client and live document**. Only joined clients
see the list. Open names are unverified; two clients named Jo appear
separately. Protected human readers, commenters and editors use their
signed-in names. One account appears once until its last joined client
leaves. Joining doesn't grant permission to post or edit. Agent credentials,
MCP, noninteractive CLI and local file or local workspace views don't join.

On a live workspace, open one authorized document first. Switching away
ends participation; returning doesn't rejoin. In `demo`, `present`, or `resume`,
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
