/bin/bash -s direct v0.25.0 <<'SH'
set -euo pipefail
[[ $(uname -s) == Darwin ]]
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
  END { exit !(NR == 5 && seen["doct.rb"] == 1 &&
    seen["doct-" tag "-darwin-arm64.tar.gz"] == 1 &&
    seen["doct-" tag "-darwin-amd64.tar.gz"] == 1 &&
    seen["doct-" tag "-linux-arm64.tar.gz"] == 1 &&
    seen["doct-" tag "-linux-amd64.tar.gz"] == 1) }
' SHA256SUMS
fetch "$asset"
checksum=$(shasum -a 256 "$asset")
grep -Fx "$checksum" SHA256SUMS

if [[ $method == direct ]]; then
  tar -xzf "$asset" doct
  [[ $(./doct version) == "doct $tag" ]]
  [[ $HOME == /* && $HOME != / ]]
  bin=$HOME/.local/bin
  [[ ! -L $HOME/.local && ! -L $bin && ! -L $bin/doct ]]
  [[ ! -e $bin/doct || -f $bin/doct ]]
  mkdir -p "$bin"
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
