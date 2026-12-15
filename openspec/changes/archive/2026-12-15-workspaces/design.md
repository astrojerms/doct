# Workspace design

## Start with two reviews (#49)

A reviewer wants to compare `plan/notes.md` and `design/notes.md`, not serve a checkout. Start with explicitly trusted local files, initialized once. For example, with `doct` and `jq` on the path in a new directory:

```sh
mkdir plan design
printf 'Who owns each write?\n' > plan/notes.md
printf 'One worker writes.\n' > design/notes.md
plan=$(doct init plan/notes.md --json | jq -er .document_id)
design=$(doct init design/notes.md --json | jq -er .document_id)
doct workspace . init plan/notes.md design/notes.md
doct workspace . list --json
doct workspace . doc "$plan" comment --quote 'each write' --author jo --body '@sam, see the design.'
doct workspace . inbox --as sam
doct workspace . search --query worker --json
rev=$(doct workspace . doc "$design" read --json | jq -er .revision)
ref=$(doct workspace . doc "$design" link --revision "$rev" --start 4 --end 10)
doct workspace . doc "$design" follow "$ref" --json
doct workspace . tui --author sam --link "$ref"
```

`init` creates only the project file, exclusively, after checking every named source and adjacent review. It does not initialize documents, find additional files or adopt later additions. A hand-written `doct.workspace.json` might look like this (substitute actual review IDs):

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

Only explicit workspace mode reads this file. The owner reviews it, including changes after checkout, and chooses which sources, raw HTML, discussions and quotes are safe to share. Do not run from an untrusted root. Project settings are data, never executable hooks, transport choices, authority or credentials. Neither document content nor an agent can add a path. Excluding a file doesn't redact a copy of its text already in another allowed file.

### Bounds and identity

- Strict UTF-8 JSON, at most 1 MiB; reject unknown, duplicate, malformed or null fields. Require 1–256 documents and at most 256 exclusions. Storage defaults to `adjacent`, exclusions to none. IDs are unique case-sensitive handles (`[A-Za-z0-9_][A-Za-z0-9_.-]*`) of at most 128 bytes. Reject unsupported legacy IDs rather than rewriting them. IDs name reviews, not content revisions, paths, prefixes or row positions.
- Require portable slash-separated relative names, at most 1,024 UTF-8 bytes, 32 components, 255 bytes each, 245 for a document basename to leave room for `.doct.json`. Accept `.md`, `.markdown`, `.htm` and `.html` case-insensitively. Apply portable sharing restrictions including reserved device names, trailing dots/spaces and `.doct.json`/`.doct.txn` suffixes. Reject hidden, empty, `.` or `..` components, absolute names, aliases, control characters, backslashes, wildcards (including brackets) and file/directory or case-fold collisions. A syntactically valid excluded entry needs no filesystem access even if missing.
- Filesystems can treat composed and decomposed names as the same entry. For workspace collisions and exclusions only, compare whole root-relative components using canonical decomposition, Unicode simple case folding and NFC recomposition on every platform. Keep exact path labels. Don't normalize IDs, authorization, document text, search or byte offsets. No change to ordinary archive naming rules.
- Check source and review independently at **16 MiB each**, with the sharing limit of **32,768 total array entries** per review. Apply bounds before decoding and to proposed outputs before publication, including acceptance. Never commit a change which the workspace itself cannot read. Keep existing single-file and Git contracts.

## Contain reads as well as writes (#49, #51)

Open configuration without requiring all selected stores to exist. First intersect in-memory configured IDs with exclusions and the caller's scope. Only then bind a document, read and validate the actual selected review and project its visible state through the same session logic as single-file review. A missing, invalid or substituted review is unavailable, not uninitialized. Skip it in aggregates; a local owner can diagnose the specific binding directly. Never let a broken out-of-scope file affect a result. Do not return raw local errors, directory names outside the visible tree, private ownership evidence or hidden history.

Use immutable root, project and review bindings, not a process-wide selected document. The project owns configuration and scope. A common review store owns both candidate locations, reads, writes, locks and acceptance. Use one descriptor-relative filesystem layer for all stages including migration. Walk components without following links, including root ancestors; pin the root and bound parents, compare path entries with open descriptors and revalidate at use. Reject redirection, hard-linked files, special files before blocking I/O, and access, certificate or key aliases by path or identity. Register private files before any catalog disclosure and prevent tokens appearing in labels or IDs. Recheck configuration identity and contents; a detected change requires reopen or restart. Regular editor saves to the same approved name are expected. Revalidate the new file rather than continuing to read an obsolete descriptor.

