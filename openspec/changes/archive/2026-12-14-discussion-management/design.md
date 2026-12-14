# Design

## Context

A source revision cannot distinguish two edits of one reply. A display name cannot identify the person entitled to change it. A sidecar that can undo a deletion necessarily holds more information than a reader should receive. Separate current discussion, recovery and evidence of past actions rather than copying the stored review to every client.

## Decisions

### Identify intent before writing

Keep the document, thread and message IDs stable. Project `controls` for the thread and its messages, and content-free `trash` entries for recoverable deleted threads. A control identifies its target and current `guard`; `manage`, `undo` (action ID) and `purge` describe available actions, not grants of authority. Recheck access independently at execution. Never accept the caller's role, proof or claimed name as authorization.

Bind the opaque guard to the review identity, target, current state and action lineage. Include child messages, placement, status, assignment and proposals for a thread. A value changed and then changed back is not a reusable action. Compare the supplied intent with the latest valid review under the existing directory lock, alongside source revision checks and, on the server, the displayed live instance. Do not replace a stale guard with a freshly fetched one. Apply one transition, revalidate and publish atomically. Retain the interrupted-acceptance barrier. A conflict means inspect again, not retry. Independent updates need not invalidate unrelated message actions.

### Separate history from presentation

Keep v1 for ordinary unverified contributions until a history or ownership record is required. Upgrade in the same write; require valid v2 evidence, never an empty version bump. A v0.5.1 writer rejects the unsupported version. No read migration or downgrade path. Keep ordered records, unique action IDs and non-content evidence binding transitions to their targets and predecessors. Store private recovery and ownership information separately from public message and thread data.

A withdrawn message keeps its slot with an empty body and a deletion marker. An edited message shows the current body, modification time and editor separately from authorship. Keep earlier edit and deletion payloads privately until purge or archive redaction. Removing a highlight suppresses painting, not placement. Leave a deleted thread's ID and creation time in order and move the discussion into private recovery, without taking a second undo copy of every descendant. A pending proposal prevents deletion. A final decision can never become pending again. None of these operations changes the source, moves a suggestion or decides one.

Undo names the latest reversible action on one target and restores its previous state, not a whole-file snapshot. It is not itself reversible and does not expose an older undo stack. Restoring a thread respects earlier message deletions and purges. Recompute safe placement against the current document; explicit reattachment supersedes intentional mark removal.

### Keep authority narrow

| Caller | Read current discussion and links | Edit, withdraw and undo a message | Remove mark, delete and restore thread | Preview or confirm purge |
| --- | --- | --- | --- | --- |
| CLI or TUI on a local file | Yes | Any | Yes | Yes |
| Open loopback browser, URL CLI or TUI | Yes | Any | Yes | No |
| Protected reader | Yes | No | No | No |
| Protected commenter | Yes | Verified own only, not moderator actions | No | No |
| Protected editor | Yes | Any | Yes | No |
| Local MCP reader or commenter | Yes | No | No | No |
| Local MCP editor | Yes | Any | Yes | No |

Preserve existing contribution and suggestion permissions. A trusted path is not authentication. Anyone with open port access can moderate but does not get filesystem-owner purge powers. Protected message creation records a private keyed proof bound to the configured HTTPS authority, credential, account, document and message. Verify it on the server; equal names, legacy data, other authorities and replacement credentials do not confer ownership. Keep secrets, proofs and raw credential hashes out of projections. A local MCP handle is a launch constraint, not such a credential. Do not allow calls to change the path, identity or role, set personal defaults or escalate to purge.

### Make loss deliberate

A preview identifies one scope without disclosing retained text. Require a separate confirmation of that exact guarded scope. Drop every recovery copy for one message in a visible thread (including superseded edits) without deleting a live body, or remove a deleted thread's retained contents and descendant recovery data together. Keep ordered IDs, times, digests, final decisions and non-content transition evidence for reconciliation. Do not keep a reversible purge record. Do not change unrelated history. Warn first: this is not disk sanitization and cannot recall another copy, rewrite Git or erase a backup.

### Project, share and merge

All inspection, search by mention, refresh, links, change records and exports derive from visible state. Events invalidate snapshots rather than carrying history. Keep local defaults out of the sidecar. Message fragments encode document, thread and message IDs only; use the session base when available. Resolve after authentication, never by position or matching text.

Opt-in packages carry a validated editable sidecar with merge evidence, not retained text or the original undo capability. Active messages can keep opaque ownership tags, not credentials or keys; no such proofs appear in live views or reading copies. Record the removal of recovery data on the copy only. A standalone HTML page carries only reading data. Raw sidecar copies are different: treat them as recovery-bearing private files. Neither sharing mode redacts independently visible source, quotes, proposals or replies.

Three-way merge checks append-only, per-target evidence rooted at the common base, not the continued presence of recoverable payloads. Combine independent changes by ID, not timestamp. Reject direct rewrites, gaps, divergent target histories, thread deletion versus competing changes to the thread and mark removal versus reattachment. Preserve the stricter removal of recovery data when compatible; otherwise conflict. Never recover purged payloads from an older branch, even into private history. Validate before replacing the current side only.

## Risks / Trade-offs

A copied secret gives its holder the account's power. Only protected message ownership is credential-bound. Unsigned history lets the driver detect inconsistent transitions, not authenticate a complete, internally consistent fabrication by a trusted file writer. Git may fast-forward or choose a side without invoking the driver; manually replacing a file with a backup also bypasses it. A removed mark can remain attached without being shown. A user may lose undo by sharing a stripped copy or purging. These boundaries need explicit examples and direct-call tests as well as interface controls.
