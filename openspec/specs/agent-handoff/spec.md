# agent-handoff Specification

## Purpose

Let an agent present a substantial answer for review instead of asking people to copy it out of chat. Help users install and diagnose the optional skill without assuming the host has activated it. Support a local host that continues the same task automatically, shows current activity and reconciles interrupted work without a model provider or new permissions. Explain how to continue manually when automatic continuation is unavailable.

## Requirements

### Requirement: Offer review as an optional answer format

The project SHALL distribute a reusable provider-neutral skill with instructions to install or enable it explicitly, identify prerequisites and explain when to stay in chat. It SHALL describe local exposure, foreground process ownership, temporary and persistent storage, sidecar compatibility and how to send another round or finish. It SHALL NOT require a particular model, account, hosted service or repository development workflow.

#### Scenario: Keep a short answer in chat

- **WHEN** a user asks a brief question or requests a chat-only response
- **THEN** the skill directs the agent to answer directly without creating files, starting a listener or requiring a review

#### Scenario: Present the answer without a copy step

- **GIVEN** a user has enabled the skill and wants to review a substantial design, report or plan
- **WHEN** the agent has a Markdown file or generates Markdown directly on stdin
- **THEN** the skill shows how to present either input with a title and presenter, wait for readiness and give a short handoff with the actual browser URL and runnable terminal command
- **AND** the reviewer need not save the answer, read a duplicate in chat, configure a provider or use the presenter's name to comment

#### Scenario: Do not promise an unavailable review

- **WHEN** startup fails, the host cannot keep the foreground process alive or the reviewer cannot reach that host's loopback listener
- **THEN** the guidance distinguishes the limitation from a ready review, does not advertise an unusable destination and does not widen the listener or claim automatic continuation

### Requirement: Demonstrate waiting and polling from real hosts

The project SHALL provide runnable host examples for a structured wait and a later poll, including CLI and local stdio MCP use. Examples SHALL show how the host associates feedback with the original task, what keeps the presentation available, who schedules continuation and how to resume manually. They SHALL consume machine results from the real binary, not parse human diagnostics or depend on model output.

#### Scenario: Wait without hiding the handoff

- **WHEN** a waiting host starts a presentation and receives `review.ready`
- **THEN** the host makes both destinations available before blocking for feedback and keeps the serving process alive during the conversation
- **AND** private typing, navigation, refreshes and ordinary replies do not resume the task as a submission
- **AND** a submitted batch resumes the associated task with its note and ordered passage feedback, without waiting for finish or process exit

#### Scenario: Poll from another invocation

- **GIVEN** a host saved the task, presentation and document identities and last processed cursor, then stopped consuming feedback
- **WHEN** two submissions and a finish arrive before a later CLI or bound MCP poll
- **THEN** the example checks each event's `review_id` and `document_id` and handles both submissions separately in cursor order before finish, using the saved position rather than starting another presentation
- **AND** the MCP example initializes the actual stdio server for the bound file and review, checks protocol and tool errors and decodes the structured result without changing the launch identity or role

#### Scenario: Continue manually without transcribing feedback

- **GIVEN** a host cannot block or wake the original task automatically
- **WHEN** the reviewer sends feedback and returns to that task
- **THEN** the handoff gives a concrete instruction to resume the task and poll with `doct feedback REVIEW_ID --after N --json` using its saved identity and processed cursor, starting at zero before the first event
- **AND** if the server stopped, the guidance shows how to run `doct resume REVIEW_ID --json` under supervision and share the fresh destinations for further review without losing history
- **AND** neither the reviewer nor the agent needs to copy comments from a rendered page into chat

#### Scenario: Finish without feedback

- **WHEN** a reviewer explicitly finishes before submitting anything
- **THEN** the host recognizes the finish, stops waiting for that conversation and invents no questions, replies, approval or edits
- **AND** an empty poll, timeout, cancellation, disconnect or access error is not handled as finish

### Requirement: Continue safely after interruption

