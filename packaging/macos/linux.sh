#!/bin/bash
# Run after pinned bundle verification on a disposable GitHub-hosted Linux runner.
set -euo pipefail
source packaging/macos/native.sh

[[ $(uname -s) == Linux ]] || fail 'expected Linux'
source /etc/os-release
[[ $ID == ubuntu && $VERSION_ID == 24.04 ]] || fail 'expected Ubuntu 24.04'
case "$arch:${RUNNER_ARCH}:$(uname -m)" in
    arm64:ARM64:aarch64) cpu=AArch64 ;;
    amd64:X64:x86_64) cpu='Advanced Micro Devices X86-64' ;;
    *) fail "not a native $arch runner" ;;
esac

digest() { sha256sum "$1" | cut -d ' ' -f 1; }

check_arch() {
    LC_ALL=C readelf -h "$1" | grep -E "Machine: +$cpu$" || fail "expected $cpu executable"
}

# Only the test installations are on PATH. No host settings, credentials,
# Go toolchain or configured service are supplied to the review commands.
run_doct() {
    /usr/bin/env -i HOME="$home" PATH="$review_path" "$active" "$@"
}

verify_direct linux packaging/macos/fixtures/linux-install.sh
