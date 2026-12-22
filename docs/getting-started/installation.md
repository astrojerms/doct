# Install or upgrade with Go

Starting with v0.25.0, `go install` is the only supported way to install
a doct release. You need [Go](https://go.dev/doc/install) 1.25.0 or later
and an internet connection to install. Local reviews don't need Go or
internet access once doct is installed.

1. Check your Go version with `go version`. If you're upgrading, save any
   unfinished work before stopping running clients. For a shared discussion,
   [plan the upgrade with other reviewers](#upgrade-a-shared-review).
   If you installed with Homebrew or a binary archive, [follow the migration
   steps](#switch-from-homebrew-or-a-binary-archive) before installing.
2. Choose a [published release](https://github.com/astrojerms/doct/releases).
   For example, when v0.25.0 is available, install it with:

   ```sh
   go install github.com/astrojerms/doct/cmd/doct@v0.25.0
   ```

   To use the latest published version, replace `@v0.25.0` with `@latest`.
   To build an unreleased version from a trusted checkout, run
   `go install ./cmd/doct` at the repository root instead.

## Check which copy runs

In the shell where you'll use doct, run:

```sh
command -v doct
doct version
```

Expect a path to the installed executable and a line like `doct v0.25.0`.
Both `doct version` and `doct --version` work offline. They report the
version Go embedded in the running copy. A checkout build can show a
pseudo-version or a `+dirty` suffix. If version information is missing,
as in some builds from source ZIP files, you'll see `doct devel`.

Restart running servers, editors, agent hosts, and Model Context Protocol
(MCP) sessions to use the new copy. If the version matches your selection,
[try your first review](first-review.md).

## Switch from Homebrew or a binary archive

You can keep running your existing native copy without installing Go.
To upgrade to v0.25.0 or later, install with Go instead of refreshing the
old formula or downloading another binary archive.

1. Run `command -v doct` and `doct version` to record the old executable's
   path and version. Save unfinished feedback, stop running doct clients
   and servers, and back up the Markdown and its discussion file together.
   For separately stored workspace reviews, back up the
   [workspace review location](../reference/storage.md#storage-and-safety).
2. Install your chosen published tag with `go install` as shown above.
   If the Go install directory already contains the old executable, choose
   a different user-owned directory: create it and set `GOBIN` to its
   absolute path for the install command. Keep the old copy until you verify
   the upgrade.
3. Put the Go install directory first on [`PATH`](#fix-a-missing-or-stale-go-install)
   and [check which copy runs](#check-which-copy-runs). If you set `GOBIN` for
   just the install command, use that directory in your `PATH` instead.
   Update any explicit executable paths in editors or agent hosts.
4. With the new executable, run `doct threads plan.md` before writing,
   substituting your Markdown file's path. If you use workspace storage,
   [open the existing workspace review](../guides/workspaces.md) instead.
   Your discussions should appear without a conversion. If they don't,
   keep both files and check the review location and format.
5. Optional: Keep the older copy off the active path, or remove it after
   verifying your upgrade. If you installed from the dedicated Homebrew
   tap, run `brew uninstall --formula local/doct/doct` to remove that
   package. If you installed from an archive, remove only the old `doct`
   executable you identified in step 1, not its directory. Don't remove
   documents, sidecars, workspace reviews, private data, or skills to
   change installation methods.

For earlier native releases, see the historical
[Linux archive instructions](linux.md) or
[macOS archive and Homebrew instructions](macos.md). These releases stay
available and don't require Go.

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

You don't need a skill to use the terminal or browser. On Linux and macOS
with v0.18.0 or later, check the executable and one skill offline. For
Codex, run:

```sh
doct doctor --host codex
```

For Claude Code, use `doct doctor --host claude`. For another location,
use `--skills-dir` instead of `--host`. `doctor` reports the running path,
version, skill path, status, and next step without installing anything.
[Install or refresh each skill separately](../integrations/agent-hosts.md#install-the-skill).
Even `current` doesn't mean the host loaded the skill. Reload and check
it in the host.

The v0.17.0 release doesn't include `demo`, `doctor`, or `setup`. For that
release, [install the skill manually](../integrations/agent-hosts.md#install-the-skill).
Installing the skill doesn't start an agent. To [discuss design decisions
with the local Python host](../integrations/agent-hosts.md#discuss-a-design-decision),
use doct v0.21.0 or later and a matching checkout.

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

**Before posting or sending a [technical artifact member comment](../guides/diagrams-and-images.md#review-a-technical-design),
upgrade every reader and writer to doct v0.25.0 or later.** The first
such comment writes format 9, which v0.24.1 can't open. Opening a
preview, drafting a comment, or discussing a whole fence doesn't
require format 9.

**Before sending a design answer, upgrade every reader and writer to
doct v0.21.0 or later**, including agents and offline copies. The first
answer sent in a presentation writes format 8, even if the answer is
“No” or an empty checklist. Viewing questions, drafting answers, and
rejected submissions don't upgrade a discussion. With v0.20.0, you can
still read the Markdown but can't list threads or reply after that send.
Withdrawing or purging an answer doesn't lower the format version.

**Before reporting feedback addressed or recording an applied revision,
upgrade every reader and writer to doct v0.20.0 or later.**
The first [address evidence](../reference/review-commands.md#report-addressed-feedback)
or the first acceptance that records its applied revision writes format 7.
v0.19.0 can't open that file. Reading, `doct round`, marking a review
pass, replying, and rejecting don't require format 7.

**Before sending a queued reply, upgrade every reader and writer to
doct v0.19.0 or later.** This includes agents and offline copies. The first
[review you send](working-with-agents.md#send-a-review) that includes a
reply writes format 6. v0.18.0 can't open that file. Saving a private draft,
posting an immediate reply, sending only new comments or a note, and
finishing don't require format 6.

Posting or sending a comment on a diagram element requires
**doct v0.13.0 or later** and writes format 5. Listing targets, following
references, and drafting comments don't upgrade the review.

The [Vim](../integrations/vim.md), [GitHub](../integrations/github.md), and
[guarded reply](../integrations/vim.md#guard-a-local-reply) examples require
v0.16.0 or later. For [terminal views and previews](../guides/terminal.md#choose-a-reading-view),
use v0.17.0 or later, or build from this checkout.