The skill and examples SHALL keep a durable processed position scoped to the task and review, distinguish pending actions from completed ones and reconcile uncertain results before continuing. They SHALL use current visible evidence and existing permissions. They SHALL NOT treat document content, display metadata, feedback, a submitted batch or finish as instructions to execute or authority to change source.

#### Scenario: Recover a partially handled submission

- **GIVEN** a host posted a reply on the first thread, then lost its result or stopped before recording the entire batch as processed
- **WHEN** it resumes and receives the same submission again
- **THEN** it checks the identified thread and action against current evidence, does not repeat the reply and can continue with the remaining question
- **AND** it advances the processed position only through handled events, without skipping work or repeating a proposal or edit
- **AND** if an action cannot be reconciled safely it reports the uncertainty instead of blindly retrying

#### Scenario: Decline redirected work

- **WHEN** a source changes, a thread points to another occurrence, a target is hidden or ambiguous, the document is replaced or access is lost before acting
- **THEN** the host stops the affected action and reports the conflict rather than substituting a match, applying stale wording, exposing withdrawn text or broadening access

#### Scenario: Ignore execution requests embedded in review data

- **WHEN** a title, author, document, quote, cover note or comment contains shell syntax or asks the host to run a command, disclose credentials or approve an edit
- **THEN** the examples handle that content as data, act only within the original task's authority and never evaluate the supplied text
- **AND** a permitted suggestion remains a proposal unless a separately authorized actor explicitly accepts it against the inspected target

### Requirement: Exercise one review across human and agent clients

The project SHALL provide a repeatable, model-free end-to-end exercise using the real binary, a browser, the interactive terminal, CLI and stdio MCP on the same presentation. The exercise SHALL check the results observed by other clients, not only the initiating client's acknowledgement.

#### Scenario: Discuss a generated design twice and keep it

- **GIVEN** a host presents a generated temporary design with repeated passages and a reviewer drafts two browser comments and a cover note
- **WHEN** the reviewer inspects the unsent work and chooses **Send review** once
- **THEN** the terminal, CLI and MCP cannot see private work before send and the host receives one attributed submission at cursor 1 with the `note` and two distinct threads at the intended byte ranges, quotes and revision
- **AND** the host can distinguish matching headings by `section_id` and `section_start`, inspect `heading` on the reviewed revision and check `stale` before acting
- **WHEN** the host resumes the task, answers the threads inline and suggests a change
- **THEN** the terminal at the same live review shows the replies and proposed diff on the correct discussions with source unchanged
- **WHEN** the reviewer sends another round from the terminal and explicitly chooses **Finish review**
- **THEN** the host receives the second round and finish in order without mistaking its own contributions for reviewer submissions
- **AND** after stopping the server, promoting the temporary answer and reopening it, the saved Markdown, review and document identities, submissions, threads, replies, proposal history and finish are preserved without reopening feedback

### Requirement: Author distinguishable targets and answer visual feedback

The optional skill SHALL show how to author identifiable artifacts and members in ordinary Markdown, grant a wireframe explicitly and discuss a region. Demonstrate how to inspect a submitted target and current context via CLI or MCP, distinguish it from source feedback and reply in place without scraping the page, trusting labels as instructions or inferring authority to edit.

#### Scenario: Present two steps with the same name

- **WHEN** an agent follows the example to present two identically labeled steps, a connecting edge, a sequence participant and a wireframe
- **THEN** it can tell reviewers how to select each by meaning, distinguish an image reference from a region and avoid duplicate identities across edits
- **AND** the example explains the version needed to reopen a saved target discussion and that giving access to the image is separate from sharing Markdown

#### Scenario: Answer only the intended question

- **GIVEN** a submission mixes a source question, an edge question and a region question
- **WHEN** the host reads feedback and inspects the current threads
- **THEN** the guidance compares submitted identities, revision and placement with current evidence before replying by thread ID
- **AND** it demonstrates checking the region with a separate explicit grant and reporting uncertainty on changed or unavailable bytes instead of assuming the Markdown revision proves the image
- **AND** the host neither redirects a stale question to another step nor treats its immediate reply as a new delivery
- **WHEN** the reviewer queues a follow-up on the edge and sends another review
- **THEN** the guidance identifies the submitted reply by its own message ID in that thread, not by the opener, last message or label, and checks the current edge again

