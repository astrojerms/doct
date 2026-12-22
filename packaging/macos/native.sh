#!/bin/bash
# Run after pinned bundle verification on a disposable GitHub-hosted Mac.
# linux.sh sources the same direct installation and discussion checks.
set -euo pipefail

fail() { echo "$*" >&2; exit 1; }
[[ $# == 3 && ($1 == candidate || $1 == published) ]] ||
    fail "usage: bash $0 candidate|published arm64|amd64 VERIFIED_BUNDLE"
mode=$1
arch=$2
bundle=$(cd "$3" && pwd -P)
version=$(<packaging/macos/version)
previous=v0.24.1
previous_commit=7b7eed4ef8ff25a2c669da9bc9f147733fa0452b
previous_manifest=01cfd065dfe8a25debb7f7c50b31d464e1e55e8abf76938ff1ffb6362867adc7

[[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted ]] ||
    fail 'native tests require a disposable GitHub-hosted runner'
[[ ${MANIFEST:-} =~ ^[0-9a-f]{64}$ ]] || fail 'missing trusted SHA256SUMS digest'

# Keep every path physical: noninteractive setup and private history reject symbolic links.
root=$(pwd -P)
temp=$(cd "$RUNNER_TEMP" && pwd -P)
work=$(mktemp -d "$temp/doct.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
home=$work/home
bin=$home/.local/bin

check_active() {
    local bin=$1 tag=$2 expected=$3 option
    review_path=${4:-$bin:$work/old}
    active=$(PATH="$review_path"; hash -r; command -v doct)
    echo "$mode $arch: $active ($tag)"
    [[ $active == "$bin/doct" ]] || fail 'wrong doct on PATH'
    cmp "$expected" "$active"
    check_arch "$active"
    printf 'doct %s\n' "$tag" > "$work/expected"
    for option in version --version; do
        (cd "$work/empty" && run_doct "$option") > "$work/actual"
        cmp "$work/expected" "$work/actual"
    done
}

start_review() {
    printf '%s\r\n' 'Café: worker' '' '```doct-question' 'version: 1' 'id: cutover' \
        'kind: approve' 'prompt: Start the migration?' 'recommend: yes' '```' > original.md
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

reject_unsupported() {
    local snapshot=$1 diagnostic=$2
    shift 2
    if run_doct "$@" > output 2> error; then fail "accepted unsupported review: $1"; fi
    [[ ! -s output ]] || fail "unexpected output from $1"
    grep -F "$diagnostic" error
    cmp original.md plan.md
    cmp "$snapshot" plan.md.doct.json
}

check_refusal() {
    reject_unsupported "$1" "$2" threads plan.md --json
    reject_unsupported "$1" "$2" reply plan.md "$id" --author Jo --body 'Must not be saved'
}

# Keep local commands offline; allow only the loopback presentation and review.
submit_answer() (
    local prior=$1 listener ready url status
    mkfifo ready
    /usr/bin/env -i HOME="$home" PATH="$review_path" "$active" present plan.md --json > ready &
    listener=$!
    trap 'kill "$listener" 2>/dev/null || :; wait "$listener" || :' EXIT
    IFS= read -r -t 15 ready < ready
    url=$(jq -er 'select(.event == "review.ready") | .url' <<< "$ready")
    [[ $url =~ ^http://127\.0\.0\.1:[0-9]+$ ]] || fail 'expected a loopback presentation'

    local http=(curl -q --noproxy '*' -sS --max-time 15)
    "${http[@]}" -f -H 'Doct-View: source' -H 'Doct-Questions: 1' "$url/api/document" |
        jq -e --argjson ready "$ready" '
            select(.presentation.review_id == $ready.review_id and .presentation.cursor == 0 and
                .document_id == $ready.document_id and .revision == $ready.revision and
                .question_scan == "complete" and (.questions | length == 1)) |
            .questions[0] as $q |
            select($q.id == "cutover" and $q.kind == "approve" and $q.recommend == true) |
            {review_id: .presentation.review_id, document_id, instance, revision,
             author: "Jo", submission_id: "upgrade-decision-1",
             comments: [{start: $q.start, quote: $q.quote, body: "Only after staging.",
                 answer: {question_id: $q.id, digest: $q.digest, kind: $q.kind, value: false}}]}
        ' > send.json
    cmp "$prior" plan.md.doct.json

    # A string isn't a boolean. Rejection must leave the previous format intact.
    jq '.comments[0].answer.value = "false"' send.json > invalid.json
    http+=(-H 'Content-Type: application/json' -H "Origin: $url" "$url/api/review")
    status=$("${http[@]}" --data-binary @invalid.json -o /dev/null -w '%{http_code}')
    [[ $status == 400 ]] || fail "expected invalid answer rejection, got $status"
    cmp "$prior" plan.md.doct.json
    cmp original.md plan.md
    "${http[@]}" -f --data-binary @send.json -o receipt.json
)

check_answer_upgrade() (
    run_doct questions plan.md --json |
        jq -e '.questions[0].answered == false and .answers == []' > /dev/null
    cmp v7.json plan.md.doct.json
    submit_answer v7.json
    cp plan.md.doct.json v8.json
    local client
    for client in "$active" "$work/old/doct"; do
        (active=$client; run_doct questions plan.md --json) |
            jq -e --slurpfile old v7.json --slurpfile saved v8.json \
                --slurpfile request send.json --slurpfile receipt receipt.json '
                $saved[0] as $review | $request[0] as $send | $receipt[0] as $ack |
                $review.deliveries[0] as $delivery | $review.threads[1] as $thread |
                $thread.messages[0] as $opener |
                $review.version == 8 and $review.document_id == $old[0].document_id and
                ($review.threads | length == 2) and $review.threads[0] == $old[0].threads[0] and
                $thread.original_quote == $send.comments[0].quote and
                $opener.answer == $send.comments[0].answer and $opener.author == $send.author and
                ($review.deliveries | length == 1) and $delivery.cursor == 1 and
                $delivery.review_id == $send.review_id and $delivery.submission_id == $send.submission_id and
                $delivery.items[0].thread_id == $thread.id and $delivery.items[0].message_id == $opener.id and
                $ack.cursor == 1 and $ack.thread_ids == [$thread.id] and $ack.finish == false and
                .questions[0].answered == true and (.answers | length == 1) and
                (.answers[0] | .thread_id == $thread.id and .message_id == $opener.id and
                    .answer == $opener.answer and .revision == $send.revision and .stale == false)
            ' > /dev/null
        cmp original.md plan.md
        cmp v8.json plan.md.doct.json
    done
    (active=$work/old/doct; run_doct read plan.md) | cmp - original.md
    cmp original.md plan.md
    cmp v8.json plan.md.doct.json
)

# In a separate copy, let the predecessor continue the discussion after the
# current presentation publishes its first structured answer.
check_live_answer() (
    local listener url answer_id client
    local online=(/usr/bin/env -i HOME="$home" PATH="$review_path")
    mkdir live
    cd live
    cp ../original.md original.md
    cp original.md plan.md
    cp ../resumed.json plan.md.doct.json
    mkfifo origin
    "${online[@]}" "$active" serve plan.md --addr 127.0.0.1:0 > origin &
    listener=$!
    trap 'kill "$listener" 2>/dev/null || :; wait "$listener" || :' EXIT
    IFS= read -r -t 15 url < origin
    [[ $url =~ ^http://127\.0\.0\.1:[0-9]+$ ]] || fail 'expected a loopback review'
    "${online[@]}" "$work/old/doct" threads "$url" --json |
        jq -e --slurpfile saved ../resumed.json '
            .threads[0].messages == $saved[0].threads[0].messages
        ' > /dev/null

    submit_answer ../resumed.json
    cp plan.md.doct.json v8.json

    answer_id=$(jq -er '.thread_ids[0]' receipt.json)
    "${online[@]}" "$work/old/doct" thread "$url" "$answer_id" --json |
        jq -e --slurpfile saved v8.json --arg id "$answer_id" '
            $saved[0].threads[1] as $answer |
            $saved[0].version == 8 and .thread.id == $id and .thread.messages == $answer.messages and
            .thread.answer_selection.stale == false
        ' > /dev/null
    cmp original.md plan.md
    cmp v8.json plan.md.doct.json

    "${online[@]}" "$work/old/doct" reply "$url" "$answer_id" --author Lee --body 'Why?' --json > previous-reply.json
    "${online[@]}" "$active" reply "$url" "$answer_id" --author Jo --body 'Check the logs.' --json > reply.json
    jq -e --slurpfile saved v8.json --slurpfile send send.json \
        --slurpfile previous previous-reply.json --slurpfile reply reply.json '
        $send[0].comments[0] as $item | $reply[0].thread as $thread |
        $thread.id == $saved[0].threads[1].id and $thread.id == .threads[1].id and
        $thread.id == $previous[0].thread.id and $thread.messages[:2] == $previous[0].thread.messages and
        $thread.messages == .threads[1].messages and $thread.messages[0] == $saved[0].threads[1].messages[0] and
        $thread.original_quote == $item.quote and $thread.messages[0].answer == $item.answer and
        $thread.answer_selection == {revision: $send[0].revision, start: $item.start,
            end: ($item.start + ($item.quote | utf8bytelength)), stale: false} and
        ($thread.messages | map([.author, .body])) ==
            [[$send[0].author, $item.body], ["Lee", "Why?"], ["Jo", "Check the logs."]]
    ' plan.md.doct.json > /dev/null
    "${online[@]}" "$work/old/doct" reply "$url" "$id" --author Lee --body 'Ready.' --json |
        jq -e --arg id "$id" '.thread.id == $id and .thread.messages[-1].body == "Ready."' > /dev/null
    cmp original.md plan.md
    cp plan.md.doct.json replied.json
    printf 'Plain prose.\n' > edited.md
    cp edited.md plan.md
    for client in "$active" "$work/old/doct"; do
        "${online[@]}" "$client" threads "$url" --json |
            jq -e --slurpfile saved replied.json --slurpfile reply reply.json '
                [.threads[] | {id, messages}] == [$saved[0].threads[] | {id, messages}] and
                .threads[1].answer_selection == ($reply[0].thread.answer_selection | .stale = true)
            ' > /dev/null
    done
    cmp edited.md plan.md
    cmp replied.json plan.md.doct.json
)

# Keep the original pair readable by the old copy for the uninstall checks.
# Marking a private pass on a copy must not migrate it; publishing evidence must.
check_round_upgrade() (
    local guard revision message
    mkdir round
    cd round
    cp ../original.md original.md
    cp original.md plan.md
    cp ../resumed.json plan.md.doct.json
    guard=$(run_doct round plan.md --as Jo --json |
        jq -er 'select(.baseline.state == "missing") | .guard')
    run_doct round plan.md --as Jo --mark-reviewed "$guard"
    cmp ../resumed.json plan.md.doct.json

    run_doct thread plan.md "$id" --json > thread.json
    revision=$(jq -er .revision thread.json)
    guard=$(jq -er '.thread.controls[0].guard' thread.json)
    message=$(jq -er '.thread.messages[0].id' thread.json)
    run_doct address plan.md "$id" --author Kai --message "$message" \
        --revision "$revision" --guard "$guard" --start 7 --end 13 --body 'Ready here.'
    cp plan.md.doct.json v7.json
    run_doct round plan.md --as Jo --json |
        jq -e --slurpfile prior ../resumed.json --slurpfile saved v7.json '
            $saved[0] as $review | $review.threads[0] as $thread |
            $thread.messages[3] as $report |
            $prior[0].version == 1 and $review.version == 7 and
            $review.document_id == $prior[0].document_id and
            $thread.id == $prior[0].threads[0].id and $thread.status == "open" and
            $thread.messages[:3] == $prior[0].threads[0].messages and
            $report.address.message_id == $thread.messages[0].id and
            .baseline.state == "available" and .baseline.revision == .revision and
            (.new | map(.id)) == [$report.id]
        ' > /dev/null

    (active=$work/old/doct; run_doct threads plan.md --json) |
        jq -e --slurpfile saved v7.json '
            .threads[0].messages == $saved[0].threads[0].messages
        ' > /dev/null
    check_answer_upgrade
)

resume_review() {
    inspect_review 2
    cmp saved.json plan.md.doct.json
    run_doct reply plan.md "$id" --author Jo --body 'Thanks!'
    inspect_review 3
    cp plan.md.doct.json resumed.json
    jq '.version = 999' plan.md.doct.json > future.json
    cp future.json plan.md.doct.json
    check_refusal future.json 'unsupported review version 999'
    cp resumed.json plan.md.doct.json
    check_round_upgrade
    check_live_answer
}

# The transition fixtures preserve the v0.25.0 guide blocks from 5befc486.
# Run the entire install, supplying only the release pin and downloads locally.
prepare_install_fixture() {
    awk -v tag="$version" '
        $0 == "/bin/bash -s " tag " <<\047SH\047" ||
        $0 == "/bin/bash -s direct " tag " <<\047SH\047" { copying = 1; starts++ }
        !copying { next }
        $0 == "IFS= read -r pin </dev/tty" { print "pin=$PIN"; pins++; next }
        $0 == "fetch SHA256SUMS" { print "cp \"$SUMS\" SHA256SUMS"; sums++; next }
        $0 == "fetch \"$asset\"" { print "cp \"$ARCHIVE\" \"$asset\""; assets++; next }
        { print }
        $0 == "SH" { copying = 0 }
        END { exit !(starts == 1 && !copying && pins == 1 && sums == 1 && assets == 1) }
    ' "$1" > "$work/install.sh" || fail "expected the direct install block in $1"
}

install_direct() {
    /usr/bin/env -i HOME="$home" TMPDIR="$work" PATH=/usr/bin:/bin:/usr/sbin:/sbin \
        PIN="$1" SUMS="$2" ARCHIVE="$3" /bin/bash "$work/install.sh"
}

reject_download() {
    echo "Expect rejection: $1"
    shift
    if install_direct "$@"; then fail 'installed an unverified download'; fi
    cmp "$work/old/doct" "$bin/doct"
}

check_downloads() {
    local sums=$bundle/SHA256SUMS file=$bundle/$archive
    reject_download 'missing pin' '' "$sums" "$file"
    reject_download 'wrong pin' "$(printf '%064d' 0)" "$sums" "$file"
    awk -v name="$archive" '$2 != name' "$sums" > missing
    reject_download 'missing entry' "$(digest missing)" "$PWD/missing" "$file"
    awk -v name="$archive" '$2 != "doct.rb"; $2 == name' "$sums" > duplicate
    reject_download 'duplicate entry' "$(digest duplicate)" "$PWD/duplicate" "$file"

    # A repack still contains the right version and would install if the
    # archive checksum were skipped. Never change the verified bundle.
    tar -czf repacked.tar.gz -C "$work/unpacked" doct
    reject_download 'changed archive' "$MANIFEST" "$sums" "$PWD/repacked.tar.gz"
    check_active "$bin" "$previous" "$work/old/doct"
}

skill() {
    local action=$1 host=$2 status=$3 changed=$4 file
    case $host in
        codex) file=$home/.agents/skills/doct/SKILL.md ;;
        claude) file=$home/.claude/skills/doct/SKILL.md ;;
    esac
    run_doct setup "$action" --host "$host" --json |
        jq -e --arg file "$file" --arg status "$status" --argjson changed "$changed" \
            '.path == $file and .status == $status and .changed == $changed' > /dev/null
    if [[ $action == status ]]; then
        run_doct doctor --host "$host" --json |
            jq -e --arg exe "$active" --arg tag "$version" --arg file "$file" --arg state "$status" '
                .executable == $exe and .version == $tag and .path == $file and
                .status == $state and .activation == "unknown" and (.next_step | length > 0)
            ' > /dev/null
    fi
    if [[ $status == current ]]; then
        cmp "$root/skills/doct/SKILL.md" "$file"
    elif [[ $status == absent ]]; then
        [[ ! -e ${file%/*} && ! -L ${file%/*} ]] || fail "unexpected $host package"
    fi
}

install_previous_skill() {
    run_doct setup install --host codex
    git -C "$root" show "$previous_commit:skills/doct/SKILL.md" |
        cmp - "$home/.agents/skills/doct/SKILL.md"
}

refresh_skill() {
    # A release can leave the bundled skill unchanged.
    if git -C "$root" show "$previous_commit:skills/doct/SKILL.md" |
        cmp -s - "$root/skills/doct/SKILL.md"; then
        skill status codex current false
    else
        skill status codex outdated false
        skill install codex current true
        skill status codex current false
    fi
    skill install codex current false
    skill uninstall codex absent true
}

check_skills() {
    local host dir unexpected
    refresh_skill

    for host in codex claude; do
        skill status "$host" absent false
        skill install "$host" current true
        skill status "$host" current false
    done
    unexpected=$(find "$home/.agents" "$home/.claude" \
        ! \( -type d -perm 0700 -o -type f -perm 0600 \) -print)
    [[ -z $unexpected ]] || fail "non-private skill paths: $unexpected"

    for dir in "$home/.agents/skills" "$home/.claude/skills"; do
        mkdir "$dir/another"
        printf 'Keep this skill\n' > "$dir/another/SKILL.md"
    done
    skill uninstall codex absent true
    skill uninstall codex absent false
    skill status claude current false
    skill uninstall claude absent true
    skill status claude absent false
}

check_preserved() {
    local dir
    for dir in "$home/.agents/skills" "$home/.claude/skills"; do
        printf 'Keep this skill\n' | cmp - "$dir/another/SKILL.md"
    done
    cmp original.md plan.md
    cmp resumed.json plan.md.doct.json
    run_doct show plan.md "$checkpoint" --json | jq -ej .version.markdown | cmp - original.md
}

# Use the published predecessor even in PR rehearsals. Verify each download
# against its staged manifest pin before extracting or using the formula.
prepare_previous() (
    local archive="doct-$previous-$1-$arch.tar.gz" file
    [[ $(git rev-parse --verify "refs/tags/$previous^{commit}") == "$previous_commit" ]] ||
        fail "wrong $previous baseline"
    cd "$work/old"
    local files=(SHA256SUMS "$archive")
    if [[ $1 == darwin ]]; then files+=(doct.rb); fi
    for file in "${files[@]}"; do
        curl -q --proto '=https' -fsSL -o "$file" \
            "https://github.com/astrojerms/doct/releases/download/$previous/$file"
        if [[ $file == SHA256SUMS ]]; then
            [[ $(digest "$file") == "$previous_manifest" ]] || fail "wrong $previous manifest"
        else
            grep -Fx "$(digest "$file")  $file" SHA256SUMS
        fi
    done
    tar -xzf "$archive" doct
    go version -m ./doct | grep -F "vcs.revision=$previous_commit"
)

verify_direct() {
    local archive="doct-$version-$1-$arch.tar.gz" checkpoint
    prepare_install_fixture "$2"
    mkdir "$work"/{empty,home,old,unpacked,direct,fresh}
    prepare_previous "$1"

    cd "$work/fresh"
    install_direct "$MANIFEST" "$bundle/SHA256SUMS" "$bundle/$archive"
    tar -xzf "$bundle/$archive" -C "$work/unpacked"
    check_active "$bin" "$version" "$work/unpacked/doct" "$bin"
    start_review
    inspect_review 2
    rm "$bin/doct"

    cd "$work/direct"
    install -m 0755 "$work/old/doct" "$bin/doct"
    check_active "$bin" "$previous" "$work/old/doct"
    start_review
    install_previous_skill
    checkpoint=$(run_doct checkpoint plan.md --json | jq -er .entry.id)
    check_downloads
    install_direct "$MANIFEST" "$bundle/SHA256SUMS" "$bundle/$archive"

    # A stale copy still wins. Invoked by absolute path, the upgraded copy
    # must diagnose itself even before we correct PATH.
    check_active "$work/old" "$previous" "$work/old/doct" "$work/old:$bin"
    (active=$bin/doct; skill status claude absent false)
    check_active "$bin" "$version" "$work/unpacked/doct"
    resume_review
    check_skills
    check_preserved

    rm "$bin/doct"
    check_active "$work/old" "$previous" "$work/old/doct" "$bin:$work/old"
    check_preserved
    cmp "$work/fresh/original.md" "$work/fresh/plan.md"
    cmp "$work/fresh/saved.json" "$work/fresh/plan.md.doct.json"
}

# Linux supplies its own runner, architecture and command environment checks.
if [[ ${BASH_SOURCE[0]} != "$0" ]]; then return; fi

[[ $(sw_vers -productVersion) == 15.* ]] || fail 'expected macOS 15'
case "$arch:${RUNNER_ARCH}:$(uname -m)" in
    arm64:ARM64:arm64) cpu=arm64 ;;
    amd64:X64:x86_64) cpu=x86_64 ;;
    *) fail "not a native $arch runner" ;;
esac
[[ $(sysctl -in sysctl.proc_translated) != 1 ]] || fail 'unexpected Rosetta session'

digest() { shasum -a 256 "$1" | cut -d ' ' -f 1; }

check_arch() {
    [[ $(lipo -archs "$1") == "$cpu" ]] || fail "expected thin $cpu executable"
}

run_doct() {
    /usr/bin/env -i HOME="$home" PATH="$review_path" /usr/bin/sandbox-exec \
        -p '(version 1) (allow default) (deny network*)' "$active" "$@"
}

# Exercise the previous guide's offline cleanup instructions in a separate shell.
sed -n "/^\\/bin\\/bash <<'CLEANUP'$/,/^CLEANUP$/p" packaging/macos/fixtures/macos-cleanup.sh > "$work/cleanup.sh"

verify_direct darwin packaging/macos/fixtures/macos-install.sh

mkdir "$work/brew"
cd "$work/brew"
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1 HOMEBREW_NO_INSTALL_CLEANUP=1
export HOMEBREW_NO_AUTOREMOVE=1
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

# Let Homebrew fetch the old keg with the verified, unmodified release formula.
install -m 0644 "$work/old/doct.rb" "$formula"
brew install --formula local/doct/doct
check_brew "$previous" "$work/old/doct"
start_review
install_previous_skill
install -m 0644 doct.rb "$formula"
brew upgrade --formula local/doct/doct
check_brew "$version" "$work/unpacked/doct"
resume_review
# Use the physical path for doctor even when the active command is a brew link.
(active=$cellar/doct/${version#v}/bin/doct; refresh_skill)
brew cleanup local/doct/doct
brew uninstall --formula local/doct/doct
brew untap local/doct
[[ ! -e $cellar/doct && ! -e $tap && ! -e $prefix/bin/doct && ! -L $prefix/bin/doct ]] ||
    fail 'Homebrew did not remove the test installation'
check_active "$work/old" "$previous" "$work/old/doct" "$prefix/bin:$work/old"
cmp original.md plan.md
cmp resumed.json plan.md.doct.json
