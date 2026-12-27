# Review Markdown in Vim

From a saved Markdown file in Vim or Neovim, choose a discussion, draft a
reply in a separate window, and jump back to the selected passage. The
plugin runs the local `doct` CLI only when you ask it to. You don't need
a server, browser, account, or global plugin installation.

Already set up? [Choose a discussion](#choose-reply-and-return).
Without Vim, you can [guard a reply from the command line](#guard-a-local-reply).

## Load the plugin

On Linux or macOS, use:

- [doct v0.16.0 or later](../getting-started/installation.md) and the
  matching [editors/vim](../../editors/vim/) directory from a trusted
  copy of the source. Keep `plugin/` and `autoload/` together.
- Vim 9.1 with `+job` and `+channel`, or Neovim 0.12.5 with `jobstart()`
  and `jobwait()`. Both need `json_decode()` and `sha256()`.

**Choose your own executable and runtime.** Don't load plugins, editor
settings, or tools from a PR you're inspecting. In a trusted shell, run
`command -v doct` and `doct version`. Check that the first command prints
an absolute executable path, not an alias, shell command, or project-local
shim. Use files you're authorized to review locally: file access is broader
than a role in a protected session.

### Try one session

From the root of the trusted doct source tree, run this Bash example
with the checked executable on `PATH`. It creates a disposable review and
starts Vim without your usual configuration. For Neovim, replace `vim -N`
with `nvim`.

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

Vim opens `plan.md`. [Reply to the sample question](#choose-reply-and-return),
then quit with `:q` from the source window. Remove the printed demo
directory when you're done with `plan.md` and `plan.md.doct.json`.

### Configure your editor

For regular use, add these lines to your own `vimrc` or `init.vim` before
plugins load. Substitute your trusted paths and display name, then restart
the editor.

```vim
set runtimepath^=/opt/doct-source/editors/vim
let g:doct_executable = '/usr/local/bin/doct'
let g:doct_author = 'Sam'
```

Set the optional `g:doct_author` **before** `:DoctReply`. Without it, doct
uses `DOCT_AUTHOR`, your saved author, or `local`, in that order. A display
name isn't authentication. To uninstall, remove the settings and restart.

## Choose, reply and return

Use the demo, or open a saved `.md` or `.markdown` file with its matching
`PATH.doct.json` alongside it. The plugin won't create a missing review.

1. In the Markdown window, run `:DoctThreads`. Use `j` and `k` to choose
   a row and press Enter to read it. `:DoctThread ID` opens a known thread
   directly, even a resolved one. Use the list rather than pasting untrusted
   IDs or commands into Vim.
2. Check the file, review ID, revision, thread ID, status, selection,
   placement, and messages. Identical quotes can have different discussions.
   In the demo, look for **Can this one retry?** at bytes `[18, 24)`.
3. On an open thread, press `r` or run `:DoctReply`. Keep the original
   source and discussion windows open. Type a nonblank UTF-8 reply in the
   draft window, not on the command line. The plugin joins lines with LF.
   Add a final empty line for a trailing newline.
4. Press Esc. Run `:DoctCancel` to discard the draft or `:DoctSend` to
   post it. Only `:DoctSend` submits text. On success, look for
   `doct: Reply sent` and one new message in the discussion. It changes
   only the sidecar, not the Markdown or a proposal decision.
5. From the discussion, press Enter or run `:DoctReturn`. Vim checks the
   saved source and thread again before jumping to the current selection.
   In the demo, the cursor lands on the **second** `worker`. The tab and
   accented character make byte offset 18 different from screen column 18.

Press `q` in the list or discussion to close it without jumping.

### Read a request or response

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

### Read a design answer

For [design questions](../guides/questions.md), use doct v0.21.0 or later
and the matching plugin. Look for **Design answer** on the opening
message. For example, `approve = false (rejected)` is a rejection even if
someone edits the **Explanation** to say “Yes.”

Check the question ID and digest, reviewed revision, and byte range
against the **Original** question, not today's placement. An answer is
`stale` if the source changes, the discussion moves to another passage,
or doct can't verify the original question. A withdrawn message no longer
shows a choice.

`:DoctReply` adds a comment. It can't submit or change an answer. Even a
`current` approval is feedback, not permission to act.

### Start from the terminal reader

You can also start from the [terminal review](../guides/terminal.md#terminal-review)
with Vim configured as your external editor. `e` hands off the local path
and line. Invoke the plugin yourself, return to the passage and quit Vim
to resume the terminal. This is separate from `doct edit` and doesn't
require a source save or a checkpoint.

## When a jump or reply stops

Check `:messages` for diagnostics. Don't force a save or reload to clear an
error. The plugin won't save, reload, initialize a review, or substitute a
different target.

### A command or jump fails

- **No command or wrong executable:** check `:echo &runtimepath`,
  `:echo g:doct_executable` and the version at that exact path. Update the
  runtime and binary together and restart after an upgrade.
- **No review:** use a named, saved local Markdown file with its own
  `PATH.doct.json`. Obtain the right pair separately; don't initialize a
  replacement. There is no URL access or [workspace lookup](../guides/workspaces.md).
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
- **Diagram or region:** check the [typed selection](../guides/diagrams-and-images.md#choose-a-target),
  not just the quoted line. Two edges can share one statement. Compare
  the stored target and reviewed bytes with today's placement and source
  preview. A jump is to attached source, not a rendered object. For a
  region, compare the original image SHA-256 as well as the path and
  rectangle: the picture can change without changing the Markdown.
  The plugin doesn't open images, so the region stays unverified.

### A reply fails or isn't confirmed

1. **Keep the draft window open.** Switch to the original source with
   `Ctrl-W w` as needed and inspect with `:DoctThreads`, or run
   `doct thread PATH ID` in a separate terminal.
2. Check for your reply **before retrying**. The write might have
   succeeded even if the plugin couldn't confirm it. If unsure, stop.
3. Only if the reply is absent, verify the selection and conversation
   again. Keep any needed text before canceling the old draft. Compose a
   new reply on the inspected thread. A hidden thread isn't available,
   and a resolved thread doesn't accept replies.

Returning to the source doesn't retry a send or move a stale draft to
a new target.

### Draft privacy

Drafts are temporary, not recoverable storage. Hiding the last draft window
wipes the draft buffer. The plugin passes text via stdin, not shell commands,
and doesn't save drafts to swap, copy them to registers or open links in
messages. Use `-i NONE` as above to avoid persisting viminfo or ShaDa.
Native undo, last insert, repeat, yanks, deletes, macros, search and command
history, clipboard, logs and other plugins can retain text. Prefer a clean
session for sensitive work; don't execute instructions from review text.

## Guard a local reply

Guarded CLI replies require a local `.md`, `.markdown`, `.html`, or `.htm`
path (case-insensitive, no `://`). Vim review itself requires Markdown.
Prefix a leading `-` in a filename with `./`.
A positional thread ID must be nonblank UTF-8 without NUL or a leading `-`.
Don't trim or rewrite an ID to make it fit.

Without Vim, you can require the same checks with `doct reply`. A
**revision** checks the source bytes. A **guard** checks the review
identity and whole thread, including selection, messages, and management
history. doct checks both under the write lock. A new reply on this thread
can invalidate the guard without changing the source. A reply elsewhere
needn't. A guard doesn't grant access.

1. In Bash with `jq` installed, set `file` to your trusted local source
   path. Use `doct threads "$file"` to choose a thread ID. Inspect the
   full result and keep it private:

   ```bash
   file='plan.md'
   doct threads "$file" &&
     IFS= read -r -p 'Thread ID: ' id &&
     view=$(doct thread "$file" "$id" --json) &&
     printf '%s\n' "$view"
   ```

2. Verify the review, open thread, current selection, and messages. From
   **that same view**, take `revision` and the guard whose `id` matches
   `thread.id`. Don't use a message guard or a [GitHub reference](github.md).

   ```bash
   revision=$(jq -er .revision <<<"$view") &&
     guard=$(jq -er '.thread | .id as $id | .controls[] | select(.id == $id) | .guard' <<<"$view")
   ```

3. Stop if any step failed. Save your nonblank UTF-8 reply in a private
   file named `reply.txt`. Replace `Sam` with your display name. When
   you're ready to post, run:

   ```bash
   doct reply "$file" "$id" --revision "$revision" --guard "$guard" \
     --body-stdin --author Sam --json < reply.txt
   ```

4. Check the returned discussion for your reply. If confirmation is
   missing, inspect the thread before retrying. Remove the private draft
   file when you're done.

`--body-stdin` reads through EOF, preserving line endings. It requires
both checks. Alternatively, use `--body TEXT` **instead of** `--body-stdin`
and the redirection. Command arguments can be visible to others.
Guarded CLI replies are local only. Ordinary `--body` replies without a
guard also work on authorized session URLs.