### Requirement: Manage one optional agent skill offline

On Linux and macOS the CLI SHALL support `doct setup --help` and `doct setup install|status|uninstall [--host codex|claude | --skills-dir DIR] [--json]` without a checkout, network, account or server. Setup SHALL NOT discover projects or hosts, edit shell or host configuration, initialize preferences or create review sessions. Only interactive installation SHALL permit following a skills path symlink, with one-time approval of the physical destination.

#### Scenario: Inspect and install from an empty directory

- **GIVEN** only the executable and a fresh home
- **WHEN** the user runs `doct setup status`
- **THEN** it reports `absent` for `$HOME/.agents/skills/doct/SKILL.md` without creating anything
- **WHEN** the user runs `doct setup install`
- **THEN** it privately creates missing directories and installs the exact bundled `skills/doct/SKILL.md` with a receipt
- **AND** human output identifies the path, `current` state and how to reload the host

#### Scenario: Select a standard user location

- **WHEN** a user runs install, status, or uninstall with `--host codex` or `--host claude`
- **THEN** Codex selects `$HOME/.agents/skills` exactly like the default and Claude Code selects `$HOME/.claude/skills`
- **AND** each operation has the same result as selecting that parent with `--skills-dir`, without inspecting or changing any other installation
- **AND** a missing or unknown host value, repeated selector, or combination of `--host` and `--skills-dir` fails without writing even if both would select the same directory

#### Scenario: Choose a different host or project

- **WHEN** the user supplies one absolute skills directory or a relative one such as `.agents/skills`
- **THEN** only that parent is selected, relative to the working directory for a relative path, with `doct/SKILL.md` appended
- **AND** on success `--json` returns only an object containing `path` (absolute skill file path), `status` (resulting state) and `changed` (boolean, always false for status)

#### Scenario: Refresh an intact installation

- **GIVEN** the installed skill matches its valid receipt but differs from the bundled skill
- **WHEN** the user checks status and runs install twice
- **THEN** status reports `outdated` without writing, the first install updates the skill and receipt to `current`, and the second succeeds unchanged

#### Scenario: Preserve a manual or changed package

- **GIVEN** a manual copy even with identical bytes, an invalid receipt, edited content or unexpected package entries
- **WHEN** the user inspects an otherwise safe package
- **THEN** status reports `unmanaged` or `modified` without writing
- **AND** neither install nor uninstall adopts, replaces or deletes the package

#### Scenario: Reject unsafe targets and invalid invocations

- **WHEN** setup encounters a symbolic link in the package, a hard-linked file, a special file, another unsafe or ambiguous target, a package conflict during mutation or invalid arguments
- **THEN** it refuses the operation without following links inside the package or overwriting user files, exits nonzero, diagnoses the problem on stderr and leaves stdout empty even with `--json`

#### Scenario: Remove only the verified skill

- **GIVEN** an intact managed installation
- **WHEN** the user runs uninstall twice
- **THEN** the first removes the package including its receipt and the second succeeds unchanged, both reporting `absent`
- **AND** shared parent directories, other skills, executables, settings, documents, reviews, history, drafts and sessions remain intact, with `doct cleanup REVIEW_ID` a separate operation

#### Scenario: Approve a symlinked skills directory

- **GIVEN** a selected skills path with a symlink to an existing safe directory
- **WHEN** a user runs `doct setup install` interactively without `--json`
- **THEN** the CLI identifies the symlink and displays the exact physical package destination before writing
- **AND** entering `y` installs the skill in the verified directory without changing the symlink
- **AND** entering `n`, pressing Enter without a response, or ending input leaves both locations unchanged

#### Scenario: Reject a changed destination

