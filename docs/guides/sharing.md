# Share one document

Send the file alone if the recipient needs only the source. To include a
discussion, first decide whether you want an independent copy, changes you
can bring back, or a shared live review. For several documents, use
[workspace access](workspaces.md#choose-who-can-read-and-write).

| Goal | Share | Discussion |
| --- | --- | --- |
| Send the source | The file alone | Omitted |
| [Point to one thread in a GitHub PR](../integrations/github.md) | One inspected `doct:v1:` reference | No content or access; the recipient needs their own matching review |
| [Edit independently](#pack-an-editable-copy) | A `.doct` archive | Optional, editable after unpacking |
| [Bring changes back](offline-sync.md) | A private `doct sync checkout` for a trusted file owner | Current shareable review and private starting point for reconciliation |
| [Read in a browser](#export-a-reading-copy) | One HTML file | Optional, read-only |
| [Combine branches](#merge-sidecars-with-git) | Source and sidecar in Git | Includes private recovery data in repository history |
| [Review together](#invite-reviewers-over-https) | A trusted HTTPS URL and a separate credential | Current discussion, writes limited by role |

Already invited? [Sign in from a browser](#join-from-a-browser) or
[join from the terminal](#join-from-the-cli-or-terminal).

## Check what the recipient can keep

Single-file commands never look up project settings. If you use project
storage, [move the review back beside its source](workspaces.md#move-review-storage)
before sharing or updating it with these commands.

**A recipient can keep anything you send.** Neither an archive nor an export
is encrypted, signed, or a redaction tool. Check the source, assets, quotes
(including hidden markup), names, assignments, messages, and proposed edits.
Don't send the whole project: it can contain recovery files and keys.

- **Raw sidecar (`PATH.doct.json`):** Can contain earlier edits and deleted
  messages and threads even when `doct threads` no longer shows them. Use
  `pack` or `export` instead to omit recovery data. The same words can
  survive elsewhere, such as in replies. [Purge](discussions.md#purge-retained-content)
  removes only selected retained content from the current local review.
- **Submitted cover notes:** The raw sidecar, `pack --with-discussions`,
  and [offline checkouts](offline-sync.md#before-leaving) include permanent
  notes, authors, submission IDs, order, and finish history. Withdrawing
  messages or purging threads doesn't remove the notes. They don't carry
  the private presentation registry or let recipients resume your session.
  An HTML export with discussions shows threads, not submission history.
  Share just the source or pack without discussions to omit all review data.
- **[Design answers](questions.md):** With discussions, both an editable
  archive and a reading copy can disclose each visible choice, explanation,
  and original question, even after the author rewrites the options.
  Neither includes withdrawn or hidden answers. The raw sidecar can retain
  both. Without discussions, recipients still see the questions and
  recommendations in the Markdown, not the review answers.
- **[Artifact threads](diagrams-and-images.md#choose-a-target):** Even without
  the picture, visible threads can reveal old statements, names, relative
  paths, rectangles, and hashes of the original images. A hash can confirm
  a guess about a file.

To inspect [submitted notes](../getting-started/working-with-agents.md#send-a-review)
in a trusted private terminal, use `jq` on the original sidecar. For example,
for `notes/plan.md`:

```sh
jq '.deliveries[]? | select(has("note")) | {author, note}' notes/plan.md.doct.json
```

Upgrade recipients and Git drivers before sharing. Version 4 reviews
require doct v0.10.0 or later (v0.9.0 rejects them). Version 5 requires
v0.13.0 or later (v0.12.0 rejects it). Sending a queued reply requires at
least version 6. Upgrade everyone to **v0.19.0 or later** before that send.
Even after withdrawal or purge, v0.18.0 can't open that review.
The first `address` or acceptance that records the applied revision requires at least
[review format 7](../reference/storage.md#review-format-versions). Upgrade
everyone to **v0.20.0 or later** before granting comment access. Both human
and agent commenters can [report feedback addressed](../reference/review-commands.md#report-addressed-feedback).
**Before sending a design answer**, [upgrade all readers and writers](../getting-started/installation.md#upgrade-a-shared-review)
to v0.21.0 or later. A v0.20.0 client can't open a format 8 review, even
after you purge an answer.

Packing, unpacking, exporting a reading copy, merging reviews, and live
access don't expose [private Markdown history](revision-history.md) or
transfer attendance. A standalone `compare --html` file **does** disclose
the selected designs. Check old text, images, and discussion targets.

Only a trusted file owner should receive a [returning checkout](offline-sync.md#travel-and-retire-a-checkout).
Transfer that complete private directory, not your project. It can retain
plaintext from before a withdrawal or purge. Neither `pack` nor `export`
includes the checkout's link to the original, private starting point,
deferral, or pending recovery. Git's driver merges only sidecars.

## Pack an editable copy

An editable copy is independent. Replies don't travel back automatically.
For a round trip, use [offline sync](offline-sync.md) instead.

**This isn't a backup.** Both pack and unpack remove previous bodies and
deleted discussions from the copy and close earlier undo actions. They leave
the original alone. Merging a stripped copy back can remove recovery data
or cause conflicts.

For your own document, [check retained content](#check-what-the-recipient-can-keep)
first and finish any [interrupted acceptance](../reference/review-commands.md#interrupted-acceptance).
Unpack into a directory that **doesn't exist**, never into a served
directory. Original HTML and binary files can contain executable content.
Inspect untrusted files as data. Don't run them or open raw HTML in a
privileged context.

On Linux or macOS, use a [filesystem that supports packing and unpacking](#archive-and-review-limits).
With `doct`, `mktemp`, and `mkdir` on `PATH`, run this block in Bash.
It creates two archives in a private temporary directory. Both contain
the plan and its linked asset. `clean.doct` omits the discussion.
`review.doct` includes it so the recipient can reply.

<!-- doct-example: sharing -->
```bash
(
  set -euo pipefail
  work=$(mktemp -d "${TMPDIR:-/tmp}/doct.XXXXXXXX")
  cd -P "$work"
  printf 'Review files: %s\n' "$PWD"

  mkdir -p notes/img
  printf '# Plan\n\nUse one database.\n\n[Details](img/notes.txt)\n' > notes/plan.md
  printf 'Each worker owns its writes.\n' > notes/img/notes.txt
  doct comment notes/plan.md --quote 'one database' --author Jo --body 'Per worker?'

  doct pack notes/plan.md -o clean.doct --asset img/notes.txt
  doct pack notes/plan.md -o review.doct --asset img/notes.txt --with-discussions

  doct unpack review.doct -o copy
  printf 'Imported discussion:\n'
  doct threads copy/plan.md --json
)
```

In the JSON after `Imported discussion:`, look for `Jo` in
`threads[0].messages[0].author` and `Per worker?` in
`threads[0].messages[0].body`. Without `--json`, the thread list shows
a summary, not the question.

The block returns you to your original directory. In the directory printed
after `Review files:`, `notes/` holds the original. The recipient's copy
contains `copy/plan.md`, `copy/img/notes.txt`, and `copy/plan.md.doct.json`.
To continue, change to the printed directory and [open the browser locally](browser.md#live-browser-review)
or try the [HTML export](#export-a-reading-copy) below. Remove the temporary
directory when you're done.

A shared review keeps IDs, current messages, assignments, proposals,
placement, and mark choices. A withdrawn message keeps its place, not its
text. Non-content evidence remains for merging, including opaque ownership
tags on active messages, not passwords or tokens. Recipients can undo their
own new edits.

### Choose assets

Repeat `--asset RELATIVE` for each file, **relative to the document
directory**, not the shell. Packing preserves the document basename and
exact source and asset bytes. It doesn't crawl links, rewrite them, or
download files. Transferring an image doesn't grant display permission.

For the [illustrated handoff](diagrams-and-images.md#try-the-handoff), pack
`copy/queue.md` with `--with-discussions`. Add `--asset img/queue.svg` to
include the picture. A region thread alone doesn't copy it. After unpacking,
the recipient must grant it again to verify regions. For example, from the
directory above an unpacked `copy/`, `doct tui copy/queue.md --asset img/queue.svg`
also enables a [thumbnail](diagrams-and-images.md#terminal-image-previews)
on compatible terminals. Without the grant, the questions remain readable.

### Archive and review limits

```text
doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]
doct unpack FILE.doct -o NEW_DIRECTORY
```

Both commands print the output path on success. Use a new destination
under an existing trusted parent. Avoid concurrent edits. Packing requires
local hard links. Including discussions also requires a valid existing
review and directory locking on a [supported filesystem](../reference/storage.md#storage-and-safety).
Unpacking requires Linux or macOS and a filesystem that can rename a
directory without replacing a target.

| Item | Maximum |
| --- | --- |
| Assets | 256 files |
| Document and review | 16 MiB each |
| Review records | 32,768 entries across **all** JSON arrays in one sidecar |
| Total payload | 128 MiB |
| Manifest and ZIP | 1 MiB manifest, 132 MiB ZIP |
| Relative path | 32 components, 1,024 UTF-8 bytes total, 255 bytes per component |
| Document basename | 245 UTF-8 bytes to leave room for `.doct.json`, even without discussions |

Count each array item, including entries in answer values, nested messages,
history, deliveries, and delivery items. One thread with two messages contributes three
entries before counting other arrays. Review and payload limits apply
before and after stripping recovery data.

Use regular files with portable names and `/` separators. Avoid `./`, `..`,
absolute paths, URLs, symlinks, control characters, Windows-reserved names
and characters, trailing dots or spaces, names that differ only in case,
and file/directory collisions. Don't use `.doct.json` or `.doct.txn` suffixes
for document, archive, asset, or destination names, even under Unicode
case folding. Don't include private checkout files.

The version 1 ZIP contains `manifest.json` (`version`, `document`, `assets`,
`discussions`) and declared files under `files/`. It supports [review versions
1 through 8](../reference/storage.md#review-format-versions). Invalid inventories,
unsafe paths, and unsupported reviews fail rather than being extracted
selectively. Unpack also checks the destination filesystem for unexpected
review or recovery files.

## Export a reading copy

Choose HTML for someone who doesn't need to reply or import changes. The
page requires no server or companion files. It doesn't run source scripts
or fetch external resources.

1. Check what you want to disclose. For Markdown or HTML, repeat `--asset RELATIVE`
   on `export --html` or `serve` for each approved PNG, JPEG, or passive SVG.
   Strip sensitive metadata before granting files. Only referenced, granted
   images can appear. A bad grant stops the command. Omit it to show the
   description instead. See the [illustrated handoff](diagrams-and-images.md).
2. Choose a new `.html` or `.htm` file on a filesystem with hard-link
   support. Export never overwrites a file. Using the [sample plan](#pack-an-editable-copy),
   choose the first command for source only or the second to show the discussion:

   ```sh
   doct export notes/plan.md --html -o plan.html
   doct export notes/plan.md --html -o discussion.html --with-discussions
   ```

3. Open the file in a browser. The first command doesn't read the sidecar.
   In `discussion.html`, look for Jo's question. If no review exists,
   the discussion is empty.

Use **Contents** to jump to a heading. Click a highlight or focus it and
press Enter to read its thread. Use **Show passage** to return. Step through
threads or filter by status or placement. On a narrow screen, use **Document**
and **Threads**. Detached and ambiguous threads don't point to a guessed
location. Deliberately unmarked threads remain readable without highlights.

The discussion includes resolved and unplaced threads, quotes, authors,
assignments, current messages, edit attribution, and suggestions with
decisions. It omits superseded bodies, withdrawn text, deleted threads,
and recovery controls.
A design answer shows the choice separately from the editable message,
with the original fence, reviewed revision, byte range, and stale state.
These are passive records, not controls or permission to act.

For an artifact, choose **Show target** to locate its current mark and
**Source ranges and revisions** to compare evidence. Only a matching image
granted at export can show a region mark. Filter by **Detached** or
**Ambiguous** to read unplaced questions and see why they couldn't be marked.

In a reading copy with discussions, current comments and replies display
passive Markdown formatting. Requests, completions, approvals and agent
contributions are labeled, not live actions. Supplied HTML remains literal
text. Links, images and task boxes in messages aren't interactive. Personal
settings, unread state, credentials and unfinished drafts don't travel with
either kind of copy.

## Discuss existing HTML

**Live readers can inspect the entire original source**, including hidden
content. Don't serve HTML containing secrets. The default server is
[unauthenticated loopback](browser.md#live-browser-review). Don't forward
its port. To try a reviewer outline and a collapsible example, save this
sample as `plan.htm` in an empty directory:

```html
<nav data-doct-outline>
  <ul><li><a href="#schedule">Watering plan</a></li></ul>
</nav>
<section id="schedule">
  <h2>Schedule</h2>
  <details>
    <summary>Example</summary>
    <p>Water the <strong>herbs</strong> on Tuesday.</p>
  </details>
</section>
```

Run `doct serve plan.htm` and open the printed URL. Choose **Outline** and
select **Watering plan** to move focus to the section. Open **Example**,
enter an **Author**, and comment on the whole sentence. The quote includes
the intervening `<strong>` and `</strong>` tags. Close **Example**, then
choose **Show passage** from the published thread to reopen it and return
to the selection. From another terminal, `doct threads plan.htm --json`
shows the exact selection. The review is in `plan.htm.doct.json`, not the
page. `doct read --json` still calls the original text `markdown` even for
HTML. Stop the server with Ctrl-C.

### What the browser preserves

The browser preview and export recognize `.htm` and `.html` regardless
of case. A live browser review can display headings, paragraphs, emphasis,
lists, code, tables with `<caption>`, and passive structures such as
`<section>`, `<aside>`, `<figure>` with `<figcaption>`, and `<details>`
with `<summary>`.

An optional `<nav data-doct-outline>` supplies labels and order for doct's
**Outline** instead of appearing as a second menu. Mark only one `<nav>`.
Give each entry a text label and a fragment-only link such as
`href="#schedule"`. The fragment must match a unique `id` on a rendered
element exactly, including case. IDs must be nonempty and contain no spaces
or control characters. Nest `<ol>` or `<ul>` lists to show hierarchy.

Doct skips entries with empty labels, off-document links, or invalid,
missing, or duplicate target IDs. **Outline** uses rendered headings if
there is no marked menu, more than one marked menu, or no qualifying entry.
Ordinary links outside the marked menu remain passive text.

A disclosure starts closed unless you add the boolean `open` attribute to
`<details>`. Explicit jumps from search results or attached threads open
any disclosures that contain the destination. When the live review
updates without a source revision change, disclosures keep their state
in the current tab.

This is a passive preview, not a working website. Doct doesn't run authored
scripts or CSS, fetch remote resources, or turn source URLs into active links.

For figures, use inline `<svg>` with a `<title>` and a `<figcaption>` outside
the SVG. Doct renders supported SVG as an image without copying its markup
to the page. Use basic shapes, paths, and text with a `viewBox`; choose
`serif`, `sans-serif`, or `monospace` rather than a font stack. Use solid
strokes or draw separate segments instead of using `stroke-dasharray`.
Scripts, animation, external references, and other unsupported SVG features
prevent the image from rendering. Keep the caption useful on its own.

For local PNG, JPEG, and passive SVG files, use `<img src="img/worker.svg"
alt="Worker slots">` and pass `--asset img/worker.svg` when you serve, present,
resume, or export the in-place HTML file. Use an exact portable path relative
to the HTML file. Without a grant, the image doesn't load; its description
and any caption stay readable. Author HTML so the surrounding text stands
on its own. An invalid grant prevents the command from starting.

To vary the layout, use `data-doct-layout="wide"` on a figure,
`data-doct-layout="callout"` on an aside, or `data-doct-layout="columns"` on
a section containing blocks to lay out side by side. Columns stack on
narrow screens. Other values have no effect.

To make an entire `<figure>`, `<table>`, or `<pre>` commentable, add a unique
`data-doct-artifact` value such as `worker-slots`. Start it with an ASCII
letter or `_`; use at most 64 ASCII letters, digits, underscores, or hyphens.
Keep the same value when moving or revising the same object. A missing,
duplicate, or incompatible value leaves the thread visible without a target.
A whole-object comment still records the exact source range it originally
reviewed. It doesn't attach to a subregion of an image or an SVG node.

### What a comment records

A comment still records the reviewed revision, the exact quote, and its
UTF-8 byte range in the original HTML. The outline, author IDs, and the
open or closed state don't affect the range or where doct can attach a
comment. If an edit makes placement ambiguous, doct leaves the comment
unplaced rather than jumping to an outline entry or another occurrence.

Only mapped text can be used as a selection boundary. Decoded entities such
as `&amp;` and normalized line endings can make a boundary unusable.
Selections across tags or entities include their original bytes. Change the
selection or use `doct comment PATH --quote TEXT --body TEXT` with the exact
raw source and, for repeated text, its
[UTF-8 byte start](../reference/cli.md#selecting-and-finding-a-passage).

For private queues and submitted rounds with an agent, use
[`doct present plan.htm`](../reference/presentations.md#command-guide)
instead of `serve`. The same source visibility and selection rules apply.
In the [HTML presentation view](browser.md#review-an-html-presentation),
use **Comments** to open the discussion when you need it. For an in-place
presentation, pass a fresh `--asset` grant each time you start or resume it.

## Merge sidecars with Git

**Committing the raw sidecar can expose withdrawn and deleted text in Git
history.** Keep the repository private if it contains retained content.
The driver merges discussions, not source files. It never applies proposed
edits. Finish any [interrupted acceptance](../reference/review-commands.md#interrupted-acceptance)
before merging. A direct merge checks for recovery beside a sidecar named
as `OURS`, but Git's temporary files don't identify the original document.

1. Start with one shared review, not two independently initialized copies.
   For a new review, run `doct init plan.md` once. Add this line to the
   repository's `.gitattributes`:

   ```gitattributes
   *.doct.json merge=doct
   ```

2. **Before branching**, commit `.gitattributes`, `plan.md`, and
   `plan.md.doct.json` together.
3. In **each clone**, with a trusted `doct` executable on Git's `PATH`,
   configure all three local settings and check the attribute:

   ```sh
   git config --local merge.doct.driver 'doct merge %O %A %B'
   git config --local merge.doct-base.driver 'doct merge %O %A %B || { echo "Conflicting review ancestors" >%A; exit 1; }'
   git config --local merge.doct.recursive doct-base
   git check-attr merge -- plan.md.doct.json
   ```

   Expect `plan.md.doct.json: merge: doct`. No hooks or global settings
   are installed.

### How the driver handles history

Git supplies temporary files for `BASE`, `OURS`, and `THEIRS`, in that order.
`doct merge BASE OURS THEIRS` is silent on success and atomically replaces
**only `OURS`**. Use regular files from the same review, not source files,
symlinks, or an output aliased to another input.

Each input is limited to 16 MiB and [32,768 array entries in total](#archive-and-review-limits).
The driver keeps the merged history even if the result exceeds either
limit. This can block later merges, packing, workspace access, offline sync,
and local history commands. Preserve both branches and the result privately
before reconciling manually. Don't truncate history to fit.

**Keep all three settings.** When branches have multiple common ancestors, Git may merge those ancestors first. If that fails, the `doct-base` command replaces only Git's temporary base result with `Conflicting review ancestors`. Otherwise Git could mistake one side of a conflict for an agreed base and silently choose the other side. If stage 1 below contains that message instead of JSON, inspect the actual ancestors with `git merge-base --all HEAD MERGE_HEAD` and `git show COMMIT:plan.md.doct.json`.

### Changes that merge or conflict

Independent threads, replies and suggestions survive by ID. The driver respects branch order and uses creation time then ID to order independent additions. It compares status, assignee, explicit anchor and suggestion decision separately against the base. For example, one branch can reattach while the other resolves. Moving a thread does not move a proposal.

- Withdrawing one message and adding an independent reply can merge. Both changes survive: the message stays withdrawn. Corrections to different messages can also merge.
- An artifact target and its original evidence cannot be rewritten, even when both branches make the same change. A different edge or rectangle on identical source still conflicts. The driver combines compatible replies without reading images; check placement separately after merging.
- Independent answers to the same question survive by ID, even if the reviewers disagree or share a name. Rewriting an existing choice or its link to the original delivery conflicts, even if both branches make the same substitution. After merging, run `doct questions PATH` to check answers against the merged Markdown.
- A request and its response keep their IDs and original reviewed passage, even if the other branch reattached the thread. Check `doct summary PATH` for stale reviews after merging. The same response ID merges once; **two separate responses to one request conflict**, even if they agree. The merged review retains the highest input version.
- Independent presentations of the same document can merge. Within one presentation, one branch's submission history must match or extend the other's. Each event keeps its original cursor and reply order. A new submission can reply to an existing thread, but can't claim an existing message. Changing or dropping a base event or sending different batches at the same cursor conflicts.
- Two competing edits of the same message, edit versus withdrawal, thread deletion versus a reply and mark removal versus reattachment conflict. Even reattaching back to the original passage records a new choice. The driver doesn't choose the most recent clock time. Incompatible assignments and proposal decisions, direct rewrites, missing history, mismatched document IDs and invalid data also fail without modifying the inputs.
- Merging a compatible older copy won't revive a deleted discussion, removed mark or purged recovery payload. An incompatible attempt to restore purged content conflicts. Never fix that by copying an older sidecar over the newer one.

**Limits:** the driver checks transitions against a common base, not signatures on the history. A trusted file writer can fabricate a complete consistent history or replace the file with a backup. Git may fast-forward or choose a side without invoking the driver. Check the result, and keep raw sidecars and Git history private when they contain retained text.

### Resolve a Git conflict

On conflict, Git reports an unmerged path. **Do not rely on conflict markers.** Inspect the three index stages privately (here for a merge from the repository root; these commands can display withdrawn text):

```sh
git show :1:plan.md.doct.json
git show :2:plan.md.doct.json
git show :3:plan.md.doct.json
```

1. Reconcile both branches' work. If stage 1 isn't JSON, [check the actual
   ancestors](#how-the-driver-handles-history).
2. Inspect `doct threads plan.md --json` against the merged source and
   review any proposal decisions.
3. Stage the resolved files and run `git merge --continue` once all conflicts
   are resolved. To abandon the merge instead, use `git merge --abort`.

## Invite reviewers over HTTPS

The [default HTTP listener](browser.md#live-browser-review) has **no
authentication**. Anyone who can reach it can read the entire source and
moderate discussions. Never expose or forward that port.

To host a live review beyond loopback:

1. Choose a **dedicated trusted host** with a trusted TLS certificate.
   Use direct HTTPS. Don't share the hostname with untrusted services,
   even on different ports: browsers don't isolate cookies by port. doct
   doesn't implicitly trust reverse proxies or forwarded headers.
2. [Create a private access file](#set-up-access) for people and,
   optionally, [grant an agent access](#give-an-agent-access).
3. [Start the server](#start-the-server). Send each reviewer the printed
   origin and deliver only their own token through a separate private channel.
   Anyone with a token can act as its owner.

Use the instructions below for ordinary `doct serve`, which offers live
discussion but not private batches or feedback delivery to a host. To
send private batches to the local agent over HTTPS, [start a protected
presentation for a phone](phone-review.md) instead. Never forward an open
listener.

### Set up access

Choose the least access each person needs. These roles apply to the
protected server only, not [local MCP](../reference/mcp.md#connect-an-mcp-client)
or filesystem access.

| Role | What it allows over HTTPS |
| --- | --- |
| `reader` | Read the entire source and current discussion, follow live changes and copy links |
| `commenter` | Reader access plus highlight, comment, reply, report feedback addressed (`address`), suggest, answer requests addressed to this account, edit or withdraw verified own ordinary messages and undo own changes |
| `editor` | Commenter access plus initialize, assign, unassign, request a review, reject suggestions, resolve, reopen, reattach, moderate ordinary messages, remove marks, delete threads and undo those actions |

**Editors manage the discussion, not the source, by default.** Only if you
trust a person to write the file, add `"source_write": true` to that person's
`editor` entry in `users`. Anyone with that credential can then [accept
an exact proposal](../reference/review-commands.md#proposals-and-decisions),
including their own. No server user can purge recovery data, upload files,
select another path, or run commands.

Use a private directory outside the repository. Never commit the access
file, TLS key, or credentials. Don't enable shell tracing. In Bash with
OpenSSL and `jq`, create a fresh file for one commenter. This example
doesn't print the token or put it in command arguments. Keep the shell
open for the server steps.

```bash
private=$(mktemp -d) || exit 1
private=$(cd "$private" && pwd -P) || exit 1
(
  set -euo pipefail
  umask 077
  openssl rand -hex 32 | jq -R '{users:[{name:"Jo",role:"commenter",token:.}]}' > "$private/access.json"
)
```

For your own access file:

- Include `users`, `agents`, or both, with at least one account.
  Each human needs `name`, `role`, and `token`. Names must be trimmed,
  nonblank, free of control characters, and unique even ignoring case.
  Choose [handle-compatible names](../reference/review-commands.md#assignment-and-mentions)
  for requests and personal feeds.
- Generate a **different random secret** per person or agent. Use 32–1,024
  visible ASCII characters without spaces (for example, 32 random bytes
  encoded as hex). The server rejects tokens in names or document IDs.
- Use a regular, non-symlink file of at most 1 MiB, owned by the user running
  `doct` with mode `0600` or `0400`, on a [supported system](../reference/storage.md#storage-and-safety).

**Ownership isn't a name match.** A protected human comment or reply gets a tag bound to that account, credential, HTTPS authority, document and message. Keeping the same name while changing the token, host or port doesn't prove ownership. Neither does signing in as the author named on a legacy, local or open-session message. Ask an editor to moderate those messages. A commenter can't undo another person's moderation or remove the entire thread just because they wrote the opener. Anyone who can reach an **open** loopback port can moderate the discussion without proving identity. Don't expose that port.

### Give an agent access

Don't share a person's token. Use `agents` entries with a unique [handle](../reference/review-commands.md#assignment-and-mentions) as `name`, a separate secret `token` and a nonempty `grants` array. Each grant pairs an exact `document_id` from `doct init PATH --json` with one role. IDs must use the same characters as handles. No wildcard, path, content digest or duplicate document grant.

The server still serves only its selected regular file, not a symlink. Agent access is pinned to the sidecar's `document_id` at startup, not a presentation's `review_id`. Initialize the file **before** starting the server; a grant doesn't follow a replacement review with a different ID, even if that ID is also listed. Humans can still start an uninitialized review. Restart to use the new ID for agents.

| Agent role | What it adds |
| --- | --- |
| `reader` | Entire selected source and visible discussion, section reads, inbox, notifications, summary and change tracking |
| `commenter` | Comment, reply, report feedback addressed (`address`), and complete or approve a request addressed to this handle |
| `proposer` | Suggest an edit, including deletion of the selected passage |

Agents can't assign, request, resolve, moderate even their own messages, accept or reject suggestions, purge or write source. They use **HTTPS bearer tokens only**, not browser login. An assignment or mention never grants access. Use the least powerful role that will do the job. A recipient can keep anything already read.

For example, extend the **fresh single-user file above** with a proposer named `sam`. This Bash block initializes the example review if necessary and keeps credentials out of command arguments and output. Run it before starting the server:

```bash
(
  set -euo pipefail
  umask 077
  id=$(doct init notes/plan.md --json | jq -er .document_id)
  openssl rand -hex 32 |
    jq -R --slurpfile config "$private/access.json" --arg id "$id" '
      . as $token | $config[0] + {agents: [
        {name: "sam", token: $token, grants: [{document_id: $id, role: "proposer"}]}
      ]}' > "$private/next.json"
  mv "$private/next.json" "$private/access.json"
)
```

Deliver only Sam's token privately, separately from the URL. An editor on the local file can [request evidence](../integrations/agents.md#try-a-handoff) from `sam`; the agent can [connect with the CLI or MCP](../reference/mcp.md#connect-a-remote-agent) without a repository copy. A remote contribution is labeled as an agent message or proposal. The label in a copied sidecar is not proof of authorship.

### Start the server

Use the [sample document](#pack-an-editable-copy) or replace `notes/plan.md`
with the file you intend to share in every step, including agent setup.
Provision the certificate chain and matching private key at the paths
below, or substitute the actual paths. Replace `review.example.org` with
a concrete DNS name or IP address on this machine covered by a currently
valid certificate your clients trust. Supply a port. Use brackets for IPv6.

```sh
doct serve notes/plan.md --addr review.example.org:8443 \
  --access "$private/access.json" --cert "$private/chain.pem" --key "$private/key.pem"
```

Check for the printed `https://` origin. Clients must use that exact host
and port, not an alias or an IP with different authority. Don't append query
parameters. Wildcards and incomplete security options fail. doct doesn't
fall back to HTTP. The same options protect a loopback listener. Expose
only the intended port to intended reviewers.

To share the [unpacked illustrated design](diagrams-and-images.md#try-the-handoff)
instead, replace `notes/plan.md` with `copy/queue.md --asset img/queue.svg`.
Keep all three HTTPS options. If granting an agent access, use `copy/queue.md`
in the `doct init` step too. Image grants require physical paths to the
document, images, access file, certificate chain and key, with no symlinks
even in parent directories. That's why the setup uses `pwd -P` for the new
private directory: on macOS, for example, `/var` can alias `/private/var`.

### Change or revoke access

**Changing access interrupts everyone.** Stop the server with Ctrl-C, remove or replace a credential or grant and restart with the updated file. If the running server detects a change, removal or unsafe access file, it refuses protected requests (401), invalidates browser sessions and closes streams, including idle ones. Even replacing the access file with an identical copy counts. Restoring the file does not reactivate the server. New credentials and grants take effect only after restart. This does not recall copies already received.

A restart ends browser sessions but unchanged tokens still work with their configured permissions. To continue verifying human message ownership across restarts, keep the same account name, token, host and port. With `:0`, the next port may differ.

### Join from a browser

**Protected drafts live only in memory** in the browser and terminal.
Reloading, signing out, changing login in another tab, or losing the session
can clear the review and unsent drafts. A new login can't restore them.
Never put credentials in a link, browser storage, or a message.

1. Open the trusted HTTPS URL. Enter the **Access token** and choose
   **Sign in**. Check the displayed name and role before posting.
2. Optional: [Join presence](offline-sync.md#see-whos-here) to see who else
   opted in on this document. Signing in alone doesn't share your name with
   readers. Posting still attributes your contributions.
3. When finished, choose **Sign out**. This ends that browser session and
   its live streams, not other people's sessions or the token itself.

The browser receives an opaque, host-only Secure, HttpOnly, SameSite=Strict
session cookie, not the token. A temporary disconnect keeps your draft,
but posting requires a fresh snapshot.

Sessions last at most 12 hours. Signing in again in the same browser replaces its session. Each user can have up to 32 active browser sessions. If a new login hits this limit (HTTP 429), sign out from another browser or wait for a session to expire.

If the document temporarily disappears, a sign-in can still succeed even though the review can't load. Retry after the file is available, or sign out. A missing document is not the same as a revoked login.

### Join from the CLI or terminal

For a workspace, use the [workspace sign-in commands](workspaces.md#join-a-protected-workspace)
instead. For **one document**, use Bash on a trusted machine. Don't enable
shell tracing or print the environment. Local processes and child programs
can see environment variables. Trust the server certificate through your
certificate store. Install your private CA if needed. Don't disable verification.

Replace the example URL with the exact printed origin. Run the whole block.
Enter the token at the hidden prompt, not on the command line:

```bash
(
  export DOCT_ORIGIN=https://review.example.org:8443
  IFS= read -rs -p 'Access token: ' DOCT_TOKEN || exit 1
  printf '\n'
  export DOCT_TOKEN
  doct threads "$DOCT_ORIGIN" --open --json && doct tui "$DOCT_ORIGIN"
)
```

You should see open threads as JSON, then the terminal review with your
account and role. Protected drafts stay in memory only. Run any other
authenticated commands **inside the parentheses**, in place of the last
line. The subshell's settings don't persist after it exits.

### CLI authentication and write guards

- If either variable is set, both are required for URL commands. `DOCT_ORIGIN` is `https://HOST[:PORT]` with no credentials, query, fragment or path beyond an optional `/`. Host case doesn't matter; the port must match explicitly, even `:443`. No redirects are followed. Use a clean environment to reconnect to open HTTP. Neither variable changes local file review.
- `--author`, `DOCT_AUTHOR` and saved display names cannot override the authenticated name. The terminal shows the account and role and ends the protected session if authorization is lost, the server instance changes or the identity or role changes. Ordinary network interruptions can reconnect.
- Readers can inspect `doct artifacts "$DOCT_ORIGIN" --json`. To [comment on a target](../integrations/agents.md#ask-about-an-artifact) with posting permission, use `--target` with that snapshot's `--revision`, `--expected-document-id` and `--instance`. Never add a local `--asset` to a URL command.
- For scripted writes, pass the `--revision` you inspected. That checks the source, not the discussion. [Discussion changes](discussions.md#manage-a-discussion) also require a target guard; undo requires the matching action ID. Remote `accept` needs the explicit revision **and** whole-thread guard; `complete` and `approve` need the reviewed revision. If a write loses its response, inspect the thread or trash before retrying. See the [live API](../reference/http-api.md#live-review) for request and stream details.
