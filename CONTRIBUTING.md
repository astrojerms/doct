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

From the repository root with Go 1.25.0 or later:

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

Use Go 1.25.0 or later, as required by [`go.mod`](go.mod) and its pinned
dependencies. CI uses Go 1.25.x. Format changed Go files with `gofmt`. Add
unit tests for core behavior and end-to-end cases for CLI changes. Run these
commands from the repository root. They include both
[documentation checks](#check-documentation),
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
commit before merging. Require the [three PR jobs](AGENTS.md#required-workflow)
even for documentation changes, subject to the one-time transition gate
described there. Agents start with the [doct project brief](AGENTS.md) for the
coordination, review, and merge rules.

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

Only the designated publisher may tag or publish, using local `gh`
authentication for `astrojerms/doct`. CI doesn't publish. To use a release,
see [install or upgrade doct](docs/getting-started/installation.md).

Starting with v0.25.0, distribute doct only through versioned `go install`.
A GitHub release contains notes and GitHub's automatic source archives, not
uploaded binaries, Homebrew formulae, or checksum manifests. Never move,
delete, or recreate a release tag, or alter or remove assets from older
releases. Stop at any missing, failed, or mismatched check. Keep credentials
out of commands and evidence.

### Verify the exact main commit

1. For v0.25.0, confirm that both the transition-policy PR and the
   [separate cleanup PR](AGENTS.md#required-workflow) have merged after
   independent review and their required checks. The old native jobs and
   the transition PR run don't qualify as release evidence.
2. Use a clean checkout of the exact merged `main` commit. For v0.25.0,
   record the cleanup PR's merge commit SHA and hold `main` at that SHA:
   pause merges and other updates to `main` until public verification is
   complete and the release notes are published and verified. Checking
   `main` again doesn't prevent it from moving between a check and a
   publication command. For later releases, record the intended `main`
   commit SHA. Set `sha` to the recorded SHA. The following commands use
   Bash with Git, `gh`, `jq`, and Go 1.25.x on `PATH`. For later releases,
   use your release version in place of `v0.25.0`. Find the
   [CI run](.github/workflows/ci.yml) for that commit's `main` push:

   ```bash
   set -euo pipefail
   repo=astrojerms/doct
   tag=v0.25.0
   [[ $(git rev-parse HEAD) == "$sha" && -z $(git status --porcelain) ]]
   [[ $(gh api "repos/$repo/commits/main" --jq .sha) == "$sha" ]]
   gh run list --repo "$repo" --workflow ci.yml --event push --branch main \
     --commit "$sha" --json databaseId,url,status,conclusion
   ```

3. Set `run` to the run's numeric `databaseId`. Look up its current attempt
   number:

   ```bash
   gh api "repos/$repo/actions/runs/$run" \
     --jq '{html_url,run_attempt,status,conclusion}'
   ```

4. Set `attempt` to the reported `run_attempt`. Check that specific attempt,
   not just the run summary. Require **CI** to have completed successfully
   for the exact `sha` on a `main` push. Require **Unit tests and static
   checks**, **End-to-end tests**, and **Source install** to have completed
   successfully for that SHA, with each job starting at or after that
   attempt's start time. The check prints the required jobs and their links
   only if all three qualify:

   ```bash
   check_ci_attempt() {
     local endpoint="repos/$repo/actions/runs/$run/attempts/$attempt" start
     start=$(gh api "$endpoint" |
       jq -er --arg sha "$sha" --argjson attempt "$attempt" '
         select(.name == "CI" and .path == ".github/workflows/ci.yml"
           and .event == "push" and .head_branch == "main" and .head_sha == $sha
           and .run_attempt == $attempt and .status == "completed"
           and .conclusion == "success")
         | .run_started_at | fromdateiso8601
       ') || return 1
     gh api "$endpoint/jobs" --paginate |
       jq -es --arg sha "$sha" --argjson attempt "$attempt" --argjson start "$start" '
         [.[].jobs[]] as $jobs
         | ["Unit tests and static checks", "End-to-end tests", "Source install"]
         | map(. as $name | [$jobs[] | select(.name == $name)])
         | select(all(.[]; length == 1 and (.[0]
             | (try (.started_at | fromdateiso8601) catch null) as $started
             | .head_sha == $sha and .run_attempt == $attempt
               and .status == "completed" and .conclusion == "success"
               and $started != null and $started >= $start)))
         | map(.[0] | {name, started_at, html_url})
       '
   }
   check_ci_attempt
   ```

   A skipped or missing job or a missing or invalid timestamp doesn't count.
   GitHub can list a job inherited from an earlier attempt with the selected
   `run_attempt`. If a required job started before the attempt, use
   **Re-run all jobs** (not **Re-run failed jobs**) on the CI run and verify
   the new attempt. Don't combine PR runs, main runs, or attempts.

### Tag the verified commit

1. Run `check_ci_attempt` again to confirm that the recorded run attempt
   still qualifies.
2. Check the remote tags and releases, including drafts, to confirm this is
   a new version.
3. Confirm that `main` still points to `sha` immediately before creating
   the lightweight tag at that commit. Then verify the remote ref:

   ```bash
   [[ $(gh api "repos/$repo/commits/main" --jq .sha) == "$sha" ]]
   gh api -X POST "repos/$repo/git/refs" -f ref="refs/tags/$tag" -f sha="$sha"
   check_tag() {
     gh api "repos/$repo/git/ref/tags/$tag" |
       jq -e --arg sha "$sha" '.object.type == "commit" and .object.sha == $sha'
   }
   check_tag
   ```

If interrupted, inspect remote state before continuing. Resume only with the
same verified tag and commit; never replace a tag or create a second release
for it. If the source at the tag needs fixing, use a new version and repeat
the gates.

### Verify the public module and release

1. From a disposable directory **outside any checkout**, use a fresh Go
   module cache, build cache, and install directory. Use only the public
   module proxy and checksum database, with no private exceptions or direct
   fallback. This checks what users can install, not the local source tree.
   Run in the publisher's shell with `sha` and `tag` still set:

   ```bash
   work=$(mktemp -d)
   (
     cd "$work"
     export GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GO111MODULE=on
     export GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org
     export GOPRIVATE= GONOPROXY= GONOSUMDB=
     export GOMODCACHE="$work/mod" GOCACHE="$work/cache" GOBIN="$work/bin"
     mkdir "$GOBIN"
     go install "github.com/astrojerms/doct/cmd/doct@$tag"
     go mod download -json "github.com/astrojerms/doct@$tag" > "$work/module.json"
     jq -e --arg tag "$tag" --arg sha "$sha" \
       '.Version == $tag and .Origin.URL == "https://github.com/astrojerms/doct"
        and .Origin.Ref == ("refs/tags/" + $tag) and .Origin.Hash == $sha' \
       "$(jq -er .Info "$work/module.json")"
   )
   ```

   For v0.25.0, the install command resolves to
   `go install github.com/astrojerms/doct/cmd/doct@v0.25.0`. If the public
   services haven't indexed the tag, allow time for propagation and retry
   from a fresh directory. Don't switch to direct access or disable
   verification. Require the proxy's tag and full source SHA to match the
   verified GitHub ref.

2. Disable networking in the disposable environment but keep `work` and
   the installed binary available. Run the binary by absolute path in a
   clean scratch directory. Check both version forms, post a comment, and
   read it back, all without a server:

   ```bash
   (
     export HOME="$work/home" XDG_CONFIG_HOME="$work/config" XDG_DATA_HOME="$work/data"
     mkdir "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$work/smoke"
     cd "$work/smoke"
     doct="$work/bin/doct"
     version=$("$doct" version)
     [[ $version == "doct $tag" && $("$doct" --version) == "$version" ]]
     printf '%s\n' "$version"
     printf 'Review this plan.\n' > plan.md
     id=$("$doct" comment plan.md --quote 'this plan' --author Sam \
       --body 'Smoke check' --json | jq -er .thread.id)
     "$doct" thread plan.md "$id" | grep -F 'Smoke check'
   )
   ```

3. Restore networking and check the remote tag again. After the public
   install and offline smoke pass, confirm that `main` still points to
   `sha` immediately before publishing notes from a reviewed notes file
   without attaching any files. Link to the
   [installation and migration guide](docs/getting-started/installation.md)
   in the notes. Set `notes` to the absolute path to the notes file:

   ```bash
   check_tag
   [[ $(gh api "repos/$repo/commits/main" --jq .sha) == "$sha" ]]
   gh release create "$tag" -R "$repo" --verify-tag --title "$tag" --notes-file "$notes"
   gh release view "$tag" -R "$repo" --json tagName,isDraft,isPrerelease,assets,url |
     jq -er --arg tag "$tag" \
       'select(.tagName == $tag and (.isDraft | not)
        and (.isPrerelease | not) and .assets == []).url'
   ```

   GitHub's automatically generated source ZIP and tarball aren't uploaded
   assets. Don't attach anything to the new release or modify any old release
   asset.

Record the tag, full SHA, CI run and attempt, public module origin and
checksums (`Sum` and `GoModSum` in `module.json`), offline output, and release
URL on the release issue ([#135](https://github.com/astrojerms/doct/issues/135)
for v0.25.0). Report a failure without claiming verification. A tag, PR
rehearsal, or local build alone isn't proof of public availability.
