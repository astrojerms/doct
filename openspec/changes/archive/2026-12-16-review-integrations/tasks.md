## 1. Address one local discussion

- [x] 1.1 Add `reference` and `follow`, CLI help, strict parsing, terminal-safe detail and JSON. Pin a portable example and exercise the real binary across two paths, replies, resolution, repeated quotes, reattachment, changed source, substituted review, missing or hidden thread, typed targets and malformed input.
- [x] 1.2 Add guarded local replies and explicit stdin input. Race source, review and thread changes; cover interrupted writes, bad input, multiline text, version rejection and ordinary local and URL replies. Check that integration-only options never contact a server.
- [x] 1.3 Inspect the actual token for disclosure with hostile IDs, distinctive private data, drafts, unrelated threads and image paths. Show how to choose a PR, inspect and post just that token, then resolve against an independently chosen authorized copy without running comment text.

## 2. Review in Vim

- [x] 2.1 Provide opt-in installation, discovery, discussion detail, draft, explicit reply and return to the exact source byte. Exercise Vim and Neovim headlessly and interactively, including Unicode, CRLF, tabs, repeated text, relocation, dirty buffers, lost placement and stale submissions.
- [x] 2.2 Exercise unusual filenames, unsafe command text, modelines, terminal controls, failed commands and draft privacy. Verify editor return from the terminal remains separate. Document supported buffers, trust, recovery and cleanup.

## 3. Prepare the macOS release

- [x] 3.1 Build both versioned archives, release formula and checksum list from one exact commit. Preserve both primary CI jobs, add native macOS verification and restrict final staging to successful main runs. Test wrong versions, wrong architectures, corrupt downloads and mismatched bundle evidence.
- [x] 3.2 Add native checks for direct installation and a real local Homebrew tap on Apple silicon and Intel. Cover upgrade from v0.15.0, the running version, reopening an existing review and replying, and rejection of unsupported formats without changing either file.
- [x] 3.3 Document verified installation, upgrade, Gatekeeper limitations, removal, release pinning, non-replacing publication, published verification and the next version bump. Keep the user path independent of Go, developer setup for doct and GitHub credentials.

## 4. Verify the combined change

- [x] 4.1 Update user examples, architecture and roadmap. Run strict OpenSpec validation, Go checks, CLI, editor and browser scenarios. Sync accepted specs and archive the change.
- [x] 4.2 Rehearse the GitHub exchange offline using a synthetic review and a second local copy. Verify the exact shareable text, successful resolution and stale or incorrect targets.

Live gates on [#73](https://github.com/astrojerms/doct/issues/73): on the candidate PR, post a synthetic reference through an actual GitHub comment and resolve the retrieved value on a second local copy. Record redacted evidence. Require independent review, both primary jobs, packaging and successful native rehearsals of 3.2 on both architectures on the final head.

Release gates after merge: verify the exact main run and staged artifact before tagging and attaching those bytes. Record tag, SHA, digests, public downloads and both native published install and upgrade results on #73. Do not substitute PR rehearsal results for release evidence.
