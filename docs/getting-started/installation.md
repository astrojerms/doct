# Install or upgrade with Go

Use Go 1.25 or later. If you're on macOS 15 and don't have Go, you can
[install a verified prebuilt release](macos.md) instead.

1. Check your Go version with `go version`. If you're upgrading, save any
   unfinished work before stopping running clients. For a shared discussion,
   [plan the upgrade with other reviewers](#upgrade-a-shared-review).
2. Install the latest [published release](https://github.com/astrojerms/doct/releases):

   ```sh
   go install github.com/astrojerms/doct/cmd/doct@latest
   ```

   The same command upgrades an earlier Go installation. To select a
   specific release, replace `@latest` with its tag, such as `@v0.17.0`.
   To build an unreleased version from a trusted checkout, run
   `go install ./cmd/doct` at the repository root instead.

## Check which copy runs

In the shell where you'll use doct, run:

```sh
command -v doct
doct version
```

Expect a path to the installed executable and a line like `doct v0.17.0`.
Both `doct version` and `doct --version` work offline. They report the
version Go embedded in the running copy. A checkout build can show a
pseudo-version or a `+dirty` suffix. If version information is missing,
as in some builds from source ZIP files, you'll see `doct devel`.

Restart running servers, editors, agent hosts, and Model Context Protocol
(MCP) sessions to use the new copy. If the version matches your selection,
[try your first review](first-review.md).

## Fix a missing or stale Go install

If the command isn't found or the path points to an older installation,
put Go's install directory first on `PATH`. If `go env GOBIN` is empty,
Go uses `bin` under the first `GOPATH` entry. In a Unix shell, run:

```sh
doct_bin=$(go env GOBIN)
if [ -z "$doct_bin" ]; then
  go_path=$(go env GOPATH)
  doct_bin="${go_path%%:*}/bin"
fi
export PATH="$doct_bin:$PATH"
hash -r
command -v doct
doct version
```

To keep the change, put the same directory first on `PATH` in your shell
startup file. Open a new shell and check the path and version again. If a
different copy still runs, [check for an override](../troubleshooting.md#doct-is-missing-or-reports-the-wrong-version).

## Optional: Set up an agent

You don't need a skill to use the terminal or browser. To have an agent
present answers, check `doct setup --help`. The v0.17.0 release doesn't
include `setup`. Use the [manual installation](../integrations/agent-hosts.md#install-the-skill)
or, with Go 1.25 or later, run these commands at the root of a trusted
checkout that includes `setup`:

```sh
go install ./cmd/doct
command -v doct
doct setup --help
```

If help lists `install`, `status`, and `uninstall`, [choose the host's skills directory](../integrations/agent-hosts.md#install-the-skill).
After upgrading doct, refresh each managed skill separately.

## Remove a Go installation

Save unfinished work and stop running clients. If you used `setup`,
[uninstall the skill](../integrations/agent-hosts.md#refresh-or-remove-the-skill)
before removing the executable. Check `command -v doct` against the
[Go installation directory](#fix-a-missing-or-stale-go-install). Remove only
that `doct` executable, not the directory. Run `hash -r` and check
`command -v doct` again for other copies. Keep your documents, sidecars,
and private data.

## Upgrade a shared review

Before anyone writes with a new feature, upgrade **all** copies that use
that discussion, including servers, MCP processes, and Git merge drivers.
Keep a backup of the Markdown and the adjacent `.doct.json` discussion
file together. Reading a discussion doesn't migrate it. Some writes raise
the [review format version](../reference/storage.md#review-format-versions),
after which older copies can refuse to open the file.

For example, posting or sending a comment on a diagram element requires
**doct v0.13.0 or later** and writes format 5. Listing targets, following
references, and drafting comments don't upgrade the review.

The [Vim](../integrations/vim.md), [GitHub](../integrations/github.md), and
[guarded reply](../integrations/vim.md#guard-a-local-reply) examples require
v0.16.0 or later. For [terminal views and previews](../guides/terminal.md#choose-a-reading-view),
use v0.17.0 or later, or build from this checkout.
