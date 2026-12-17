## MODIFIED Requirements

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

## ADDED Requirements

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
