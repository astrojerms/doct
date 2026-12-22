# Contributing to doct

Keep each pull request (PR) focused on one observable outcome. For new
behavior, start with a GitHub issue describing the use case. Check the
[vision](docs/development/vision.md), [architecture](docs/development/architecture.md),
[decisions](docs/development/decisions/) and [OpenSpec scenarios](openspec/specs/)
before proposing a new contract.

- Editing a guide? [Check the documentation](#check-documentation).
- Changing code? [Run the local checks and submit a PR](#test-and-submit).
- Maintaining a release? [Follow the release checks](#publish-a-release).

## Describe the change

For a feature or changed contract, add a proposal, scenario-based spec delta
and task list under `openspec/changes/<change-id>/`. Include a design note for
significant trade-offs. Agree on the scenarios before implementation, then
track completed tasks and update user-facing examples. Archive the change and
sync the accepted spec once the behavior lands.

Validate spec changes with Node.js 22.20+ and npm:

```sh
npx --yes @fission-ai/openspec@2.4.1 validate --all --strict
```

Typos, internal refactors and fixes that restore specified behavior can go
straight to a PR without a new issue or proposal. Explain the existing behavior
or link the relevant scenario. The same review and CI gates apply.

## Check documentation

Keep the [README](README.md) short. Put task instructions in the
[guides](docs/README.md) and exact command or API contracts in
[the reference](docs/reference/). Follow the
[writing guide](.agents/skills/technical-writing/SKILL.md). When you rename a
heading, update links to it, including links from skills.

From the repository root with Go 1.25 or later:

```sh
go test -count=1 ./internal/doclinks
```

This checks local files, images and Markdown heading links in top-level
Markdown files, `docs/`, `skills/`, `.agents/` and `coordination/`. It skips
code samples and doesn't contact external sites. For a failure, open the
reported source file and check the path relative to that file and the
fragment after `#`.

To check the executable examples, use a trusted checkout on Linux or macOS
with Bash, `jq`, `mkdir` and `mktemp` on `PATH`. **Read changes to marked
examples before running them.** The tests run shell commands without a sandbox.

```sh
go test -count=1 -run '^TestDocs' ./e2e
```

The tests build `doct` and run the marked blocks from
[Your first review](docs/getting-started/first-review.md),
[Try a review](docs/reference/cli.md#try-a-review),
[Correct a reply and undo a withdrawal](docs/guides/discussions.md#correct-a-reply-and-undo-a-withdrawal)
and [Pack an editable copy](docs/guides/sharing.md#pack-an-editable-copy).
Each starts with an empty working directory and private temporary home and
configuration. The tests reopen the saved review to check the source,
placement, thread status and messages. A separate example test copies the
[migration design](docs/examples/migration.md) and runs `doct questions --json`
to check all seven question kinds and their recommendations without creating
a review file. No installed `doct`, account or running session is needed.
CI runs these examples on Linux and on both Apple silicon and Intel Macs.

Keep each `<!-- doct-example: NAME -->` on a line by itself immediately
above its top-level Bash fence. A missing or duplicate marker fails the test.
To add another example, register its file, name and expected results in
[the example tests](e2e/docs_examples_test.go). Only register self-contained
local examples. Don't use personal files, credentials, live servers or
release commands.

## Test and submit

Use Go 1.25 or later. Format changed Go files with `gofmt`. Add unit tests for
core behavior and end-to-end cases for CLI changes. Run these commands from
the repository root. They include both [documentation checks](#check-documentation),
so install the prerequisites above. Have Git on `PATH` for the merge driver
scenarios and Python 3 on Linux for terminal scenarios.

```sh
go vet ./...
go test -count=1 ./internal/... ./cmd/...
go test -count=1 ./e2e/...
```

### Run the browser tests

The end-to-end CI job runs the browser scenarios in headless Chromium,
repeats open and protected comment scenarios in Firefox and exercises the
core review journey in Chromium, Firefox and WebKit. A browser dependency
installation failure is not a test pass. Check the setup step separately.
The HTTPS scenarios generate temporary loopback certificates with `openssl`
(OpenSSL 1.1.1+ with `req -addext`). With Node.js 22.20+ and npm, install the
pinned Playwright runner and its matching browsers, then run the tests:

```sh
cd browser
npm ci --ignore-scripts
npx --no-install playwright install --only-shell chromium firefox webkit
npm test
npm test -- --browser=firefox -g '@origin|@journey'
npm test -- --browser=webkit -g @journey
```

On Linux hosts missing system libraries, add `--with-deps` to the install
command (requires administrator access). The tests build `doct`, serve temporary
documents on loopback and stop their own servers. No running session is needed.
Rerun any `npm test` command from `browser/` without reinstalling.

### Test the Vim plugin

For the [editor checks](docs/integrations/vim.md), use Linux with a UTF-8
locale. Put Go, a POSIX shell, `mktemp`, Vim 9.1 with jobs, channels, JSON
and SHA-256, and Neovim on `PATH`. From the repository root, run:

```sh
editors/vim/test/run.sh
```

The harness builds `doct` and drives both editors headlessly.

### Open a pull request

Push a topic branch and open a PR against `main`. Include what you ran and any
remaining uncertainty. Get independent review and passing CI on the latest
commit before merging. Require all [seven PR jobs](AGENTS.md#required-workflow),
even for documentation changes. Agents start with the [doct project brief](AGENTS.md)
for the coordination, review and merge rules.

### Compare terminal screenshots

In **End-to-end tests**, CI runs `doct tui` in Linux PTYs connected to
xterm.js in headless Chromium. Download `terminal-visual-<full SHA>-<attempt>`
from the CI run for the PR head or `main` push. Match `settings.json` to the
reviewed commit. Compare `before/` (v0.16.0) and `after/` at 80×24 and 128×44.
These PNGs and settings are review evidence, **not** release assets.

To reproduce, use a clean Linux checkout with tags, Python 3, DejaVu Sans
Mono 2.37 (`fonts-dejavu-mono` on Ubuntu 24.04)
and the browser setup above. In Bash at the repository root:

```bash
set -euo pipefail
sha=$(git rev-parse HEAD)
test -z "$(git status --porcelain)"
baseline=dcdb9c38cb3c915a98ed502b9ef46dabfc0f9a8a
test "$(git rev-parse 'refs/tags/v0.16.0^{commit}')" = "$baseline"
work=$(mktemp -d)
git clone -q --no-checkout . "$work/baseline"
(
  cd "$work/baseline"
  git checkout -q --detach "$baseline"
  CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$work/before" ./cmd/doct
)
CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$work/after" ./cmd/doct
cd browser
npm run terminal-visual -- --before "$work/before" --after "$work/after" \
  --sha "$sha" --output "$work/terminal-visual"
```

Use only disposable copies of the bundled queue example and synthetic
discussions. For a local candidate-only check, omit the baseline build and
`--before "$work/before"`. To try uncommitted changes locally, replace the
`sha` assignment and clean-tree check with
`sha=0000000000000000000000000000000000000000`. Those captures aren't
evidence for a commit.

Approval requires **both** sets of screenshots. For an intentional change,
append `--capture-only` to the last command to capture without comparing.
Inspect the actual images at
both sizes for hierarchy, contrast, spacing, clipping, pane boundaries,
keyboard focus and caret. Only then update the reference from `browser/`
with `npm run terminal-visual -- --approve "$work/terminal-visual"`.
Rerun the comparison with fresh output. Don't commit the capture directory.
Link the CI artifact and independent visual review for the exact head on
[#81](https://github.com/astrojerms/doct/issues/81); a passing comparison
doesn't replace that review.

### Check Safari on macOS

**Not verified in Safari by the Linux browser jobs.** Playwright's WebKit
engine isn't Apple's Safari application. For a separate manual check,
record the commit, macOS and Safari versions, steps passed or failed and
any steps not run. Don't report a Safari pass from WebKit results.

1. Run `doct serve` on a scratch Markdown file containing two `## Storage`
   headings and the line `Café: worker and worker.` Open the printed URL
   in Safari. Enter an author, select the second `worker`, post `Try **one** per worker`
   and check the formatting. Verify `doct threads PATH --json` reports the
   second occurrence's UTF-8 byte start and the original Markdown body.
2. Enable keyboard navigation in Safari. With the keyboard alone open
   **Commands**, search for `worker`, visit both occurrences, select the
   second heading in the outline and return to the thread. Check visible
   focus and use VoiceOver to check names, state and dialog focus return.
3. Highlight `and worker` over the existing mark. Choose each discussion
   at the overlap. Start a reply, collapse and reopen the card and hide
   and show the sidebar. Have a second client reply. Check the draft,
   target and focus survive and **Next unread** reaches the new reply.
4. Reload the open review under the same author. Restore the unfinished
   reply deliberately and verify it appears in `doct threads PATH` only
   after posting. Filter by author and open status. Resolve, show resolved
   discussions and reopen. Cancel a deletion and check the message remains.
5. Narrow the window and repeat navigation and composition. Check contrast,
   focus, reachable controls and scrolling in light and dark appearance,
   then switch macOS appearance while the reader uses **System**.

## Publish a release

For maintainers only. To install or upgrade, see the [Linux](docs/getting-started/linux.md)
or [macOS](docs/getting-started/macos.md) instructions instead.

Ship both platforms together. **Package macOS**, **Stage macOS release**, and
the **Verify published macOS** workflow cover both Linux and macOS. CI can
stage downloads but can't tag or publish. Only the designated publisher
should proceed, using local `gh` authentication for `astrojerms/doct`. Never
put credentials in commands or evidence. **Stop at any missing, failed, or
mismatched check.**

### Prepare and rehearse

Before each release PR, set `packaging/macos/version` to the new tag (one
line, including `v`). In `packaging/macos/native.sh`, set `previous`,
`previous_commit`, and `previous_manifest` to the preceding verified
release's tag, full commit ID, and SHA-256 of `SHA256SUMS` (not the
artifact ZIP). Update the installation examples and release links. Review
the Go toolchain pin in `packaging/macos/go-version` and the CI runner
and action pins.
Don't commit generated formulae or archives.

To rehearse packaging, use that exact Go version and a disposable clean
checkout of the candidate with Git history. From its root:

```bash
set -euo pipefail
sha=$(git rev-parse HEAD)
bundle=$(mktemp -d)
go run ./packaging/macos build "$sha" "$bundle"
DOCT_BUNDLE_DIR="$bundle" go test -count=1 ./packaging/macos
```

The temporary local tag supplies Go's module version. Never push a rehearsal
tag or publish this build. Leave native installation tests to disposable
Ubuntu 24.04 and macOS 15 runners. They verify the same six candidate files
before testing local archives. The Macs also install and upgrade through a
real Homebrew tap.

For v0.25.0, use the [verified v0.24.1 release](https://github.com/astrojerms/doct/issues/130)
as the upgrade baseline on all four native runners. Use the public
archives on both platforms and the public `doct.rb` on both Macs, not
a source rebuild. Check the tag against
`7b7eed4ef8ff25a2c669da9bc9f147733fa0452b` and `SHA256SUMS` against
`01cfd065dfe8a25debb7f7c50b31d464e1e55e8abf76938ff1ffb6362867adc7`.

1. Check the managed skill installed by v0.24.1. After upgrading to
   v0.25.0, `doct doctor` reports `outdated`. Reinstalling updates the
   skill, and the next check reports `current`.
2. Resume the existing discussion. On a copy, check that marking a private
   pass leaves the review unchanged. Reporting feedback addressed must
   write format 7, still readable by v0.24.1.
3. Present that copy on loopback. Discovering a question and submitting
   an invalid answer must leave both files unchanged. The first committed
   answer must write format 8 and preserve the discussion and Markdown.
   Check that `doct questions` distinguishes rejection from no answer and
   that v0.24.1 reads the saved structured answer without changing either
   file. On a separate live copy, check that v0.24.1 can read and reply
   after the first answer and that the upgraded client still sees the
   original answer, marked stale after a source edit.
4. On a copy with a synthetic future format (`999`), check that v0.25.0
   refuses both listing threads and replying without changing either file.

For the format 9 compatibility check, use a separate copy of the
[architecture review](docs/examples/architecture-review.md). Opening a
preview, drafting, or commenting on a whole fence doesn't require format 9.
Post or send the first comment on a technical artifact member and check
that it writes format 9 without changing the Markdown. Check that
v0.24.1 refuses to list threads or reply on that copy without changing
either file.

### Identify the staged bytes

After independent review, required PR checks and merge, use a **fresh clean
checkout of the exact merged `main` commit**, not the PR head. Work in a
dedicated Bash shell with Git, Go, `gh`, `jq`, `shasum` and `unzip`. Set
`sha` to the full merged commit ID and `run` to the numeric **CI** run ID
for its `main` push. Keep `main` at that commit through public verification.

```bash
set -euo pipefail
repo=astrojerms/doct
tag=$(<packaging/macos/version)
[[ $(git rev-parse HEAD) == "$sha" && -z $(git status --porcelain) ]]
[[ $(gh api "repos/$repo/commits/main" --jq .sha) == "$sha" ]]
gh run view "$run" -R "$repo" \
  --json url,workflowName,event,headBranch,headSha,attempt,status,conclusion,jobs \
  --jq '.jobs |= map({name,conclusion,url})'
```

Check the workflow is [CI](.github/workflows/ci.yml), event `push`, branch
`main`, head exactly `$sha`, completed successfully. Open the run and require
all eight jobs to pass in the same attempt: **Unit tests and static checks**,
**End-to-end tests**, **Package macOS**, **Verify macOS (arm64)**,
**Verify macOS (amd64)**, **Verify Linux (amd64)**, **Verify Linux (arm64)**,
and **Stage macOS release**. Don't use skipped jobs, earlier attempts, PR
artifacts, or mixed runs. If necessary, rerun the entire workflow and start
verification over.

From **Stage macOS release** in that successful attempt, record the run URL,
attempt, artifact name `doct-<tag>-<full main SHA>`, numeric artifact ID
(`id`), ZIP SHA-256 (`zipsha`) and **separate** `SHA256SUMS` SHA-256
(`digest`). Set those variables from the summary, using 64 lowercase hex
digits without `sha256:` for each digest. Fetch by ID, not by name:

```bash
work=$(mktemp -d)
bundle=$work/bundle
api="repos/$repo/actions/artifacts/$id"
gh api "$api" | jq -e --arg name "doct-$tag-$sha" --arg sha "$sha" \
  --arg hash "sha256:$zipsha" --argjson run "$run" --argjson id "$id" '
  .id == $id and .name == $name and .expired == false and .digest == $hash
  and .workflow_run.id == $run and .workflow_run.head_branch == "main"
  and .workflow_run.head_sha == $sha'
gh api "$api/zip" > "$work/stage.zip"
printf '%s  %s\n' "$zipsha" "$work/stage.zip" | shasum -a 256 -c -
assets=(
  "doct-$tag-darwin-arm64.tar.gz" "doct-$tag-darwin-amd64.tar.gz"
  "doct-$tag-linux-arm64.tar.gz" "doct-$tag-linux-amd64.tar.gz"
  doct.rb SHA256SUMS
)
printf '%s\n' "${assets[@]}" | sort > "$work/expected"
unzip -Z1 "$work/stage.zip" | sort | diff - "$work/expected"
unzip -q "$work/stage.zip" -d "$bundle"
go run ./packaging/macos verify "$sha" "$bundle" "$digest"
```

Require exactly those six files. The pinned `SHA256SUMS` must cover the four
archives and `doct.rb` once each. The formula must pin only the two Mac
archives at their final versioned GitHub URLs. Verify all four platforms,
module versions, and commit identities. Never substitute a local rebuild or
a candidate formula with test URLs. Record the checksums before tagging.

### Tag and attach once

Confirm the tag matches the intended release, the same run and `main` head
still qualify and there is no release (including drafts) or existing asset
for this tag. Use `gh release list -R "$repo"` and check the repository's
tags and releases. **Never move a tag, overwrite an asset or use `--clobber`.**
For a new lightweight tag create the ref directly at the verified SHA:

```bash
gh api -X POST "repos/$repo/git/refs" -f ref="refs/tags/$tag" -f sha="$sha"
```

If interrupted, reconcile remote state first. Reuse only an already verified
tag at exactly that commit. Don't repeat creation or upload over a partial
release. Prepare user-facing notes in `$work/notes` with links to both
installation guides. Append one plain `SHA256SUMS: <digest>` line, with no
Markdown markup:

```bash
check_tag() {
  gh api "repos/$repo/git/ref/tags/$tag" |
    jq -e --arg sha "$sha" '.object.type == "commit" and .object.sha == $sha'
}
check_tag
printf '\nSHA256SUMS: %s\n' "$digest" >> "$work/notes"
go run ./packaging/macos verify "$sha" "$bundle" "$digest"
(
  cd "$bundle"
  gh release create "$tag" -R "$repo" --verify-tag --target "$sha" --draft \
    --title "$tag" --notes-file "$work/notes" "${assets[@]}"
)
gh release view "$tag" -R "$repo" --json tagName,isDraft,body,assets
```

Check the draft tag, notes, and exactly six uploaded asset names and
`sha256:` digests against the staged files (`shasum -a 256 "$bundle"/*`).
If anything differs, stop. Otherwise publish and start the separate
[public verification](.github/workflows/verify-published.yml):

```bash
check_tag
[[ $(gh api "repos/$repo/commits/main" --jq .sha) == "$sha" ]]
gh release edit "$tag" -R "$repo" --verify-tag --draft=false
gh workflow run verify-published.yml -R "$repo" --ref main \
  -f commit="$sha" -f manifest_sha256="$digest"
```

Check the dispatched run's SHA and inputs against the recorded evidence.
Require all four public checks to pass:
**Verify published Linux (amd64)** and **Verify published Linux (arm64)**
on Ubuntu 24.04, and **Verify published macOS (arm64)** and
**Verify published macOS (amd64)** on macOS 15.

Each runner verifies all six public downloads against the staged manifest
pin before testing native installation, upgrade, and removal. Check for
checksum rejection, the active path, skill setup and diagnosis, preserved
discussions, first-answer upgrade, and refusal of newer formats. On Macs,
require both direct installation and real Homebrew fetches, installs,
and upgrades.

Record the tag, SHA, release URL, CI and dispatch links, artifact ID, all
digests, and results on the release issue
([#135](https://github.com/astrojerms/doct/issues/135) for v0.25.0). Rehearsal
isn't proof of publication. Report any failure without claiming verification.
If the published bytes need fixing, use a new version and repeat the gates.
