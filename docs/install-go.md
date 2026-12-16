# Install or upgrade with Go

On macOS you can also [install without Go](installation.md).

**With Go 1.25 or later**, install the latest [published release](https://github.com/astrojerms/doct/releases)
or replace `@latest` with a specific tag:

```sh
go install github.com/astrojerms/doct/cmd/doct@latest
```

To install from a checkout before a tag is available, run
`go install ./cmd/doct` at the repository root. The [Vim](editor.md),
[GitHub](github.md) and [guarded reply](editor.md#guard-a-local-reply)
examples need v0.16.0 or later. For the [terminal views and previews](terminal.md#choose-a-reading-view),
use **v0.17.0 or this checkout**.

## Check which copy runs

```sh
command -v doct
doct version
```

`doct version` and `doct --version` work offline. Both print `doct` followed
by the version Go embedded in the binary, including the leading `v` on a
release tag. A checkout build may show a pseudo-version or a `+dirty` suffix.
Without version information, as when building from a source ZIP, you'll see
`doct devel`.

## Fix a missing or stale Go install

Put Go's install directory first on `PATH`.
If `go env GOBIN` prints nothing, Go uses `bin` under the first `GOPATH`
entry. In a Unix shell:

```sh
doct_bin=$(go env GOBIN)
if [ -z "$doct_bin" ]; then
  go_path=$(go env GOPATH)
  doct_bin="${go_path%%:*}/bin"
fi
export PATH="$doct_bin:$PATH"
command -v doct
doct version
```

To keep the change, put that directory first on `PATH` in your shell's
startup file. Restart any running doct servers and MCP sessions to use
the new binary.

## Upgrade a shared review

**Upgrade everyone sharing a review**, including servers, MCP clients and
Git merge drivers. Some actions change the [review format](storage.md#review-format-versions)
when you save. Older copies of doct can then refuse to open the review.
For example, posting or sending an artifact comment requires **doct v0.13.0
or later** and writes format version 5. Listing targets, following references
and drafting comments don't upgrade the review.

[Try a review from the command line](cli.md#try-a-review).
