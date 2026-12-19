# Install or upgrade doct on Linux

Install `doct` in `~/.local/bin` on x86-64 (`amd64`) or AArch64 (`arm64`).
You need a terminal, Bash, `curl`, `awk`, `grep`, GNU coreutils (including
`sha256sum`), `tar`, and `gzip`. You need internet access to download the
release, not for local reviews. You don't need Go, a checkout, a package
manager, an account, or `sudo`.

- **First install:** [Verify and install the download](#verify-and-install-the-download).
- **Upgrade:** [Back up your review](#before-replacing-a-copy) first.
- **Other options:** [Install with Go](installation.md) or [install on macOS](macos.md).

## Before replacing a copy

1. Run `command -v doct`. If you trust that copy, run `doct version`.
   Record the path and version. A Go installation in another directory
   will stay there.
2. Send queued feedback or copy unsent text somewhere private before
   closing the review. Pause writes with other reviewers and stop running
   doct clients and servers. Back up your Markdown and its
   discussion file together. For [workspace storage](../reference/storage.md#storage-and-safety),
   use the workspace's review location, not an adjacent file.
3. For a review stored as `plan.md` and `plan.md.doct.json`, record the
   checksums, document and thread IDs, quote, authors, and messages privately:

   ```sh
   sha256sum plan.md plan.md.doct.json
   doct threads plan.md --json
   ```

## Verify and install the download

1. Open [v0.20.0 in astrojerms/doct](https://github.com/astrojerms/doct/releases/tag/v0.20.0)
   once published. Use only a release with a `SHA256SUMS:` line in its
   notes and these six assets. Ignore GitHub's source archives.

   | `uname -m` | Linux download |
   | --- | --- |
   | `x86_64` | `doct-v0.20.0-linux-amd64.tar.gz` |
   | `aarch64` | `doct-v0.20.0-linux-arm64.tar.gz` |

   The other files are `SHA256SUMS`, `doct.rb`,
   `doct-v0.20.0-darwin-amd64.tar.gz`, and `doct-v0.20.0-darwin-arm64.tar.gz`.
   For [another release](https://github.com/astrojerms/doct/releases)
   starting with v0.18.0, use its tag in the filenames and on the first
   line of the block.
2. Copy the **64 lowercase hex digits** after `SHA256SUMS:` from the notes
   for that tag. This pins the checksum list. Don't use a hash you computed
   from the download. Checksums aren't signatures: if you don't trust the
   release page, confirm the digest independently with the publisher.
3. **This replaces `~/.local/bin/doct` if present.** Use only a directory
   you control and a file you intend to replace. Run the whole block and
   paste the digest at the prompt. It downloads the list and only the
   matching archive, checks both before extraction, and checks the version
   before replacing your copy.

```sh
/bin/bash -s v0.20.0 <<'SH'
set -euo pipefail
export LC_ALL=C
tag=$1
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
case "$(uname -s):$(uname -m)" in
  Linux:x86_64) arch=amd64 ;;
  Linux:aarch64) arch=arm64 ;;
  *) echo 'Expected Linux x86_64 or aarch64' >&2; exit 1 ;;
esac
asset=doct-$tag-linux-$arch.tar.gz
printf 'SHA-256 of SHA256SUMS for %s: ' "$tag"
IFS= read -r pin </dev/tty
[[ $pin =~ ^[0-9a-f]{64}$ ]]
[[ $HOME == /* && $HOME != / ]]
bin=$HOME/.local/bin
[[ ! -L $HOME/.local && ! -L $bin && ! -L $bin/doct ]]
[[ ! -e $bin/doct || -f $bin/doct ]]
mkdir -p "$bin"
work=$(mktemp -d "$bin/.doct.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
cd "$work"
fetch() {
  curl -q -fLsS --proto '=https' -o "$1" \
    "https://github.com/astrojerms/doct/releases/download/$tag/$1"
}
fetch SHA256SUMS
printf '%s  SHA256SUMS\n' "$pin" | sha256sum -c -
awk -v tag="$tag" '
  length($1) == 64 && $1 ~ /^[0-9a-f]+$/ && substr($0, 65, 2) == "  " {
    seen[substr($0, 67)]++
  }
  END { exit !(NR == 5 && seen["doct.rb"] == 1 &&
    seen["doct-" tag "-darwin-arm64.tar.gz"] == 1 &&
    seen["doct-" tag "-darwin-amd64.tar.gz"] == 1 &&
    seen["doct-" tag "-linux-arm64.tar.gz"] == 1 &&
    seen["doct-" tag "-linux-amd64.tar.gz"] == 1) }
' SHA256SUMS
fetch "$asset"
checksum=$(sha256sum "$asset")
grep -Fx "$checksum" SHA256SUMS
tar -xzf "$asset" doct
[[ -f doct && ! -L doct ]]
chmod 0755 doct
[[ $(./doct version) == "doct $tag" ]]
mv -T doct "$bin/doct"
printf 'Installed %s/doct: doct %s\n' "$bin" "$tag"
SH
```

Look for **Installed** with the path and tag. `SHA256SUMS: OK` alone only
confirms the list. If the block stops early, check the platform, tag,
digest, connection, directory permissions, and any symbolic links. A
failed checksum leaves your previous executable in place. Don't extract
or run a failed download. Resolve the discrepancy with the publisher
before repeating the whole block.

## Check the active copy

Put the installation first on `PATH` and clear the shell's cached paths:

```sh
export PATH="$HOME/.local/bin:$PATH"
hash -r
command -v doct
```

Expect the path printed after **Installed**. If it differs, check `type -a doct`
for aliases, functions, or other copies. Once the path matches, run:

```sh
doct version
doct --version
doct doctor
```

Expect `doct v0.20.0` twice (or your chosen tag). `doctor` identifies the
running executable and checks the default Codex skill without changing it.
`absent` is fine for local reviews. If the result surprises you, compare
`"$HOME/.local/bin/doct" doctor` and check your editor's executable setting.

To keep the change, add the `export` line to your shell startup file and
check again in a new shell. Restart editors, servers, and agent hosts.
Before reporting feedback addressed or accepting a proposal with v0.20.0,
[upgrade everyone sharing the review](installation.md#upgrade-a-shared-review)
to v0.20.0 or later. Those writes require format 7, which older copies can't
open. Sending a queued reply requires at least v0.19.0 (format 6).

## Open a local review

**First install:** Run `doct demo` to [try a comment on a sample](first-review.md).

**Upgrade:** In the original directory, inspect the same pair before writing:

```sh
doct threads plan.md --json
sha256sum plan.md plan.md.doct.json
```

Reading doesn't migrate the discussion. Compare both checksums and the
thread details with your earlier results. If they differ, stop, keep both
copies, and check the paths and any intervening writes. If doct reports an
unsupported review version, listing and replying fail without rewriting the
pair. Get a [compatible version](installation.md#upgrade-a-shared-review).
Don't edit the version, delete the discussion, or reinitialize it.

## Manage an optional skill

For Codex, run the following commands. For Claude Code, replace `--host codex`
with `--host claude` throughout. Use `install` again to refresh an `outdated`
managed copy after upgrading doct.

```sh
doct setup install --host codex
doct doctor --host codex
```

Expect `current` for the selected file. Activation is unknown: [reload and
check the skill in the host](../integrations/agent-hosts.md#install-the-skill).
Preserve `modified` or `unmanaged` copies instead of forcing a replacement.

## Uninstall

Save unfinished work and stop running clients. If you installed a managed
skill, disable it in the host and [remove that skill](../integrations/agent-hosts.md#refresh-or-remove-the-skill)
**before** removing the executable. Use the original host or `--skills-dir`.
For example, for Codex:

```sh
doct setup uninstall --host codex
doct doctor --host codex
```

Expect `absent`. Reload the host. Confirm `~/.local/bin/doct` is the copy
you installed here, then remove only that file:

```sh
rm -i "$HOME/.local/bin/doct"
hash -r
command -v doct
```

No result means the shell no longer finds doct. A different path identifies
another copy. Remove the startup change only if you no longer need it.
Keep other skills, documents, discussions, and private review data intact.
