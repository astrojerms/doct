## ADDED Requirements

### Requirement: Address a workspace review explicitly from the CLI

`doct workspace ROOT|ORIGIN` SHALL offer `list`, `search`, `inbox` and `doc ID COMMAND` with human and structured results. Reuse existing review commands without a second path argument. Include `document_id` and a root-relative `path` in structured document results and aggregate entries. Check the exact ID on reads, writes, responses, cursors and watches. Never retarget, refresh a supplied guard or fall back to single-file mode.

#### Scenario: Work against one of two copies

- **WHEN** a reviewer finds a question with workspace search, runs `doc ID thread THREAD --json`, replies and inspects `doc ID changes --json` locally or against a session origin
- **THEN** the reviewer sees the same document, discussion and contribution IDs as in the selected interactive review and only that sidecar changes
- **AND** the same basename, revision and thread ID in a different review cannot satisfy an omitted, partial or wrong document selection

#### Scenario: Distinguish a complete result from a bounded page

- **WHEN** `doc ID search` or a workspace MCP per-document `search` would return more than 200 rows
- **THEN** it stops during enumeration and reports an error directing the caller to paginated workspace search rather than silently truncating the single-review result
- **AND** this workspace limit does not change `doct search PATH`

#### Scenario: Resume only the intended stream

- **WHEN** a caller uses A's cursor with `doc B changes` or `doc B watch`, or the client receives a different document or live instance while watching A
- **THEN** the command fails rather than issuing a delta against the wrong baseline, disclosing another review or silently starting again
- **AND** a valid resume on A still reports a discussion-only change once

#### Scenario: Preserve administrative boundaries

- **WHEN** someone requests initialization of a review, purge, packing, export, editor execution, project configuration changes or storage migration through a document command, session or MCP tool
- **THEN** it cannot perform that operation or interpret a returned label as a local path
- **AND** explicit local project initialization and migration remain distinct from local single-file operations

### Requirement: Limit workspace tools by launch and live scope

`doct workspace ROOT|HTTPS_ORIGIN mcp --as NAME --allow ID[,ID...] [--role ROLE]` SHALL require explicit nonempty scope and default to reader. Restrict stdio discovery and use to the intersection of allowed IDs, project, live grants and role ceiling. Offer `tree`, `workspace_search` and `workspace_inbox` for that scope. Per-document tools SHALL require `document_id` with an enum of eligible IDs per tool. Reject unexpected arguments.

#### Scenario: Discover across mixed grants

- **GIVEN** an HTTPS agent with reader on A, commenter on B, proposer on C and another grant D, launched as proposer with `--allow A,B,C`
- **WHEN** the client lists tools and inspects the tree
- **THEN** `read` offers A, B and C, `reply` only B and C, and `suggest` only C, with D absent from discovery and all aggregate queries
- **AND** lowering the launch ceiling to commenter removes `suggest` and reports no broader effective authority, while a direct attempt to suggest still fails

#### Scenario: Refuse expansion

- **WHEN** launch omits the allowlist, supplies a wildcard or empty selection, requests a remote human or editor credential, targets open HTTP or disagrees with the authenticated agent name
- **THEN** no usable workspace tool session starts
- **AND** direct calls cannot bypass a missing tool or document enum, select a path, impersonate a reviewer or recover personal history

#### Scenario: Recheck after discovery

- **WHEN** an MCP client lists tools, then a document is replaced, authorization is revoked or the upstream instance changes
- **THEN** subsequent discovery, reads and mutations cannot use stale eligibility, leak the replacement or silently switch identity
- **AND** remote MCP never follows redirects or forwards credentials to a different origin

#### Scenario: Preserve local authority without exporting it

- **WHEN** a local workspace MCP editor inspects and accepts an exact pending proposal on a permitted review
- **THEN** the guarded acceptance can succeed offline while a local reader, commenter or editor outside its allowed documents cannot do it
- **AND** no HTTPS agent can decide any proposal, moderate, write source or purge, regardless of its display name or arguments

### Requirement: Exchange workspace destinations across clients

CLI `doc ID link` and workspace MCP `link` SHALL produce a document, thread, visible message or exact passage reference. CLI `doc ID follow FRAGMENT` and workspace MCP `follow` SHALL resolve the same fragments as interactive clients, returning the authorized current target identity and applicable revision, coordinates or discussion IDs without launching a viewer. Both operations require the explicit authorized document ID and current visible evidence.

#### Scenario: Exchange a precise destination

- **WHEN** an agent builds a link for the second occurrence of a phrase using its inspected revision and byte range and a reviewer follows the same fragment from CLI or TUI
- **THEN** both identify the same document and occurrence and the link can also be used at the workspace browser root
- **AND** changing the addressed document, mixing selector kinds, using a stale revision or supplying a withdrawn message cannot resolve an alternate target