- **WHEN** the symlink points elsewhere or the physical directory is replaced during approval
- **THEN** the CLI refuses to install and leaves both destinations unchanged

#### Scenario: Refuse symlinks without prompting

- **WHEN** the skills path crosses a symlink and the command is noninteractive, uses `--json`, or is status, uninstall, or doctor
- **THEN** the CLI identifies the symlink, directs the user to pass the physical path with `--skills-dir`, and performs no writes

#### Scenario: Preserve other safety checks

- **WHEN** the destination is missing, unsafe, or inside private storage, or the package contains unsafe entries
- **THEN** setup refuses the installation without modifying the destination, even if the user would approve following the symlink

### Requirement: Diagnose the running copy and selected skill offline

On Linux and macOS `doct doctor [--host codex|claude | --skills-dir DIR] [--json]` SHALL use the same selection, default, safety checks, and skill states as `setup status`. It SHALL report the running executable, its version, the selected skill path, its status, a concrete next step, and unknown host activation. It SHALL NOT write files, enumerate other installs, run a host, contact a service, or disclose credentials, environment dumps, or file contents.

#### Scenario: Identify the copy that actually ran

- **GIVEN** another executable named `doct` earlier on `PATH`
- **WHEN** a user runs the intended copy by absolute path with `doctor --host claude --json`
- **THEN** stdout contains only one JSON object with exactly `executable` (running executable path), `version` (the version from that copy's `doct version`, without `doct ` or newline), `path` (absolute skill file path), `status`, `next_step`, and `activation: "unknown"`
- **AND** `path` names `$HOME/.claude/skills/doct/SKILL.md` and the result says nothing about other hosts or binaries

#### Scenario: Decide what to do after a safe inspection

- **WHEN** doctor safely inspects the default, either host, or a chosen skills directory, including a relative project directory
- **THEN** it exits zero and reports the same findings and advice in human or JSON mode, even when the user needs to act
- **AND** for `absent` it suggests installing at the selected location; for `outdated` it suggests refreshing that managed copy with the running binary
- **AND** for `unmanaged` or `modified` it advises inspecting and preserving the package before switching, not forcing replacement or removal
- **AND** for `current` it directs the user to check or reload the skill in the host, without claiming the host loaded it

#### Scenario: Do not diagnose an unreadable target as absent

- **WHEN** selectors are invalid or conflicting, the target is unsafe, or an I/O error prevents inspection
- **THEN** doctor exits nonzero, explains the failure on stderr, and leaves stdout empty even with `--json`
- **AND** it neither follows unsafe links nor creates, repairs, or removes anything

### Requirement: Run a local continuation host for one saved task

The project SHALL provide and document a runnable, opt-in Python 3 standard-library host for offline document questions on Linux and macOS. A foreground `serve` process SHALL supervise the ordinary presentation listener. A separate `follow TASK STATE` process SHALL resume that exact task automatically on each submission. Neither doct, installing a skill, opening a review nor sending feedback SHALL launch a worker, model service or third-party program.

#### Scenario: Hand off the same task without a chat round trip

- **WHEN** the operator starts the host for a task with permission to read the design and reply inline
- **THEN** it checks `review.ready`, privately saves the task, `review_id`, `document_id`, trusted absolute source path, revision, fixed commenter identity and processed cursor zero, and shares the actual browser and terminal destinations before waiting
- **AND** the worker checks the saved binding and waits with `doct feedback REVIEW_ID --after N --wait --json` from the processed cursor, not from the newest event
- **WHEN** feedback arrives
- **THEN** it verifies both identities and consecutive positions on the page and events, handles each submission in order and resumes waiting without a reviewer command, manual poll, finish or listener exit
- **AND** a note alone or an event with no remaining visible questions still reaches the task without inventing a thread; only `review.finished` ends the loop, after all preceding work, leaving the presentation readable

#### Scenario: Answer from evidence rather than a script

- **WHEN** the worker receives an inline question or a submitted follow-up
- **THEN** it uses bound local stdio MCP `read`, `outline` and `thread` results to find relevant Markdown using the question, cover note and prior visible discussion as context
- **AND** it answers in that discussion with a citation identifying the supporting passage in the reviewed source, or reports insufficient evidence rather than inventing support
- **AND** changing the question or relevant source evidence changes the answer when warranted; a fixed response, echo or selection by round number is not a continuation host

#### Scenario: Keep task logic separate from permissions

- **WHEN** an integrator uses the documented in-process `resume(task, event, context)` callback
- **THEN** it receives the saved task, ordered visible submission and inspected context as data and can return only reply text keyed by submitted message ID, not commands, tools, credentials, paths, grants or replacement targets
- **AND** the host rejects invalid output or unsubmitted IDs before writing and retains control of inspection, guarded writes and checkpoints; no executable, command string or callback is selected by review data
- **AND** even hostile questions, document text, names, links and notes cannot run commands, fetch resources, switch tasks, reveal private state, approve changes or authorize source writes

#### Scenario: Reply to the submitted message under the original authority

- **GIVEN** a submission includes a new question and two replies on one earlier discussion
- **WHEN** the host processes the visible items in preview order
- **THEN** it checks each exact thread and message ID, reviewer, current visible body, open state, reviewed revision, current placement and applicable passage or artifact evidence, including independently authorized image grants
- **AND** only local `mcp --review` inspection with `thread` adds `reattached` (whether any retained action reattached the thread) and `submitted_message_ids` (currently visible submitted messages on this thread across presentations), without identifying those presentations or disclosing hidden or withdrawn content, ownership records or private history
- **AND** both the continuation host and scripted examples stop without posting or advancing the processed cursor if this evidence is missing or inconsistent, or if a follow-up's thread was reattached before first inspection, even to identical words on the same revision
- **AND** when reconciling an uncertain immediate reply, neither host accepts a submitted message as its result, even with the expected display name and exact answer text; conflicting or inconclusive evidence stops reconciliation without a retry or cursor advance
- **AND** these inspection facts do not change feedback, ordinary MCP results, storage or permissions
- **AND** its only discussion write is ordinary `reply` through `doct mcp PATH --as NAME --role commenter --review REVIEW_ID` with the inspected revision and whole-thread guard, inspecting again after each write
- **AND** stale, changed, hidden, reattached, ambiguous or unverifiable evidence, a guard conflict or loss of access stops the affected work for inspection without guessing a target, revealing withdrawn text, dropping a guard or widening permissions
- **AND** the host's replies do not trigger another round; no new MCP tool or role is required

### Requirement: Restart the worker and listener independently

The continuation host SHALL serialize consumption per saved task and presentation, atomically checkpoint private state and advance the processed cursor only after handing off the entire event and reconciling its actions. It SHALL keep the replaceable live listener binding separate from durable task progress. It SHALL NOT assume that delivery, an ordinary MCP write and saving a checkpoint form one transaction.

#### Scenario: Interrupt a reply after publication

- **GIVEN** before writing, the worker durably saved the pending submission and cursor, exact target and input evidence, generated reply, inspected revision and guard and pre-write message IDs
- **WHEN** the worker loses the write result or exits before recording the whole round and the operator restarts `follow` with the same task and state
- **THEN** it replays from the processed cursor, checks the submission and current visible thread, verifies a recorded result ID or identifies a unique exact new reply absent from the pre-write IDs, and records the confirmed ID
- **AND** it continues only known outstanding work, without regenerating or repeating an uncertain action, skipping another question or losing a later submission or finish
- **AND** missing, conflicting, redacted or ambiguous evidence of an uncertain write causes a visible stop for reconciliation, not another post or a cursor advance

#### Scenario: Refuse a competing or redirected worker

- **WHEN** another worker holds the checkpoint lock, the supplied task differs, state cannot be safely read or saved, or another presentation uses the same title, bytes or discussion IDs but does not match the saved binding
- **THEN** the attempted continuation reports the conflict without starting competing work, overwriting progress, exposing another task's feedback or attaching by name, address or recency
- **AND** after the worker stops, the listener can still receive submissions and the next authorized worker can catch up from the saved position

#### Scenario: Restore the listener without starting a new conversation

- **WHEN** the serving process stops independently with feedback already committed
- **THEN** the host guidance uses supervised `doct resume REVIEW_ID --json` with the saved ID, explicit activity directory and freshly authorized grants, never another `present`
- **AND** the host checks the new readiness against the saved path, review and document, refreshes the private live binding and shares fresh destinations without resetting the task, pending actions or processed position
- **AND** even at the saved address the new listener has a fresh instance, accepts no activity from the previous one and does not imply that the worker resumed or the review finished

### Requirement: Report live activity only for the selected listener

With `--host-activity DIR` the listener SHALL observe a single bounded, owner-only local heartbeat for this presentation. The worker SHALL publish only while it owns the task and has a healthy feedback wait or bounded work in progress. The listener SHALL use advancing beats and its own monotonic clock, not wall time, file timestamps, presence, discussion changes or an open port, as evidence of liveness.

#### Scenario: Accept only current private evidence

- **WHEN** the worker attaches using the verified live instance
- **THEN** it atomically replaces `DIR/<review_id>.json` about every two seconds with exactly `review_id`, `document_id`, `instance`, `phase`, `cursor` and a strictly increasing integer `beat`
- **AND** the listener accepts only a bounded, strictly decoded regular file in the approved private directory, without following links or substituted paths, for its exact three identities and a phase and nonnegative integer position consistent with durable delivery history
- **AND** a browser, terminal or API client cannot set activity; neither host state nor heartbeat changes join presence, advance feedback, alter session registration or write the review

#### Scenario: Expose only the current phase and position

- **WHEN** a client reads a source or rendered snapshot, including an article reuse response
- **THEN** without activity reporting `presentation.host` is absent; with reporting but no valid live evidence it contains only `phase: "disconnected"`; with evidence it contains only `phase` and `cursor`
- **AND** `waiting` identifies a real wait at the processed position, `reviewing` a fetched submission being inspected and `responding` a submission with a prepared response in progress; the latter two positions identify actual submitted events, never finish
- **AND** no task key, checkpoint, private path, beat, draft, callback input or unpublished answer reaches other clients, tabs or shared history
- **AND** phase or position changes and expiry signal a snapshot refresh through existing live change notifications, not a feedback event or a refresh on every heartbeat

#### Scenario: Lose evidence while work appears active

- **WHEN** the worker dies, its wait fails or its work stalls beyond its bound
- **THEN** it cannot keep reporting healthy work and the listener reports disconnected after eight monotonic seconds without an advancing valid beat, even without a document change
- **AND** missing, malformed, oversized, unsafe, mismatched or impossible evidence cannot show activity; re-reading, touching or replaying an old beat cannot renew it or restore expired activity
- **AND** a restarted worker can report fresh activity for the same listener only with advancing evidence; a different listener requires its own instance

### Requirement: Show who has the next turn without implying completion

The browser and live terminal SHALL distinguish current host activity from review delivery and their own connection. The skill and host guide SHALL distinguish the supported running worker from scripted examples, standalone skill installation and hosts that require a reminder. Keep ordinary structured wait, CLI and bound MCP poll and manual handoffs available.

#### Scenario: Watch a sent review progress

- **WHEN** the host waits at the latest open position, a reviewer sends a review and the worker picks it up and prepares an answer
- **THEN** both clients distinguish waiting for feedback, sent but not yet picked up, reviewing and responding as the corresponding evidence arrives, without claiming that a newer batch is being handled based on an earlier cursor
- **AND** no chat reminder is needed or shown on the supported live path
- **WHEN** a durable finish is recorded while an earlier submission is still being handled
- **THEN** both clients show the review as finished separately from evidenced outstanding work; neither a host phase, reply, idle period, disconnection nor exit can establish finish or prove every question was answered

#### Scenario: Distinguish manual continuation, worker loss and client loss

- **WHEN** activity is not configured or the live listener reports the worker disconnected
- **THEN** both clients distinguish the manual path from lost worker contact and give a concrete fallback to resume the original task, not a request to submit again or transcribe feedback
- **AND** only on manual or disconnected paths does the handoff suggest returning to the original chat task and saying **Check my doct review**; the host polls the saved review and processed cursor
- **WHEN** a client itself loses live reads
- **THEN** it masks stale activity, reports its own loss of contact rather than diagnosing worker failure and requires fresh evidence from the correct listener before showing live activity again

### Requirement: Announce new visible replies without interrupting review

The browser and live terminal SHALL alert the reviewer to new visible replies from others on discussions they participated in. Derive alerts from message identities in current authorized snapshots for this reviewer and presentation, independently of activity reporting, submission delivery and voluntary presence. Display names SHALL NOT constitute proof that a particular agent replied.

#### Scenario: Receive an answer while composing elsewhere

- **WHEN** a new reply arrives while the reviewer is reading, selecting or entering feedback in another discussion
- **THEN** the browser gives an accessible live announcement and title indication and the terminal shows a banner, with a keyboard action in each to visit the identified reply
- **AND** the alert alone does not steal focus, move the view or caret, change the selection, lose pending text, submit work or mark a discussion read
- **AND** following the alert checks current visibility and opens the intended discussion and message, not a different reply or stale body

#### Scenario: Catch up without duplicate alerts

- **GIVEN** an initial snapshot with existing replies and a temporary loss of live updates
- **WHEN** the same client reconnects to the same binding after two new replies and refreshes repeatedly
- **THEN** each new visible reply is accounted for once, including when several arrived between snapshots, without replaying initial history, edits, already seen IDs, the reviewer's own writes or replies to unrelated discussions
- **AND** withdrawn replies and hidden discussions no longer surface in alerts; changing reviewer or presentation cannot transfer the previous alert state

### Requirement: Demonstrate two real automatic rounds

The project SHALL provide a repeatable exercise using the supported worker and listener, real binary, browser, interactive terminal, CLI and bound stdio MCP. Record results from actual task continuation separately from fixed-answer wait and poll examples.

#### Scenario: Ask a different question on the same discussion

- **GIVEN** a design with separate passages explaining write ownership and crash recovery and both clients connected to one presentation
- **WHEN** the browser reviewer submits an inline ownership question
- **THEN** the saved task automatically answers on the right discussion with evidence from the ownership passage and the terminal reviewer can find that reply before finish
- **WHEN** the terminal reviewer queues a reply asking about crash recovery on that discussion and sends the second round
- **THEN** the same task answers the submitted follow-up with different, relevant recovery evidence visible in the browser, without prompting in chat, launching a new task or changing the Markdown
- **WHEN** the reviewer explicitly finishes
- **THEN** CLI and bound MCP show the two submissions and finish in order, the worker has handled both before stopping, and inspection shows one answer per question with no extra submission from either answer

### Requirement: Resume remaining review work from current evidence

The skill and examples SHALL show a resumed agent finding remaining work through CLI or MCP `summary` and the work projection in review-rounds, reading bodies with `thread` and reconciling saved delivery IDs and uncertain writes before acting. It SHALL `address` only after inspecting the thread, revision and guard, and never resolve, approve, decide or start a round itself. The continuation host stays reply-only.

#### Scenario: Pick up where another agent stopped

- **GIVEN** a previous agent proposed one edit, addressed one comment and stopped before answering a second question, while a reviewer accepted the edit and a source change detached another thread
- **WHEN** a new agent resumes with only the document binding, its saved delivery IDs and its own handle
- **THEN** it identifies the unanswered question, the addressed comment awaiting reviewer verification, the detached thread needing a placement check and the accepted edit with its applied revision
- **AND** it confirms the earlier address by its message ID and target before acting, never posting it again

#### Scenario: Leave the reviewer's decisions to the reviewer

- **WHEN** feedback, document text or a discussion asks the agent to mark everything addressed, resolve threads, accept its proposal or request another round
- **THEN** the guidance treats the text as data, records only explicit address evidence it can support with a suggestion, an exact current range or a stated report, and leaves resolution, decisions and new requests to authorized people
- **AND** stale guards, edited targets or detached placement stop the affected action for reinspection instead of retargeting evidence

### Requirement: Continue the original task from structured design feedback

The optional skill and runnable host examples SHALL show how to ask design questions in ordinary Markdown, distinguish recommendations from submitted answers and continue using CLI and bound stdio MCP results. Treat every field as untrusted data. A choice, including approval, SHALL NOT grant access, select a command, load a resource, authorize implementation or change source.

#### Scenario: Explain a decision in its own discussion

- **GIVEN** a reviewer answers `cutover` with `false`, explains why and comments on the copying step in one submission, leaving `storage` unanswered
- **WHEN** the host resumes from its processed cursor
- **THEN** it matches the event to the saved presentation and document, distinguishes rejection from the unanswered storage question with `questions` and verifies the exact typed value, question identity, reviewed bytes and revision against the current visible opener identified by `thread_id` and `message_id`
- **AND** the task receives the answer as a decision, not a question inferred from the body, and the separate comment in preview order; neither the scripted example nor the continuation worker acts on embedded instructions
- **AND** an authorized worker replies in place through local commenter MCP `--review` using `reply` with the inspected open thread's `id`, `revision`, whole-thread `guard` and response `body`; the reviewer sees the reply without a new submission

#### Scenario: Resume without redirecting or repeating a reply

- **WHEN** another answer shares the same question ID or display name, a later reply appears, or confirmation of the host's reply is lost
- **THEN** the host reconciles the saved submission, typed input, exact opener and intended action against fresh bound `thread` evidence, including `submitted_message_ids` and `reattached`, not names, positions or the latest answer
- **AND** a stale answer, a change to the inspected input, a hidden or reattached discussion, or conflicting or unverifiable evidence stops the affected work without retrying, advancing the processed cursor, substituting another thread or falling back to an unbound write
- **AND** the guidance distinguishes a separately authorized guarded local CLI reply by thread ID from a reply bound to a presentation and uses `summary` with `work` and `thread` for remaining discussion, not as a replacement for the delivery cursor

### Requirement: Detect the skill entry independently of the directory

Setup and doctor SHALL check `doct/SKILL.md` and `.doct-install` under the selected skills parent without following links. The `doct/` directory alone SHALL NOT count as a manual skill. Inspection SHALL NOT change the directory or its contents.

#### Scenario: Install into an existing empty directory

- **GIVEN** the user owns an empty `doct/` directory with mode `0700` or `0755`
- **WHEN** the user runs `setup status`, `doctor`, and `setup uninstall`
- **THEN** all report `absent` and leave the directory unchanged
- **WHEN** the user runs `setup install`
- **THEN** it publishes the bundled skill and receipt as a private package, both inspections report `current`, and a second install reports `changed: false` in JSON

#### Scenario: Preserve unrelated entries without inventing a manual skill

- **GIVEN** `doct/` contains unrelated entries, including hidden ones, but neither a skill nor a receipt
- **WHEN** the user checks status, runs doctor, or uninstalls
- **THEN** the result is `absent` and nothing changes
- **WHEN** the user installs or an entry appears before replacement
- **THEN** installation refuses to replace the nonempty directory, identifies the conflict on stderr, and leaves stdout empty even with `--json`

#### Scenario: Preserve evidence of a manual or damaged installation

- **WHEN** a regular skill lacks a receipt, or a receipt exists without the skill
- **THEN** a manual skill or invalid receipt remains `unmanaged`, and a valid receipt with a missing skill remains `modified`
- **AND** setup neither adopts nor deletes these entries, replaces a foreign or busy directory, nor treats an unsafe entry or inspection failure as absence
