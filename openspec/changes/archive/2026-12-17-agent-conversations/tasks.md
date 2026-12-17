## 1. Publish one mixed round

- [x] 1.1 Extend strict request, delivery, and receipt handling with indexed replies. Preserve v4 and v5 digest fixtures and response shapes. Test zero and missing indices, invalid order, combined bounds, blank input, reply-only, note-only, finish, and repeated targets.
- [x] 1.2 Check authority, reviewed bytes, peer-visible guards, placement, and grants against one locked snapshot. Stage only independent changes. Cover stale selections, peer changes, competing sends and finish, failed publication, and rollback without a partial upgrade.
- [x] 1.3 Validate v6 references and replay against visible, retained, and retired evidence. Cover exact and altered intent through corrections, withdrawal, purge, sharing, promotion, Git merge, and offline sync. Reject fabricated continuity and unsupported versions.
- [x] 1.4 Project current visible order into human output, JSON streams, CLI pages, and bound MCP. Compare repeated targets, redactions, changed source and image grants, correct wakeups, and unchanged permissions across real clients.

## 2. Keep draft and delivery recovery separate

- [x] 2.1 Route browser and live terminal presentation replies through private composition. Exercise a mixed preview, edit, remove, inspect, send, and separate finish by keyboard in each. Preserve ordinary drafts, immediate actions, demo, and peer-finish behavior.
- [x] 2.2 Add per-draft encrypted recovery in browser-origin storage and the private terminal profile. Exercise reopen and discard, exact scope, wrong or missing code, tampering, competing writers, unsafe storage, unsaved edits, and failed saves. Check that no plaintext, recovery key, or readable index escapes.
- [x] 2.3 Revalidate restored composition, preview items, note, and guards. Cover same-revision reattachment and changed image evidence. Exercise listener quarantine, fresh readiness, explicit recovery, and delayed callbacks.
- [x] 2.4 Freeze send and finish before transmission, saving first when enabled. Match complete receipts and checked rejections. Test preflight substitution, sealed retry, terminal connection loss, bad receipts, cursor floors, and deliberate retry after restart in each client.

## 3. Continue the task and show the next turn

- [x] 3.1 Add opt-in activity on `present` and `resume`. Validate private writer and listener bindings, bounded input, advancing beats, expiry, disconnected and manual modes, and transition notifications without feedback or presence changes.
- [x] 3.2 Add the independently restartable Python continuation host, offline document answers, and documented callback. Exercise exact task selection, bound MCP inspection and guarded writes, uncertain action reconciliation, passive input, and draining through finish. Keep existing poll and wait exercises working with mixed events.
- [x] 3.3 Show evidenced activity, disconnection, and durable finish in both clients. Notify and navigate to new visible replies without stealing focus. Check duplicate, edit, initial snapshot, own-write, reconnect, and manual fallback cases.

## 4. Prove the conversation and prepare delivery

- [x] 4.1 Run the supported host with the real binary, browser, PTY, CLI, and bound stdio MCP on one review. Demonstrate two evidence-dependent automatic rounds including a queued follow-up. Interrupt the client, listener, and worker separately, lose committed responses, and check identities, counts, unchanged source, and finish last.
- [x] 4.2 Update the skill, examples, guides, CLI, API, feedback, MCP, storage, privacy, troubleshooting, architecture, and roadmap. Explain who must upgrade before v6, the recovery limits and saved address, and exactly which host continues automatically.
- [x] 4.3 Prepare v0.19.0 packaging and installation guidance with the verified v0.18.0 upgrade baseline. Preserve all four native paths, direct and Homebrew checks, skill lifecycle, existing discussions, and refusal of unsupported formats.
- [x] 4.4 Sync and archive the agreed specs with the completed behavior. Run strict OpenSpec validation and focused local checks, including the browser and terminal journeys.

## Verification and release gates

Record actual supported-host evidence separately from scripted examples on [#91](https://github.com/astrojerms/doct/issues/91). Require independent review and all seven checks on the PR head. Track the eight jobs in one attempt on the exact merged `main` push, the six staged files, immutable publication, and all four public download checks separately on GitHub. Completing this list isn't evidence of a verified release.
