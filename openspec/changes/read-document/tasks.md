# Tasks

## 1. Document reader

- [ ] 1.1 Read one local file, preserve its bytes and reject invalid UTF-8.
- [ ] 1.2 Compute the `sha256:` revision from the bytes read and cover content and revision semantics with unit tests.

## 2. Command

- [ ] 2.1 Implement `doct read [--json] PATH` with byte-exact default output and the specified JSON fields.
- [ ] 2.2 Reject invalid invocations and input with actionable stderr, nonzero status and empty stdout. Cover command behavior with unit tests.

## 3. Acceptance

- [ ] 3.1 Exercise the built binary end to end for successful reads, unchanged files and failure behavior.
- [ ] 3.2 Run `go test ./internal/... ./cmd/...` and `go test -count=1 ./e2e/...` in CI.
