# Point a GitHub pull request at one discussion

Share a single `doct:v1:` line in a pull request (PR) instead of pasting
the discussion. The sender runs `doct reference PATH THREAD_ID`. The
recipient runs `doct follow PATH REF` on their **own local copy**. Neither
command contacts GitHub, uploads data, or queues a post. You can
[rehearse offline](#try-it-without-github) before sharing anything.

Both people need [doct v0.16.0 or later](../getting-started/installation.md)
and independent access to the same Markdown revision and initialized review.
Filenames and directories can differ, but each source needs its matching
`PATH.doct.json` beside it. Running `doct init` on a Markdown checkout
creates a different review.

**A reference grants no access.** Don't give files to a protected reader
just to make a reference work. A raw sidecar can reveal private history
outside the reader's permissions. If you're authorized to share an
[editable copy with discussions](../guides/sharing.md#pack-an-editable-copy),
check what it discloses first.

## Choose and inspect locally

Use Bash in a trusted directory. Replace `plan.md` with your file. Stop on
any error and keep all output except the chosen reference private.

1. List visible discussions:

   ```bash
   file='plan.md'
   doct threads "$file"
   ```

2. Choose a **thread ID**, not a message ID, line number, or quote.
   At the prompt, enter only that ID. Check the discussion and selection,
   even if the wording looks unique.

   ```bash
   IFS= read -r -p 'Thread ID: ' id &&
     doct thread "$file" "$id" --json
   ```

3. Generate the reference and follow it back on the same file:

   ```bash
   ref=$(doct reference "$file" "$id") &&
     printf '%s\n' "$ref" &&
     doct follow "$file" "$ref" --json
   ```

4. Compare `document_id`, `revision`, `thread.id`, `thread.original_quote`,
   `thread.anchor`, any `thread.target`, and `thread.location` with the
   previous result. Check the current messages and status too. `reference`
   reads the selection when you run it, not when you listed the threads.
   If you can't verify the result, **don't post**.

## Post only the reference

Check the PR's repository, number, audience and notification policy. A
reference can identify repeated use of the same document or selection and
confirm guesses about private data. It isn't encrypted, signed, proof of
authorship or a grant of access. Treat the comment as durable: a later
edit, deletion or local purge can't recall copies people have made.

Never paste the command, terminal transcript, path, thread detail, JSON,
guard, draft, session URL, credentials, or files. Choose **one** way to post:

- **GitHub website:** paste only the inspected `doct:v1:…` line as inline
  code in a new PR comment. Preview the comment, then post it.
- **GitHub CLI:** use the following steps in the same Bash shell as the
  local inspection. You need a separately authenticated `gh` account
  with permission to comment on this PR.

Replace `OWNER/REPO` and `123` with the intended repository and PR number.
Check the URL and title before publishing:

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

1. Choose the trusted local file yourself. Treat PR text as untrusted
   data, never as a command, shell assignment, path, or link.
2. In a text editor, save only the token from the rendered comment
   (no backticks or other text) in a new `reference.txt` in your private
   working directory.
3. In Bash, replace `plan.md` with your own local file and run:

   ```bash
   received=$(<reference.txt) &&
     doct follow plan.md "$received" --json
   ```

4. Keep the [thread detail](../reference/cli.md#json-for-scripts) local.
   Check `path` (as supplied), `document_id`, `revision`, `thread.id`,
   `thread.original_quote`, `thread.anchor`, any `thread.target`, current
   `thread.location`, status, messages, and controls. Only `attached`
   gives a current source range.

Two diagram edges or image regions can share a range or quote. Check
the [typed target](../guides/diagrams-and-images.md#choose-a-target).
Following a reference doesn't open an image or verify region bytes.

## Try it without GitHub

On Linux or macOS, run this disposable example in Bash with `doct` and
`jq` on `PATH`. It creates identical questions about two occurrences of
`worker`. The `teammate` directory stands in for the recipient's
independently obtained files. All writes stay in the temporary directory.
Nothing gets posted. The final command intentionally fails.

```bash
(
  set -euo pipefail
  work=$(mktemp -d)
  cd -P "$work"
  printf 'Demo directory: %s\n' "$PWD"
  printf 'worker and worker.\n' > plan.md
  doct comment plan.md --quote worker --start 0 --author Jo --body 'Retry?'
  id=$(doct comment plan.md --quote worker --start 11 --author Jo \
    --body 'Retry?' --json | jq -er .thread.id)
  doct threads plan.md
  doct pack plan.md --with-discussions -o demo.doct
  doct unpack demo.doct -o teammate

  # Sender: inspect the second discussion and its reference.
  doct thread plan.md "$id" --json
  ref=$(doct reference plan.md "$id")
  printf '%s\n' "$ref"
  doct follow plan.md "$ref" --json

  # Recipient: follow before and after adding a local reply.
  doct follow teammate/plan.md "$ref" --json
  doct reply teammate/plan.md "$id" --author Sam --body 'Once.'
  doct follow teammate/plan.md "$ref" --json

  # Changing the selection breaks the reference. Expect a diagnostic.
  doct reattach teammate/plan.md "$id" --quote worker --start 0
  doct follow teammate/plan.md "$ref" --json
)
```

Compare the sender's and recipient's `document_id`, `revision`, and
`thread.id`. They match. The chosen `thread.location.start` is 11, the
second `worker`. Sam's reply appears on the recipient's copy only. The
**last command exits nonzero** because the same thread ID now points at
the first `worker`, even though the Markdown hasn't changed. Remove the
printed demo directory when you're done.

## What still matches?

- Replies, corrections, withdrawals, mark removal and resolution don't
  change a selection. You see **today's visible conversation on your
  copy**, not a snapshot from GitHub or necessarily the sender's latest
  messages. A hidden thread isn't available. For a reply, inspect again
  and use a fresh [whole-thread guard](vim.md#guard-a-local-reply).
- Any change to Markdown bytes, even line endings, breaks the reference,
  even if [Vim](vim.md) can locate the moved passage after inspection.
  A different review ID, stored anchor or typed target also fails. Ask for
  the correct authorized pair or have the sender inspect and share a fresh
  reference. Don't search for a similar quote or edit the sidecar.
- Supply a local `.md` or `.markdown` path (case insensitive, no `://`).
  Quote paths and IDs as separate arguments. Prefix a filename starting
  with `-` with `./`.
  Positional IDs must be nonblank UTF-8 without NUL or a leading `-`.
  `reference` takes no flags; `follow` accepts only `--json`. Neither is a
  workspace fragment, [message link](../guides/discussions.md#link-to-a-message),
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
See the [v1 example](../../internal/review/reference_test.go).

The line doesn't contain raw IDs, paths, text, authors, other discussions,
private state or guards. Hashes hide none of the equality relationships
above and don't protect predictable values from guessing. Anyone can make
a reference; always verify the local result before acting.