Check actual spelling on the opened descriptor without enumerating siblings, using `/proc/self/fd` on Linux or `F_GETPATH` on macOS. Refuse workspace filesystem operations where required primitives are unavailable. These checks do not sandbox a process with filesystem access or defend against an owner installing a malicious mount or racing the final check and rename. Keep authority files private outside the project. Coordinate with other file writers during moves, recovery and final publication. No repository crawler, persistent index, shell commands from data or second source copy.

## Select where discussions live (#51)

For `plan/notes.md` the default review is `plan/notes.md.doct.json`. In `project` mode use `.doct/reviews/<key>.doct.json`, where `<key>` is the 64 lowercase hex digits of SHA-256 over the exact document ID bytes, **not** the source digest or a path. This keeps names fixed length, separate even on case-insensitive volumes. Verify the ID inside the file. Store the acceptance journal beside the selected review with `.doct.txn` instead of `.doct.json`. Reserve `.doct` for internal storage, never inclusion.

Stop writers, finish interrupted acceptances, back up privately, edit `storage` to the destination, then migrate **each** included ID. The destination must match the setting. For example, after setting `project`:

```sh
doct workspace . migrate "$plan" --to project
doct workspace . migrate "$design" --to project
doct workspace . list
```

To reverse, set `adjacent` and repeat with `--to adjacent`. Do not serve a partly migrated project. Ordinary access never falls back or creates a missing review. Migration has a separate checked view of both locations:

| Selected | Other | Ordinary use | Explicit move to selected |
| --- | --- | --- | --- |
| Valid | Absent | Use selected | Already complete |
| Absent | Valid | Unavailable | Publish, verify, remove original |
| Valid | Byte-identical | Unavailable | Verify and complete removal |
| Both absent, different bytes, invalid, unsafe or wrong ID | | Unavailable | Refuse; restore or reconcile privately first |

Take independently opened, cooperating directory locks once per distinct directory, ordered by filesystem identity, including the source/adjacent directory and project directory when involved. Do not reacquire through a path-based writer. Under lock recheck configuration, source, both locations, IDs and journals. A move refuses **either** journal. Stage private exact bytes in the destination directory, sync and publish exclusively, sync the directory, recheck both copies, then remove only the unchanged original and sync its directory. A second copy after interruption is recoverable by the same command, not an invitation to write to either. Never choose by timestamp or serialize a parsed review anew.

For ordinary writes keep the existing guarded operations, exact placement and atomic per-file publication. Reject alternate journals. Stage source in its directory and review in its own directory. Recheck authority before committing; once an acceptance publishes source, finish recording the decision even if a login expires, without disclosing the result to a revoked caller. Only verified same-proposal recovery at the selected journal can finish an interruption. This is not a two-file atomic transaction.

To rename, preserve the ID, move the adjacent sidecar with the source if applicable, edit the configured path and reopen. Project reviews need no rename. The existing `*.doct.json` Git driver still applies; finish transactions before merging because Git supplies temporary paths. If a merged output exceeds workspace input limits, preserve it, reconcile in a trusted offline workflow or restore a compatible backup before reopening; don't truncate, reinitialize or overwrite it by migration. Single-file clients still look beside the source and can create a competing history. Migrate back before using them for review, purge, pack, export or external editor handoff. No workspace equivalent of those administrative or path-based actions.

## Public interfaces and authority (#49, #51)

Use `doct workspace ROOT|ORIGIN COMMAND`. An origin is a session root, not a document URL. Local-only commands are `init FILE...`, `migrate ID --to project|adjacent` and `serve` with existing listener and security options. The remaining commands are:

| Command | Contract |
| --- | --- |
| `list` | Document IDs, root-relative paths and visible total/open thread counts |
| `search [--query TEXT] [--author NAME] [--assignee NAME] [--status open|resolved] [--offset N]` | Current matches only |
| `inbox [--as HANDLE] [--offset N]` | Local/open require a handle; protected identity prevails, with empty results for a name that isn't a handle; reject invalid or conflicting overrides |
| `doc ID COMMAND ...` | Existing per-review reads, discussion, moderation, collaboration, links, changes and watch, omitting the old target argument; never `init` or `purge` |
| `tui [--author NAME] [--link FRAGMENT]` | Keyboard navigator, offline or live |
| `mcp --as HANDLE --allow ID[,ID...] [--role ROLE]` | Local or trusted HTTPS agent only, stdio, reader by default |

