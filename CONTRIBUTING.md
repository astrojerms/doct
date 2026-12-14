# Contributing to doct

Keep each PR focused on one observable outcome. For new behavior, start with a
GitHub issue describing the use case. Check [the design notes](docs/) and
[OpenSpec](openspec/) for existing decisions before proposing a new contract.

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

## Test and submit

Use Go 1.25 or later. Format changed Go files with `gofmt`. Add unit tests for
core behavior and end-to-end cases for CLI changes. The end-to-end tests build
and run the real binary; no installed `doct` is needed. Have Git on `PATH`
for the merge driver scenarios and Python 3 on Linux for terminal scenarios.

```sh
go vet ./...
go test ./internal/... ./cmd/...
go test -count=1 ./e2e/...
```

The end-to-end CI job also runs the browser scenarios in headless Chromium
and repeats open and protected comment scenarios in Firefox.
The HTTPS scenarios generate temporary loopback certificates with `openssl`
(OpenSSL 1.1.1+ with `req -addext`). With Node.js 22.20+ and npm, install the
pinned Playwright runner and its matching browsers, then run the tests:

```sh
cd browser
npm ci --ignore-scripts
npx --no-install playwright install --only-shell chromium firefox
npm test
npm test -- --browser=firefox -g @origin
```

On Linux hosts missing system libraries, add `--with-deps` to the install
command (requires administrator access). The tests build `doct`, serve temporary
documents on loopback and stop their own servers. No running session is needed.
Rerun either `npm test` command from `browser/` without reinstalling.

Push a topic branch and open a PR against `main`. Include what you ran and any
remaining uncertainty. Get independent review and passing CI on the latest
commit before merging. Agents start with the [doct project brief](AGENTS.md)
for the coordination, review and merge rules.
