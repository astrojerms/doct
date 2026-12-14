# Share one document

Choose what the recipient needs. A recipient can keep anything you send.

| Goal | Share | Discussion |
| --- | --- | --- |
| Send the source | The file alone | Omitted |
| [Continue offline](#pack-an-editable-copy) | A `.doct` archive | Optional, editable after unpacking |
| [Read in a browser](#export-a-reading-copy) | One HTML file | Optional, read-only |
| [Combine branches](#merge-sidecars-with-git) | Source and sidecar in Git | In repository history |
| [Review together](#invite-reviewers-over-https) | A trusted HTTPS URL and a separate credential | Visible in full, writes limited by role |

**Check for private material first.** A sidecar can reveal deleted text, names, assignments, messages and proposed edits. A quote can include markup that isn't visible on screen. Neither an archive nor an export is encrypted, signed or a redaction tool. Don't send the whole working directory: it may contain recovery files, keys or other private material.

## Pack an editable copy

With `doct` on your `PATH`, try these commands in a new directory:

```sh
mkdir -p notes/img
printf '# Plan\n\nUse one database.\n\n[Details](img/notes.txt)\n' > notes/plan.md
printf 'Each worker owns its writes.\n' > notes/img/notes.txt
doct comment notes/plan.md --quote 'one database' --body 'Per worker?'
doct pack notes/plan.md -o clean.doct --asset img/notes.txt
doct pack notes/plan.md -o review.doct --asset img/notes.txt --with-discussions
doct unpack review.doct -o copy
doct threads copy/plan.md
```

`clean.doct` contains the source and asset but no review. The second archive restores `copy/plan.md`, `copy/img/notes.txt` and `copy/plan.md.doct.json`. Continue with `doct serve copy/plan.md` or a local review command. This is an independent copy; replies don't travel back automatically.

- `doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]` keeps the document basename and the bytes of each file. Repeat `--asset` for each file to include, **relative to the document directory**, not the shell. No crawling, link rewriting or downloads. `--with-discussions` requires a valid existing review. Finish any [interrupted acceptance](agent-review.md#interrupted-acceptance) first.
- `doct unpack FILE.doct -o NEW_DIRECTORY` requires a destination that doesn't exist, not even an empty directory. Use an existing, trusted parent for both commands. Packing needs local hard links and, for a review, directory locking on a [supported filesystem](../README.md#storage-and-safety). Unpacking requires Linux or macOS and a filesystem that supports renaming a directory without replacing a target. Avoid concurrent edits while taking a copy.
- Both commands print the output path on success. The `.doct.json` and `.doct.txn` suffixes are reserved, even under Unicode case folding. Don't use them for document, archive, asset or destination names. Unpacking also checks for unexpected review or recovery files on the destination filesystem.
- Use regular files with portable names and `/` separators. Avoid `./`, `..`, absolute paths, URLs, symlinks, control characters, Windows-reserved names and characters, trailing dots or spaces, names that differ only in case and collisions between file and directory names. Allow at most 32 components, 255 UTF-8 bytes per component and 1,024 bytes per relative path. The document basename has a 245-byte limit to leave room for `.doct.json`, even without discussions.
- Limits: 256 assets, 16 MiB each for document and review, 128 MiB total payload, 1 MiB manifest and 132 MiB ZIP. A packaged review can contain at most 32,768 threads, messages and suggestions combined. The version 1 ZIP contains `manifest.json` (`version`, `document`, `assets`, `discussions`) and the declared files under `files/`. Invalid inventories, unsafe paths and unsupported reviews fail rather than being extracted selectively.

**Unpacking is not sanitization.** An archive preserves original files, including executable content in HTML and binary assets. Inspect untrusted files as data; don't run them, open raw HTML in a privileged context or unpack into a served directory.

## Export a reading copy

Using the example above:

```sh
doct export notes/plan.md --html -o plan.html
doct export notes/plan.md --html -o discussion.html --with-discussions
```

Open the new `.html` or `.htm` file in a browser. No server or companion files are needed. The first command doesn't read the sidecar. The second includes a snapshot of the discussion, including resolved and unplaced threads, quotes, authors, assignments, full messages and suggestions with decisions. If no review exists, the discussion is empty. Export requires a destination filesystem with hard-link support and never overwrites a file.

Use **Contents** to jump to a heading. Click a highlight or focus it and press Enter to read its thread. Use **Show passage** to return to a mapped passage. Step through threads or filter by status or placement. On a narrow screen use the **Document** and **Threads** links. Detached and ambiguous threads remain readable but don't point to a guessed location. This is a reading copy, not a way to post replies or import changes. The page doesn't run source scripts or fetch external resources.

## Discuss existing HTML

```sh
printf '<p>Use <strong>one database</strong> per worker.</p>\n' > plan.htm
doct serve plan.htm
```

Open the printed URL and select the bold words to comment. The review is in `plan.htm.doct.json`, not the page. Select the whole sentence instead to include the intervening `<strong>` and `</strong>` tags in the quote. From another terminal, `doct threads plan.htm --json` shows the exact selection. `doct read --json` still calls the original text `markdown` even for HTML.

The browser preview and export recognize `.htm` and `.html` regardless of case. They show a passive subset such as headings, paragraphs, emphasis, lists, code and tables, not a working copy of a website. Source attributes, active content, link destinations and resources aren't trusted. The **entire original source** is available to live readers, including hidden content. Don't serve HTML containing secrets.

Only mapped text can be used as a selection boundary. Decoded entities such as `&amp;` and normalized line endings can make a boundary unusable. Change the selection or use `doct comment PATH --quote TEXT --body TEXT` with the exact raw source and, for repeated text, its [UTF-8 byte start](../README.md#selecting-and-finding-a-passage). Selections across tags or entities include their original bytes.

## Merge sidecars with Git

Start with one shared review, not two independently initialized copies. Run `doct init plan.md` once if needed. Add this line to the repository's `.gitattributes` and commit it, the document and `plan.md.doct.json` **before branching**:

```gitattributes
*.doct.json merge=doct
```

In **each clone**, with a trusted `doct` executable on Git's `PATH`, configure the local driver:

```sh
git config --local merge.doct.driver 'doct merge %O %A %B'
git config --local merge.doct-base.driver 'doct merge %O %A %B || { echo "Conflicting review ancestors" >%A; exit 1; }'
git config --local merge.doct.recursive doct-base
git check-attr merge -- plan.md.doct.json
```

Git supplies temporary files for `BASE`, `OURS` and `THEIRS`, in that order. `doct merge BASE OURS THEIRS` is silent on success and atomically replaces **only `OURS`**. It expects regular files from the same review, not source files, symlinks or an output aliased to another input. No hooks or global settings are installed.

Each input is limited to 16 MiB and 32,768 threads, messages and suggestions combined. The driver keeps the full merged history even if the result exceeds either limit. If a later merge needs that larger sidecar as input, reconcile it manually.

**Keep all three settings.** When branches have multiple common ancestors, Git may merge those ancestors first. If that fails, the `doct-base` command replaces only Git's temporary base result with `Conflicting review ancestors`. Otherwise Git could mistake one side of a conflict for an agreed base and silently choose the other side. If stage 1 below contains that message instead of JSON, inspect the actual ancestors with `git merge-base --all HEAD MERGE_HEAD` and `git show COMMIT:plan.md.doct.json`.

Finish any [interrupted acceptance](agent-review.md#interrupted-acceptance) before merging. A direct `doct merge` checks for a recovery file beside a sidecar named as `OURS`, but Git's temporary files don't identify the original document.

Independent threads, replies and suggestions survive by ID. The driver respects branch order and uses creation time then ID to order independent additions. It compares status, assignee, explicit anchor and suggestion decision separately against the base. For example, one branch can reattach while the other resolves. Moving a thread does not move a proposal. Incompatible assignments, different decisions on one proposal, deletion or rewriting of history, mismatched document IDs and invalid data fail without modifying the inputs.

On conflict, Git reports an unmerged path. **Do not rely on conflict markers.** Inspect the three index stages (here for a merge from the repository root):

```sh
git show :1:plan.md.doct.json
git show :2:plan.md.doct.json
git show :3:plan.md.doct.json
```

Reconcile both branches' work, then inspect `doct threads plan.md --json` against the merged source and review any proposal decisions. Stage the resolved files and run `git merge --continue` once all conflicts are resolved, or use `git merge --abort` to abandon the merge. The driver only merges discussion data. It never applies proposed source changes, and Git can resolve some paths without invoking any driver.

## Invite reviewers over HTTPS

The [default HTTP listener](../README.md#live-browser-review) has **no authentication**. Never expose or forward that port. To share beyond loopback, use direct HTTPS, a private access file and a **dedicated trusted host**. Don't share that hostname with untrusted services, even on different ports: browser cookies are not isolated by port. There is no implicit trust in reverse proxies or forwarded headers.

### Set up access

Use a private directory outside the repository. The following Bash example creates a new access file with a single commenter using OpenSSL and `jq`. It doesn't print the credential or put it in command arguments. Keep the directory path for the server steps below.

```bash
private=$(mktemp -d) || exit 1
(
  set -euo pipefail
  umask 077
  openssl rand -hex 32 | jq -R '{users:[{name:"Jo",role:"commenter",token:.}]}' > "$private/access.json"
)
```

The JSON object has a `users` array. Give each person a distinct object with `name`, `role` and `token`. Use unique, trimmed, nonblank names without control characters; names must differ even ignoring case. Generate a **different random secret** per user (32 random bytes encoded as hex works; the token must be 32–1,024 visible ASCII characters without spaces).

Use a regular, non-symlink file of at most 1 MiB, owned by the user running `doct` with mode `0600` or `0400`, on a [supported system](../README.md#storage-and-safety). Never commit it, the TLS key or credentials. Deliver each token privately, separately from the session URL. Anyone holding it can act as that user.

| Role | What it allows over HTTPS |
| --- | --- |
| `reader` | Read the entire source and discussion, follow live changes |
| `commenter` | Reader access plus highlight, comment and reply |
| `editor` | Commenter access plus initialize, resolve, reopen and reattach |

An editor edits the **discussion only**. No role can accept suggestions, change source, upload files, choose another server path or run commands. These roles are separate from [local MCP roles](agent-review.md#connect-an-mcp-client) and don't restrict people or programs with filesystem access. Stored author names are not signed proof of identity.

### Start the server

Supply a concrete DNS name or IP address on this machine and a port. The name or IP must be covered by a currently valid certificate trusted by your clients. Use the matching private key. For example, with a dedicated host, certificate chain and key already provisioned:

```sh
doct serve notes/plan.md --addr review.example.org:8443 \
  --access "$private/access.json" --cert "$private/chain.pem" --key "$private/key.pem"
```

Replace the example host with yours. Use brackets for an IPv6 address. Wildcards and incomplete security options fail; doct doesn't fall back to HTTP. The same options protect a loopback listener. Only expose the intended port to intended reviewers. Clients must use the printed `https://` origin, not an IP or alias with different authority. Don't append query parameters.

Press Ctrl-C to stop. To revoke a token, stop the server, replace or remove its entry and restart with the updated file. A restart ends browser sessions but unchanged tokens still work.

### Join from a browser

Open the trusted URL, enter the **Access token** and choose **Sign in**. Check the displayed name and role. The browser receives an opaque, host-only Secure, HttpOnly, SameSite=Strict session cookie, not the token. Choose **Sign out** when finished. Signing out ends that browser session and its live streams, not other people's sessions or the token itself.

Sessions last at most 12 hours. Signing in again in the same browser replaces its session. Each user can have up to 32 active browser sessions. If a new login hits this limit (HTTP 429), sign out from another browser or wait for a session to expire.

A temporary disconnect keeps the draft but posting requires a fresh snapshot. Signing out, changing login in another tab or losing the session can clear the review **and unsent drafts**. Reload or sign in again and check the identity before continuing. Don't put credentials in a link, browser storage or a message.

### Join from the CLI or terminal

Use Bash on a trusted machine. Replace the example URL with the exact printed origin. Enter the token at the hidden prompt, not on the command line:

```bash
(
  export DOCT_ORIGIN=https://review.example.org:8443
  IFS= read -rs -p 'Access token: ' DOCT_TOKEN || exit 1
  printf '\n'
  export DOCT_TOKEN
  doct threads "$DOCT_ORIGIN" --open --json && doct tui "$DOCT_ORIGIN"
)
```

The subshell limits the lifetime of these settings. Environment variables can be visible to local processes and are inherited by child programs. Don't enable shell tracing or print the environment. Use a trusted certificate store; install your private CA where needed rather than disabling verification.

- If either variable is set, both are required for URL commands. `DOCT_ORIGIN` is `https://HOST[:PORT]` with no credentials, query, fragment or path beyond an optional `/`. Host case doesn't matter; the port must match explicitly, even `:443`. No redirects are followed. Use a clean environment to reconnect to open HTTP. Neither variable changes local file review.
- `--author` and `DOCT_AUTHOR` cannot override the authenticated name. The terminal shows the account and role and ends the session if authorization is lost or the identity or role changes. Ordinary network interruptions can reconnect.
- For scripted writes, pass the `--revision` you inspected. That guard checks the source, not the discussion. If a write loses its response, inspect the thread before retrying. See the [live API](architecture.md#live-review) for request and stream details.
