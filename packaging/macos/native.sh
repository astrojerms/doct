#!/bin/bash
# Run on a disposable GitHub-hosted Mac, after bundle verification. The runner
# supplies the previous release from source; neither installation needs Go.
set -euo pipefail

fail() { echo "$*" >&2; exit 1; }
[[ $# == 3 && ($1 == candidate || $1 == published) ]] ||
    fail 'usage: bash packaging/macos/native.sh candidate|published arm64|amd64 VERIFIED_BUNDLE'
mode=$1
arch=$2
bundle=$(cd "$3" && pwd -P)
version=$(<packaging/macos/version)
previous=v0.16.0
previous_commit=dcdb9c38cb3c915a98ed502b9ef46dabfc0f9a8a

[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]] ||
    fail 'Homebrew test requires a disposable GitHub-hosted runner'
[[ $(sw_vers -productVersion) == 15.* ]] || fail 'expected macOS 15'
case "$arch:${RUNNER_ARCH}:$(uname -m)" in
    arm64:ARM64:arm64) cpu=arm64 ;;
    amd64:X64:x86_64) cpu=x86_64 ;;
    *) fail "not a native $arch runner" ;;
esac
[[ $(sysctl -in sysctl.proc_translated) != 1 ]] || fail 'unexpected Rosetta session'

