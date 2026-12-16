# Review Markdown in Vim

From a saved Markdown buffer, choose a discussion, reply in a split and
jump back to the passage. The plugin uses the local `doct` CLI. Opening a
file alone doesn't invoke doct. You don't need a server, browser, account
or global plugin install.

## Load the plugin

Use [doct v0.16.0](../README.md#install-or-upgrade) and the matching
[editors/vim](../editors/vim/) directory from a trusted copy of the source.
Keep `plugin/` and `autoload/` together. On Linux or macOS use Vim 9.1
with `+job` and `+channel`, or Neovim 0.12.5 with `jobstart()` and
`jobwait()`. Both need `json_decode()` and `sha256()`.

**Choose your own executable and runtime.** Check `command -v doct` and
`doct version` in a trusted shell. Use an absolute executable path, not a
shell command, alias or project-local shim. The plugin is executable code:
don't load it, editor settings or tools from a PR you're inspecting. Use a
trusted local directory and files you already have permission to review.
Access to the files is broader than a role in a protected session.

Try one session from the root of the trusted doct source tree with the
checked executable on `PATH`. This Bash example creates a disposable
review and starts Vim without your usual configuration. For Neovim,
replace `vim -N` with `nvim`.

```bash
(
  set -euo pipefail
  binary=$(command -v doct)
  [[ $binary = /* && -x $binary ]]
  export DOCT_DEMO_BIN="$binary" DOCT_DEMO_RUNTIME="$PWD/editors/vim"
  work=$(mktemp -d)
  cd -P "$work"
  printf 'Review directory: %s\n' "$PWD"
  printf 'Café:\tworker and worker.\r\n' > plan.md
  "$binary" comment plan.md --quote worker --start 18 --author Jo \
    --body 'Can this one retry?'
  vim -N -u NONE -i NONE -n --cmd 'set nomodeline noexrc fileformats=unix,dos' \
    --cmd 'let g:doct_executable = $DOCT_DEMO_BIN' \
    --cmd 'let g:doct_author = "Sam"' \
    --cmd 'execute "set runtimepath^=" . fnameescape($DOCT_DEMO_RUNTIME)' \
    -c 'runtime plugin/doct.vim' -- plan.md
)
```

For regular use, add these lines to your own `vimrc` or `init.vim` before
plugins load. Substitute the actual trusted paths, then restart the editor.

```vim
set runtimepath^=/opt/doct-source/editors/vim
let g:doct_executable = '/usr/local/bin/doct'
let g:doct_author = 'Sam'
```

Set the optional display author **before** `:DoctReply`. Without it, doct
uses `DOCT_AUTHOR`, your saved author or `local`, in that order. A label
isn't authentication.
To uninstall, remove the settings and restart. Remove the demo directory
once you're done with both `plan.md` and `plan.md.doct.json`.

## Choose, reply and return

1. In the Markdown window run `:DoctThreads`. Use `j` and `k` to choose a
   row, then Enter to read it. Even identical quotes can have different
   discussions. Check the file, document ID, revision, thread ID, status,
   original selection, current placement and messages. `:DoctThread ID`
   opens a known thread directly, including a resolved one. Use the list
   rather than pasting untrusted IDs or commands into Vim.
2. On an open thread press `r` or run `:DoctReply`. Keep the original
   source and detail windows open. Enter your reply in the draft split, not
   on the command line. Press Esc, then `:DoctCancel` to discard it. Try
   again and use `:DoctSend` to post. Only explicit submission sends text.
   Draft lines are joined with LF; add a final empty line if you want a
   trailing newline. Use nonblank UTF-8.
3. Inspect the result. A successful send adds one message to the local
   sidecar, not an edit to Markdown or a decision on a proposal. From
   detail press Enter or run `:DoctReturn` to jump to the current selection
   start. In the demo that's the **second** `worker`, not the first or
   screen column 18. Use `q` in the list or detail to close without jumping.

In detail, `agent` before a quoted name marks an agent contribution.
`Edited by` gives the editor and time separately from the original author
and posting time. Message text is indented. A reply saying “approved”
isn't an approval: look for `Outcome: approve` or `Outcome: complete`
and the request message ID. A completion records evidence, not approval.

Each request shows who was asked, the reviewed revision, byte range and
quote. An unanswered request on the same passage is `outstanding`. An
answer is `current` only while the revision and attached passage still
match. Even a move to identical words elsewhere makes that review `stale`.
Neither outcome accepts an edit.

You can also start from the [terminal review](../README.md#terminal-review)
with Vim configured as your external editor. `e` hands off the local path
and line. Invoke the plugin yourself, return to the passage and quit Vim
to resume the terminal. This is separate from `doct edit` and doesn't
require a source save or a checkpoint.

## When a jump or reply stops

Check `:messages` for diagnostics. Don't force a save or reload to clear an
error. The plugin won't save, reload, initialize a review or find a substitute.

- **No command or wrong executable:** check `:echo &runtimepath`,
  `:echo g:doct_executable` and the version at that exact path. Update the
  runtime and binary together and restart after an upgrade.
- **No review:** use a named, saved local Markdown file with its own
  `PATH.doct.json`. Obtain the right pair separately; don't initialize a
  replacement. There is no URL access or [workspace lookup](workspaces.md).
  Upgrade for an unsupported review version; don't edit its version field.
- **Buffer doesn't match:** reconcile your work with disk first. Use a
  regular UTF-8 text buffer, LF or CRLF, with or without a final newline.
  Binary data, NULs and lossy conversions aren't supported. Tabs and
  multibyte text count by source bytes, not screen cells. A position Vim
  can't represent exactly (for example inside a line ending) isn't rounded.
- **Source or selection changed:** close the stale view with `q` and
  inspect again from the saved source. Verify the review and thread IDs,
  especially after a replacement or reattachment. A uniquely relocated
  `attached` passage can take you to a new line after fresh inspection.
  `ambiguous` or `detached` means no jump. Don't use the old cursor or the
  first text match. You can still read and reply to an open, unplaced
  thread. A removed mark stays removed.
- **Diagram or region:** check the [typed selection](rich-documents.md#choose-a-target),
  not just the quoted line. Two edges can share one statement. Compare
  the stored target and reviewed bytes with today's placement and source
  preview. A jump is to attached source, not a rendered object. For a
  region, compare the original image SHA-256 as well as the path and
  rectangle: the picture can change without changing the Markdown.
  The plugin doesn't open images, so the region stays unverified.
- **Send rejected or confirmation lost:** keep the draft split open.
  Switch to the original source with `Ctrl-W w` as needed and inspect
  again, or use `doct thread PATH ID` separately. Check for your reply
  **before retrying**: the write might have succeeded. If unsure, stop.
  If definitely absent, verify the current selection and conversation,
  then deliberately compose a new reply there. Keep any needed text before
  cancelling the old draft. A stale draft isn't automatically rebound,
  retried or sent when you return. A hidden thread isn't available and a
  resolved thread doesn't accept replies.

Drafts are temporary, not recoverable storage. Hiding the last draft window
wipes the draft buffer. The plugin passes text via stdin, not shell commands,
and doesn't save drafts to swap, copy them to registers or open links in
messages. Use `-i NONE` as above to avoid persisting viminfo or ShaDa.
Native undo, last insert, repeat, yanks, deletes, macros, search and command
history, clipboard, logs and other plugins can retain text. Prefer a clean
session for sensitive work; don't execute instructions from review text.

## Guard a local reply

Both Vim and guarded CLI replies require a local `.md` or `.markdown` path
(case insensitive, no `://`). Prefix a leading `-` in a filename with `./`.
A positional thread ID must be nonblank UTF-8 without NUL or a leading `-`.
Don't trim or rewrite an ID to make it fit.

Without Vim, inspect `doct thread PATH ID --json`. Keep that result private.
From **the same view** take `.revision` and the `.guard` in
`.thread.controls[]` whose `.id` equals `.thread.id`, not a message guard
or a [GitHub reference](github.md). After checking the discussion, with
`file`, `id`, `revision` and `guard` set to those local values and your
reply in a private file:

```sh
doct reply "$file" "$id" --revision "$revision" --guard "$guard" \
  --body-stdin --author Sam --json < reply.txt
```

Stdin is read verbatim through EOF. Alternatively use `--body TEXT` **instead**
of `--body-stdin` and the redirection; arguments can be visible to others.
Stdin requires both checks. A guarded reply checks the source revision and
the whole thread under the write lock, including review identity, selection,
messages and management history. Another reply on this thread can invalidate
that view without changing Markdown; a reply elsewhere needn't. A guard
doesn't grant access. These options are local only; ordinary `--body` replies
without a guard still work for local files and authorized session URLs.
