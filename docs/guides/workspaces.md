# Review several documents together

Use a workspace to search several reviews, follow a question from a plan
to its design notes, or collect open work in one inbox. You choose
individual documents, not a directory to scan. Each document keeps its
own source, review ID, discussion, and permissions.

| If you want to… | Start here |
| --- | --- |
| Join a review by invitation | [Join a protected workspace](#join-a-protected-workspace) |
| Learn locally | [Try two reviews](#try-two-reviews), then [navigate and bookmark](#navigate-and-bookmark) |
| Check your assignments | [Find open work](#find-open-work) and [reply on one document](#work-on-one-document) |
| Host a review | [Choose documents](#choose-the-documents), [limit access](#choose-who-can-read-and-write), and optionally [connect an agent](#connect-an-agent) |
| Manage review files | [Move review storage](#move-review-storage) or [recover a review](#recover-a-review) |

For one file with its discussion beside it, use the [single-file commands](../reference/cli.md#try-a-review).
They **never** read project settings, even inside the project.

## Join a protected workspace

Ask the host for the trusted HTTPS origin (the printed URL with no document
path or query) and your own token, delivered separately. For a browser,
[sign in](sharing.md#join-from-a-browser) and choose a document. You see
only available reviews you can access.

For a terminal, use Bash on a trusted machine with a trusted certificate
store. Don't disable verification, enable shell tracing, or print the
environment. Local processes and child programs can see environment
variables. Replace the example origin with the exact printed host and port.
Run the whole block. Enter your token at the hidden prompt:

```bash
(
  export DOCT_ORIGIN=https://review.example.org:8443
  IFS= read -rs -p 'Access token: ' DOCT_TOKEN || exit 1
  printf '\n'
  export DOCT_TOKEN
  doct workspace "$DOCT_ORIGIN" list && doct workspace "$DOCT_ORIGIN" tui
)
```

Check the listed paths and IDs before opening a document in the terminal.
For just your inbox, replace the last command **inside the parentheses**
with `doct workspace "$DOCT_ORIGIN" inbox`. The variables don't persist
after the subshell exits. Use `doct workspace` for this URL, not
single-document `doct threads` or `doct tui`. See [CLI authentication](sharing.md#cli-authentication-and-write-guards).

## Try two reviews

Use Bash with [doct](../../README.md#install-or-upgrade) and `jq` on
Linux or macOS. Keep this shell open for the examples. No server or
credentials are needed.

1. Create a private sample project:

   ```bash
   work=$(mktemp -d) || exit 1
   cd -P "$work" || exit 1
   printf 'Project: %s\n' "$PWD"
   mkdir plan design
   printf 'Who owns each write?\n' > plan/notes.md
   printf 'One worker writes.\n' > design/notes.md
   ```

2. Initialize each review and save its ID. `doct init PATH` starts or
   preserves **one adjacent review**. Don't use it to recreate a review
   already in project storage.

   ```bash
   plan=$(doct init plan/notes.md --json | jq -er .document_id)
   design=$(doct init design/notes.md --json | jq -er .document_id)
   doct workspace . init plan/notes.md design/notes.md
   doct workspace . list
   ```

   `doct workspace ROOT init FILE...` creates only `ROOT/doct.workspace.json`.
   It takes initialized reviews by path relative to `ROOT` and won't
   replace a project file. Check for two `notes.md` files with different
   IDs. Names and even identical text can't distinguish reviews. Use the
   exact `document_id` from `list --json`.

3. Ask a question in the design and copy a link to that thread:

   ```bash
   thread=$(doct workspace . doc "$design" comment --quote worker --author jo \
     --body 'Does each worker have its own database?' --json | jq -er .thread.id)
   ref=$(doct workspace . doc "$design" link --thread "$thread")
   ```

4. Mention Sam in the plan. Put the link on its own line, then check
   Sam's inbox and follow the link:

   ```bash
   printf -v body '@sam, check the design decision here:\n%s' "$ref"
   doct workspace . doc "$plan" comment --quote 'each write' --author jo --body "$body"
   doct workspace . inbox --as sam
   doct workspace . doc "$design" follow "$ref" --json
   ```

   Sam's inbox points to `plan/notes.md`. Following the fragment identifies
   the question in `design/notes.md`. It doesn't grant access or send a reply.

## Navigate and bookmark

**Check the path and ID before posting or switching.** Switching doesn't
cancel a sent change or move a draft to the next document. If a save loses
its response, inspect the original review before trying again. Protected
lists and drafts stay in memory. Reloading, losing access, signing out,
or quitting can lose unsent work.

### Use the browser

For the local sample, use **unauthenticated loopback** only if you trust
everyone who can reach that port. They can read every included review
and change the discussion. Never expose or forward the port. Use
[protected HTTPS](#choose-who-can-read-and-write) for other people.

Run `doct workspace . serve --addr 127.0.0.1:0` and open the printed URL.

1. Set **Author** to `sam` in an open session. This is a local display name, not a sign-in. In a protected workspace, **Signed in as** shows the account that controls what you can see and do.
2. Choose **Workspace inbox** and open the plan question. Choose **Follow link** on the message to reach the design. For a pasted fragment, use **Follow link** in the navigator.
3. Choose **Bookmark thread**. To save exact text instead, select a mapped passage and choose **Bookmark passage**. Use **Copy thread link**, **Copy passage link**, a message's **Copy link** or **Copy document link** to share. If clipboard access is unavailable, select the displayed text.
4. Choose **Workspace** to return. Use **Documents**, **Search workspace**, **Bookmarks** or **Recent documents**. Use **Remove bookmark** to forget an item. You can also use the browser's Back and Forward controls.

In **Documents**, **Search workspace**, or **Workspace inbox**, start with
the relative path and the available context: discussion counts, result kind,
snippet, or inbox reason. To verify an exact target without opening it,
Tab to **Target details** next to the result and press Enter or Space.
Check its exact path, document ID, revision, and applicable discussion IDs
or UTF-8 byte range. Paths and IDs appear as JSON strings so spaces and
non-ASCII characters remain distinguishable. For example, `\u0020`
represents a space. To navigate to the exact target, activate the result itself.

Stop the sample server with Ctrl-C.

### Use the terminal

Use `doct workspace . tui --author sam` offline. To start at the design
question, add `--link "$ref"`. For an open server, replace `.` with its
printed base URL. For HTTPS, use the [protected workspace commands](#join-a-protected-workspace).
Both stdin and stdout must be a terminal.

**Ctrl-W abandons an unfinished protected terminal draft.** In a local
or open review, return to the original document and use `B` to find
[saved drafts](../reference/configuration.md#resume-a-draft).

| Where | Keys |
| --- | --- |
| Navigator | Up/Down or `j`/`k` to move, `g`/`G` for first/last, Enter to open. `l` or Right shows details including revision and snippet; `j`/`k` scroll, Esc returns. `i` inbox, `b` bookmarks (`d` removes), `R` recent, Esc or `W` tree. |
| Workspace search | `/` then text and Enter. `f` author, `a` assignee, `s` status, Ctrl-U clears the field. `C` clears filters to list all discussions. `[` and `]` change pages. |
| Reading a document | `W` returns to the tree. Ctrl-W also works during a draft or save. Ctrl-L cycles [reading views](terminal.md#choose-a-reading-view), Tab switches panes, `r` replies, Ctrl-J inserts a newline, `t` switches raw/rendered views. `?` help, `q` quit. |
| Sharing | `L` shows the link; Esc closes it. `b` bookmarks the target. Use `v` to select a passage, focus the discussion for a thread or use `m` to pick a message. `F` opens **Follow link**; paste a fragment and press Enter. From a message it can pick up a fragment on its own line. |

Workspace mode doesn't launch external editors, switch terminal authors,
or offer irreversible purge.

### What stays personal

Bookmarks and recent documents store references, not source or snippets.
Keep up to 32 bookmarks and 16 recent documents per workspace and reviewer.
Local terminal lists are private to the project and author on your device.
Open browser and terminal lists are specific to the origin, server instance,
and author. doct checks access again before showing or following a saved
reference. Don't treat browser history or a copied fragment as private storage.

For local and open workspace sessions, the terminal keeps references, visits and [plaintext drafts](../reference/configuration.md#resume-a-draft) under `doct/workspaces/<scope-hash>/` in your [user configuration directory](../reference/configuration.md#reading-preferences), not under the project root. Keep that directory private. Close the terminal review before removing a profile to clear its saved state.

On a live URL, open one document and [join presence](offline-sync.md#see-whos-here)
to see others who opt in on that review. Switching away ends participation.
Reopening doesn't rejoin. There's no workspace-wide list or local presence.
To [work offline and reconnect](offline-sync.md), a file owner must use
the original Markdown and adjacent review, not a workspace ID or URL.

## Find open work

From the [sample project](#try-two-reviews), list both documents, search
for `worker`, then narrow results to Jo's open question about a database:

```sh
doct workspace . list --json
doct workspace . search --query worker --json
doct workspace . search --author jo --status open --query database
doct workspace . inbox --as sam --json
doct workspace . doc "$design" thread "$thread" --json
```

- The tree counts **all visible threads** and **open threads**, including discussions without an attached mark. Deleted threads don't count. Unavailable and unauthorized reviews don't appear. If a document is missing, [check the binding](#recover-a-review) locally.
- Search is case-insensitive literal text, not a pattern. It preserves spaces and doesn't normalize Unicode. It covers source, visible quotes and current messages, not withdrawn or superseded bodies. Combine `--author NAME`, `--assignee HANDLE` and `--status open|resolved` to narrow **discussions**; any of these excludes standalone source matches. An empty query lists matching discussions only.
- The workspace inbox shows each open discussion once if you're assigned, mentioned, or have a current unanswered request there. A stale or answered request alone doesn't count. Use `--as HANDLE` locally and on open HTTP. Protected sessions use the authenticated name and reject attempts to select another handle. A name that isn't a [valid handle](../reference/review-commands.md#assignment-and-mentions) has an empty inbox. The single-review inbox still selects assignments and mentions only.

### Query results and limits

| JSON field | How to use it |
| --- | --- |
| `documents` | For `list`, check `path`, `document_id`, `revision`, `threads` (total), `open`, and `actor` where applicable. |
| `matches` | For search and inbox, use the path and identity fields, `kind`, `snippet`, `fragment`, and relevant `thread_id` or `message_id`. Use `start` and exclusive `end` only for a `passage`. |
| `reasons` | An inbox match can have `assignment`, `mention`, or `request` reasons. |
| `instance` and `actor` | Live queries include `instance`. Protected queries also identify the top-level `actor`. Check an individual document for an agent's role. |

The unused array is empty. Results are in relative path order, with source
hits before discussions in each file. Query fields are limited to 4,096 bytes.
For search and inbox, if `has_more` is true, add the number of matches
returned to `--offset` (initially zero, up to 200 rows per page). Each
request sees current data, not a frozen index. Never use a row number as an ID.

Search returns one row per matching discussion, pointing to the first matching message where possible. Snippets are at most 256 UTF-8 bytes. If a long message ID won't fit in a 4,096-byte reference, the result points to the thread. If even the thread link is too long, the row is omitted and `partial: true` warns that results are incomplete. Inspect the individual review with `doc ID threads --json`. Creating or following a specific link never substitutes a shorter target.

`doc ID search` and the workspace MCP `search` tool keep the single-review result shape. If more than 200 rows match, they report an error rather than returning an incomplete list. Narrow the query or page through `doct workspace ROOT search` or `workspace_search` and select rows by `document_id`. This limit doesn't change `doct search PATH` outside a workspace.

### Work on one document

`doct workspace ROOT|ORIGIN doc ID COMMAND` takes the usual [review](../reference/cli.md#review-commands) or [agent](../reference/review-commands.md#commands-and-json) command **without its path or URL argument**. For example:

```sh
rev=$(doct workspace . doc "$design" read --json | jq -er .revision)
doct workspace . doc "$design" reply "$thread" --author sam \
  --revision "$rev" --body 'Yes, one per worker.'
doct workspace . doc "$design" threads --open --json
doct workspace . doc "$design" changes --json
```

Use `read`, `artifacts`, `questions`, `outline`, `section`, `search`, `threads`, `thread`, `inbox`, `notifications`, `summary`, `changes`, and `watch` on that ID. `watch` requires `--json`. Keep a separate cursor per document. `path` is a display label relative to the root, **not** a local path supplied by the server. `read` and `section` without JSON print original bytes, including any terminal controls.

To inspect [design questions and answers](../reference/cli.md#design-questions),
run `doct workspace . doc "$design" questions --json` or call MCP
`questions` with only the eligible `document_id`. Use **Questions** in
the browser or `P` in the terminal. Workspace readers can inspect visible
choices but can't submit answers. A workspace isn't a presentation.

Workspace Markdown can show [diagrams and highlighted code](diagrams-and-images.md).
Discuss a diagram, member, code block, table, or image reference. Local images
stay descriptions even if you can read every document. Workspace commands
don't accept `--asset`. Existing image regions are unverified. You can
inspect and answer those threads but can't select new regions.

For [artifact discussions](../integrations/agents.md#ask-about-an-artifact), inspect
`doct workspace . doc "$design" artifacts --json`. Use `doc "$design" comment`
with `--target`, `--body` and the inspected `--revision`. `doc ID` supplies
the expected document ID. For a workspace URL also pass `--instance` from
the same result. In workspace MCP, call `artifacts` with `document_id`
and pass that `document_id` instead of `expected_document_id` to typed
`comment`. Never carry the selection across documents, even when the
drawings match. Use **Artifacts** in the browser or `Y` in the terminal.

You can also highlight, comment, reply, reattach, resolve, reopen, [manage a discussion](discussions.md#manage-a-discussion), assign work, request evidence and [decide a proposal](../reference/review-commands.md#proposals-and-decisions) within your role. Keep the inspected source revision and required target guards. Over HTTPS, accepting requires both `--revision` and `--guard` and an opted-in human editor. A document ID doesn't replace a revision, guard or permission. If the target changes, inspect it again. No automatic write retry.

### Choose a CLI target

- **Local:** Use the Markdown path for a single review, or the workspace
  root with `doct workspace ROOT`. Use `doc ID` to act on one workspace review.
- **Live:** Use the printed base URL for a single-document listener, without
  a message fragment. For a workspace listener, use the printed origin with
  `doct workspace ORIGIN`; `doc ID` selects the review. Neither a shared link
  nor a displayed path replaces the base address or the required ID.
- **Shared link:** Open a message URL in the browser. For a workspace
  fragment, append it to the trusted workspace root URL in the browser, or
  pass just the fragment to `doc ID follow` or `tui --link`.

For live writes, use the guards from the target you inspected and
[check which identity the command uses](../reference/configuration.md#check-which-name-a-command-uses).
A link selects evidence, not credentials or permission.

### Link to a passage or discussion

A fragment doesn't grant access, but anyone reading it can see the literal
IDs you post. Don't link private work in a public discussion. Using `rev`
from [the reply example](#work-on-one-document), select `worker`:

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

Plain `link` prints a portable `#document?…`, `#thread?…`, `#message?…`,
or `#passage?…` fragment, at most 4,096 bytes. `link` and `follow` with
`--json` identify `path`, `document_id`, `revision`, `link`, `kind`, and
applicable target IDs or coordinates.

- **Message:** Paste the fragment alone on a line.
- **Browser:** Append the fragment to the trusted workspace root URL.
- **CLI or terminal:** Supply the fragment, **not** a full URL. Quote it
  in the shell. `follow` requires the destination's ID.

A missing, withdrawn, hidden, replaced or denied target is unavailable. Check your login and ask the owner about access. doct doesn't select a different message or the nearest copy of a quote.

A [GitHub discussion reference](../integrations/github.md) isn't a workspace fragment. `doct follow PATH REF` and the [Vim plugin](../integrations/vim.md) require direct access to a local Markdown file and its adjacent review. Neither uses workspace grants or finds reviews in project storage.

## Choose the documents

Choose files safe to read **in full**, including raw HTML, source hidden
by formatting, quotes, and current replies. Excluding a document can't
remove an excerpt already posted elsewhere. Keep keys, tokens, and private
files outside the project. Workspace rules don't sandbox a program with
filesystem access or stop another writer from changing files.

Review `doct.workspace.json` before using it, including after pulling
changes. This example uses illustrative IDs. Keep the **actual** IDs
from your generated file:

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

- `documents` is the exact list. No recursive discovery, globs, or automatic
  inclusion of links, assets, or new files.
- Optional `exclude` wins even for explicitly listed files. `design/private`
  excludes that path and its descendants, not `design/private-notes.md`.
- `storage` defaults to `adjacent`. Changing the setting doesn't
  [move the files](#move-review-storage).

Stop and reopen clients and servers after changes. Running sessions won't
adopt new settings. Check `doct workspace . list` before inviting reviewers.

### Project file and filesystem limits

Exclusions and name collisions compare whole path components using Unicode
canonical decomposition, simple case folding, and NFC recomposition.
Composed and decomposed accents match even on filesystems that distinguish
them. Stored path spelling, IDs, document bytes, and offsets don't change.
Keep identities unique.

- Use strict UTF-8 JSON up to 1 MiB, with 1–256 documents and up to
  256 exclusions. No duplicate or unknown keys or `null`. A document ID
  is case-sensitive, at most 128 bytes, using `[A-Za-z0-9_][A-Za-z0-9_.-]*`.
  doct won't rewrite an incompatible existing ID.
- Use `.md`, `.markdown`, `.htm`, or `.html` files with portable relative
  paths and `/` separators. Allow up to 32 components, 1,024 UTF-8 bytes
  per path, 255 per component, and 245 for the document basename.
- Avoid hidden or empty components, `.` or `..`, backslashes, brackets,
  wildcards, control characters, Unicode direction controls, line or
  paragraph separators, [reserved names](sharing.md#archive-and-review-limits),
  and `.doct.json` or `.doct.txn` suffixes. Don't use one name as both
  file and directory. `doct.workspace.json` is reserved at the root.
- Each UTF-8 source and each review must fit in 16 MiB, including after
  a write. Each review can contain at most [32,768 array entries in total](sharing.md#archive-and-review-limits),
  including nested history. Use regular files, not symlinks, hard links,
  or devices.
- Use a trusted local filesystem with directory locking, atomic replacement, exclusive rename and directory sync. Checking exact file names requires Linux with `/proc/self/fd` available or macOS with `F_GETPATH`. Use the actual spelling on disk. Avoid symlinks even in ancestors of the root and private files; use physical paths such as `/private/tmp` rather than the `/tmp` alias on macOS.

## Choose who can read and write

To share beyond loopback, use [direct HTTPS on a dedicated trusted host](sharing.md#invite-reviewers-over-https).
Only documents both included in the project and authorized in the **private
access file** are visible. Use exact [workspace document IDs](#choose-the-documents)
of at most 128 bytes, never wildcards.

- **People:** Give each user a [role](sharing.md#set-up-access) and a
  nonempty `documents` array of distinct IDs. A single-file user entry
  without that list won't start a workspace. Only an editor with explicit
  `source_write: true` can accept an exact proposal over HTTPS. **This
  applies to every ID on that user's list**, including their own proposals.
  Open HTTP can't accept. Local file writers can still change the files.
- **Agents:** Give each agent separate per-document `grants` and a unique
  token. Agents use bearer credentials only, not browser login.

Keep [access file permissions and credentials](sharing.md#set-up-access)
private. Never put a token in a label, path, link, command argument, project
setting, or message. Use regular files for access, certificate chain, and key.
No hard links or symlinks, even symlinks in parent directories. The chain
and key are limited to 16 MiB each.

### Serve the sample over HTTPS

Use the `plan` and `design` IDs from [the sample project](#try-two-reviews).
In Bash with OpenSSL and `jq`, create a private file outside the project.
Don't enable shell tracing. Jo can manage both discussions but can't accept
proposals. Sam can read the plan and propose on the design.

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

Provision a trusted certificate chain and key at the paths below, or
substitute your own paths. Replace `review.example.org` with your host:

```sh
doct workspace . serve --addr review.example.org:8443 \
  --access "$private/access.json" --cert "$private/chain.pem" --key "$private/key.pem"
```

Send the printed origin and [workspace sign-in instructions](#join-a-protected-workspace).
Deliver each token privately, separately from the URL. Have Jo check that
both documents appear. See the [workspace HTTP API](../reference/http-api.md#workspace-http-api)
for direct requests.

### Access changes and limits

To change policy, stop the server with Ctrl-C, update the private file,
and restart. Detected changes invalidate sessions, including idle streams.
Reconnect and inspect the target again. A single unavailable review doesn't
prevent signing out. Revocation can't recall copies already read.

The name used for a workspace action, whether human or agent, must fit in
4,096 UTF-8 bytes. The same limit applies to new assignees and request
recipients so they can use the inbox. doct rejects longer values rather
than shortening them. This workspace limit doesn't change single-file review.

## Connect an agent

Configure your [stdio MCP client](../reference/mcp.md#connect-an-mcp-client)
to launch doct with an explicit comma-separated `--allow` list of 1–256
distinct exact IDs without spaces. The default role is `reader`. Choose one
launch:

- **Local:** `reader`, `commenter`, or `editor`. A commenter can report
  feedback addressed (`address`) and suggest edits.
  An editor can also moderate and **apply edits** to allowed documents.
  Don't grant this to an untrusted agent. To read only the sample design:

  ```sh
  doct workspace . mcp --as sam --allow "$design"
  ```

- **Remote:** Use an HTTPS **agent** account matching `--as` with at
  least one readable allowed review. The launch role caps each current
  document grant: `reader`, `commenter` (comment, reply, report feedback
  addressed with `address`, and answer requests addressed to the agent),
  or `proposer` (also suggest). Supply Sam's verified
  `DOCT_ORIGIN` and private `DOCT_TOKEN` in the MCP server's environment,
  not a human's sign-in or settings left over from another shell. Pass
  the actual `plan` and `design` IDs from the sample:

  ```sh
  doct workspace "$DOCT_ORIGIN" mcp --as sam --role proposer --allow "$plan,$design"
  ```

The first [address report](../reference/review-commands.md#report-addressed-feedback)
requires at least review format 7 for that document. Upgrade all readers and writers
to doct v0.20.0 or later before granting comment access. No remote agent can
assign, request, moderate, decide proposals, or write source. No MCP tool
can purge or change personal settings.

### Workspace MCP tools

- `tree`, `workspace_search` and `workspace_inbox` return the [workspace results](#find-open-work) within the intersection of project, grants and launch list. Search takes optional `query`, `author`, `assignee`, `status` and `offset`; inbox uses the fixed handle and optional `offset`.
- Add `document_id` to every [per-review tool](../reference/mcp.md#connect-an-mcp-client). `tools/list` gives eligible IDs for each tool. In the remote example `read` covers both reviews but `suggest` only the design. A direct call still checks access. No tool can supply another path, origin, account or grant.
- For `link`, supply only `document_id` for the document, or add `thread_id`, message `id`, or `revision`, `start` and `end` together. For `follow`, supply `document_id` and `fragment`. Poll `changes` for the same document; use CLI `watch` for a stream.

## Move review storage

Keep `adjacent` for compatibility unless you want all reviews together
under `.doct/reviews/`. **Coordinate with everyone using the project.**
Older versions and all single-file commands still look for `PATH.doct.json`.
They can start a competing review or omit the discussion you meant to
share. Never run `init` to replace a project review.

Moving a review doesn't move [private Markdown checkpoints](revision-history.md).
Before moving or renaming an adjacent Markdown pair, run `doct history PATH`
at the original location. Record the directory and preserve wanted versions.
Workspace commands don't expose checkpoints. Editing or inspecting source
history requires the real Markdown path and an adjacent review.

[Conversational reviews](../integrations/agent-hosts.md) require v0.10.0
or later and one local Markdown file. `doct present FILE` can initialize a
competing adjacent review. Move the review back first or use `--temporary`
to review an independent source copy without its discussion. Workspace
comments post immediately. Workspace MCP doesn't offer `feedback`, and
a presentation's `review_id` isn't a workspace `document_id`.

### Migrate all reviews

1. Stop writers and servers. Finish interrupted acceptances and [pending sync](offline-sync.md#recover-after-interruption) first. Bring outstanding checkouts back before moving the hub or its review. Back up sources, configuration and reviews privately, including retained history. Keep the old paths and IDs.
2. Set `"storage": "project"` in `doct.workspace.json`. This sets the intended destination; it doesn't move any data. For the sample with both included documents, run:

   ```sh
   doct workspace . migrate "$plan" --to project
   doct workspace . migrate "$design" --to project
   doct workspace . list
   ```

3. Check each expected ID and discussion before resuming. To reverse, change `storage` to `adjacent` first and run both commands with `--to adjacent`. Move back before using single-file tools such as `pack`, `export`, `purge`, `present` or a single-file server. Don't serve a partly moved project.

### What moves

Migration preserves [formats 1–8](../reference/storage.md#review-format-versions),
including submitted answers, original questions, replies, cover notes,
finish records, artifact selections, and address evidence. It doesn't
redirect a presentation's local registration. Resume and feedback require
the original binding, including the adjacent sidecar.
[Upgrade every workspace client and merge driver](../getting-started/installation.md#upgrade-a-shared-review)
to v0.21.0 or later before anyone sends a design answer.

Each move preserves the review bytes, IDs and history. The project name is `.doct/reviews/KEY.doct.json`, where `KEY` is lowercase hexadecimal SHA-256 of the exact document ID bytes, without an added newline. It's not a hash of the source or path. For example, inspect the design's file name with:

```sh
key=$(printf '%s' "$design" | openssl dgst -sha256 -r | awk '{print $1}')
printf '.doct/reviews/%s.doct.json\n' "$key"
```

### Rename a source

1. Stop writers, finish recovery, bring back outstanding checkouts, and
   preserve wanted history and backups as for [migration](#migrate-all-reviews).
2. Move the source and adjacent sidecar together. In project storage,
   move only the source.
3. Update only `path` in the project file, keeping `document_id`.
   Reopen and check the ID. Discussion links still identify the same review.
   Passage links also require unchanged source bytes.

### Use Git with either storage mode

A raw sidecar and Git history can disclose deleted text. Don't commit
credentials, transaction markers, or temporary files. Keep the project file,
sources, and intended reviews together. Check that Git includes the hidden
review directory if you intend to track it. The [`*.doct.json` merge driver](sharing.md#merge-sidecars-with-git)
applies in either location.

Finish recovery before merging. Git's temporary inputs don't identify the
checkout's recovery marker. A merged output can exceed the workspace limits.
Preserve both branches and the result, then reconcile offline or restore a
compatible backup before reopening. Don't truncate history to force a read.

## Recover a review

If a review is missing from the tree, try `doct workspace . doc "$design" threads --json` locally using its configured ID. Check the source name, exclusion rules, actual review ID, permissions, limits, storage setting and both review locations. After a project or policy change, restart. Don't initialize a fresh sidecar to repair a missing one.

| Situation | What to do |
| --- | --- |
| Only the old location exists | Check the configured destination and run `migrate ID --to project` or `--to adjacent` under `doct workspace ROOT`. |
| Move interrupted, identical valid copies | Run the same migration again. It verifies both before removing the original. A valid destination alone is already complete. Ordinary review refuses both copies, even if identical. |
| Different copies, wrong ID, unsafe path, missing or invalid data | Stop. Back up both copies privately. Restore the intended pair or reconcile the histories from a common base. Never choose by timestamp. Migration won't replace a conflict. |
| Pending acceptance | Neither migration direction can proceed. Check the journal beside the review, with `.doct.txn` in place of `.doct.json`. Resolve it in the original storage mode first. |
| Pending sync | Don't migrate, remove a marker or retry acceptance. Use [`doct sync recover WORK HUB`](offline-sync.md#recover-after-interruption) with the original files. |

### Recover an interrupted acceptance

Source publication and recording the decision are [separate writes](../reference/review-commands.md#interrupted-acceptance).
Don't delete a marker to unblock writes. These steps apply only to
acceptance, **not pending sync**.

1. Stop other writers. Preserve both files and the journal. Inspect
   `doct workspace ROOT doc ID thread THREAD_ID --json`.
2. If the intended decision is already recorded and no journal remains,
   don't repeat it. With an acceptance journal, check the current state.
   Retry only `doct workspace ROOT doc ID accept SAME_SUGGESTION_ID`
   locally, without a stale revision or guard.
3. Check the decision again. Verified recovery can finish without applying
   the change twice. If verification fails, reconcile the exact source,
   review, and journal privately.
