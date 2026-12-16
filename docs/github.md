# Point a GitHub pull request at one discussion

Use `doct reference PATH THREAD_ID` to print one line you can inspect and
choose to share. A teammate with **independent access** runs
`doct follow PATH REF` on their own local copy. Neither command needs
GitHub, a network connection, credentials or a running session. There is
no automatic post, sync or queued upload.

Both people need [doct v0.16.0](../README.md#install-or-upgrade) and a
trusted Markdown file with its initialized adjacent `PATH.doct.json`.
Names and directories can differ. A Markdown checkout alone isn't enough;
initializing it creates a different review. If appropriate, use a separately
approved [editable copy with discussions](sharing.md#pack-an-editable-copy).
Check what that discloses first. **Don't give a protected reader the files
just to make a reference work.** Local files can reveal more than their
session allows, including private history in a raw sidecar.

## Choose and inspect locally

For an existing review, list `doct threads PATH`, then check the chosen
conversation with `doct thread PATH THREAD_ID`. Use the thread ID, not a
message ID, line number or search result's quote. Check the selection even
if the words look unique. To rehearse with no real review data, use these
blocks in order in a fresh Bash shell with `doct` and `jq` on `PATH`.
Stop on any error.

```bash
work=$(mktemp -d) && cd -P "$work" || exit 1
printf 'Demo directory: %s\n' "$PWD"
printf 'worker and worker.\n' > plan.md
doct comment plan.md --quote worker --start 0 --author Jo --body 'Retry?'
id=$(doct comment plan.md --quote worker --start 11 --author Jo \
  --body 'Retry?' --json | jq -er .thread.id) || exit 1
doct threads plan.md
doct thread plan.md "$id"
doct pack plan.md --with-discussions -o demo.doct
doct unpack demo.doct -o teammate
```

Only in this simulation, `teammate/plan.md` and its own adjacent review
stand in for the recipient's independently obtained files. Inspect the
reference and follow it back **before** deciding whether to publish:

```bash
ref=$(doct reference plan.md "$id") || exit 1
printf '%s\n' "$ref"
doct follow plan.md "$ref"
```

Check for the second `worker` (UTF-8 byte start 11), the intended thread
ID and the intended revision. `reference` reads the current selection at
invocation, not a cached result from `threads`. If the wrong one is shown,
stop. For an offline rehearsal skip posting and use `$ref` directly below.

## Post only the reference

Check the PR's repository, number, audience and notification policy. A
reference can identify repeated use of the same document or selection and
confirm guesses about private data. It isn't encrypted, signed, proof of
authorship or a grant of access. Treat the comment as durable: a later
edit, deletion or local purge can't recall copies people have made.

In the GitHub web UI paste **only** the inspected `doct:v1:…` line as
inline code in a new comment on the chosen PR. Preview, then post. Never
paste the command, terminal transcript, path, thread detail, JSON, guard,
draft, session URL, credentials or files.

Alternatively, with a separately authenticated GitHub CLI, set `repo` and
`pr` yourself (replace both examples) and check the destination:

```bash
repo=OWNER/REPO
pr=123
gh pr view "$pr" --repo "$repo" --json url,title
```

Only after checking that output and the exact `$ref` above, run this
**publishing step**. It posts the token alone, using your GitHub authority.

```bash
if [[ $ref =~ ^doct:v1:[0-9a-f]{64}:[0-9a-f]{64}:[0-9a-f]{64}$ ]]; then
  printf '%s\n' "$ref" | gh pr comment "$pr" --repo "$repo" --body-file -
fi
```

If posting is interrupted, check the PR before posting again. No GitHub
access is delegated to doct.

## Follow the comment on your copy

Choose the trusted local file yourself. Treat PR text as untrusted data,
not a command, shell assignment, path or link. In a text editor save only
the token from the rendered comment (no backticks or other text) in a new
`reference.txt` in your private working directory. For the offline demo
instead run `printf '%s\n' "$ref" > reference.txt` in the demo directory.

```bash
received=$(<reference.txt) || exit 1
doct follow teammate/plan.md "$received"
doct follow teammate/plan.md "$received" --json
```

Keep those results local. The JSON is [current thread detail](../README.md#json-for-scripts):
check `path` (as supplied), `document_id`, `revision`, `thread.id`,
`thread.original_quote`, `thread.anchor`, any `thread.target`, current
`thread.location`, status, messages and controls. In the demo, compare
both IDs and the revision with the sender's view. Only `attached` gives a
current source range. Two diagram edges or image regions can share that
range or quote. Check the [typed target](rich-documents.md#choose-a-target);
following doesn't open an image or verify region bytes.

Try the difference between changing the conversation and changing the
selection on **the demo copy only**:

```bash
doct reply teammate/plan.md "$id" --author Sam --body 'Once.'
doct follow teammate/plan.md "$received"
doct reattach teammate/plan.md "$id" --quote worker --start 0
doct follow teammate/plan.md "$received"
```

The first follow shows Sam's local reply; it doesn't travel back to Jo.
The last command should fail: the same ID and Markdown now point to the
other `worker`. Leave the demo directory and remove it when done.

## What still matches?

- Replies, corrections, withdrawals, mark removal and resolution don't
  change a selection. You see **today's visible conversation on your
  copy**, not a snapshot from GitHub or necessarily the sender's latest
  messages. A hidden thread isn't available. For a reply, inspect again
  and use a fresh [whole-thread guard](editor.md#guard-a-local-reply).
- Any change to Markdown bytes, even line endings, breaks the reference,
  even if [Vim](editor.md) can locate the moved passage after inspection.
  A different review ID, stored anchor or typed target also fails. Ask for
  the correct authorized pair or have the sender inspect and share a fresh
  reference. Don't search for a similar quote or edit the sidecar.
- Supply a local `.md` or `.markdown` path (case insensitive, no `://`).
  Quote paths and IDs as separate arguments. Prefix a filename starting
  with `-` with `./`.
  Positional IDs must be nonblank UTF-8 without NUL or a leading `-`.
  `reference` takes no flags; `follow` accepts only `--json`. Neither is a
  workspace fragment, [message link](../README.md#manage-a-discussion),
  MCP operation, historical lookup or way to join a session.
- A malformed or unsupported reference, mismatch, missing file, unreadable
  or incompatible review gives a nonzero exit, diagnostic on stderr and
  no result on stdout. Check the version, pair and exact token. Neither
  command initializes, rewrites or searches for another review.

## Reference format

`doct:v1:D:R:T` is exactly 202 ASCII characters. Each field after `v1`
is a SHA-256 digest written as 64 lowercase hexadecimal digits. `reference`
adds a newline on stdout; the newline isn't part of the argument.

- **D** hashes the exact UTF-8 `document_id` without JSON quotes.
- **R** hashes all original bytes of the current Markdown, the `revision`
  without its `sha256:` prefix. This isn't a Git commit or the revision
  stored in the anchor.
- **T** hashes the UTF-8 bytes of one compact JSON object. In order, its
  keys are `id`, `original_quote`, `anchor` and, only for typed selections,
  `target`. Use the stored values, not an inferred current location.

For interoperability, use Go `encoding/json.Marshal` encoding (including
its default HTML escaping, no trailing newline), not the formatting of the
sidecar. `anchor` keys in order are `revision`, `start`, `quote`, `before`,
`after`, `context`; omit zero `before` and `after` and empty `context`.
`target` keys are `kind`, `artifact`, `element`, `image`, `rect`, omitting
absent fields. Nested keys in order are `kind`, `key` for `artifact`;
`path`, `sha256` for `image`; and `x`, `y`, `width`, `height` for `rect`.
See the [v1 example](../internal/review/reference_test.go).

The line doesn't contain raw IDs, paths, text, authors, other discussions,
private state or guards. Hashes hide none of the equality relationships
above and don't protect predictable values from guessing. Anyone can make
a reference; always verify the local result before acting.