Use `--json` for structured queries and document operations. Every document result carries `document_id`; `path` is a relative label, never an input or returned absolute path. Keep raw source and section output exact. Require cursors to match the bound document for `changes` and CLI `watch`. Keep existing operation-specific arguments, including explicit inspected revision and guard for remote acceptance. Never replace a conflicting precondition or replay uncertain writes.

`doct workspace . serve` starts open loopback. With the existing `--access`, `--cert`, `--key` and appropriate `--addr`, use direct HTTPS. Keep the private access file distinct from the project. For example, a human `jo` with `role: "editor"` and `documents: ["plan_a", "design_b"]` can reject in either; `source_write: true` would additionally allow exact acceptance in **both**, not elsewhere. An agent `sam` with `grants: [{"document_id":"plan_a","role":"reader"},{"document_id":"design_b","role":"proposer"}]` can only propose in the design. Give each a separate random token under existing private access rules. No wildcard, missing human list or implicit project-wide upgrade. With Sam's trusted HTTPS `DOCT_ORIGIN` and `DOCT_TOKEN` supplied privately, `doct workspace "$DOCT_ORIGIN" mcp --as sam --role proposer --allow design_b` further excludes the plan.

Bound each effective workspace actor name, human or agent, to 4,096 UTF-8 bytes after attribution. A name may be repeated for every document in the tree. Apply the same limit to new assignees and request recipients so each can be queried. Reject longer values rather than truncating or changing an identity. Other fields retain their existing limits and workspace storage checks. Keep single-file rules unchanged.

| Principal within scope | Maximum powers beyond reading |
| --- | --- |
| Local CLI or TUI | Local discussion and exact acceptance |
| Open HTTP | Discussion, reversible management and rejection; no acceptance |
| Human HTTPS reader / commenter / editor | None / highlight, comment, reply, answer, suggest and manage verified own ordinary messages / additionally manage discussions, assign, request and reject; acceptance only with explicit editor opt-in |
| Local MCP reader / commenter / editor | None / comment, reply, answer and suggest / existing local editor tools including acceptance |
| HTTPS agent reader / commenter / proposer | None / comment, reply and answer / additionally suggest; never moderation, assignment, request, decision or source writing |

Answer only addressed requests. No remote or tool purge. A name, assignment, approval, mention or matching guard is not authority. MCP intersects the fixed launch set and role with current authorization per document. List the union of callable tools with the eligible `document_id` enum for each, report only effective powers and enforce again on every invocation. Use `tree`, `workspace_search` and `workspace_inbox` for aggregates; other tools require `document_id`. No model-supplied path, upstream, role, allowlist or routing identity. Pin the protected agent, instance and trusted origin. Keep bearer credentials out of URLs, logs and redirects. No agent browser login.

### Routes and refresh

- Root browser, assets and login/logout remain independent of selection. Keep existing host, same-origin JSON, HTTPS cookie, bearer and rendering protections. `GET /api/workspace` returns the tree. `POST /api/workspace` takes JSON `op` of `list`, `search` or `inbox` with applicable filters, `offset` and optional `allow` array. A supplied scope must be nonempty and can only narrow. Remote MCP supplies its launch restriction **on the server query**, never filters an unrestricted response after reading. No query text in URLs.
- Bind `GET /d/ID/api/document`, `POST /d/ID/api/threads` and `GET /d/ID/api/events` to one canonical ID. For every mutation add `document_id` to the flat action object independently of the route, instance and revision. Keep existing action fields, including `expected_document_id` where required. Verify the actual ID and authority under lock even for status changes and highlight. Check returned `document_id` and `instance` on snapshots, receipts and streams. Reject malformed requests (400), authentication failure (401), forbidden operations (403), unavailable or unauthorized IDs (404) and stale writes (409).
- Recheck scope before disclosure, on idle subscriptions and reconnect, not just when data changes. A policy change invalidates the protected server until restart; a missing review doesn't revoke a login. Refresh visible navigation panels periodically with bounded, cancellable requests, on focus and history restoration and before following an item. Discard stale responses and clear protected views and personal state on session loss. Don't transfer pending work when switching even between identical documents.

## Find the intended discussion (#50)

