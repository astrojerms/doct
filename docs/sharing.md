# Share one document

For a live review of several selected files, use [workspace access](workspaces.md#choose-who-can-read-and-write). If you keep reviews in the project directory, [move them back beside their sources](workspaces.md#move-review-storage) before using single-file commands to share or update them. Those commands never look up project settings.

Packing, unpacking, exporting a reading copy and merging reviews don't transfer [private Markdown history](revision-history.md). Live access doesn't expose it either. Sharing a standalone `compare --html` file is different: inspect both selected designs, including old text, images and discussion targets, before sending it.

Choose what the recipient needs. A recipient can keep anything you send.

| Goal | Share | Discussion |
| --- | --- | --- |
| Send the source | The file alone | Omitted |
| [Point to one thread in a GitHub PR](github.md) | One inspected `doct:v1:` reference | No content or access; the recipient needs their own matching review |
| [Edit independently](#pack-an-editable-copy) | A `.doct` archive | Optional, editable after unpacking |
| [Bring changes back](offline-sync.md) | A private `doct sync checkout` for a trusted file owner | Current shareable review and private starting point for reconciliation |
| [Read in a browser](#export-a-reading-copy) | One HTML file | Optional, read-only |
| [Combine branches](#merge-sidecars-with-git) | Source and sidecar in Git | Includes private recovery data in repository history |
| [Review together](#invite-reviewers-over-https) | A trusted HTTPS URL and a separate credential | Current discussion, writes limited by role |

**Check for private material first.** A sidecar can reveal deleted text, names, assignments, messages and proposed edits. A quote can include markup that isn't visible on screen. Neither an archive nor an export is encrypted, signed or a redaction tool. Don't send the whole working directory: it may contain recovery files, keys or other private material.

A [returning checkout](offline-sync.md#travel-and-retire-a-checkout) is an exception for trusted file owners only. Move that complete private directory, not your project. It can retain plaintext from before a withdrawal or purge. `pack` and `export` include neither its hub binding nor private starting point, deferral or pending recovery. Git's merge driver reconciles sidecars, not Markdown or checkout state. None of these methods transfers attendance.

A raw `.doct.json` can include earlier edits and deleted messages and threads **even when inspection no longer shows them**. Use `pack` or `export` rather than copying the sidecar for a recipient who shouldn't receive recovery data. That won't remove the same words from a surviving reply, quote, suggestion, asset or the source. [Purge](../README.md#purge-retained-content) only removes selected retained content from the current local review; it can't recall a copy.

**Version 4 reviews require doct v0.10.0 or later.** Check for [submitted cover notes](../README.md#send-a-review) before sharing. The raw sidecar and `pack --with-discussions` include permanent notes, authors, submission IDs, order and finish history even after withdrawing messages or purging threads. They don't transfer the private presentation registry or let a recipient resume your session. A standalone HTML export with discussions shows threads, not submission history. To omit all review data, share just the source or pack without discussions.

**Version 5 reviews require v0.13.0 or later.** Even without the
picture, visible [artifact threads](rich-documents.md#choose-a-target)
can disclose old statements, names, relative paths, rectangles and hashes
of the original images. A hash can confirm a guess about a file. Check
this evidence as well as the current source before sharing.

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

**An editable copy is not a backup.** The optional review preserves IDs, current messages, assignments, proposals, placement and mark choices. Both pack and unpack strip previous bodies and deleted discussions from the copy and close previous undo actions, without changing the original. A withdrawn message still has its place, not its text. Non-content evidence remains for merging, including opaque ownership tags on active messages, not passwords or tokens. A recipient can start new edits and undo those. Merging a stripped copy back can remove recovery data or conflict; don't use a public copy as your recovery file.

- `doct pack PATH -o FILE.doct [--asset RELATIVE ...] [--with-discussions]` keeps the document basename and exact source and asset bytes. Repeat `--asset` for each file to include, **relative to the document directory**, not the shell. No crawling, link rewriting or downloads. `--with-discussions` requires a valid existing review. Finish any [interrupted acceptance](agent-review.md#interrupted-acceptance) first.
- `doct unpack FILE.doct -o NEW_DIRECTORY` requires a destination that doesn't exist, not even an empty directory. Use an existing, trusted parent for both commands. Packing needs local hard links and, for a review, directory locking on a [supported filesystem](../README.md#storage-and-safety). Unpacking requires Linux or macOS and a filesystem that supports renaming a directory without replacing a target. Avoid concurrent edits while taking a copy.
- Both commands print the output path on success. The `.doct.json` and `.doct.txn` suffixes are reserved, even under Unicode case folding. Don't use them for document, archive, asset or destination names. Unpacking also checks for unexpected review or recovery files on the destination filesystem.
- Use regular files with portable names and `/` separators. Avoid `./`, `..`, absolute paths, URLs, symlinks, control characters, Windows-reserved names and characters, trailing dots or spaces, names that differ only in case and collisions between file and directory names. Allow at most 32 components, 255 UTF-8 bytes per component and 1,024 bytes per relative path. The document basename has a 245-byte limit to leave room for `.doct.json`, even without discussions.
- Limits: 256 assets, 16 MiB each for document and review, 128 MiB total payload, 1 MiB manifest and 132 MiB ZIP. A packaged review can contain at most 32,768 array entries in total, including nested messages, history, deliveries and their items. Review and payload limits apply before and after removing recovery data. The version 1 ZIP contains `manifest.json` (`version`, `document`, `assets`, `discussions`) and the declared files under `files/`. Its review can be [version 1 through 5](../README.md#storage-and-safety). Upgrade recipients and Git drivers before sharing; v0.9.0 rejects v4 and v0.12.0 rejects v5. Invalid inventories, unsafe paths and unsupported reviews fail rather than being extracted selectively.

To continue discussing the [worked example](rich-documents.md#try-the-handoff),
pack `copy/queue.md` with `--with-discussions` and separately choose whether
to include `--asset img/queue.svg`. A region thread doesn't copy the image.
After unpacking, the recipient still needs to grant that image explicitly
to verify regions. Running `doct tui copy/queue.md --asset img/queue.svg`
locally also enables a [thumbnail](rich-documents.md#terminal-image-previews)
on compatible terminals. Without the grant the original questions remain
readable.

**Unpacking is not sanitization.** An archive preserves original files, including executable content in HTML and binary assets. Inspect untrusted files as data; don't run them, open raw HTML in a privileged context or unpack into a served directory.

## Export a reading copy

[Try an illustrated handoff](rich-documents.md) to
include Mermaid diagrams, highlighted examples and selected local images.
`pack --asset` transfers original files, not display permission. For
Markdown, repeat `--asset RELATIVE` on `export --html` or `serve` for each
approved PNG, JPEG or passive SVG. Strip sensitive metadata before granting
files. Only referenced, granted images can appear. A bad grant stops the
command; leaving it out lets readers see the description instead.

Using the example above:

```sh
doct export notes/plan.md --html -o plan.html
doct export notes/plan.md --html -o discussion.html --with-discussions
```

Open the new `.html` or `.htm` file in a browser. No server or companion files are needed. The first command doesn't read the sidecar. The second shows the current discussion, including resolved and unplaced threads, quotes, authors, assignments, current messages, edit attribution and suggestions with decisions. Deliberately unmarked threads remain readable without their highlights. The page doesn't embed superseded bodies, withdrawn text, deleted threads or recovery controls. If no review exists, the discussion is empty. Export requires a destination filesystem with hard-link support and never overwrites a file.

Use **Contents** to jump to a heading. Click a highlight or focus it and press Enter to read its thread. Use **Show passage** to return to a mapped passage. Step through threads or filter by status or placement. On a narrow screen use the **Document** and **Threads** links. Detached and ambiguous threads remain readable but don't point to a guessed location. This is a reading copy, not a way to post replies or import changes. The page doesn't run source scripts or fetch external resources.

For an artifact, choose **Show target** to locate its current mark and
**Source ranges and revisions** to compare evidence. Only a matching image
granted at export can show a region mark. Filter by **Detached** or
**Ambiguous** to read unplaced questions and see why they couldn't be marked.

In a reading copy with discussions, current comments and replies display
passive Markdown formatting. Requests, completions, approvals and agent
contributions are labeled, not live actions. Supplied HTML remains literal
text. Links, images and task boxes in messages aren't interactive. Personal
settings, unread state, credentials and unfinished drafts don't travel with
either kind of copy.

## Discuss existing HTML

```sh
printf '<p>Use <strong>one database</strong> per worker.</p>\n' > plan.htm
doct serve plan.htm
```

Open the printed URL, enter an **Author** and select the bold words to comment. The review is in `plan.htm.doct.json`, not the page. Select the whole sentence instead to include the intervening `<strong>` and `</strong>` tags in the quote. From another terminal, `doct threads plan.htm --json` shows the exact selection. `doct read --json` still calls the original text `markdown` even for HTML.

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

Each input is limited to 16 MiB and 32,768 array entries combined, counted as for [packing](#pack-an-editable-copy). The driver keeps the merged history even if the result exceeds either limit. If a later merge needs that larger sidecar as input, reconcile it manually.

**Keep all three settings.** When branches have multiple common ancestors, Git may merge those ancestors first. If that fails, the `doct-base` command replaces only Git's temporary base result with `Conflicting review ancestors`. Otherwise Git could mistake one side of a conflict for an agreed base and silently choose the other side. If stage 1 below contains that message instead of JSON, inspect the actual ancestors with `git merge-base --all HEAD MERGE_HEAD` and `git show COMMIT:plan.md.doct.json`.

Finish any [interrupted acceptance](agent-review.md#interrupted-acceptance) before merging. A direct `doct merge` checks for a recovery file beside a sidecar named as `OURS`, but Git's temporary files don't identify the original document.

Independent threads, replies and suggestions survive by ID. The driver respects branch order and uses creation time then ID to order independent additions. It compares status, assignee, explicit anchor and suggestion decision separately against the base. For example, one branch can reattach while the other resolves. Moving a thread does not move a proposal.

- Withdrawing one message and adding an independent reply can merge. Both changes survive: the message stays withdrawn. Corrections to different messages can also merge.
- An artifact target and its original evidence cannot be rewritten, even when both branches make the same change. A different edge or rectangle on identical source still conflicts. The driver combines compatible replies without reading images; check placement separately after merging.
- A request and its response keep their IDs and original reviewed passage, even if the other branch reattached the thread. Check `doct summary PATH` for stale reviews after merging. The same response ID merges once; **two separate responses to one request conflict**, even if they agree. The merged review retains the highest input version.
- Independent presentations of the same document can merge. Within one presentation, one branch's submission history must match or extend the other's. Each event keeps its original cursor. Changing or dropping a base event or sending different batches at the same cursor conflicts; the driver won't guess which came first.
- Two competing edits of the same message, edit versus withdrawal, thread deletion versus a reply and mark removal versus reattachment conflict. Even reattaching back to the original passage records a new choice. The driver doesn't choose the most recent clock time. Incompatible assignments and proposal decisions, direct rewrites, missing history, mismatched document IDs and invalid data also fail without modifying the inputs.
- Merging a compatible older copy won't revive a deleted discussion, removed mark or purged recovery payload. An incompatible attempt to restore purged content conflicts. Never fix that by copying an older sidecar over the newer one.

**Limits:** the driver checks transitions against a common base, not signatures on the history. A trusted file writer can fabricate a complete consistent history or replace the file with a backup. Git may fast-forward or choose a side without invoking the driver. Check the result, and keep raw sidecars and Git history private when they contain retained text.

On conflict, Git reports an unmerged path. **Do not rely on conflict markers.** Inspect the three index stages privately (here for a merge from the repository root; these commands can display withdrawn text):

```sh
git show :1:plan.md.doct.json
git show :2:plan.md.doct.json
git show :3:plan.md.doct.json
```

Reconcile both branches' work, then inspect `doct threads plan.md --json` against the merged source and review any proposal decisions. Stage the resolved files and run `git merge --continue` once all conflicts are resolved, or use `git merge --abort` to abandon the merge. The driver only merges discussion data. It never applies proposed source changes, and Git can resolve some paths without invoking any driver.

## Invite reviewers over HTTPS

The [default HTTP listener](../README.md#live-browser-review) has **no authentication**. Never expose or forward that port. To share beyond loopback, use direct HTTPS, a private access file and a **dedicated trusted host**. Don't share that hostname with untrusted services, even on different ports: browser cookies are not isolated by port. There is no implicit trust in reverse proxies or forwarded headers.

[Presentations](conversational-reviews.md) are local only. `doct serve` over HTTPS can share the same document and current discussion but doesn't offer a private batch queue, send, finish or agent feedback polling. Never forward a presentation to work around that distinction.

### Set up access

Use a private directory outside the repository. The following Bash example creates a new access file with a single commenter using OpenSSL and `jq`. It doesn't print the credential or put it in command arguments. Keep the directory path for the server steps below.

```bash
private=$(mktemp -d) || exit 1
private=$(cd "$private" && pwd -P) || exit 1
(
  set -euo pipefail
  umask 077
  openssl rand -hex 32 | jq -R '{users:[{name:"Jo",role:"commenter",token:.}]}' > "$private/access.json"
)
```

The JSON object can contain `users`, `agents` or both. Include at least one person or agent. Give each person a distinct object with `name`, `role` and `token`. Use unique, trimmed, nonblank names without control characters; names must differ even ignoring case. Choose [handle-compatible names](agent-review.md#assignment-and-mentions) for requests and personal feeds. Generate a **different random secret** per person or agent (32 random bytes encoded as hex works; the token must be 32–1,024 visible ASCII characters without spaces).

Use a regular, non-symlink file of at most 1 MiB, owned by the user running `doct` with mode `0600` or `0400`, on a [supported system](../README.md#storage-and-safety). Never commit it, the TLS key or credentials. Never include an access token in a name or document ID; the server rejects such configurations. Deliver each token privately, separately from the session URL. Anyone holding it can act as that person or agent.

| Role | What it allows over HTTPS |
| --- | --- |
| `reader` | Read the entire source and current discussion, follow live changes and copy links |
| `commenter` | Reader access plus highlight, comment, reply, suggest, answer requests addressed to this account, edit or withdraw verified own ordinary messages and undo own changes |
| `editor` | Commenter access plus initialize, assign, unassign, request a review, reject suggestions, resolve, reopen, reattach, moderate ordinary messages, remove marks, delete threads and undo those actions |

**Editors manage the discussion, not the source, by default.** To let a specific person [accept an exact proposal](agent-review.md#proposals-and-decisions) over HTTPS, add `"source_write": true` to that person's `editor` entry in `users`. Anyone with that credential can then change the served source by accepting proposals, including their own. Omit this option unless you trust the person to write the file. No server user can purge recovery data, upload files, select another path or run commands. These roles are separate from [local MCP roles](agent-review.md#connect-an-mcp-client) and don't restrict filesystem access.

**Ownership isn't a name match.** A protected human comment or reply gets a tag bound to that account, credential, HTTPS authority, document and message. Keeping the same name while changing the token, host or port doesn't prove ownership. Neither does signing in as the author named on a legacy, local or open-session message. Ask an editor to moderate those messages. A commenter can't undo another person's moderation or remove the entire thread just because they wrote the opener. Anyone who can reach an **open** loopback port can moderate the discussion without proving identity. Don't expose that port.

### Give an agent access

Don't share a person's token. Use `agents` entries with a unique [handle](agent-review.md#assignment-and-mentions) as `name`, a separate secret `token` and a nonempty `grants` array. Each grant pairs an exact `document_id` from `doct init PATH --json` with one role. IDs must use the same characters as handles. No wildcard, path, content digest or duplicate document grant.

The server still serves only its selected regular file, not a symlink. Agent access is pinned to the sidecar's `document_id` at startup, not a presentation's `review_id`. Initialize the file **before** starting the server; a grant doesn't follow a replacement review with a different ID, even if that ID is also listed. Humans can still start an uninitialized review. Restart to use the new ID for agents.

| Agent role | What it adds |
| --- | --- |
| `reader` | Entire selected source and visible discussion, section reads, inbox, notifications, summary and change tracking |
| `commenter` | Comment, reply, complete or approve a request addressed to this handle |
| `proposer` | Suggest an edit, including deletion of the selected passage |

Agents can't assign, request, resolve, moderate even their own messages, accept or reject suggestions, purge or write source. They use **HTTPS bearer tokens only**, not browser login. An assignment or mention never grants access. Use the least powerful role that will do the job. A recipient can keep anything already read.

For example, extend the **fresh single-user file above** with a proposer named `sam`. This Bash block initializes the example review if necessary and keeps credentials out of command arguments and output. Run it before starting the server:

```bash
(
  set -euo pipefail
  umask 077
  id=$(doct init notes/plan.md --json | jq -er .document_id)
  openssl rand -hex 32 |
    jq -R --slurpfile config "$private/access.json" --arg id "$id" '
      . as $token | $config[0] + {agents: [
        {name: "sam", token: $token, grants: [{document_id: $id, role: "proposer"}]}
      ]}' > "$private/next.json"
  mv "$private/next.json" "$private/access.json"
)
```

Deliver only Sam's token privately, separately from the URL. An editor on the local file can [request evidence](agent-review.md#try-a-handoff) from `sam`; the agent can [connect with the CLI or MCP](agent-review.md#connect-a-remote-agent) without a repository copy. A remote contribution is labeled as an agent message or proposal. The label in a copied sidecar is not proof of authorship.

### Start the server

Supply a concrete DNS name or IP address on this machine and a port. The name or IP must be covered by a currently valid certificate trusted by your clients. Use the matching private key. For example, with a dedicated host, certificate chain and key already provisioned:

```sh
doct serve notes/plan.md --addr review.example.org:8443 \
  --access "$private/access.json" --cert "$private/chain.pem" --key "$private/key.pem"
```

Replace the example host with yours. Use brackets for an IPv6 address. Wildcards and incomplete security options fail; doct doesn't fall back to HTTP. The same options protect a loopback listener. Only expose the intended port to intended reviewers. Clients must use the printed `https://` origin, not an IP or alias with different authority. Don't append query parameters.

To share the [unpacked illustrated design](rich-documents.md#try-the-handoff)
instead, replace `notes/plan.md` with `copy/queue.md --asset img/queue.svg`.
Keep all three HTTPS options. If granting an agent access, use `copy/queue.md`
in the `doct init` step too. Image grants require physical paths to the
document, images, access file, certificate chain and key, with no symlinks
even in parent directories. That's why the setup uses `pwd -P` for the new
private directory: on macOS, for example, `/var` can alias `/private/var`.

**Changing access interrupts everyone.** Stop the server with Ctrl-C, remove or replace a credential or grant and restart with the updated file. If the running server detects a change, removal or unsafe access file, it refuses protected requests (401), invalidates browser sessions and closes streams, including idle ones. Even replacing the access file with an identical copy counts. Restoring the file does not reactivate the server. New credentials and grants take effect only after restart. This does not recall copies already received.

A restart ends browser sessions but unchanged tokens still work with their configured permissions. To continue verifying human message ownership across restarts, keep the same account name, token, host and port. With `:0`, the next port may differ.

### Join from a browser

Signing in doesn't share your name with other readers. To appear and see others who opt in on this document, [join presence](offline-sync.md#see-whos-here) separately in a browser or live terminal. Readers, commenters and editors appear by authenticated name, once per account while any client remains joined. Agent credentials can't participate. Posting still attributes contributions independently.

Open the trusted URL, enter the **Access token** and choose **Sign in**. Check the displayed name and role. The browser receives an opaque, host-only Secure, HttpOnly, SameSite=Strict session cookie, not the token. Choose **Sign out** when finished. Signing out ends that browser session and its live streams, not other people's sessions or the token itself.

Sessions last at most 12 hours. Signing in again in the same browser replaces its session. Each user can have up to 32 active browser sessions. If a new login hits this limit (HTTP 429), sign out from another browser or wait for a session to expire.

If the document temporarily disappears, a sign-in can still succeed even though the review can't load. Retry after the file is available, or sign out. A missing document is not the same as a revoked login.

Protected drafts live **only in memory** in the browser and terminal. A temporary disconnect keeps the draft but posting requires a fresh snapshot. Reloading, signing out, changing login in another tab or losing the session can clear the review **and unsent drafts**. Check the identity before continuing. A new login can't restore a previous login's unfinished work. Don't put credentials in a link, browser storage or a message.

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
- `--author`, `DOCT_AUTHOR` and saved display names cannot override the authenticated name. The terminal shows the account and role and ends the protected session if authorization is lost, the server instance changes or the identity or role changes. Ordinary network interruptions can reconnect.
- Readers can inspect `doct artifacts "$DOCT_ORIGIN" --json`. To [comment on a target](agent-review.md#ask-about-an-artifact) with posting permission, use `--target` with that snapshot's `--revision`, `--expected-document-id` and `--instance`. Never add a local `--asset` to a URL command.
- For scripted writes, pass the `--revision` you inspected. That checks the source, not the discussion. [Discussion changes](../README.md#manage-a-discussion) also require a target guard; undo requires the matching action ID. Remote `accept` needs the explicit revision **and** whole-thread guard; `complete` and `approve` need the reviewed revision. If a write loses its response, inspect the thread or trash before retrying. See the [live API](architecture.md#live-review) for request and stream details.
