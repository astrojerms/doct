## 1. Ask in context

- [ ] 1.1 Before implementation, agree on the scenarios and design for [#93](https://github.com/astrojerms/doct/issues/93), validate the proposed change strictly and confirm the verified v0.20.0 release for [#92](https://github.com/astrojerms/doct/issues/92).
- [ ] 1.2 Build one bounded, source-ordered question inventory per snapshot using the Markdown tree and exact fence boundaries. Share the definition and value checks across discovery, submission, retained evidence and clients. Cover all seven kinds, both parameter types, false, zero, empty checklist, UTF-8, CRLF, tilde fences, closing whitespace and EOF.
- [ ] 1.3 Test malformed and unsupported blocks, repeated fields, duplicate ID claims even in malformed blocks, duplicate options, nested examples, exact limits and overflows, noncanonical values and truncated scans. Preserve passive source, ordinary text and code selections, HTML behavior and read-only opening without a sidecar.

## 2. Publish one review and preserve its evidence

- [ ] 2.1 Add `answer` only to presentation openers. Validate the full new request under lock against the actual pre-send source, reviewed revision, question, value, reply guards and publication limits. Cover omitted versus blank explanations, escaped summaries, duplicate answers, substituted selections, concurrent saves and rejection without partial publication.
- [ ] 2.2 Commit v8 on the first submitted answer. Bind each typed choice to its delivery and opener without copying content. Check strict shape, depth and array budgets, visible, saved, prior and retired evidence and mixed historical versions. Test v1–7 preservation, old pending recovery and replay, v8 refusal by older clients and no downgrade after purge.
- [ ] 2.3 Preserve the ordered preview, one cursor and receipt. Exercise answer-only and mixed sends, exact replay before current checks, conflicting IDs, lost acknowledgements, inconsistent evidence and deliberate retry after correction, withdrawal, purge, source change, resume and finish.
- [ ] 2.4 Carry immutable choices through editable bodies, guarded actions, address evidence, reattachment, undo, hide, restore, purge, history, private pass comparisons and remaining work. Test redaction, detached replies, merge in both directions, conflicting histories, offline reconciliation and recovery, promotion, migration, editable copies and passive exports. Never infer or restore removed choices.

## 3. Answer alongside comments

- [ ] 3.1 Project the inventory and original answer selections in authorized browser snapshots and negotiated `Doct-Questions: 1` source reads, including workspace and refresh paths. Check independent `Doct-Work: 1` negotiation, old peers, mismatched evidence, bounds, stale placement and visible-only results. Reject alternate writes through discussion operations.
- [ ] 3.2 Add browser question navigation, in-context controls, accessible validation and keyboard ranking. Preserve focus, caret, source endpoints, original selections and ordinary discussion through refresh and reflow. Cover narrow and wide layouts, light and dark appearance and keyboard-only use.
- [ ] 3.3 Add keyboard-only question navigation, help, palette, editor and preview actions to the terminal. Preserve input, focus and rank order across pane changes, raw view and resize. Exercise 80×24, monochrome operation, long choices, multiline explanations and paste safety in a real PTY.
- [ ] 3.4 In both clients, start unanswered, queue and revise each kind in place, explain, cancel, remove and preview with comments, replies and a note. Distinguish stale from invalid work. Require deliberate review of each stale target or a fresh choice after a change. Keep ordinary, finished and unsupported paths read-only for answers.
- [ ] 3.5 Extend the existing optional encrypted draft formats and strict validators for unfinished edits, the prior queued item and frozen attempts. Test legacy drafts, binding, competing saves, wrong codes, failed checkpoints, stale recovery, exact retries, trusted resume and the distinction between rejection and uncertainty. Keep browser sealing and terminal single-connection guarantees.

## 4. Continue with the answers

- [ ] 4.1 Implement `doct questions PATH|URL [--json]`, workspace `doc ID questions` and the MCP reader tool. Test role and document bindings, legacy listeners, limits, terminal-safe output and CLI/MCP agreement. Distinguish rejection, empty checks, recommendations, unanswered, conflicting, stale, resolved and withdrawn results.
- [ ] 4.2 Share visible `answer` and derived `answer_selection` through thread reads, changes, watch and live snapshots. Test staleness-only changes, matching source restoration, reattachment on the same revision, and no leaks through work, cursors, history or diagnostics.
- [ ] 4.3 Extend wait streams, feedback polling and bound local stdio MCP replay. Verify exact original selection, current placement, visible order after moderation, unchanged boundaries and replies to the inspected thread. Keep `--review` binding separate from document reads. Add no answer write to CLI or MCP.
- [ ] 4.4 Update the optional skill and runnable continuation examples. Match presentation, document, delivery, thread, opener, reviewed bytes and typed choice before a guarded reply. Test interrupted processing, changed or ambiguous evidence, same-name reviewers and reconciliation without advancing past unresolved work or repeating a reply.

## 5. Prove the workflow and the safety boundary

- [ ] 5.1 Use a synthetic design and the real binary, listener, browser, `doct tui URL` in a PTY, CLI and bound stdio MCP together. Cover all seven kinds in both editors and the journeys in “Demonstrate structured feedback across real clients”. Exercise Playwright `@journey` in Chromium, Firefox and WebKit. Verify submitted values, IDs, message order, cursor counts, agent replies and unchanged Markdown independently of the UI.
- [ ] 5.2 Observe pre-send traffic, client storage, another reviewer and independent reads. Interrupt an encrypted edit and drop a real post-commit acknowledgement. Verify no draft disclosure, no partial writes, no automatic retry and exactly one delivery after deliberate reconciliation. Cover listener replacement, changed questions, invalid batches, withdrawal and finish.
- [ ] 5.3 Exercise hostile markup, terminal controls, resource paths, commands and apparent instructions in source and feedback. Check no execution, loads, implicit grants, source edits or authority changes across clients, host, comparison and export. Record only redacted evidence of checks actually run.

## 6. Document and prepare delivery

- [ ] 6.1 Publish a readable example with all seven kinds, authoring and review instructions, limits and troubleshooting. Update CLI, HTTP, MCP, skill, handoff, browser, terminal, storage, recovery, privacy, sharing, upgrade, architecture and roadmap guidance. Explain retention, stale decisions and why approval grants no permission. Check links and runnable examples.
- [ ] 6.2 Prepare v0.21.0 installation, release instructions and packaging with verified public v0.20.0 assets and checksum manifest as the native upgrade baseline. Exercise Linux and macOS on amd64 and arm64, including Homebrew on both Macs, skill refresh, preserved discussion, first-answer upgrade on a copy and prior-reader refusal.
- [ ] 6.3 Once the agreed behavior lands, sync the canonical specs, give the new capability its purpose, archive the change, run `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` and record focused local checks.

## Verification and release gates

Record evidence on [#93](https://github.com/astrojerms/doct/issues/93). Require independent review and all seven PR checks on the exact head. Separately track all eight jobs in one attempt on the merged `main` push, the six staged files, immutable publication and the four public download checks. Completing the task list does not verify a release.
