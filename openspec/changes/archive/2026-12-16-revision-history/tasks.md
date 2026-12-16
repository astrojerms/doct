## 1. Bind and retain local versions

- [x] 1.1 Restrict editing and history to checked local Markdown and an initialized adjacent review. Cover first use, external rename-on-save, copied pairs, replaced directories and reviews, links, aliases, special files, managed paths and project storage.
- [x] 1.2 Capture exact Markdown and referenced granted images in private, bounded, ordered checkpoints. Verify on reopen. Exercise image-only changes, no grant, unused grants, invalid content, isolation, missing or damaged storage, permissions and capacity for both sides of a change.
- [x] 1.3 Serialize source saves and restores with review writers. Preserve the outgoing version, permissions and latest review, recheck evidence before atomic replacement and record the result. Test concurrent writers, stale identity, read-only source, pending acceptance, failed publication and recovery without blind rollback.

## 2. Edit, inspect and restore

- [x] 2.1 Add keyboard source editing and comparison, explicit save, safe discard and conflict recovery. Keep message correction and external editor handoff distinct. Exercise real terminal input, paste, controls, resize, Unicode, CRLF, missing final newline, empty files and failed reload.
- [x] 2.2 Expose `checkpoint`, `history`, `show`, `compare` and `restore` with help, safe human output and JSON. Test selection from printed IDs, current disk without retention, exact source recovery, no-op saves, invalid options, unknown choices and no implicit writes.
- [x] 2.3 Preview the impact of Markdown-only restore, cancel or confirm that exact choice. Test changed file, review, entry and image evidence, concurrent discussion, deliberate retry and persistent before/after history with unchanged review and external assets.

## 3. Compare complete designs

- [x] 3.1 Compare exact prose and diagram source with readable changes and bounded work, including significant whitespace and widely divergent files. Project the same current visible discussions onto each side and distinguish moved, lost, regained and uncertain placements.
- [x] 3.2 Produce standalone passive HTML with before/after drawings, image evidence and accessible source. Check offline use, small screens, unsupported diagrams, missing and replaced images, no external requests, unsafe inputs, output collisions and absence of unrelated data.
- [x] 3.3 Exercise both historical comparison and restore preview with region evidence, including an old picture that no longer verifies the proposed placement. Confirm that unmarked, withdrawn, deleted and purged material cannot return through history.

## 4. Prove the review journey

- [x] 4.1 Use the real CLI, Linux PTY and browser to edit, reopen externally, checkpoint, compare, cancel, race an external save, inspect the conflict and deliberately restore. Verify exact Markdown, retained versions, live refresh, current discussion, submission integrity and final proposal decisions on reopening.
- [x] 4.2 Exercise open and protected sessions, agent tools, presentations, workspaces and portable copies. Verify no new source authority, private history disclosure, automatic capture or implicit grant.
- [x] 4.3 Update user examples, command reference, storage and architecture guidance. Cover first use, permission and filesystem limits, external save races, sensitive comparison copies, retention, removal and interrupted operations.
- [x] 4.4 Run focused regressions and integrated Go, CLI, browser and terminal checks. Reconcile [#71](https://github.com/astrojerms/doct/issues/71) with results, sync accepted specs, archive the change and validate OpenSpec strictly.

Require fresh independent review and both **Unit tests and static checks** and **End-to-end tests** on the published head before merge.
