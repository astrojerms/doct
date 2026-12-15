## 1. Ask for and track a review (#47)

- [x] 1.1 Store immutable request and response messages and agent attribution in validated version 3. Exercise v1/v2 preservation, upgrade on write, invalid metadata, history, whole-thread recovery, purge and current-only projection.
- [x] 1.2 Preserve relationships and redaction through editable sharing and Git. Test mixed versions, independent additions, competing answers, forged rewrites and unchanged inputs on conflict.
- [x] 1.3 Implement targeted review operations under lock, including exact placement, required answer revision, matching handle, idempotent identical responses and conflicting concurrent outcomes.
- [x] 1.4 Derive current summaries and handle-scoped notifications. Exercise mention boundaries, assignments, participation, edits, withdrawals, hidden threads, stale outcomes, pending decisions and unchanged inbox semantics.
- [x] 1.5 Expose human and JSON CLI results and role-filtered MCP operations. Test local compatibility and remote equivalents, direct denials, target and identity overrides, stale failures and reconnect without duplicate evidence.

## 2. Restrict remote authority (#48)

- [x] 2.1 Validate separate users and document-scoped agents, unique identities and secrets, grant roles, HTTPS-only bearer use and explicit human editor source-write opt-in. Exercise old access files and invalid configurations.
- [x] 2.2 Enforce scope and role on discovery, snapshots, reads, events, tools and every mutation, including locked writes. Revoke on access file changes and require restart. Test replaced documents, invalidation, live stream closure and stale sessions.
- [x] 2.3 Exercise real TLS clients, CLI, remote stdio MCP and subscriptions. Verify launch ceilings, direct unauthorized requests, origin checks, no agent cookie login or moderation, no secret disclosure and no code execution.

## 3. Decide proposals interactively (#46)

- [x] 3.1 Check exact current placement on fresh acceptance everywhere. Bind interactive decisions to the inspected diff and target. Test moved copies, stale guards, unsafe files, concurrent decisions, exact bytes and interrupted publication recovery.
- [x] 3.2 Implement browser and terminal navigation, routing, typed questions and evidence, proposals, inline diffs, cancellation, decisions and actionable local handoff. Preserve keyboard operation and safe rendering through refresh.
- [x] 3.3 Exercise real browser and PTY clients on permitted and denied paths, including loopback, protected editors with and without opt-in, stale confirmations and local acceptance. Verify decisions and exact source through an independent client.

## 4. Integrate

- [x] 4.1 Document the provider-independent handoff, commands, schemas, role and transport exceptions, access rotation, compatibility, recovery and safe configuration examples.
- [x] 4.2 Verify the acceptance matrix across clients with focused unit and end-to-end evidence. Validate strict OpenSpec, sync and archive accepted behavior and run project checks.

Before merge, require independent review and both CI jobs on the published head.
