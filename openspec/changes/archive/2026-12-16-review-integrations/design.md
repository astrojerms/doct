# One discussion, two entry points

## Start with access, not a link

Use a trusted local Markdown file and its initialized adjacent review. The recipient needs their own authorized copy of both, perhaps from an existing discussion package. They select the file; neither a reference nor an editor guesses a path, looks up a repository, reads project configuration or connects to a session. File owners already have access to the review. A protected reader must not be handed the underlying files just to make a link work.

```text
doct threads PATH --json
doct reference PATH THREAD_ID
doct follow PATH REF [--json]
doct reply PATH THREAD_ID --revision REV --guard TOKEN --body-stdin [--author NAME] [--json]
```

The first command is existing discovery. `reference` prints one line, not a command or a URL. Inspect the choice and destination, then paste that line as inline code in a chosen GitHub pull request, or explicitly use `gh pr comment NUMBER --repo OWNER/REPO --body-file -` with just the inspected text. Posting uses the reviewer's existing GitHub authority outside doct. Do not send a generated comment automatically or run commands copied from a PR. The recipient supplies the single token as data, separately from their own path. Never parse a whole comment as instructions.

## Name the selection, not the state of the conversation

Use `doct:v1:D:R:T` with three 64-character lowercase hex SHA-256 digests. D identifies the exact `document_id`, R is the exact Markdown revision without `sha256:`, and T binds the thread ID, original quote, stored anchor and complete typed target when present. Use an unambiguous deterministic encoding of those values, independent of sidecar formatting; freeze it with a known example. Reject malformed or noncanonical input. Hashing opaque IDs keeps arbitrary ID text out of the comment. It does not hide equality or protect predictable values from guessing. A reference is neither signed nor a secret.

Match one visible thread under D and R, never the first similar quote, a line number or a filename. Check T even if the revision matches: a reviewer can reattach to the second identical sentence without editing the file. Two regions can share the same source range. Conversely a reply, correction or resolution need not invalidate a link to the conversation. Show today's visible detail as for `thread`, not a historical message snapshot. A changed source needs a fresh reference even when the passage can be relocated locally. No implicit image grant. Keep existing message fragments and workspace navigation unchanged; neither is a revision-bound GitHub reference. Don't publish a whole-thread guard: it changes with unrelated discussion activity.

## Keep the editor on the inspected version

Provide an opt-in Vim runtime plugin, not a new meaning for the terminal's `e` or for `doct edit`. Start from the current saved file. Let the reviewer discover threads, inspect one, compose a reply and return without retyping coordinates. Retain the inspected review and target identity. Recheck the saved buffer against exact source bytes before jumping or sending. Convert attached UTF-8 byte offsets to the editor's line and byte column, accounting for line endings; refuse lossy mappings. After a save distinguish verified relocation from changed selection, ambiguous placement, disappearance or a replacement review. Don't silently switch targets or save the user's buffer.

Use argument vectors with a trusted doct binary and passive views, not shell or Ex interpolation, modelines or executable discussion text. Keep drafts out of command arguments, registers, histories and recovery files. Send only on explicit submission. `--body-stdin` reads the exact UTF-8 body; it requires the guarded local reply form. Also allow `--body TEXT` with that guard. The displayed revision covers source; the existing whole-thread guard covers the review ID, target and discussion. Check both under the ordinary write lock. Preserve drafts on rejection; inspect before retrying an uncertain result. A guard confers no permission. Ordinary replies, including URL replies, retain their existing contract. No new HTTP, MCP, workspace or source-write operation.

## Build once, verify the bytes, publish separately

Target macOS 15 on Apple silicon and Intel. Rehearse on the PR and repeat on the exact merged `main` SHA. `Package macOS` builds both architectures with pinned Go in a disposable CI checkout with a temporary matching local release tag, preserving Go's reported module version. Never create rehearsal tags in a user's repository, push tags from CI or inject a version into a different build. Generate `doct-v0.16.0-darwin-arm64.tar.gz`, `doct-v0.16.0-darwin-amd64.tar.gz`, a version-specific `doct.rb` with final release URLs and archive hashes, then `SHA256SUMS` covering all three. Stage only the expected files, never checkout data or credentials. This avoids putting an archive's future hash in its own source tree.

`Verify macOS (arm64)` and `Verify macOS (amd64)` run natively, including real Homebrew in an explicit local tap. Before publication use the candidate archives locally, keeping the release formula unchanged for publication. Exercise a prior v0.15.0 installation and review, upgrade and reopen, then try a future format and check both files. Only CI may need a pinned source install to supply the older binary. Keep **Unit tests and static checks** and **End-to-end tests**. Only after all pass on main may `Stage macOS release` stage the verified files as `doct-v0.16.0-<full main SHA>`. Pin actions by commit and keep CI read-only with respect to the repository and releases.

The publisher checks the successful main run, exact commit, artifact identity and digest, inventory, manifest and candidate version. Publish only those bytes at the release tag pinned to that commit; never replace published assets. Pin the manifest digest in the release notes. Verify actual downloads, formula and upgrades via read-only `Verify published macOS (arm64)` and `Verify published macOS (amd64)`. A rehearsal isn't a published install. For later releases advance the version and previous-release baseline, repeat the gates and replace the verified formula in the same local tap before `brew upgrade`. No new tap repository, write credential in CI, Gatekeeper bypass or signing claim. Checksums depend on trust in the release source; verify the formula before executing it.
