#!/bin/sh
# Run from the repository root. Neither editor needs an installed plugin.
set -eu

runtime=$PWD/editors/vim
work=$(mktemp -d "${TMPDIR:-/tmp}/doct-vim.XXXXXXXX")
work=$(cd "$work" && pwd)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

go build -o "$work/doct" ./cmd/doct
go run ./editors/vim/test/testdata/answers.go "$work/answers.md"
for editor in vim nvim; do
    case $editor in
        vim) set -- -Nu NONE -es ;;
        nvim) set -- --headless -u NONE ;;
    esac
    for suite in review fail; do
        echo "$editor: $suite"
        dir=$work/$editor-$suite
        mkdir -p "$dir/src" "$dir/tmp"
        if [ "$suite" = review ]; then
            cp "$work/answers.md" "$work/answers.md.doct.json" "$dir/src/"
        fi
        (
            cd "$dir/src" || exit 1
            env -i HOME="$dir" TMPDIR="$dir/tmp" LC_ALL=C.UTF-8 PATH="$work:$PATH" \
                DOCT="$work/doct" DOCT_RUNTIME="$runtime" DOCT_SUITE="$suite" \
                "$editor" "$@" -i NONE -n -S "$runtime/test/driver.vim" -c 'cquit' || exit 1
            test -f "$dir/passed"
        ) || {
            if test -f "$dir/errors"; then cat "$dir/errors" >&2; fi
            exit 1
        }
    done
done