Apply project scope before opening each candidate. Use one current projected review at a time, not a cross-file transaction. Order by relative path UTF-8 bytes, then source hits in byte order followed by threads in creation order. Count visible threads, including detached, resolved and deliberately unmarked, with open counted separately. Never count deleted threads or search retained bodies. Search uses the existing case-insensitive literal matcher without normalization or trimming and intersects exact discussion filters. Give bounded snippets and the matching source range or thread and applicable message ID, not entire reviews. The workspace inbox groups open work by `(document_id, thread_id)` with reasons for assignment, current mention and unanswered, nonstale addressed requests. Resolution removes the row. This does not change per-review notifications or inbox.

Bound each query field to 4,096 bytes. Search and inbox accept a nonnegative row `offset` (default zero), return at most 200 rows with `has_more`, and bound allocation while matching, not after materializing all hits. Advance by rows returned. A changed review can change page boundaries; refresh rather than treating offsets as durable identities. No totals or timing-dependent error from a restricted file. A tree has at most the configured 256 entries.

The per-document `search` result lacks pagination metadata. Stop enumeration and report a limit error directing the caller to paginated workspace search if more than 200 rows would match. Do not silently truncate, collect unbounded hits or change non-workspace search.

Query results use `documents` for the tree and `matches` for search and inbox, with the unused array empty. Include `path`, `document_id` and `revision` per row. Protected queries identify the top-level `actor`; an agent's role is per document, not global. Tree entries add `threads`, `open` and the effective `actor` where applicable. Matches give `kind`, a `snippet` of at most 256 UTF-8 bytes, the target `fragment`, applicable thread/message IDs or passage coordinates and inbox `reasons` (`assignment`, `mention`, `request`). Document `link` and `follow` return `link` rather than `fragment` alongside the identified target.

Keep one row per matching discussion, with the first matching visible message where applicable. Only document IDs use handle syntax; thread and message IDs remain opaque. A legacy ID can be much longer than the snippet, and repeating it can amplify an otherwise small result. If an optional message link exceeds the fragment bound, return the identified thread instead; if the thread link itself is too large, omit that row and flag `partial: true`. Indicate partial results to the reader. Never truncate identities or apply this aggregate display rule when creating or following an explicitly chosen link.

### Portable references

Use one fragment grammar. Parameters are UTF-8 form-encoded; order is immaterial. Reject duplicate, missing, extra or malformed fields, unsupported kinds, paths, external URLs and fragments over 4,096 bytes. Always resolve within the currently chosen root or origin. A browser can append the fragment to that trusted origin for sharing.

| Fragment shape | `doc ID link` arguments | MCP `link` in addition to `document_id` |
| --- | --- | --- |
| `#document?document=D` | None | None |
| `#thread?document=D&thread=T` | `--thread T` | `thread_id` |
| `#message?document=D&thread=T&id=M` | `M` | `id` |
| `#passage?document=D&revision=REV&start=N&end=M` | `--revision REV --start N --end M` | `revision`, `start`, `end` |

`doc ID follow FRAGMENT` and MCP `follow` with `document_id` and `fragment` verify that the IDs agree and return the resolved target, never execute it. Check canonical revision and nonempty decimal half-open UTF-8 byte coordinates against exact source. Never relocate a passage link. Check discussion and message membership and visibility; a detached thread remains readable without an inferred mark. Return stale for changed passage evidence in an authorized review and unavailable for inaccessible targets. Browser and terminal offer selectable text, explicit copy/paste and deliberate follow from another discussion, not automatic activation of untrusted HTML or Markdown links.

Keep at most 32 removable bookmarks and 16 distinct recent documents per workspace and reviewer, most recently used first. Store only references, not labels, snippets, source, credentials or authority. Resolve each display anew. Separate local roots and profiles and isolate live state by origin and instance; a restart never transfers protected data. Keep protected items and drafts only in memory. Existing draft protections apply separately: never share across documents, reuse a stale selection or post on restore. Keyboard, narrow and touch navigation must preserve visible focus and target identity.

## Acceptance evidence

Use focused adversarial filesystem and policy cases with real local CLI, Git and sharing round trips. Exercise mixed grants through HTTPS, CLI, stdio MCP and idle events. In browser and local, open and protected PTY sessions follow a reference between duplicate names, bookmark, post, inspect from another client and return. Cover delayed responses during switches, denial and stale writes, loss of access while idle, and an agent proposal decided by an authorized human. Verify exact bytes and IDs and check that unrelated files, credentials and private history never appear, not just that commands succeed.
