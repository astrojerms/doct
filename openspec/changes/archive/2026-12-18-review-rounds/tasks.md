## 1. Keep a personal pass

- [x] 1.1 Add `doct round PATH --as HANDLE [--json | --html -o NEW]` and `--mark-reviewed GUARD` around one locked observation. Checkpoint unrecorded current source first, then store only the entry ID and bounded visible-record fingerprints per binding and exact handle. Test first use, plain Markdown without a review and later initialization, different reviewers at different revisions, case-sensitive handles, stale guards after the reviewer's own actions, interrupted marks both during checkpoint staging and after a committed checkpoint, a fresh mark after a lost entry, and refusal to replace damaged, oversized or foreign pass records until removed.
- [x] 1.2 Classify current visible records as new, changed or unchanged against the pass. Cover replies beside old decisions, edits, rejections, address evidence, and withdrawn, hidden, restored and purged discussions. Check that nothing removed is counted or reconstructed.
- [x] 1.3 Keep rounds within the existing alignment, image, history, file and record limits, with explicit limited and coarse results. Cover large rewrites, image-only and ungranted changes, and concurrent saves during computation.
- [x] 1.4 Verify that no pass, history or prior source reaches HTTP, MCP, workspaces, URLs or managed presentations. Also check that opening, sending, deciding, refreshing and exiting never create or advance one.

## 2. Describe changes inline

- [x] 2.1 Derive ordered inline edits from the existing bounded diff without changing `Diff` or `Hunk` JSON. Cover replacement, pure insertion and deletion, empty files and EOF, Unicode, CRLF, syntax-only edits and coarse fallback.
- [x] 2.2 Collect the touched sections on each side, including the preamble and repeated headings. Never treat alignment as a move or as placement evidence.
- [x] 2.3 Write the private offline round report with hashed CSP and exclusive output. Embed only the selected sides and safe IDs.

## 3. Record evidence and decisions

- [x] 3.1 Add v7 address evidence on typed replies with the target message, its state, reviewed revision and an optional same-thread proposal or exact range. Upgrade only on first use. Cover stale targets, mutually exclusive links, detached and artifact feedback, and role denial.
- [x] 3.2 Record `applied_revision` only on final acceptance, report legacy acceptances as unknown, and recover old pending journals unchanged. Compare decisions as `(status, applied_revision)` in merge, history and sync. Refuse offline introduction.
- [x] 3.3 Add `address` to the CLI and commenter-level MCP. Require explicit guards and bindings, and stamp agents from access. Keep acceptance and rejection on the existing guarded path, with no automatic rebase or resolution.

## 4. Share remaining work

- [x] 4.1 Project `work` beside the unchanged `summary` in the CLI, MCP, `doct round` and both client snapshots. Cover addressed-but-open, resolved-with-pending, stale, ambiguous, detached and unplaced items, a confidently relocated discussion that stays attached while its moved request and proposal are flagged independently, and decided context.
- [x] 4.2 Resume an agent from `work`, #91 delivery IDs and a fresh `thread`, keeping local stdio display names distinct from access-verified agents. Request another round through a guarded `request` on a still-attached passage or a presentation reply, never inferring attachment after replacement or reopening a finished presentation.

## 5. Compare and decide in both clients

- [x] 5.1 Render inline additions, changes and inert removed runs in the browser and a terminal panel. Keep the full view, original source of both sides, text labels and explicit source fallback. Keep ghost text out of selectable source.
- [x] 5.2 Navigate evidence both ways by stable IDs, and decide proposals separately with fresh guards. Cover external saves, rejecting proposals made before a writer's save and accepting only fresh ones, stale neighbors and narrow keyboard use.
- [x] 5.3 Keep live passes in memory per document, listener and reviewer. Save and restore them with encryption only on request, in a namespace separate from drafts and only for ordinary open local or loopback reviews and trusted presentations. Show lifetime, origin and missing baselines, and report image changes since a live pass as unavailable. Clear passes on any access or scope change and reserve the terminal's saved-pass tree as private storage. Never persist protected or remote grants, image bytes, guards, keys or prior bodies.

## 6. Prove the rounds and prepare delivery

- [x] 6.1 Run the real binary with two reviewers across the browser, an interactive PTY, the CLI and bound stdio MCP, covering every scenario in "Demonstrate review rounds across clients". Record executed results separately from scripted fixtures.
- [x] 6.2 Update the CLI, MCP, storage, privacy, revision-history, troubleshooting, architecture, skill and roadmap documentation. Explain who must upgrade before v7 and what passes do and don't record.
- [x] 6.3 Prepare v0.20.0 packaging with v0.19.0 as the verified upgrade baseline. Preserve all four native paths and refuse unsupported formats.
- [x] 6.4 Sync and archive the agreed specs with the completed behavior. Run strict OpenSpec validation and focused local checks.

## Verification and release gates

Record evidence on [#92](https://github.com/astrojerms/doct/issues/92). Require independent review and all seven checks on the PR head. Track separately on GitHub: the eight jobs in one attempt on the exact merged `main` push, the six staged files, immutable publication and all four public download checks. Completing this list isn't evidence of a verified release.
