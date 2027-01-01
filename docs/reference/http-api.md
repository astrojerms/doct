# HTTP API

Use the origin printed by doct, including the port. The API serves a live
review, not a directory of files. Choose the route for the process you
connected to:

| Process | Snapshot | Immediate write | Other operations |
| --- | --- | --- | --- |
| `doct serve PATH` | `GET /api/document` | `POST /api/threads` | [Events](#events), [presence](#live-presence), and [protected login](#access-boundary) |
| `doct demo`, open `doct present` or `doct resume` | `GET /api/document` | `POST /api/threads` with `instance`, no `init` | Events, presence, and [batch submission or finish](#presentation-api) |
| Protected `doct present` or `doct resume` | `GET /api/document` | None | Events, presence, human login, and [authorized batch submission or finish](#presentation-api) |
| `doct workspace ROOT serve` | `GET /d/ID/api/document` | `POST /d/ID/api/threads` with `instance` and `document_id`, no `init` | Per-document events and presence, protected login, and [workspace queries](#workspace-http-api) |

## Live review

Open HTTP is **unauthenticated and loopback only**. Anyone who can reach the
port can read and moderate the discussion under any name. Don't forward the
port. For a shared network, use [protected HTTPS](#access-boundary).

Send a single UTF-8 JSON object with `Content-Type: application/json` for
POST requests. The limit is 1 MiB, except for [presence](#live-presence)
(4,096 bytes). Use only the fields for that operation. Keep credentials,
reviewer filters, and document paths out of URLs. Protected sessions,
presentations, workspaces, and presence reject query strings.

### Read a snapshot

With the [sample browser review](../guides/browser.md#live-browser-review)
running on the default port, run this in a second terminal:

```sh
curl -sS -H 'Doct-View: source' -H 'Doct-Work: 1' -H 'Doct-Questions: 1' \
  -H 'Doct-Technical-Artifacts: 1' http://127.0.0.1:7331/api/document
```

Replace the origin if doct printed a different one. A file without a review
returns `document_id: ""` and `threads: []`. Reading doesn't initialize it.

`GET /api/document` returns these fields in both views:

| Field | Meaning |
| --- | --- |
| `path` | Basename for one file, root-relative path in a workspace. Not a path to open on the client. |
| `markdown`, `revision` | Exact UTF-8 source, even for HTML, and `sha256:` followed by the lowercase SHA-256 digest of those bytes. Replies don't change the revision. |
| `document_id` | Review identity across source edits. An empty string means no review yet. |
| `instance` | Opaque value for this listener and, on HTTPS, this credential or browser login. Changes on restart. Not a credential. |
| `threads` | Visible [thread data](cli.md#json-for-scripts), including current `location` and per-target `controls`. The first control belongs to the whole thread. |
| `trash` | When available, controls for deleted threads without their contents. |
| `artifacts` | When available, the [artifact inventory](../integrations/agents.md#ask-about-an-artifact), including source ranges and evidence for referenced, granted images. |
| `actor` | On HTTPS, authenticated `name` and `role`, plus `agent` or `source_write` when applicable. |
| `presentation` | Only on a [presentation listener](#presentation-api). |
| `work` | [Remaining work](review-commands.md#remaining-work). Included by default in the rendered view and on request in the source view. |
| `question_scan`, `questions` | [Scan state and definitions](cli.md#design-questions) for this revision, without `answered` or a separate `answers` array. Rendered view by default, source view on request. |

No response includes a [review pass](../guides/revision-history.md#review-since-your-last-pass),
private history, or earlier source. Browser passes stay in the page.

Choose the view by request header:

- **Default:** Includes rendered `html` when present and `comment_html`
  keyed by visible, non-withdrawn message ID. The server renders each current
  Markdown `body` for display. Edit `body`, not the markup. You can't select
  source from a rendered reply. `headings` indexes the current source,
  including on article refreshes and in workspaces. Each heading has a
  `start` byte offset, a `level` from 1 to 6, and a `label` array of
  `[start, end)` UTF-8 byte ranges, one per label line. `[]` means no
  headings. `null` means the source exceeds 256 KiB or 4,096 lines and
  contains a possible heading marker (`#`, `=`, or `-`).
- **`Doct-View: source`:** Omits `html`, `headings`, `comment_html`, `summary`, `inbox`,
  `notifications`, and the presentation's `submission_key`. This applies even
  with `Doct-Reviewer`. Missing groups **don't mean there's no open work**.
  The source, visible discussion, and artifact evidence remain available
  without inline image bytes.
  To include `work`, send exactly one `Doct-Work: 1` header. This also
  applies to presentations and `GET /d/ID/api/document` in a workspace.
  Without that opt-in, the source view omits `work` so that v0.19 clients
  can still read v1–v6 reviews. Older listeners can ignore the header.
  Only `work: []` indicates an empty work list.
  To request the question inventory, send exactly one `Doct-Questions: 1`
  header, independently of `Doct-Work: 1`. Use it again on refresh and
  preflight, including for workspace documents. Neither header adds
  `headings` or `summary`.

**Technical artifact compatibility.** In the source view, send exactly one
`Doct-Technical-Artifacts: 1` header on each snapshot GET, including workspace
reads and refreshes. A listener that supports this version returns
`Doct-Technical-Artifacts: 1` with the snapshot. Check the response header
before interpreting the inventory. This opt-in is independent of `Doct-Work`
and `Doct-Questions`. The rendered view includes technical artifacts without
this header.

With this version, a technical fence's `artifacts` entry keeps its `code`
target and can include `format` (`d2`, `math`, `chart-csv`, `chart-json`, or
`openapi`), a `preview_reason` when the preview is unavailable, and `elements`
with typed targets and original source ranges. A missing, unsupported, or
repeated request header leaves technical fences as ordinary code without this
metadata or these members. Whole-fence targets, ranges, and placement still
apply. If a technical member discussion is visible, the source view returns
`400` instead of omitting that discussion.

An older listener can omit the response header. Verify its plain inventory
against the source and don't infer technical member targets. With exactly one
`Doct-Technical-Artifacts: 1` response header, verify the full technical
inventory against the source. Reject unsupported or repeated response headers.

**HTML artifact compatibility.** Send exactly one `Doct-HTML-Artifacts: 1`
header on each HTML snapshot GET to request whole-object evidence. Check the
matching response header before interpreting the inventory. The target has
`kind: "artifact"` and an artifact kind of `html-figure`, `html-table`, or
`html-code`, with an `id:` key derived from `data-doct-artifact`. Verify the
inventory against the exact document source. A listener cannot return visible
HTML object threads as text threads to a client that didn't opt in.
Send the same header on `/api/threads` writes affecting a whole HTML object,
including restoring a deleted object thread. Text-only actions don't require it.

**Answer compatibility.** If your client understands design answers, send
exactly one `Doct-Questions: 1` header on every snapshot GET, including
refreshes, preflight checks, and workspace reads. A rendered response
includes the question inventory even when reusing an article. If any
answer is visible, a missing, repeated, or incorrect header returns `400`
instead of a rendered snapshot. This applies even to stale answers after
the last question was removed. In an older browser tab, copy any private
drafts, then reload the page. If no answers are visible, the rendered view
doesn't require the header.

Without `Doct-Questions: 1`, the source view omits the inventory,
**not** the evidence for visible answers. In either view, check
`threads[].messages[0].answer` with the same thread's `original_quote` and
`answer_selection` (reviewed `revision`, `start`, `end`, and `stale`).
Withdrawal removes both `answer` and `answer_selection`.

Verify the binding, revision, full inventory, and answer evidence against
the source and visible threads. An older listener might omit both inventory
fields. Ordinary review can continue, but don't infer an empty list, reuse
an earlier scan, or construct answers from rendered content.

The default view includes [summary and notification groups](review-commands.md#summary-and-notifications)
and an `inbox` of open thread IDs matching assignments or mentions. To select
personal results on open HTTP, send one `Doct-Reviewer` header with a handle.
HTTPS always uses the authenticated name. An unusable handle yields empty
personal lists.

To reuse an article, keep the `Doct-Article` response header with the rendered
article and send it back in **one** `Doct-Article` request header. An exact
match on `instance`, `document_id`, `path`, and `revision` skips rendering
and omits `html` and its images. You still get a fresh, authorized `200`
snapshot, including discussion, controls, and personal results. The header
isn't a credential. Workspace and source views don't use it.

### Post an immediate change

`POST /api/threads` applies one operation immediately, even during a
presentation. To send a private draft queue together instead, use
[`POST /api/review`](#presentation-api).
No operation on `/api/threads` accepts `answer`, even `comment` or
`approve`. A comment quoting a question doesn't answer it.

1. Read the snapshot. Inspect the source and the target of the change.
2. Send `op`, `revision`, and `instance` from that view, plus the applicable
   fields below. In a [workspace](#workspace-http-api), also send `document_id`.
3. On success, check `document_id`, `revision`, and the affected visible
   `thread`, if any. A deletion can succeed without a visible thread. Refresh
   to get current controls. If the response is lost, **inspect the review or
   trash before retrying**. An ordinary retry can duplicate a message.

For example, for the exact source `Use one database per worker.` in a new
open review, send this JSON to `POST /api/threads`. Replace `REVISION` and
`INSTANCE` with the inspected values. Use `""` for `expected_document_id`
only if the snapshot actually returned an empty ID.

```json
{
  "op": "comment",
  "revision": "REVISION",
  "instance": "INSTANCE",
  "expected_document_id": "",
  "author": "Ada",
  "start": 4,
  "quote": "one database",
  "body": "Who coordinates writes?"
}
```

**Answer compatibility.** If your client understands `answer` and
`answer_selection`, send exactly one `Doct-Questions: 1` header on each
immediate POST, even if you sent it on the snapshot request. This includes
presentations and `POST /d/ID/api/threads` in a workspace. The server
requires it for any operation on a thread opened by a design answer,
including replies, proposal decisions, and undo after withdrawal or
deletion. A missing, repeated, or incorrect header on such a request
returns `400` without changing either file. This prevents older clients
from treating the explanation as the entire answer. Other threads don't
require the header. It grants no permissions.

**Session check.** Always send `instance`. Only ordinary open, single-file
`serve` accepts its omission for `init`, `highlight`, text `comment`, `reply`,
`resolve`, `reopen`, or `reattach`. A replacement listener can serve identical
bytes at the same address.

**Review check.** For `comment` and `reply`, send the displayed `document_id`
as `expected_document_id`. The server checks it under lock, even before
initialization. A replacement review can reuse a thread ID and source
revision. Omitting this check is allowed only for a text `comment` or `reply`
among message posts. It's required for an artifact `comment` and all
[collaboration operations](#collaboration-operations). A non-string value,
`null`, or this field on any other operation returns `400`.

### Basic operations

On open HTTP, include a nonblank `author` for `highlight`, `comment`, and
`reply`. On HTTPS, the server supplies the authenticated author. Use a
nonblank `body` for messages.

| `op` | Operation fields | Result |
| --- | --- | --- |
| `init` | None | Initialize or keep the review. Single-file `serve` only. |
| `highlight` | `quote`, optionally `start` | Create a text thread without a message. |
| `comment` on text | `quote`, optionally `start`, plus `body` and recommended `expected_document_id` | Start a text discussion. |
| `comment` on an artifact | `target`, `body`, `expected_document_id` | Start a discussion about the selected object, member, or region. |
| `reply` | Thread `id`, `body`, and recommended `expected_document_id` | Append to an open discussion. Immediate HTTP replies don't take `guard`. |
| `resolve`, `reopen` | Thread `id` | Set status without deciding proposals. |
| `reattach` | Text thread `id`, `quote`, optionally `start` | Replace the selection and restore the mark, keeping the original quote and discussion. |

Select a nonempty exact `quote` in the source, including syntax and line
endings. `start` is a zero-based UTF-8 **byte** offset, required if the quote
occurs more than once. The first highlight or comment can initialize a review.

An immediate artifact `comment` takes a [structured target](../integrations/agents.md#ask-about-an-artifact)
**instead of** `quote`, `start`, or `id`. No other immediate action accepts
`target`. The server checks authority, review identity, source, and selection
under lock before deriving the anchor. Even on loopback, both `instance` and
`expected_document_id` are required. A [batch item](#presentation-api) uses
a different shape.

### Discussion management

Send `id` and `guard` from the **same target's control**, in addition to
`op`, `revision`, and `instance`. Use `thread.controls` for visible targets
and `trash` for a deleted thread. Don't send an author or selection.

| `op` | Target | Additional field |
| --- | --- | --- |
| `edit` | Ordinary message | `body` with the new nonblank text |
| `delete` | Ordinary message | None. Withdraws the body and any design answer, not the replies. |
| `unhighlight` | Thread | None. Keeps the discussion. |
| `delete-thread` | Thread with no pending proposals | None. Hides the discussion. |
| `undo` | Message or thread | `undo` with that control's action ID |

A guard is a precondition, not permission. You can't individually edit or
withdraw a review request or response. No HTTP operation purges retained
content. See [discussion recovery](../guides/discussions.md#manage-a-discussion).

### Collaboration operations

Send `op`, `revision`, `instance`, `expected_document_id`, the target `id`,
and the **whole-thread** `guard` from `thread.controls[0].guard`. Use this
guard even when `id` names a request or suggestion. On open HTTP, include
a nonblank `author` for `request`, `complete`, `approve`, `suggest`, and
`address`. On HTTPS, the server supplies the author.

| `op` | `id` | Additional fields |
| --- | --- | --- |
| `assign`, `unassign` | Thread | `assignee` for `assign` only |
| `request` | Text thread | `assignee` (recipient), `body` (question) |
| `complete`, `approve` | Request message | `body` (evidence). The addressed reviewer must use the requested revision. |
| `suggest` | Open, attached text thread | `replacement` with the complete new Markdown. `""` proposes deletion. |
| `accept`, `reject` | Suggestion | None. Don't submit replacement text or a patch. |
| `address` | Open thread | `message_id` (earlier comment, ordinary reply, or request), nonblank `body` (evidence), and optionally one link: `suggestion_id` or both `start` and `end`. |

`address` [reports feedback addressed](review-commands.md#report-addressed-feedback)
and requires at least review format 7. It doesn't resolve, answer, or
decide anything. Commenters and agent grants that can reply can also address.
Use a nonblank `suggestion_id` from the same thread or a range of UTF-8
byte offsets on the current revision. Both endpoints must fall on character
boundaries, with `0 ≤ start ≤ end ≤ source length`. Send `start: 0` explicitly
for a range at the beginning. Omit unused fields. An empty `suggestion_id`,
conflicting links, or unknown fields return `400`, a stale revision or guard
returns `409`, and a reader gets `403`.

Approval doesn't apply an edit. Only `accept` can change the source, and
only a named HTTPS human editor with explicit `source_write: true` can use
it. The proposal must still match the exact reviewed revision and the thread's
current range. See [proposals and decisions](review-commands.md#proposals-and-decisions).

### Events

`GET /api/events` returns a `text/event-stream` with `data: changed` on
connection and on changes to the source or review, including external saves.
Heartbeats can also trigger a refresh. Fetch a fresh snapshot after an event
or reconnect. Events aren't a durable log and don't identify individual edits.
On a presentation, a host phase or cursor change or activity expiry also
signals a refresh. Individual host heartbeats don't. Never treat a refresh
as a submission, receipt, or answer.
Workspace events [carry JSON instead](#workspace-http-api).

## Access boundary

Use [direct HTTPS and a private access file](../guides/sharing.md#invite-reviewers-over-https)
for protected sessions, even on loopback. The host must match the certificate.
The server checks the request authority and browser origin, not forwarded
headers. Host and origin checks and a restrictive content security policy
also apply on open HTTP. They don't protect an open port from local programs.

- **CLI, terminal, and remote MCP:** Send `Authorization: Bearer TOKEN` only
  to the configured HTTPS origin, including for events. Never combine a bearer
  header and a browser session cookie.
- **Human browser login:** `POST /api/login` with same-origin JSON containing
  `token` returns `name` and `role` and sets an opaque, host-only `Secure`,
  `HttpOnly`, `SameSite=Strict` cookie. It identifies an in-memory session, not
  the token. Don't retain the token. Cookie-based POSTs require the same origin.
  Sessions last up to 12 hours, with at most 32 active logins per user.
- **Browser logout:** `POST /api/logout` with same-origin JSON revokes the
  cookie's session and closes its streams. Send `instance` to avoid signing
  out a replacement login; the field is optional. Success returns `{}`.
  A temporarily unavailable source doesn't prevent human login or logout.

The following actions apply to ordinary protected reviews. A [protected
presentation](#presentation-api) has separate, narrower permissions.

| Identity | Allowed actions within the selected review |
| --- | --- |
| Human reader | Read, follow events, and opt into presence. |
| Human commenter | Reader actions, plus highlight, comment, reply, report feedback addressed (`address`), answer addressed requests, suggest, and manage verified own ordinary messages and undo own permitted actions. |
| Human editor | Commenter actions, plus initialize where supported, resolve, reopen, reattach, assign, unassign, request, reject, and moderate ordinary messages and threads. Acceptance requires separate source-write permission. |
| Bearer agent | All grants can read and follow changes. A `commenter` can also comment, reply, report feedback addressed (`address`), and answer addressed requests. A `proposer` can additionally suggest. No browser login, presence, moderation, or source writes. |

Protected ownership depends on the credential, account, HTTPS authority,
document, and message, not a matching display name. No ownership proof appears
in a snapshot. An editor can moderate ordinary messages, including agent
contributions, without that proof. Filesystem writers aren't bound by HTTP
permissions.

[Agent grants](../guides/sharing.md#give-an-agent-access) apply to specific
initialized review IDs, not paths. A single-file listener checks the grant
at startup and again at use. The server rechecks access before disclosure,
under lock for writes, and on idle streams. A detected access file change
revokes protected access until restart. Restart, expiry, logout, or login
replacement invalidates old browser sessions and streams. Discard protected
views and drafts when a login is lost or replaced.

## Live presence

`POST /api/presence` lets a [human reviewer opt in](../guides/offline-sync.md#see-whos-here)
before seeing who else joined this document. Requests have a 4,096-byte
limit. Send `op`, the displayed `instance`, and `document_id` (even `""`
before initialization). Don't send a source revision.

| `op` | Additional fields | Success fields in addition to `instance` and `document_id` |
| --- | --- | --- |
| `join` on open HTTP | `name` | `lease`, `participants` |
| `join` on HTTPS | `expected_actor` copied from the snapshot. The login determines identity. | `lease`, `participants` |
| `refresh` | This client's `lease` only | `lease`, `participants` |
| `leave` | This client's `lease` only | None |

Names must be 1–256 UTF-8 bytes, with no surrounding whitespace, control
characters, bidirectional controls, or line or paragraph separators. Each
participant has only `name` and `self`. Open entries represent unverified
clients; protected entries represent distinct accounts. A new join at capacity
(128 active leases per document) returns `429` without affecting reviews.

Keep the lease private and in memory, separate even between tabs with the
same login. Refresh on a timer, not user input. A lease expires after 60
seconds without successful contact. A departed, expired, or revoked lease
can't renew. Ordinary saves preserve participation; first initialization,
listener or review replacement, and access loss don't. Never transfer consent
to another opening, document, or identity.

An unavailable list isn't an empty one. Don't cache or truncate lists or save
attendance in personal or shared files. Presence doesn't mutate the review,
trigger events, or appear in snapshots or deliveries. Changes shouldn't reload
the document, move focus, or advance unread state.

## Presentation API

Only `demo`, `present`, and `resume` expose `POST /api/review`. By default
they use open loopback without authenticated attribution. `present` and
`resume` can instead [serve a protected presentation](../guides/phone-review.md).
Neither mode exposes source writes, session administration, or feedback
polling through HTTP.

The rendered snapshot adds `presentation` with `review_id`, `title`,
presenter `author`, `finished`, and `cursor` (zero before the first delivery).
With `--host-activity DIR`, snapshots that include `presentation` also
include [the current `host` object](presentations.md#live-client-wire).
There's no HTTP setter. Only the rendered browser view includes
`submission_key`. The absolute path stays in local readiness output.
In open presentations, every `POST /api/threads` requires `instance`;
`init` is forbidden. Those operations take effect independently of batches
and finish. Protected presentations don't permit immediate thread changes.

Protected presentations admit human credentials only, using the browser
session cookie or an HTTPS bearer header. Protected POSTs require the exact
configured browser origin even with a bearer header. Readers can view the
original source and published discussion. Commenters can also send batches,
and those with `review_finish` can finish. The server uses the signed-in
human's name; a different `author` can't override it.

The protected rendered browser view includes `view.actor` and
`view.presentation.can_finish`. Its opaque `view.presentation.reviewer_id`
binds draft recovery to the same review, credential, and HTTPS authority.
It isn't a credential. A successful protected browser login, a document
read authenticated by cookie, and a matching browser presence `join` or
`refresh` return the same identifier in `Doct-Reviewer-ID`, even when
the document is unavailable. Those responses also include `Doct-Listener`,
an opaque identifier that changes on restart, and `Doct-Login-Order`,
a positive decimal number that increases with each successful browser
login on that listener. Reads and presence report the order of the login
that authorized the request. If presence detects an unavailable document,
the browser hides editable work until a full document read confirms the
same login and presentation.

The browser discards an unconfirmed send if another tab reports a different
reviewer who signed in after the login that prepared the send. Compare login
orders only within the original listener. Each authenticated response can
identify a resumed listener. A different reviewer on any such listener
invalidates the send, even if the notice arrives after another restart or
restore. The original tab tracks up to 16 verified resumes per send. On
the next one, it clears the memory-only copy rather than forgetting a
verified listener. It also keeps up to eight unverified listener IDs as
hints until an authenticated response identifies one.

With Web Locks, same-origin sign-ins and sign-outs take turns changing the
session cookie. Signing out waits for a sign-in already sent and cancels
earlier queued sign-ins that observe the logout marker in shared storage.
A sign-in notice doesn't cancel another tab's queued sign-in. A logout
marker signals a request, not proof that the server revoked the session.
A changed `instance` still prevents signing out a replacement login.
Without Web Locks, overlapping responses can install cookies out of order.
A tab can miss an intervening account
change if a notice is lost, the listener was never verified, or a sign-in
bypasses this coordination. Neither notices nor these headers grant access.
Restoring a send still requires a matching authorized snapshot. Source-only
and bearer responses omit all three headers. The protected source-only
projection also omits `presentation`.

For the complete [JSON request and receipt fields](presentations.md#live-client-wire):

1. Bind one send or finish to a fresh `submission_id` before transmission.
   A send can mix `comments`, `replies`, and a permanent `note`. Include
   [design answers](presentations.md#submit-a-design-answer) only in
   `comments`, once per eligible question. Each reply
   requires an explicit combined `index`, `thread_id`, whole-thread `guard`,
   and `body`. All targets must pass together against the pre-send snapshot.
2. Check the [entire receipt](presentations.md#confirm-the-result), including
   ordered `thread_ids` for comments and `reply_ids` only for replies.
   Keep an uncertain intent frozen. Don't follow redirects or retry automatically.
3. An authorized identical retry returns the original delivery result.
   After a deliberate rebind to a trusted `resume` of that presentation
   or explicit reauthentication as the same principal, use the new live
   `instance` with the same intent and ID. The receipt must name that new
   instance. Protected reconciliation requires the same credential and
   HTTPS authority and current permission for the original operation.
   This guarantee doesn't extend to `POST /api/threads`.

The open terminal preflights and posts JSON on **one connection per attempt**.
The browser can't pin a connection. It pins `presentation.submission_key`
from the first trusted rendered snapshot and seals the same JSON with Web
Crypto. It sends `application/octet-stream` (at most 1 MiB plus 93 bytes)
with no plaintext fallback. Both forms use the same access and validation
checks. An unreadable envelope returns `409` without a receipt or evidence
about an earlier attempt.

For the same listener the browser retries the exact sealed bytes, saved
only in memory unless the reviewer enabled [local recovery](configuration.md#presentation-draft-recovery).
After explicit recovery on a new listener it seals for the new trusted key.
A refresh can't switch keys. Sealing protects against port reuse between
requests, not an untrusted page, access to an unlocked client, or other
traffic on the open review.

## Workspace HTTP API

A workspace has no default or shared current document. Use `/` for the
browser and the origin-level [login and logout](#access-boundary). For review
routes, replace `ID` with the canonical literal `document_id` from a query,
not a path, prefix, or escaped alternative. Unscoped document routes and
query strings aren't supported.

### Query the workspace

`GET /api/workspace` returns the current tree, equivalent to posting
`{"op":"list"}`. `POST /api/workspace` accepts these operations. An optional
nonempty `allow` array of document IDs narrows any query **before** reading
files. It can't widen the project's selection, human `documents`, or agent
`grants`.

| `op` | Additional fields | Result |
| --- | --- | --- |
| `list` | None | `documents` with counts |
| `search` | Optional `query`, `author`, `assignee`, `status` (`open` or `resolved`), `offset` | `matches` for passages or discussions |
| `inbox` | `as` on open HTTP; use the authenticated handle on HTTPS. Optional `offset`. | Open discussions matching assignment, mention, or a current unanswered request |

For example, send this body to `POST /api/workspace`:

```json
{"op":"search","query":"worker","status":"open","offset":0}
```

Results include `instance` and, on HTTPS, `actor`. Check the actor and role
**per document**. When `has_more` is true, advance `offset` by the number of
matches returned. Pages reflect current data, not a frozen index. See the
[workspace result fields, limits, and partial results](../guides/workspaces.md#find-open-work).

### Use a selected document

| Endpoint | Differences from single-file review |
| --- | --- |
| `GET /d/ID/api/document` | Exact `document_id`, relative `path`, `instance`, and per-document `actor` on HTTPS. The [source view](#read-a-snapshot) has the same omissions. No article reuse or image grants. |
| `POST /d/ID/api/threads` | **Add `document_id` matching the route** to the [immediate operation](#post-an-immediate-change). Require `revision` and `instance` even on open HTTP. Keep `expected_document_id` and all other applicable checks. No `init` or `purge`. Success identifies `document_id`, `path`, `revision`, and `instance`. |
| `POST /d/ID/api/presence` | Use [presence](#live-presence) with `document_id` matching the route. Leave on switch. There is no project-wide list. |
| `GET /d/ID/api/events` | Server-sent data events contain JSON `document_id` and `instance`. Check both before refreshing. |

Discard delayed results for another document, instance, or actor. The server
checks document identity and scope before disclosure and mutation. Losing
one document doesn't necessarily end a login or other subscriptions. After
a source rename, recording an accepted decision can finish even when access
to its response is lost.

## Errors

HTTP request failures return a JSON `error`. Don't automatically replay a
write or replace a stale guard with a newer one.

| Status | What to check |
| --- | --- |
| `400` | Check required fields, operation-specific fields, types, and selectors. |
| `401` | Authenticate again. Don't mix or reuse invalid credentials. |
| `403` | Check host, origin, role, ownership, and whether this listener allows the operation. |
| `404` | Check the route and listener mode. An unavailable or unauthorized workspace document can also return `404`. |
| `405` | Use the method in the `Allow` header. |
| `409` | Reload and inspect the session, review, revision, and target. A stale lease, changed submission, or finished presentation can also conflict. |
| `413`, `415` | Reduce the request size or correct `Content-Type`, respectively. |
| `429` | A login or presence limit was reached. Close unused sessions or wait for capacity. |
| `500`, `503` | Check availability, contention, and the current review before deciding what to do next. A failed confirmation doesn't prove the write failed. |
