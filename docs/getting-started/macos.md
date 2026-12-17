# Install or upgrade doct on macOS

On macOS 15, install a prebuilt `doct` for Apple silicon (`arm64`) or Intel
(`amd64`). Use the **direct** method with the Mac's built-in tools, or use
**Homebrew** if you already have a working native installation. You need an
internet connection for the downloads, but not for local review. Neither
method requires Go, a checkout, a GitHub account, or an editor plugin.
For other systems, [install with Go](installation.md).

- **First install:** [Choose a release and method](#choose-a-release-and-method),
  then [check the active copy](#check-the-active-copy).
- **Upgrade:** [Back up your review](#before-replacing-a-copy) first. After
  installation, [verify that the discussion is unchanged](#open-a-local-review).

## Before replacing a copy

1. Run `command -v doct` and, if it's your trusted copy, `doct version`.
   Record the path and version.
2. Save your work. Send queued feedback or copy it somewhere private before
   closing the review. Ask other reviewers to pause writes. Stop running
   doct processes.
3. Back up your Markdown and its adjacent `.doct.json` file together.
   To compare them after the upgrade, record both checksums and the
   discussion privately. For a file named `plan.md`, run:

   ```sh
   shasum -a 256 plan.md plan.md.doct.json
   doct threads plan.md --json
   ```

   Note the document and thread IDs, passage, authors, comment, and replies.
   You don't need to initialize, export, or migrate the review.

## Choose a release and method

**These executables aren't Apple Developer ID signed or notarized.** A
checksum isn't macOS approval. If Gatekeeper or local policy blocks the
installation, stop and ask your administrator about an approved method.
Don't disable protections or strip quarantine attributes.

1. Open [v0.17.0](https://github.com/astrojerms/doct/releases/tag/v0.17.0)
   in `astrojerms/doct`. Use only a published release with a **SHA-256 of
   `SHA256SUMS`** in its notes and the four named assets below. If these
   aren't available, stop. Don't use GitHub's source archives. For a later
   upgrade choose a [newer release](https://github.com/astrojerms/doct/releases)
   and change the tag on the first line of the block to match its notes.
   For v0.17.0 the list is `SHA256SUMS` and covers `doct.rb`,
   `doct-v0.17.0-darwin-arm64.tar.gz` and `doct-v0.17.0-darwin-amd64.tar.gz`.
2. Use a native Terminal, not Rosetta. Choose **one** method on the first
   line, leaving the rest of the block intact:
   - `direct` installs or replaces `~/.local/bin/doct`. Use only a directory
     you control and a destination you intend to replace.
   - `install` creates a dedicated `local/doct` tap in Homebrew. Use this
     for the first Homebrew install, including when switching from a Go
     install. Don't reuse an unrelated tap.
   - `upgrade` refreshes **that same tap** with the new release's verified
     `doct.rb` before `brew upgrade`. Use this if you installed an earlier
     version such as v0.16.0 through the tap. `brew update` alone won't
     update this local formula.
     There is no remote tap to clone or push.
3. Run the whole block. If Homebrew asks for approval, approve only the
   intended local formula. At the checksum prompt, paste the 64 lowercase hex digits
   from the notes, **not** a digest calculated from the download itself.
   The formula is executable Ruby. Like the binary, it must be verified
   **before use**. These hashes check the bytes against the release notes;
   they aren't signatures and can't protect you from a compromised release
   source. If in doubt, confirm the digest independently with the publisher.

```sh
/bin/bash -s direct v0.17.0 <<'SH'
set -euo pipefail
method=$1
tag=$2
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
case $(uname -m) in
  arm64) arch=arm64 ;;
  x86_64) [[ $(sysctl -in sysctl.proc_translated) != 1 ]]; arch=amd64 ;;
  *) exit 1 ;;
esac
case $method in
  direct) asset=doct-$tag-darwin-$arch.tar.gz ;;
  install|upgrade) asset=doct.rb ;;
  *) exit 1 ;;
esac
printf 'SHA-256 of SHA256SUMS for %s: ' "$tag"
IFS= read -r pin </dev/tty
[[ $pin =~ ^[0-9a-f]{64}$ ]]
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
fetch() {
  curl -q -fLsS --proto '=https' -o "$1" \
    "https://github.com/astrojerms/doct/releases/download/$tag/$1"
}
fetch SHA256SUMS
printf '%s  SHA256SUMS\n' "$pin" | shasum -a 256 -c -
awk -v tag="$tag" '
  length($1) == 64 && $1 ~ /^[0-9a-f]+$/ && substr($0, 65, 2) == "  " {
    seen[substr($0, 67)]++
  }
  END { exit !(NR == 3 && seen["doct.rb"] == 1 &&
    seen["doct-" tag "-darwin-arm64.tar.gz"] == 1 &&
    seen["doct-" tag "-darwin-amd64.tar.gz"] == 1) }
' SHA256SUMS
fetch "$asset"
checksum=$(shasum -a 256 "$asset")
grep -Fx "$checksum" SHA256SUMS

if [[ $method == direct ]]; then
  tar -xzf "$asset" doct
  [[ $(./doct version) == "doct $tag" ]]
  bin=$HOME/.local/bin
  mkdir -p "$bin"
  [[ ! -L $bin/doct && ! -d $bin/doct ]]
  install -m 0755 doct "$bin/doct"
else
  root=$(brew --prefix)
  cellar=$(brew --cellar)
  tap=$(brew --repository local/doct)
  receipt() {
    [[ $(plutil -extract source.tap raw "$1/INSTALL_RECEIPT.json") == local/doct ]]
  }
  if [[ $method == install ]]; then
    for path in "$cellar/doct" "$root/opt/doct" "$root/bin/doct" "$tap"; do
      [[ ! -e $path && ! -L $path ]] || { echo "Already present: $path"; exit 1; }
    done
    HOMEBREW_DEVELOPER=1 brew tap-new --no-git local/doct
    # Record the verified formula checksum and Homebrew's new tap for recovery.
    (
      cd "$tap"
      printf '%s\n' "$checksum"
      /usr/bin/find -s . -type f ! -path ./.doct-setup -exec shasum -a 256 {} +
      /usr/bin/find -s . ! -type f -print0
    ) > "$tap/.doct-setup"
  else
    receipt "$root/opt/doct"
  fi
  [[ -d $tap/Formula && ! -L $tap && ! -L $tap/Formula && ! -e $tap/.git ]]
  install -m 0644 doct.rb "$tap/Formula/doct.rb"
  brew "$method" --formula local/doct/doct </dev/tty
  brew list --versions local/doct/doct
  keg=$cellar/doct/${tag#v}
  receipt "$keg"
  bin=$keg/bin
  [[ $root/bin/doct -ef $bin/doct ]]
fi
[[ $("$bin/doct" version) == "doct $tag" ]]
printf 'Installed %s/doct: doct %s\n' "$bin" "$tag"
SH
```

Look for `Installed` followed by the executable path and version. If you see
it, [check the active copy](#check-the-active-copy). If the block stops
earlier, check the method, tag, digest, network, and any Homebrew errors.
Don't force links over another installation or skip verification.

The block verifies the checksum list and selected download. For Homebrew,
`tap-new` uses developer mode for that command only, without setting up Git.
Homebrew checks the native archive against the hash in the verified formula.
Look for `0.17.0` (or your chosen version) in `brew list --versions
local/doct/doct`, not just a new formula on disk. The block also checks the
installation receipt's `source.tap` and that Homebrew linked that version.

## Recover an interrupted first Homebrew install

If you saw **Created local/doct** but the archive download failed, you
may have a tap without an installed package. `install` won't replace a tap;
`upgrade` and `uninstall` need an installation. Wait for Homebrew to finish.
**Only** if you created this tap with the block above, never used it for
anything else and haven't changed it, run this cleanup. It checks for an
installation and compares the tap with the setup record before removing
formula trust and the tap. Don't use it after an upgrade or on someone
else's tap, even if the name matches.

```sh
/bin/bash <<'CLEANUP'
set -euo pipefail
root=$(brew --prefix)
cellar=$(brew --cellar)
tap=$(brew --repository local/doct)
for path in "$cellar/doct" "$root/opt/doct" "$root/bin/doct"; do
  [[ ! -e $path && ! -L $path ]] || { echo "Already present: $path"; exit 1; }
done
(
  [[ ! -L $tap && ! -L $tap/Formula && ! -e $tap/.git ]]
  cd "$tap"
  [[ -f .doct-setup && ! -L .doct-setup ]]
  if [[ -e Formula/doct.rb || -L Formula/doct.rb ]]; then
    [[ -f Formula/doct.rb && ! -L Formula/doct.rb ]]
    [[ $(cd Formula && shasum -a 256 doct.rb) == "$(head -n 1 .doct-setup)" ]]
  fi
  {
    head -n 1 .doct-setup
    /usr/bin/find -s . -type f ! -path ./.doct-setup ! -path ./Formula/doct.rb \
      -exec shasum -a 256 {} +
    /usr/bin/find -s . ! -type f -print0
  } | cmp - .doct-setup
)
brew untrust --formula local/doct/doct
brew untap local/doct
echo 'Ready for a fresh install'
CLEANUP
```

After **Ready for a fresh install**, either stop here or fix the original
problem and repeat the [whole install block](#choose-a-release-and-method)
with `install` and the digest from the release notes. If cleanup stops,
leave the tap and any installation intact. Check Homebrew's diagnostics
and the [active copy](#check-the-active-copy); don't force an untap.

## Check the active copy

Your shell or editor might still run an older copy. Run **one** of the next
two commands for your installation method. To keep the change, add that
line to your shell startup file.

```sh
export PATH="$HOME/.local/bin:$PATH"       # direct
```

```sh
export PATH="$(brew --prefix)/bin:$PATH"  # Homebrew
```

Clear the shell's cached command paths and check both version commands:

```sh
hash -r
command -v doct
doct version
doct --version
```

Expect the selected path and `doct v0.17.0` twice (or your chosen tag).
If you still see `doct v0.16.0`, `devel`, a different version or a different
path, use `type -a doct` to find aliases, functions or an older copy earlier
on `PATH`. Check the full installed path printed above directly. For Homebrew
also compare `"$(brew --prefix local/doct/doct)/bin/doct" version`. Fix
path order or explicit executable settings, open a fresh shell and check
again. Restart servers, editors, and MCP sessions. Update Git merge drivers
and [other clients sharing the review](installation.md#upgrade-a-shared-review).

## Open a local review

**First install:** [Post a comment on a disposable sample](first-review.md).

**Upgrade:** Inspect the same pair you backed up. Use the original filename
and directory. These commands don't add a reply or change either file:

```sh
doct threads plan.md --json
shasum -a 256 plan.md plan.md.doct.json
```

Compare the document and thread IDs, passage, authors, messages, and both
checksums with your earlier results. If they match, you can resume the
review. If they differ, stop and check the paths and whether anyone wrote
to the files. Keep both copies until you understand the difference.

If doct reports an unsupported review version, listing and replying fail
without rewriting either file. Keep the pair intact and get a
[compatible release](installation.md#upgrade-a-shared-review). Don't lower
the version by hand, delete the `.doct.json` file, or reinitialize.

## Uninstall

Save unfinished work and stop running clients first. If you used a build
with `doct setup install`, [uninstall the skill](../integrations/agent-hosts.md#refresh-or-remove-the-skill)
with that build before removing the executable. Skip this step for v0.17.0.

For direct installation remove just your installed
copy with `rm -i "$HOME/.local/bin/doct"`. For Homebrew, if this is the
dedicated tap you created above and doct is installed (otherwise see
[interrupted installation](#recover-an-interrupted-first-homebrew-install)):

```sh
brew uninstall --formula local/doct/doct && brew untap local/doct
```

Remove any startup changes you no longer need and check `command -v doct`
again for older copies. Uninstalling the executable doesn't delete documents,
reviews or private history.
