/bin/bash -s v0.25.0 <<'SH'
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
