# Troubleshoot doct

- [doct is missing or reports the wrong version](#doct-is-missing-or-reports-the-wrong-version)
- [The demo didn't save my comment or left files behind](#the-demo-didnt-save-my-comment-or-left-files-behind)
- [Skill setup fails or the host can't find doct](#skill-setup-fails-or-the-host-cant-find-doct)
- [The agent hasn't responded to my review](#the-agent-hasnt-responded-to-my-review)
- [I can't answer a design question](#i-cant-answer-a-design-question)
- [A design answer is stale or missing](#a-design-answer-is-stale-or-missing)
- [A draft is stale or missing](#a-draft-is-stale-or-missing)
- [A discussion has no highlight](#a-discussion-has-no-highlight)
- [A presentation won't start or resume](#a-presentation-wont-start-or-resume)
- [I can read the review but can't post or accept an edit](#i-can-read-the-review-but-cant-post-or-accept-an-edit)
- [An offline review is empty or won't save](#an-offline-review-is-empty-or-wont-save)
- [A round says the baseline is unavailable](#a-round-says-the-baseline-is-unavailable)
- [Mark reviewed fails](#mark-reviewed-fails)
- [An older doct can't open a review with address evidence](#an-older-doct-cant-open-a-review-with-address-evidence)
- [The review link won't open or reaches the wrong machine](#the-review-link-wont-open-or-reaches-the-wrong-machine)

## doct is missing or reports the wrong version

1. In the environment that runs doct, check `command -v doct` and
   `doct version`. Check inside the agent host or editor too. A new shell
   can use a different `PATH` from a running app.
2. If the command is missing, [check the Go install directory and `PATH`](getting-started/installation.md#fix-a-missing-or-stale-go-install).
   If you're switching from a prebuilt copy, [follow the migration
   steps](getting-started/installation.md#switch-from-homebrew-or-a-binary-archive).
   In Bash or Zsh, `type -a doct` also shows aliases, functions, and older
   copies. Check any explicit executable path in your app's settings.
3. Open a fresh shell and check the path and version again. For a release,
   expect the exact tag, such as `doct v0.20.0`. `doct devel` means no usable
   version was embedded. With v0.18.0 or later, compare `doct doctor` with
   `doctor` run using the intended executable's absolute path. Each reports
   the copy that actually ran. Restart affected apps, servers, and MCP sessions.

If `go install` can't find a tag, check whether the requested version is
published. If Go reports a checksum mismatch, stop and keep your working
copy. Don't disable the checksum database. For a historical
[Linux](getting-started/linux.md) or [macOS](getting-started/macos.md)
archive, follow the verification instructions for that release instead.

If doct reports an **unsupported review version**, keep the Markdown and
`.doct.json` file together. [Upgrade everyone sharing the review](getting-started/installation.md#upgrade-a-shared-review),
including Git merge drivers. Don't edit the format number or reinitialize.
Run `doct threads plan.md --json` on the original pair to check the result.

## The demo didn't save my comment or left files behind

`doct demo` requires v0.18.0 or later. For the HTML sample, check that
`doct demo --help` lists `--html`. If the sample can't start, check the
[presentation storage requirements](#a-presentation-wont-start-or-resume).

- **Still queued:** Keep the client open. Choose **Review & send** in the
  HTML browser view or **Preview review** in the Markdown browser view,
  then **Send review**. In the terminal, press `V` then `s`. Quitting loses
  unsaved work. Finishing doesn't send it.
- **Missing after restart:** Each `demo` creates a different sample.
  Use the original ID with `doct feedback REVIEW_ID --json` to check for
  `review.submitted`. Run `doct resume REVIEW_ID` to reopen that sample.
  No agent is connected to it.
- **Cleanup refused:** Stop the serving process with Ctrl-C, then
  [archive, check, and remove that exact sample](getting-started/first-review.md#clean-up).
  Stopping alone doesn't delete it. Don't remove the sessions directory.

## Skill setup fails or the host can't find doct

In the host's environment, run `doct doctor --host codex` (the default),
`doct doctor --host claude` for Claude Code, or `doct doctor --skills-dir DIR`
for a custom installation. Return to the original working directory for
relative paths. Use the same option on **every** setup and doctor command.
An inspection error doesn't mean the package is missing.

- **Unknown command:** Check `doct version`. v0.17.0 doesn't include `setup`
  or `doctor`. [Upgrade or install the skill manually](integrations/agent-hosts.md#install-the-skill).
- **Wrong location:** Check the absolute path against the directory the host
  reads. The host shortcuts need an absolute `HOME` and only select standard
  user directories. Use `--skills-dir` instead for a project or changed path.
- **`absent` or `outdated`:** Check that `doctor` shows the intended binary.
  Run `doct setup install` for that directory and check again for `current`.
- **`absent` but install reports a package conflict:** The `doct/` directory
  contains other entries but no `SKILL.md` or `.doct-install` receipt.
  Check for hidden files, too. Choose another skills directory or back up
  and move the entire directory as described below. You don't need to
  remove an empty directory you own with mode `0700` or `0755`.
- **`current` but not available:** Activation is always `unknown` to doct.
  Reload or restart the host. [Check the skill in the host](integrations/agent-hosts.md#install-the-skill)
  and confirm that local policy allows it.
- **Symlink in the skills path:** In a terminal, `doct setup install` shows
  the physical destination before writing. Enter `y` only if you recognize
  and trust that destination. For scripts, `--json`, or other setup and doctor
  commands, pass the physical path with `--skills-dir`.
- **Unsafe path:** Use a trusted local directory you control. Check the
  package for symbolic links, hard-linked files, or special files. Don't
  elevate privileges or delete the target to get past the error.
  Keep the managed package private to its owner. If you're in a temporary
  review, switch to your project directory before installing a project skill.
- **Package in use:** Wait for the other writer to finish, then check
  `doct setup status` before retrying. A review of `SKILL.md` can add a
  discussion file to the package. Preserve that file along with the skill.
- **Interrupted setup or lost output:** Check [status](reference/cli.md#agent-skill-setup)
  before retrying. A change might already have taken effect.
  If cleanup failed, save the recovery path from the error. The active
  skill can already be updated or absent while the previous copy remains
  at that path. Inspect and back up that copy before removing anything.
  An interruption can leave a hidden `.doct-*` directory beside `doct`.
  Setup doesn't remove these leftovers. Inspect and back up any such
  directory before deciding what to keep. Don't delete by wildcard.

For `unmanaged` or `modified`, inspect the entire `doct` package, including
hidden files. A missing or invalid receipt, edits, or extra entries can
prevent replacement and removal. To keep a manual copy, leave it in place.
To switch to a managed copy:

1. Disable the skill. Confirm the directory is yours and safe to move.
2. Move the entire `doct` directory to a new, unused backup location outside
   all host skills directories. Don't overwrite an existing backup.
3. Check for `absent`, then run `doct setup install` and check for `current`
   at the same location. Reload the host. Keep the backup for comparison;
   don't copy an old receipt into the new installation.

## The agent hasn't responded to my review

If the agent never provided a review link, [enable the doct skill](integrations/agent-hosts.md#install-the-skill)
in the app that runs the agent and [ask for a presentation](getting-started/working-with-agents.md#ask-for-a-review).
If you already have a review, keep it open and check these steps:

1. **Check the client.** Use the URL from the agent's `present` or `resume`
   command, not a separate `demo` sample. A file path, workspace, or ordinary
   `serve` session posts directly. In an open presentation with v0.19.0
   or later, comments **and replies** queue privately. Highlights,
   ordinary CLI posts, and replies after finish don't submit a round.
2. **Check the preview.** Open **Preview review** or press `V`. If the
   questions are still queued, [send the review](getting-started/working-with-agents.md#send-a-review).
   If the result is uncertain, keep the client open. Inspect the threads
   and submission history before using **Retry submission** or `s` for the
   same operation. Never create a second batch to retry the first.
3. **Check activity.** If your client lost contact, reconnect before
   judging the host. A worker waiting at an earlier cursor hasn't yet
   reported pickup of your round. Reviewing or responding can refer to
   earlier work too. Check for **Go to reply** in the browser or press
   `J` at the terminal alert. A finished review can still have answers
   in progress.
4. **Manual or disconnected host:** Return to the original chat task and
   say “Check my doct review.” The skill alone doesn't start a worker.
   If you run the [Python agent](integrations/agent-hosts.md#restart-the-agent-or-listener),
   check `follow` separately from `serve`. Restart only a stopped process,
   using the same task and state. Don't start a fresh review.

If you run the host, use `doct sessions --json` privately and match the
original `review_id` and `document_id`, not just the title. Replace
`REVIEW_ID` below with that presentation's ID:

```sh
doct feedback REVIEW_ID --after 0 --json
```

Look for `review.submitted` in `events`. Check `replies` and `note` even
when `comments` is empty. Only `review.finished` signals finish. This
checks the history from the beginning. Don't repeat replies. Continue from the
[last processed event](integrations/agent-hosts.md#continue-the-task).

## I can't answer a design question

1. **Check the review.** Use the printed URL from an open `present` or
   `resume`, not a path, workspace, ordinary `serve` URL, or finished
   review. Check `doct version` on the host and terminal. Use v0.21.0 or
   later. An older listener can show the code block without providing a
   question inventory. Protect unsent work before restarting anything.
2. **Check discovery.** Run `doct questions URL --json` on the same
   document. `unsupported` means the source isn't Markdown. `incomplete`
   means doct couldn't check the whole file. Check [candidate counts and
   byte limits](guides/questions.md#check-discovery-and-limits), including
   malformed or unclosed fences. A `complete` scan with a missing ID
   usually means an invalid block or duplicate ID. Check **all** claims,
   including `ID: Storage` in a broken block. Move examples inside a
   longer fence. Compare field order, spacing, and recommendations with
   the [migration example](examples/migration.md), then run the read again.
3. **Check the value.** Use [the question's exact type and bounds](guides/questions.md#question-kinds).
   Select at least one item for `multiple`. Only `checklist` allows no
   checks. Rank every option once. Type `0`, not `-0` or `0.0`. Keep text
   on one line, without surrounding spaces. Use the explanation for more
   lines. Clear it completely to omit it; spaces alone aren't valid.
4. **Check the preview.** Queue or cancel unfinished edits. In the browser,
   use **Resume answer** to return to an edit. You don't need to answer
   the next question just because it opened. Inspect each stale item,
   including replies. One bad item blocks the whole send.
   A batch can have at most 100 comments, answers, and replies together
   and 1 MiB of JSON. Also check the [review's storage limits](reference/storage.md#presentation-files-and-sessions).
   If a send might have succeeded, [reconcile it first](getting-started/working-with-agents.md#recover-a-send-or-finish).

## A design answer is stale or missing

- **Still private:** Check **Preview review** or `V`. A recommendation or
  an unqueued choice isn't an answer. After any source change, inspect
  and reselect each unchanged question. Start over for a changed question.
  A missing or ambiguous one can't be renewed. See [browser](guides/browser.md#answer-a-design-question)
  or [terminal](guides/terminal.md#answer-a-design-question) controls.
- **Already sent:** Inspect `doct questions URL --json`. A visible answer
  can be stale even when attached. Compare the original fence and reviewed
  revision to the current document and placement. Stale answers don't count
  toward `answered`. Resolution doesn't hide an answer; withdrawal or
  thread deletion does. Check the exact thread, not another reviewer's name.
  For a temporary presentation, inspect its URL or managed copy, not the
  file it was copied from.
- **Read failed:** A missing inventory or an [oversized aggregate](reference/cli.md#design-questions)
  isn't an empty list. Use `doct threads PATH --json` to inspect individual
  discussions. If an older client refuses format 8, keep both files intact.
  [Upgrade all readers and writers](getting-started/installation.md#upgrade-a-shared-review)
  to v0.21.0 or later. Purging an answer won't downgrade the review.

## A draft is stale or missing

**Keep the original client open.** Copy any text you still need to a private
location before closing, changing identity, or discarding anything. If a
post lost its confirmation, inspect the discussion before sending it again.

- **Queued review:** Without [local recovery](getting-started/working-with-agents.md#save-a-private-round),
  a reload or exit loses the draft. Ordinary **Saved drafts** and `B` won't
  find it. After a source or thread change, [recheck each target and note](getting-started/working-with-agents.md#check-the-submission).
  If a send or finish is pending, [retry only that operation](getting-started/working-with-agents.md#recover-a-send-or-finish).
- **Can't unlock:** Check the exact reviewer name (including case), review,
  document, code, and original terminal or browser profile. A browser also
  needs the same scheme, host, and port. Ask the host to resume at the saved
  address. Use only the freshly announced destination. Don't give anyone
  your code. There's no reset for a lost code, damaged copy, or cleared
  browser storage.
- **Save or discard failed:** Keep the client open. Check free space and
  browser storage permissions, or verify that your terminal profile is
  private and writable. Don't bypass ownership checks. If another client
  saved or discarded the same draft, don't overwrite it. Compare your
  private text with the current saved copy before continuing. An unsaved
  change won't survive exit. If cleanup failed after a receipt, a saved
  operation can still need the same retry, not a new send.
- **Ordinary comment or reply:** Use the same device, profile, name, and
  review. For open HTTP, you also need the same running server instance.
  Choose **Saved drafts** → **Restore draft**, or press `B` in the terminal
  and `r` on a matching draft. In the browser, use **View text** to copy
  stale text. Restoration alone doesn't post anything.
- **Protected login or memory-only storage:** Don't expect recovery after
  exit or a login change. For local and open reviews, check that personal
  storage is available in your browser or terminal. See
  [draft storage and limits](reference/configuration.md#resume-a-draft).

### Recover a stale draft in the terminal

If the terminal says **Draft stale** in the same review, press Esc to keep
your text. Don't use Esc for a current draft: it cancels the draft. To
recover the text, choose the same kind of target again:

- **Passage:** Press `v`, move to extend the selection, and press `c`.
- **Diagram, table, code block, or image:** Press `Y`, choose the original
  [artifact or part](guides/diagrams-and-images.md#choose-a-target), and
  press Enter. For an image region, select the same area on the verified
  image. Selecting source text with `v` and `c` won't recover an artifact draft.
- **Reply:** Choose the same open thread and press `r`.

Check the target and text before posting. If the target is gone, press
`R` outside the composer and target picker to read or copy kept drafts.
This view can't send anything. If the review itself was replaced, [copy
your text before dismissing the read-only view](guides/terminal.md#keep-writing-while-you-read).

### The first comment created the review while I was typing

The first time doct creates a discussion file, it assigns a document ID.
A new, still-open text comment can continue if the session, source, and
selection haven't changed. Saved or restored drafts from before that point
don't transfer to the new ID. A terminal artifact draft also needs a fresh
selection. Copy any available text before leaving and verify the target
again.

## A discussion has no highlight

1. Clear filters, including the status filter, and [find the discussion](guides/discussions.md#find-a-discussion)
   by its original quote or message. For a local file, `doct threads plan.md`
   lists visible threads, including resolved ones. Deleted threads are in
   **Trash** if you have access.
2. Check placement. **Detached** means doct can't verify a match.
   **Ambiguous** means it can't choose between candidates. Neither deletes
   the conversation. An **attached** thread can also have its highlight
   deliberately removed.
3. For a text thread, compare the original quote with the current source.
   If you're sure of the intended passage and have permission, select it in
   the browser and choose **Reattach** on that thread. Check that the mark
   points to the intended occurrence and the replies are still there. If
   unsure, leave it unplaced.

You can't reattach a diagram or image thread to different text. For a
region, verify the original image bytes and the specific image grant.
A matching filename alone isn't enough. See [diagram and image targets](guides/diagrams-and-images.md).

## A presentation won't start or resume

Open loopback presentations have no login. Don't expose or forward that
port. For phone review, use a [protected presentation](guides/phone-review.md).

- **Missing session:** Run `doct sessions` under the original host account
  and configuration directory. Use the exact review ID with
  `doct resume REVIEW_ID`, not a document ID, title, or URL. `present`
  starts a new presentation. A resumed finished review stays finished.
  For browser draft recovery on loopback, supply `--addr IP:PORT` with the
  original address. For a protected resume, renew the complete
  [protected launch options](reference/presentations.md#command-guide).
  For the local Python agent, [resume from its task state](integrations/agent-hosts.md#restart-the-agent-or-listener)
  instead of running a separate listener.
- **Protected destination doesn't open:** Check the phone's tailnet
  connection and access rules for the host IP and port. Verify that the
  dedicated DNS name resolves to that IP and that the phone trusts the
  certificate for that name. Don't bypass a certificate warning or expose
  the open listener instead.
- **Already running:** Use that process's current URL. To restart, preserve
  unsent work and stop the original process first. Use the new URL printed
  by `resume`. Don't remove locks or start a competing review.
- **Unavailable files:** Verify that the registered source and adjacent
  discussion still exist at the registered paths. Check for renamed
  directories, links, or a replacement review. Don't initialize a new
  sidecar or substitute another document with the same text.
- **Permission denied:** On Linux or macOS, check the
  [presentation storage requirements](reference/presentations.md#permissions-and-limits).
  You must own the user configuration directory and its `doct` directory.
  Neither can be group- or world-writable. Keep `doct/sessions` private
  (`0700`). On Linux use the same private `XDG_CONFIG_HOME` for the host
  and all session commands. Don't use `sudo` or change modes recursively.

After recovery, confirm the original review ID and discussion at the newly
printed address. Protect session listings: they include private paths.

## I can read the review but can't post or accept an edit

- **Open localhost:** Enter a nonblank display name to post. Open HTTP
  never grants source writes. Ask an authorized local editor to inspect the
  exact proposal instead of trying to accept it over that connection.
- **Protected phone review loses sign-in:** Keep the tab open and sign in
  again with the same authorized credential. If a send was pending,
  [reconcile the existing operation](guides/phone-review.md#recover-after-an-interrupted-send)
  rather than sending a new batch.
- **HTTPS sign-in fails (401):** Check the exact trusted URL, including the
  port. If the access file changed, the operator must restart the server.
  A new login can lose unsent work. Preserve any text still available to
  you, then sign in with your own current token. For terminal access,
  [set both `DOCT_ORIGIN` and `DOCT_TOKEN` privately](guides/sharing.md#join-from-the-cli-or-terminal).
  Never put a token in a URL, command argument, or message.
- **“Untrusted host or origin” (403):** The server couldn't verify where
  the browser request came from. Copy your draft privately before refreshing
  or leaving the page. For a local review, open the exact URL printed by
  the running server in a new tab on the same machine, directly without a
  proxy. Check the thread before posting again. Compare `doct version` with
  the [latest release](https://github.com/astrojerms/doct/releases/latest).
  If the problem persists on the current release,
  [report it](https://github.com/astrojerms/doct/issues) with the error text
  and your doct and browser versions. Omit tokens, private URLs, and review
  content.
- **Action denied (403):** Check your displayed account, role, and document.
  A reader can't post. Over HTTPS, accepting a proposal requires a human
  editor with explicit source-write access. A display name doesn't prove
  ownership of a message. Ask the operator to check the [access settings](guides/sharing.md#invite-reviewers-over-https).

After signing in, verify your identity and the current thread before acting.
A resolved thread can't receive a reply. Ask an editor to reopen it if
needed. If an action lost its response, check for the change before retrying.

## An offline review is empty or won't save

1. Check the file location. A single-file command looks for
   `plan.md.doct.json` beside `plan.md`. Copying only the Markdown leaves
   the discussion behind. If your workspace uses [project storage](guides/workspaces.md#move-review-storage),
   open it through the workspace instead. Don't initialize a second history.
2. If reading works but writing fails, check that the containing directory
   allows reading, writing, and traversal. Use a regular sidecar, not a
   symlink. Local writes require [directory locking and atomic rename](reference/storage.md#supported-systems-and-permissions).
   Don't assume a network drive provides these guarantees.
3. If an operation is pending, **don't move files or delete `.doct.txn`**.
   Follow the recovery steps for [interrupted acceptance](reference/review-commands.md#interrupted-acceptance)
   or [interrupted sync](guides/offline-sync.md#recover-after-interruption).
   They use the same marker name but different recovery commands.

For `doct sync`, keep the entire private checkout, including hidden files,
and the original hub. A Markdown file and sidecar alone aren't a checkout.
Restore access at the original locations, then run `doct sync preview WORK HUB`
with your working file and original hub file. Inspect the result before
applying anything. If preview refuses the work, [preserve the checkout](guides/offline-sync.md#if-preview-refuses-the-work).

## A round says the baseline is unavailable

`doct round` reports why. It still shows the current document and all
remaining work, and it never falls back to another entry.

- **Entry not in history:** someone removed the history directory or the
  entry your pass pointed at. Your next mark starts a new pass from the
  current file.
- **Pass damaged, unsafe, or too large:** doct refuses to use or replace
  the record and prints no mark command. Delete only the file that
  `doct round` reports as **Your pass file** (`pass_file` in JSON), then
  inspect again.
  It affects only your passes. History, the review, and the source stay
  unchanged. The HTML report gives only a generic reason, never the path.
- **Baseline missing after `doct init` or a first comment:** starting a
  review gives the file a new identity. Passes and checkpoints you marked
  before then no longer apply. Mark a new pass. The earlier history and
  pass stay on disk. If you noted `history_directory` and `pass_file` from
  `doct round` before starting the review, use them to keep or remove that
  plaintext.
- **Baseline missing after moving or copying files:** passes belong to the
  original location, directory, and review, like [history](guides/revision-history.md#before-moving-or-deleting-files).
  Return to the original path, or mark a new pass at the new one.
- **Baseline missing for the right file:** check the handle. `--as Jo` and
  `--as jo` are different reviewers.

In the browser or connected terminal, a pass also disappears when you
reload, lose access, or switch listeners, unless you saved it with a code.

## Mark reviewed fails

- **Stale guard:** something changed after your inspection, including your
  own reply, decision, or request, or another client's save. Run
  `doct round PATH --as HANDLE` again, review the changes, and mark with the
  new guard. Never reuse an old guard.
- **History is full:** marking records a checkpoint of the current source
  first unless a matching entry already exists. If history is at its limit
  (256 entries or 256 MiB), the mark is refused, nothing is pruned, and
  your previous pass still applies. [Make room](guides/revision-history.md#keep-or-remove-history)
  and inspect again.
- **Images changed:** a granted image changed on disk after inspection.
  Inspect again with the same `--asset` grants.
- **`unexpected file at PATH`:** something other than doct's own temporary
  file is in the way under `doct/rounds/`. Remove that path, then mark again.

### Recover an interrupted mark

A mark has two steps: record a checkpoint if needed, then replace your
pass. After an interruption, `doct round` shows either your previous pass
or the new one, never a mix. Which recovery you need depends on which step
was interrupted:

- **The checkpoint wasn't completed.** The mark reports `mark not recorded:
  an interrupted revision history write blocks new checkpoints, and the
  previous pass still applies`, and `doct history PATH --json` shows
  `incomplete_staging` or `interrupted`. doct never deletes those staging
  files. Follow [Interrupted writes](guides/revision-history.md#interrupted-writes),
  which ends with moving the inactive history directory aside. Passes that
  pointed into the moved history then report **unavailable**. Run
  `doct round` again and mark with the fresh guard; doct records a new
  checkpoint. Until then, a mark whose state matches an entry already in
  history still succeeds.
- **The checkpoint was recorded, but the pass wasn't replaced.** The mark
  reports `mark did not complete: a new checkpoint was recorded but the
  pass was not replaced`, or prints nothing if it was killed. The new
  checkpoint stays as an ordinary history entry, and your previous pass
  still applies. Run `doct round` again. The old guard is refused, so mark
  with the fresh one. doct reuses that checkpoint (`checkpointed: false`).

For a file without a review, `doct history` isn't available. Use the
history directory named in the mark error, which `doct round PATH --as
HANDLE` also reports as `history_directory`. Preserve the copies you want
from it, move the whole directory aside privately, then run `doct round`
again. Don't share the path.

## An older doct can't open a review with address evidence

The first address evidence, or the first acceptance that records its
applied revision, requires at least [format 7](reference/storage.md#review-format-versions).
doct v0.19.0 and earlier refuse to open it without rewriting it, with
`malformed review JSON or unsupported field` or `unsupported review version
7 or missing history`. Upgrade every copy that reads
or writes the review, including agents, servers, MCP processes, and Git
merge drivers, to doct v0.20.0 or later. Don't edit the version by hand.

If `doct sync` reports that `offline review requests, responses, address
evidence or agent attribution cannot be synchronized` or `offline proposals
or suggestion decisions cannot be synchronized`, nothing was applied. The
whole reconnect is refused, including source edits and ordinary replies,
and both file pairs stay unchanged. To recover:

1. Keep the private working copy.
2. Check out the current hub separately.
3. Reapply the supported edits there.
4. Report the address or make the decision again on the hub.

Address evidence and decisions already on the hub still sync to working
copies. The preview lists a hub address as an `address` change.

## The review link won't open or reaches the wrong machine

**Don't forward the port.** The default local HTTP server has no login.
Any user or program that can reach it can read and change the discussion.

1. Check that the serving process is still running. Open the exact URL it
   printed, not a guessed port or a bookmark from a previous session. For a
   busy port in an ordinary review, use `doct serve plan.md --addr 127.0.0.1:0`
   and open the new URL. Check that you see the expected document.
2. `localhost` and `127.0.0.1` point to the browser's or terminal's own
   environment. An agent in a container, remote shell, or virtual machine
   may have a different localhost. Use a client in the same environment as
   the server. For a local HTTP URL, use a terminal without protected HTTPS
   credentials set.
3. To invite someone on another machine, [share a copy or set up protected HTTPS](guides/sharing.md).
   A protected review supports discussion, not presentation queues or
   agent feedback delivery. Never widen the presentation listener or
   disable certificate checks to work around a connection problem.
