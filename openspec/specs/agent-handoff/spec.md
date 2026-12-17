# agent-handoff Specification

## Purpose

Let an agent present a substantial answer for review instead of asking people to copy it out of chat. Help users install and diagnose the optional skill without assuming the host has activated it. Show hosts how to resume the original task from submitted feedback, reconcile interrupted work and answer in place without depending on a model provider or gaining new permissions.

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
- **AND** the host neither redirects a stale question to another step nor treats a reply as a new delivery

### Requirement: Manage one optional agent skill offline

On Linux and macOS the CLI SHALL support `doct setup --help` and `doct setup install|status|uninstall [--host codex|claude | --skills-dir DIR] [--json]` without a checkout, network, account or server. Setup SHALL NOT discover projects or hosts, edit shell or host configuration, initialize preferences or create review sessions.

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

- **WHEN** setup encounters a symbolic link in the path, a hard-linked file, a special file, another unsafe or ambiguous target, a package conflict during mutation or invalid arguments
- **THEN** it refuses the operation without following links or overwriting user files, exits nonzero, diagnoses the problem on stderr and leaves stdout empty even with `--json`

#### Scenario: Remove only the verified skill

- **GIVEN** an intact managed installation
- **WHEN** the user runs uninstall twice
- **THEN** the first removes the package including its receipt and the second succeeds unchanged, both reporting `absent`
- **AND** shared parent directories, other skills, executables, settings, documents, reviews, history, drafts and sessions remain intact, with `doct cleanup REVIEW_ID` a separate operation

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
