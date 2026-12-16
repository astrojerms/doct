# Review several documents together

A workspace lets you follow a question from a proposal to its design notes without sharing the rest of the checkout. You choose individual documents, not a directory to crawl. Each keeps its own source, review ID, discussion and permissions.

Workspace Markdown can show [diagrams and highlighted code](rich-documents.md).
You can discuss a diagram, member, code block, table or image reference.
Local images stay descriptions even if you can read every document.
Workspace commands don't accept `--asset`. Existing regions are unverified;
you can inspect and answer those threads but can't select new regions.

- [Try two reviews](#try-two-reviews) offline, then [open the browser or terminal](#navigate-and-bookmark).
- [Choose the documents](#choose-the-documents) and [limit access](#choose-who-can-read-and-write) before inviting a person or [connecting an agent](#connect-an-agent).
- Keep reviews beside their sources by default or [move review storage](#move-review-storage). No new review format is required.

For just one file, keep using the [ordinary commands](../README.md#try-a-review). They **never** read project settings, even when run inside the project.

[Conversational reviews](conversational-reviews.md) require v0.10.0 or later. They cover one local Markdown file, not a workspace. `doct present FILE` uses adjacent storage and can initialize a competing review if the real one is in project storage. [Move it back first](#move-review-storage), or use `--temporary` to review an independent copy of the source without its discussion. Workspace comments still post immediately. Workspace MCP doesn't offer `feedback`, and the presentation's `review_id` isn't a workspace `document_id`.

## Try two reviews

Use Bash, Go 1.25 or later and `jq` on Linux or macOS. Start at the root of this checkout. These examples build a temporary binary and create a new sample project. Keep the shell open for the later commands.

```bash
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
go build -o "$work/doct" ./cmd/doct || exit 1
export PATH="$work:$PATH"
mkdir -p "$work/example/plan" "$work/example/design"
cd "$work/example" || exit 1
printf 'Project: %s\n' "$PWD"
printf 'Who owns each write?\n' > plan/notes.md
printf 'One worker writes.\n' > design/notes.md
plan=$(doct init plan/notes.md --json | jq -er .document_id)
design=$(doct init design/notes.md --json | jq -er .document_id)
doct workspace . init plan/notes.md design/notes.md
doct workspace . list
```

`doct init PATH` starts or preserves **one review**. `doct workspace ROOT init FILE...` creates **only** `ROOT/doct.workspace.json` from explicitly named, initialized reviews beside their sources. File names are relative to `ROOT`. It won't replace a project file. Neither the shared name `notes.md` nor identical text could tell the reviews apart; use the exact `document_id` from `list --json`.

Start a discussion in the design and post a link to it in the plan:

```bash
thread=$(doct workspace . doc "$design" comment --quote worker --author jo \
  --body 'Does each worker have its own database?' --json | jq -er .thread.id)
ref=$(doct workspace . doc "$design" link --thread "$thread")
doct workspace . doc "$plan" comment --quote 'each write' --author jo \
  --body "@sam, check the design decision here:
$ref"
doct workspace . inbox --as sam
doct workspace . doc "$design" follow "$ref" --json
```

Sam's inbox points to **plan/notes.md**. Following the fragment goes to the question in **design/notes.md**. It doesn't grant permission or send a reply.

## Navigate and bookmark

On a live URL, open one document and [join presence](offline-sync.md#see-whos-here) to see other volunteers in that review. Switching away ends participation; reopening doesn't rejoin. There's no workspace-wide list, local presence or automatic checkout. To [work offline and reconnect](offline-sync.md), a file owner must use the original Markdown and adjacent review directly, not a workspace ID or URL.

**Browser:** run `doct workspace . serve --addr 127.0.0.1:0` and open the printed URL. This is **unauthenticated** loopback. Anyone who can reach that port can read every included review and change the discussion. Don't expose or forward it. Use [protected HTTPS](#choose-who-can-read-and-write) for other people. Stop the server with Ctrl-C.

1. Set **Author** to `sam` in an open session. Choose **Workspace inbox** and open the plan question. Choose **Follow link** on the message to reach the design. For a pasted fragment, use **Follow link** in the navigator.
2. Choose **Bookmark thread**. To save exact text instead, select a mapped passage and choose **Bookmark passage**. Use **Copy thread link**, **Copy passage link**, a message's **Copy link** or **Copy document link** to share. If clipboard access is unavailable, select the displayed text.
3. Choose **Workspace** to return. Use **Documents**, **Search workspace**, **Bookmarks** or **Recent documents**. Use **Remove bookmark** to forget an item. You can also use the browser's Back and Forward controls.

**Terminal:** use `doct workspace . tui --author sam` offline. To start at the design question, add `--link "$ref"`. To join a server instead, replace `.` with its printed base URL. Both stdin and stdout must be a terminal.

| Where | Keys |
| --- | --- |
| Navigator | Up/Down or `j`/`k` to move, `g`/`G` for first/last, Enter to open. `l` or Right shows details including revision and snippet; `j`/`k` scroll, Esc returns. `i` inbox, `b` bookmarks (`d` removes), `R` recent, Esc or `W` tree. |
| Workspace search | `/` then text and Enter. `f` author, `a` assignee, `s` status, Ctrl-U clears the field. `C` clears filters to list all discussions. `[` and `]` change pages. |
| Reading a document | `W` returns to the tree. Ctrl-W also works during a draft or save. Ctrl-L cycles [reading views](../README.md#choose-a-reading-view), Tab switches panes, `r` replies, Ctrl-J inserts a newline, `t` switches raw/rendered views. `?` help, `q` quit. |
| Sharing | `L` shows the link; Esc closes it. `b` bookmarks the target. Use `v` to select a passage, focus the discussion for a thread or use `m` to pick a message. `F` opens **Follow link**; paste a fragment and press Enter. From a message it can pick up a fragment on its own line. |

Check the path and ID before posting. A switch doesn't cancel a change already sent or move a draft to the next document. In a local or open terminal review, return to the original document and use `B` to find [saved drafts](../README.md#resume-a-draft). **Ctrl-W abandons an unfinished protected terminal draft.** If a save lost its response, inspect the original review before trying again. No external editor, terminal author switch or irreversible purge from a workspace.

Bookmarks and recent documents are personal, not shared review data. Keep up to 32 bookmarks and 16 recent documents per workspace and reviewer. These lists store references, not source or snippets. Local terminal lists are private to the project and author on your device. Open browser and terminal lists are specific to the origin, server instance and author. Protected lists and drafts stay in memory. Reloading, losing access, signing out or quitting can lose unsent work. Access is checked again before showing or following a saved reference. Don't treat browser history or a copied fragment as private storage.

For local and open workspace sessions, the terminal keeps references, visits and [plaintext drafts](../README.md#resume-a-draft) under `doct/workspaces/<scope-hash>/` in your [user configuration directory](../README.md#reading-preferences), not under the project root. Keep that directory private. Close the terminal review before removing a profile to clear its saved state.

## Find open work

```sh
doct workspace . list --json
doct workspace . search --query worker --json
doct workspace . search --author jo --status open --query database
doct workspace . inbox --as sam --json
doct workspace . doc "$design" thread "$thread" --json
```

- The tree counts **all visible threads** and **open threads**, including discussions without an attached mark. Deleted threads don't count. Unavailable and unauthorized reviews don't appear. If a document is missing, [check the binding](#recover-a-review) locally.
- Search is case-insensitive literal text, not a pattern. It preserves spaces and doesn't normalize Unicode. It covers source, visible quotes and current messages, not withdrawn or superseded bodies. Combine `--author NAME`, `--assignee HANDLE` and `--status open|resolved` to narrow **discussions**; any of these excludes standalone source matches. An empty query lists matching discussions only.
- The workspace inbox shows each open discussion once if you're assigned, mentioned, or have a current unanswered request there. A stale or answered request alone doesn't count. Use `--as HANDLE` locally and on open HTTP. Protected sessions use the authenticated name and reject attempts to select another handle. A name that isn't a [valid handle](agent-review.md#assignment-and-mentions) has an empty inbox. The single-review inbox still selects assignments and mentions only.

`list --json` returns `documents` with `path`, `document_id`, `revision`, `threads` (total), `open` and, where applicable, `actor`. Search and inbox return `matches` with the same path and identity fields, `kind`, `snippet`, `fragment` and relevant `thread_id` or `message_id`. Use `start` and exclusive `end` only for a `passage`. Inbox `reasons` are `assignment`, `mention` or `request`. The unused array is empty. Live queries include `instance`. Protected queries also identify the top-level `actor`; look at the individual document for an agent's role.

Search returns one row per matching discussion, pointing to the first matching message where possible. Snippets are at most 256 UTF-8 bytes. If a long message ID won't fit in a 4,096-byte reference, the result points to the thread. If even the thread link is too long, the row is omitted and `partial: true` warns that results are incomplete. Inspect the individual review with `doc ID threads --json`. Creating or following a specific link never substitutes a shorter target.

Results are in relative path order; source hits precede discussions within a document. Query fields are limited to 4,096 bytes. For search and inbox, if `has_more` is true, add the number of matches returned to `--offset` (initially zero, up to 200 rows per page). A later request sees current data, not a frozen index. Don't use a row number as an ID.

`doc ID search` and the workspace MCP `search` tool keep the single-review result shape. If more than 200 rows match, they report an error rather than returning an incomplete list. Narrow the query or page through `doct workspace ROOT search` or `workspace_search` and select rows by `document_id`. This limit doesn't change `doct search PATH` outside a workspace.

### Work on one document

`doct workspace ROOT|ORIGIN doc ID COMMAND` takes the usual [review](../README.md#review-commands) or [agent](agent-review.md#commands-and-json) command **without its path or URL argument**. For example:

```sh
rev=$(doct workspace . doc "$design" read --json | jq -er .revision)
doct workspace . doc "$design" reply "$thread" --author sam \
  --revision "$rev" --body 'Yes, one per worker.'
doct workspace . doc "$design" threads --open --json
doct workspace . doc "$design" changes --json
```

Use `read`, `artifacts`, `outline`, `section`, `search`, `threads`, `thread`, `inbox`, `notifications`, `summary`, `changes` and `watch` on that ID. `watch` requires `--json`. Keep a separate cursor per document. `path` is a display label relative to the root, **not** a local path supplied by the server. `read` and `section` without JSON print original bytes, including any terminal controls.

For [artifact discussions](agent-review.md#ask-about-an-artifact), inspect
`doct workspace . doc "$design" artifacts --json`. Use `doc "$design" comment`
with `--target`, `--body` and the inspected `--revision`. `doc ID` supplies
the expected document ID. For a workspace URL also pass `--instance` from
the same result. In workspace MCP, call `artifacts` with `document_id`
and pass that `document_id` instead of `expected_document_id` to typed
`comment`. Never carry the selection across documents, even when the
drawings match. Use **Artifacts** in the browser or `Y` in the terminal.

You can also highlight, comment, reply, reattach, resolve, reopen, [manage a discussion](../README.md#manage-a-discussion), assign work, request evidence and [decide a proposal](agent-review.md#proposals-and-decisions) within your role. Keep the inspected source revision and required target guards. Over HTTPS, accepting requires both `--revision` and `--guard` and an opted-in human editor. A document ID doesn't replace a revision, guard or permission. If the target changes, inspect it again. No automatic write retry.

### Link to a passage or discussion

```sh
passage=$(doct workspace . doc "$design" link --revision "$rev" --start 4 --end 10)
doct workspace . doc "$design" follow "$passage" --json
```

This identifies `worker` in `One worker writes.` by **zero-based UTF-8 byte range** `[4,10)`. Even an edit elsewhere changes the revision and makes the link stale. Select again. A thread link instead follows the same discussion through edits and resolution, even if its mark becomes detached.

| After `doc ID` | Destination |
| --- | --- |
| `link` | Document |
| `link --thread THREAD_ID` | Discussion |
| `link MESSAGE_ID` | Current visible message |
| `link --revision REV --start N --end M` | Exact nonempty source range, ending before byte M |
| `follow FRAGMENT` | Check and identify the target, without opening a browser |

Plain `link` prints a portable `#document?…`, `#thread?…`, `#message?…` or `#passage?…` fragment. `link` and `follow` with `--json` identify `path`, `document_id`, `revision`, `link`, `kind` and applicable target IDs or coordinates. Quote fragments in the shell. Paste the fragment alone on a line in a message, or append it to the trusted workspace root URL for a browser. The CLI and terminal take a fragment, **not** a full link, and `follow` requires the destination's ID. Fragments are limited to 4,096 bytes. Don't share references to private work in a public discussion: even an unauthorized reader can see the literal IDs you posted.

A missing, withdrawn, hidden, replaced or denied target is unavailable. Check your login and ask the owner about access. doct doesn't select a different message or the nearest copy of a quote.

A [GitHub discussion reference](github.md) isn't a workspace fragment. `doct follow PATH REF` and the [Vim plugin](editor.md) require direct access to a local Markdown file and its adjacent review. Neither uses workspace grants or finds reviews in project storage.

## Choose the documents

Review `doct.workspace.json` before using it, including after pulling changes. Example structure with illustrative IDs; keep the **actual** IDs from the generated file:

```json
{
  "version": 1,
  "documents": [
    {"path": "plan/notes.md", "document_id": "plan_a"},
    {"path": "design/notes.md", "document_id": "design_b"}
  ],
  "exclude": ["design/private", "draft.md"],
  "storage": "adjacent"
}
```

`documents` is the exact list. No recursive discovery, globs or automatic inclusion of links, assets or new files. Optional `exclude` wins even for an explicitly listed file. `design/private` excludes that path and its descendants, not `design/private-notes.md`. Exclusions and name collisions compare whole path components using Unicode canonical decomposition, simple case folding and NFC recomposition. This treats composed and decomposed accents alike, even on filesystems that distinguish them. The stored path spelling, ID, document bytes and offsets do not change. Keep identities unique. Stop and reopen clients and servers after changing the file; running sessions won't adopt new settings.

- Use strict UTF-8 JSON up to 1 MiB, with 1–256 documents and up to 256 exclusions. No duplicate or unknown keys or `null`. `storage` defaults to `adjacent`. A document ID is case-sensitive, at most 128 bytes, using `[A-Za-z0-9_][A-Za-z0-9_.-]*`. An incompatible existing ID isn't rewritten.
- Use `.md`, `.markdown`, `.htm` or `.html` files and portable relative paths with `/`. At most 32 components, 1,024 UTF-8 bytes per path, 255 per component and 245 for the document basename. No hidden or empty components, `.` or `..`, backslashes, brackets, wildcards, control characters, Unicode direction controls, line or paragraph separators, [reserved names](sharing.md#pack-an-editable-copy), `.doct.json` or `.doct.txn` suffixes. Don't use one name as both file and directory. `doct.workspace.json` is reserved at the root.
- Each UTF-8 source and each review must fit in 16 MiB, including after a write. A review can contain at most 32,768 array entries in total, including history. Keep source and review files regular, not symlinks, hard links or devices.
- Use a trusted local filesystem with directory locking, atomic replacement, exclusive rename and directory sync. Checking exact file names requires Linux with `/proc/self/fd` available or macOS with `F_GETPATH`. Use the actual spelling on disk. Avoid symlinks even in ancestors of the root and private files; use physical paths such as `/private/tmp` rather than the `/tmp` alias on macOS.
- Choose files safe to read **in full**, including raw HTML, source hidden by formatting, quoted text and current replies. Excluding a document can't remove an excerpt already posted elsewhere. Keep keys, tokens and private files outside the project. These restrictions don't sandbox a program with its own filesystem access or prevent another writer changing files during publication.

## Choose who can read and write

To share beyond loopback use [direct HTTPS on a dedicated trusted host](sharing.md#invite-reviewers-over-https). Each protected human needs a nonempty `documents` array of distinct exact IDs in the **private access file**, not in project settings. An old single-file user entry without that list won't start a workspace. Each agent instead needs separate per-document `grants`. Both use [workspace document IDs](#choose-the-documents) of at most 128 bytes, never wildcards. Only documents both included and authorized are visible.

The name actually used for a workspace action, whether human or agent, must fit in 4,096 UTF-8 bytes. The same limit applies to new assignees and review request recipients so they can use the inbox. Longer values are rejected, never shortened. This workspace limit doesn't change single-file review.

This Bash example creates a private file outside the sample project with two unique tokens. Jo can manage discussions in both reviews but can't accept proposals. Sam can read the plan and propose on the design. Use `openssl` and `jq`; don't enable shell tracing.

```bash
private=$(mktemp -d) || exit 1
private=$(cd "$private" && pwd -P) || exit 1
(
  set -euo pipefail
  umask 077
  { openssl rand -hex 32; openssl rand -hex 32; } |
    jq -Rn --arg p "$plan" --arg d "$design" '
      {users: [{name:"jo", role:"editor", documents:[$p,$d], token:input}],
       agents: [{name:"sam", token:input, grants:[
         {document_id:$p, role:"reader"},
         {document_id:$d, role:"proposer"}]}]}' > "$private/access.json"
)
```

Keep [access file permissions and credential requirements](sharing.md#set-up-access). Deliver each token privately and separately from the URL. Don't put it in a label, path, link, command argument, project setting or message. Use regular files for access, certificate chain and key, not hard links or symlinks. Avoid symlinks in parent directories too. The certificate chain and key are each limited to 16 MiB. With a trusted certificate and key already provisioned at the paths below, replace the host with yours:

```sh
doct workspace . serve --addr review.example.org:8443 \
  --access "$private/access.json" --cert "$private/chain.pem" --key "$private/key.pem"
```

- Humans keep the [reader, commenter and editor roles](sharing.md#set-up-access). Only an editor with explicit `source_write: true` can accept an exact proposal over HTTPS. That option applies to **every ID on that user's list**. Open HTTP can't accept. Anyone with direct local write access can still change files.
- Use the printed origin to [sign in](sharing.md#join-from-a-browser) or [set `DOCT_ORIGIN` and `DOCT_TOKEN` privately](sharing.md#join-from-the-cli-or-terminal). Then use `doct workspace "$DOCT_ORIGIN" list`, `doct workspace "$DOCT_ORIGIN" inbox` or `doct workspace "$DOCT_ORIGIN" tui`. Don't add a document path or query string. Agents use bearer credentials only, not browser login.
- To change policy, stop the server, update the private file and restart. Detected changes invalidate sessions, including idle streams. Reconnect and inspect the target again. A single unavailable review doesn't prevent signing out. Credentials and grants can't recall copies already read. See the [workspace HTTP API](architecture.md#workspace-http-api) for direct requests.

## Connect an agent

A [stdio MCP client](agent-review.md#connect-an-mcp-client) must launch with an explicit comma-separated `--allow` list of 1–256 distinct exact IDs without spaces. The default role is `reader`. For the sample project, choose **one** of these launches:

```sh
# Local: read the design only.
doct workspace . mcp --as sam --allow "$design"

# Connected: with Sam's own verified HTTPS origin and token in the environment.
doct workspace "$DOCT_ORIGIN" mcp --as sam --role proposer --allow "$plan,$design"
```

Local roles are `reader`, `commenter` and `editor`. A local commenter can suggest; a local editor can also moderate and **apply edits** to allowed documents. Don't grant this to an untrusted agent. Remote MCP requires an HTTPS **agent** account matching `--as` and at least one readable allowed review. The launch role caps the current grant per document: `reader`, `commenter` (comment, reply and answer addressed requests) or `proposer` (also suggest). No remote agent can assign, request, moderate, decide proposals or write source. No MCP tool can purge or change personal settings.

- `tree`, `workspace_search` and `workspace_inbox` return the [workspace results](#find-open-work) within the intersection of project, grants and launch list. Search takes optional `query`, `author`, `assignee`, `status` and `offset`; inbox uses the fixed handle and optional `offset`.
- Add `document_id` to every [per-review tool](agent-review.md#connect-an-mcp-client). `tools/list` gives eligible IDs for each tool. In the remote example `read` covers both reviews but `suggest` only the design. A direct call still checks access. No tool can supply another path, origin, account or grant.
- For `link`, supply only `document_id` for the document, or add `thread_id`, message `id`, or `revision`, `start` and `end` together. For `follow`, supply `document_id` and `fragment`. Poll `changes` for the same document; use CLI `watch` for a stream.

## Move review storage

Workspace commands don't expose [private Markdown checkpoints](revision-history.md).
Moving a review doesn't move those versions. Note the directory from
`doct history PATH` before moving or renaming. For local Markdown editing
or history, use the real file path with its review back beside it, not a
workspace ID. Don't run `init` to replace a project review.

Keep `adjacent` for compatibility unless you want reviews together under `.doct/reviews/`. **Coordinate with everyone using the project.** Older versions and all single-file commands still look for `PATH.doct.json`. With project storage, using them to write can start a competing history. It can also omit the discussion you meant to share.

1. Stop writers and servers. Finish interrupted acceptances and [pending sync](offline-sync.md#recover-after-interruption) first. Bring outstanding checkouts back before moving the hub or its review. Back up sources, configuration and reviews privately, including retained history. Keep the old paths and IDs.
2. Set `"storage": "project"` in `doct.workspace.json`. This sets the intended destination; it doesn't move any data. For the sample with both included documents, run:

   ```sh
   doct workspace . migrate "$plan" --to project
   doct workspace . migrate "$design" --to project
   doct workspace . list
   ```

3. Check each expected ID and discussion before resuming. To reverse, change `storage` to `adjacent` first and run both commands with `--to adjacent`. Move back before using single-file tools such as `pack`, `export`, `purge`, `present` or a single-file server. Don't serve a partly moved project.

Migration preserves [version 4 and 5](../README.md#storage-and-safety) submissions, cover notes, finish records and artifact selections. It doesn't redirect a presentation's local registration. Resume and feedback require the original binding, including the adjacent sidecar. Upgrade every workspace client and merge driver before publishing an artifact discussion; v0.12.0 can't open v5.

Each move preserves the review bytes, IDs and history. The project name is `.doct/reviews/KEY.doct.json`, where `KEY` is lowercase hexadecimal SHA-256 of the exact document ID bytes, without an added newline. It's not a hash of the source or path. For example, inspect the design's file name with:

```sh
key=$(printf '%s' "$design" | openssl dgst -sha256 -r | awk '{print $1}')
printf '.doct/reviews/%s.doct.json\n' "$key"
```

**Rename a source:** stop writers, move the file and its adjacent sidecar together, or just the source in project storage. Update only `path` in the project file, keeping `document_id`. Reopen. Discussion links still identify the same review. A passage link still requires unchanged source bytes.

**Use Git:** keep the project file, sources and intended reviews together. The existing [`*.doct.json` merge driver](sharing.md#merge-sidecars-with-git) applies in either location. Check that Git includes the hidden review directory if you intend to track it. Don't commit credentials, transaction markers or temporary files. A raw sidecar and Git history can disclose deleted text. Finish recovery before merging; Git's temporary inputs don't identify the checkout's recovery marker. A merged output can exceed the workspace limits. Preserve both branches and the result, then reconcile offline or restore a compatible backup before reopening. Don't truncate history to force a read.

## Recover a review

If a review is missing from the tree, try `doct workspace . doc "$design" threads --json` locally using its configured ID. Check the source name, exclusion rules, actual review ID, permissions, limits, storage setting and both review locations. After a project or policy change, restart. Don't initialize a fresh sidecar to repair a missing one.

| Situation | What to do |
| --- | --- |
| Only the old location exists | Check the configured destination and run `migrate ID --to project` or `--to adjacent` under `doct workspace ROOT`. |
| Move interrupted, identical valid copies | Run the same migration again. It verifies both before removing the original. A valid destination alone is already complete. Ordinary review refuses both copies, even if identical. |
| Different copies, wrong ID, unsafe path, missing or invalid data | Stop. Back up both copies privately. Restore the intended pair or reconcile the histories from a common base. Never choose by timestamp. Migration won't replace a conflict. |
| Pending acceptance | Neither migration direction can proceed. Check the journal beside the review, with `.doct.txn` in place of `.doct.json`. Resolve it in the original storage mode first. |
| Pending sync | Don't migrate, remove a marker or retry acceptance. Use [`doct sync recover WORK HUB`](offline-sync.md#recover-after-interruption) with the original files. |

**For interrupted acceptance only:** source publication and recording a decision are [separate writes](agent-review.md#interrupted-acceptance). Stop other writers, preserve both files and the journal, and inspect `doct workspace ROOT doc ID thread THREAD_ID --json`. If the intended decision is already recorded and no journal remains, don't repeat it. With an acceptance journal, retry only `doct workspace ROOT doc ID accept SAME_SUGGESTION_ID` locally after checking the current state, not with a stale revision or guard. Verified recovery can finish the decision without applying the change twice. If verification fails, reconcile the exact source, review and journal privately. Don't delete a marker just to unblock writes.