work=$(mktemp -d "$RUNNER_TEMP/doct.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work"/{empty,home,old,unpacked,bin,direct,brew}
git clone -q --no-checkout . "$work/source"
(
    cd "$work/source"
    [[ $(git rev-parse "refs/tags/$previous^{commit}") == "$previous_commit" ]] ||
        fail "wrong $previous baseline"
    git checkout -q --detach "$previous_commit"
    CGO_ENABLED=0 go build -trimpath -buildvcs=true -o "$work/old/doct" ./cmd/doct
)
tar -xzf "$bundle/doct-$version-darwin-$arch.tar.gz" -C "$work/unpacked"

# Only the copies under test are on doct's PATH. No server, network, account,
# toolchain or existing user configuration is available to the review commands.
run_doct() {
    /usr/bin/env -i HOME="$work/home" PATH="$review_path" /usr/bin/sandbox-exec \
        -p '(version 1) (allow default) (deny network*)' "$active" "$@"
}

check_active() {
    local bin=$1 tag=$2 expected=$3 option
    review_path="$bin:${4:-$work/old}"
    active=$(PATH="$review_path" command -v doct)
    echo "$mode $arch: $active ($tag)"
    [[ $active == "$bin/doct" ]] || fail 'wrong doct on PATH'
    cmp "$expected" "$active"
    [[ $(lipo -archs "$active") == "$cpu" ]] || fail "expected thin $cpu executable"
    printf 'doct %s\n' "$tag" > "$work/expected"
    for option in version --version; do
        (cd "$work/empty" && run_doct "$option") > "$work/actual"
        cmp "$work/expected" "$work/actual"
    done
}

start_review() {
    printf 'Café: worker\r\n' > original.md
    cp original.md plan.md
    run_doct comment plan.md --quote worker --author Sam --body 'Ready?' --json > comment.json
    id=$(jq -er '.thread.id | select(length > 0)' comment.json)
    run_doct reply plan.md "$id" --author Kai --body 'Yes.'
    cmp original.md plan.md
    cp plan.md.doct.json saved.json
}

inspect_review() {
    run_doct threads plan.md --json > view.json
    jq -e --slurpfile saved saved.json --argjson count "$1" '
        $saved[0] as $old |
        .document_id == $old.document_id and (.document_id | length > 0) and
        (.threads | length == 1) and
        (.threads[0] |
            .id == $old.threads[0].id and .original_quote == "worker" and
            .anchor == $old.threads[0].anchor and .anchor.quote == "worker" and
            .location.state == "attached" and .location.start == 7 and .location.end == 13 and
            .messages[:2] == $old.threads[0].messages and
            (.messages | map([.author, .body])) ==
                [["Sam", "Ready?"], ["Kai", "Yes."], ["Jo", "Thanks!"]][:$count])
    ' view.json > /dev/null
    cmp original.md plan.md
}

reject_future() {
    if run_doct "$@" 2> error; then fail "accepted future review: $1"; fi
    grep -F 'unsupported review version 999' error
    cmp original.md plan.md
    cmp future.json plan.md.doct.json
}

resume_review() {
    inspect_review 2
    cmp saved.json plan.md.doct.json
    run_doct reply plan.md "$id" --author Jo --body 'Thanks!'
    inspect_review 3
    jq '.version = 999' plan.md.doct.json > future.json
    cp future.json plan.md.doct.json
    reject_future threads plan.md --json
    reject_future reply plan.md "$id" --author Jo --body 'Must not be saved'
}

# Exercise the actual offline cleanup instructions in a separate shell.
sed -n "/^\\/bin\\/bash <<'CLEANUP'$/,/^CLEANUP$/p" docs/getting-started/macos.md > "$work/cleanup.sh"

cd "$work/direct"
install -m 0755 "$work/old/doct" "$work/bin/doct"
check_active "$work/bin" "$previous" "$work/old/doct"
start_review
install -m 0755 "$work/unpacked/doct" "$work/bin/doct"
# A stale copy earlier in PATH still wins, even after replacing the direct install.
check_active "$work/old" "$previous" "$work/old/doct" "$work/bin"
check_active "$work/bin" "$version" "$work/unpacked/doct"
resume_review

cd "$work/brew"
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1 HOMEBREW_NO_INSTALL_CLEANUP=1
export HOMEBREW_CACHE="$work/cache" XDG_CONFIG_HOME="$work/config"
prefix=$(brew --prefix)
cellar=$(brew --cellar)
[[ ! -e $cellar/doct && ! -e $prefix/bin/doct && ! -L $prefix/bin/doct ]] ||
    fail 'expected a fresh Homebrew installation without doct'
tap=$(brew --repository local/doct)
formula=$tap/Formula/doct.rb

create_tap() {
    local checksum
    checksum=$(shasum -a 256 doct.rb)
    HOMEBREW_DEVELOPER=1 brew tap-new --no-git local/doct
    (
        cd "$tap"
        printf '%s\n' "$checksum"
        /usr/bin/find -s . -type f ! -path ./.doct-setup -exec shasum -a 256 {} +
        /usr/bin/find -s . ! -type f -print0
    ) > "$tap/.doct-setup"
    install -m 0644 doct.rb "$formula"
}

check_brew() {
    local keg="$cellar/doct/${1#v}"
    brew list --versions local/doct/doct
    [[ $(plutil -extract source.tap raw "$keg/INSTALL_RECEIPT.json") == local/doct ]] ||
        fail "wrong tap for $keg"
    [[ $prefix/bin/doct -ef $keg/bin/doct ]] || fail "expected $keg to be linked"
    check_active "$prefix/bin" "$1" "$2"
}

# Keep the real archive pins but give Homebrew a corrupt local download.
# The failure must be the checksum rejection, not a tap or runner error.
archive="doct-$version-darwin-$arch.tar.gz"
printf 'incomplete download\n' > "$archive"
sed "s|https://github.com/astrojerms/doct/releases/download/$version/|file://$PWD/|g" \
    "$bundle/doct.rb" > doct.rb
create_tap
if brew install --formula local/doct/doct > interrupted.log 2>&1; then
    fail 'Homebrew installed a corrupt archive'
fi
cat interrupted.log
grep -F "$(shasum -a 256 "$archive" | cut -d ' ' -f 1)" interrupted.log
[[ ! -e $cellar/doct && -f $formula ]] || fail 'expected only the interrupted tap'

# A changed tap is not disposable. After restoring it, clean up and retry
# from the already verified bundle, never the formula from the failed tap.
printf 'keep\n' > "$tap/private"
if bash "$work/cleanup.sh"; then fail 'cleaned up a modified tap'; fi
[[ $(<"$tap/private") == keep ]]
rm "$tap/private"
bash "$work/cleanup.sh"
[[ ! -e $tap ]] || fail 'interrupted tap was not removed'
(cd "$bundle" && shasum -a 256 -c SHA256SUMS)

# Only substitute the download origin in rehearsal. For the published check
# Homebrew must independently fetch the pinned release, not a seeded cache.
if [[ $mode == candidate ]]; then
    sed "s|https://github.com/astrojerms/doct/releases/download/$version/|file://$bundle/|g" \
        "$bundle/doct.rb" > doct.rb
else
    cp "$bundle/doct.rb" doct.rb
fi
create_tap
brew install --formula local/doct/doct
if bash "$work/cleanup.sh"; then fail 'cleaned up an installed tap'; fi
check_brew "$version" "$work/unpacked/doct"
mkdir fresh
(
    cd fresh
    start_review
    inspect_review 2
)
brew uninstall --formula local/doct/doct

# Bootstrap the old keg from the pinned checkout using the same install stanza.
archive="doct-$previous-darwin-$arch.tar.gz"
tar -czf "$archive" -C "$work/old" doct
hash=$(shasum -a 256 "$archive" | cut -d ' ' -f 1)
sed -E -e "s|url \"[^\"]+\"|url \"file://$PWD/$archive\"|" \
    -e "s|sha256 \"[0-9a-f]+\"|sha256 \"$hash\"|" \
    -e "/version/s|${version#v}|${previous#v}|g" "$bundle/doct.rb" > previous.rb
install -m 0644 previous.rb "$formula"
brew install --formula local/doct/doct
check_brew "$previous" "$work/old/doct"
start_review
install -m 0644 doct.rb "$formula"
brew upgrade --formula local/doct/doct
check_brew "$version" "$work/unpacked/doct"
resume_review
