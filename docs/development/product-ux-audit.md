# Product and UX audit

This audit records baseline observations and the approved modernization plan.
Start with terminal draft safety, keyboard commenting, Web read recovery, and
CLI help. Keep the document-centered layout, terminal density, and existing
scripting contracts. Don't replace the three interfaces with one interaction
model or change review storage.

## One product, three interfaces

Doct lets people and agents review ordinary Markdown where it lives, without
moving it into a service or changing it just to comment. The **document** is
the source. The **review** is the shared record beside it. A **thread** is a
conversation about a **passage or object**; a highlight is the mark, not the
conversation. A source edit can make a thread **unplaced** without closing it
or removing its original quote. Keep exact offsets, IDs, and placement evidence
available for inspection and automation, not as prerequisites for reading.

A **design question** is authored in the document. An answer is feedback with
its own thread, not approval of a review request or authorization to act. A
**proposal** is a suggested source edit; only authorized acceptance applies it.
A **presented review** adds private drafts and explicit batch delivery. Sending
one batch doesn't finish submissions for everyone. A **comparison pass** is
one reviewer's private baseline, not a shared approval or submission. A
**workspace** selects documents; it isn't a new kind of document or thread.
See the [vision](vision.md), [architecture](architecture.md), and
[workflow guide](../guides/workflows.md) for the current boundaries.

| Primary job | Best entry and handoff |
| --- | --- |
| Read, ask, and follow a passage | Browser for visual context and live discussion; TUI for the same work offline or alongside an editor. CLI for exact source, thread lookup, and scripted replies. |
| Review an answer or revision | Browser for inspecting a question, thread, or diff in context; TUI for keyboard triage and local source decisions; CLI for exact evidence, explicit writes, and automated follow-up. |
| Send feedback to a person or agent | Start a presentation from the CLI. Queue and preview on the browser or TUI; send deliberately. Read deliveries in the CLI without finishing the review. |
| Find work or share several reviews | Navigate a workspace from either reader. Use CLI commands for explicit document selection, sharing, storage, and session lifecycle. |

## Shared design conventions

- **Lead with the job and object.** In prose and interactive UI, use *comment*
  for starting a discussion, *reply* for adding to it, *resolve* and *reopen*
  for its status. Say *Post* for an immediate shared write, *Queue* for a
  private draft item, and *Send review* for publication. Name who is affected
  before finishing or changing source. Don't rename machine fields to match
  copy. (`rule/canonical-verb`, `rule/name-object-scope-consequence`)
- **Show independent states independently.** Connection, placement, open or
  resolved status, unread state, edit decisions, and draft delivery aren't
  interchangeable. Use plain labels first (for example, *Unplaced* with the
  reason), preserve exact codes in machine output, and use color as a cue,
  never the only indicator. (`rule/cover-reachable-states`)
- **Make recovery part of the action.** Show what failed, whether anything
  was written, and the next safe step. Keep input and its target on failure.
  For missing receipts, inspect before retrying. For stale targets, inspect
  new evidence before confirming; don't guess or silently rebind.
  (`rule/error-states-recovery`, `rule/preserve-user-input`)
- **Keep preferences personal and authority explicit.** Show the active
  identity and whether it's a display name or a signed-in account. Explain
  what lasts: browser profile and origin, terminal session, or saved local
  setting. Keep separate browser and terminal reading defaults; don't sync
  preferences or drafts implicitly. (`rule/name-object-scope-consequence`)

### Conventions by interface

- **Web:** Make the document and its linked conversation the two primary
  regions. Keep search and outline close to reading. On narrow screens,
  keep the current target visible or one labeled action away. Let a
  thread's main action and status lead; disclose maintenance actions beside
  their object. Keep modal focus, native scrolling, deep links, and visible
  keyboard focus. See [Working Margin](../../DESIGN.md) for the approved
  document and conversation design.
- **TUI:** Keep one-key expert paths, contextual key hints, and the split
  view when space allows. Use the command palette for named actions and
  group help by current task. Prefer ordinary motion and paging conventions;
  reserve limited rows for draft, target, connection or recovery state, and
  the next usable action. Respect `NO_COLOR` and emulator font size.
- **CLI:** Put runnable examples and local-file vs. session URL support in
  command help. Use stdout for data, stderr for diagnostics, and explicit
  machine output. Keep writes non-interactive unless the user opened an
  interactive command. Preserve exact source bytes, stream framing, and
  distinctions between a successful empty result, failure, and timeout.

## Evidence and priorities

Audited a source build at `925013a6c7e3fc0f6f6fcd1c76286abb7afa0f71` on
Linux with disposable files, profiles, and loopback listeners. Evidence names
below refer to session artifacts, not repository files. *Observed* means we
operated the interface. *Contract* means source or specification evidence,
not an additional runtime result. Priorities describe task impact, not usage
frequency.

| Priority and scope | Observed finding and impact | Rule and evidence |
| --- | --- | --- |
| P1 · Terminal draft safety | In **Memory only** mode, Help said `Ctrl+C` keeps unfinished comments and replies. Exiting that way and reopening as the same reviewer yielded **No saved drafts** and lost the test draft. With a private configuration directory the same steps restored the exact text. Keep the permission check; make exit guidance reflect whether the draft can actually be recovered. | `rule/preserve-user-input`, `rule/error-states-recovery`; `tui-compact-probes.txt`, `tui-saved-draft-picker-memory-only.png`, `tui-saved-draft-restored-private.png`. |
| P1 · Web keyboard parity | Searching and visiting an exact match in a presentation focused **Comment on match**; Enter opened the composer. The ordinary live review instead focused the document and offered no equivalent match action. The efficient no-pointer path disappears across session types. This does not establish that browser caret selection is impossible. | `rule/keyboard-complete-flow`; `web-keyboard-search-live.yml`, `web-keyboard-comment-presentation.png`; `onMatch` in [app.js](../../internal/server/web/app.js). |
| P1 · Web first read | With `/api/document` returning 503, the body still read **Loading document…**. **Retrying** appeared in the header, with the reason in its title and no visible recovery action in the body. Restoring the endpoint let automatic retry recover. | `rule/error-states-recovery`; `web-loading.png`, `web-initial-error.png`. |
| P1 · CLI help | Root help is 407 lines across 66 named commands. Of those, 52 rejected leaf `--help`, including `read`, `comment`, `watch`, and `feedback`. A typo and `help comment` both returned generic `read` usage. `edit --help` covered source editing but not editing a message. | `rule/smallest-intervention`, `rule/error-states-recovery`; `cli-help-matrix.txt`. |
| P2 · Resolution of ambiguous placement | CLI search and exact anchoring answer different questions: in `éaaa`, search for `aa` returned byte 2, but exact anchors exist at bytes 2 and 3. An ambiguous thread didn't show candidates; an attempted reattachment did, capped at eight starts. Human repair currently depends on a failed write or manual byte counting. | `rule/error-states-recovery`; `cli-recovery.txt`. Preserve conservative placement per [ADR 0002](decisions/0002-source-anchors.md). |
| P2 · Review activity and thread chrome | The Web margin puts Inbox, Notifications, Summary, and Remaining work above the conversation, even on a fresh review. They are not synonyms: in the detached-thread fixture, Summary showed no outstanding requests while Remaining work identified a placement check. At 360 px the four entries take two rows above the composer. The expanded desktop card also shows routine actions alongside message and thread deletion. | `rule/one-primary-action`, `rule/inline-before-modal`; `web-activity-and-pass.json`, `web-thread-desktop.png`, `web-reply-compact-dark.png`. |
| P2 · Presentation preview | In the 360 × 800 touch capture, one queued answer, optional cover note, its warning, and recovery instructions pushed **Send review** below the initial viewport. Touch scrolling and sending worked. The preview is justified; its optional sections compete with the decision to publish. | `rule/one-primary-action`; `web-presentation-preview.png`, `web-state-observations.json`. |
| P2 · Terminal compact navigation | At 52 × 16 after `G` in a 26-line reply, Page Up and Page Down had no effect; `k`, `g`, and `G` worked. Compact help wraps some words mid-word. Compact footers omit palette and quit keys while reading, and pane/view keys while drafting, even though they're active. `:settings` found no commands while `:theme` and `:density` worked. | `rule/preserve-mental-model`, `rule/keyboard-complete-flow`; `tui-compact-probes.txt`, `tui-38-reply-compact-draft.png`, `tui-16-commands-settings.png`. |
| P2 · Configuration and target vocabulary | Open Web uses its own Author or Reviewer field; TUI and CLI follow flag → environment → saved name → `local`, but `author --json` reports the saved name, not the effective name. Web **Confirm status changes** and TUI `confirm` affect different actions. A browser message link isn't a CLI session root; `read` places `--json` before the path unlike review commands. | `rule/name-object-scope-consequence`, `rule/error-states-recovery`; `cli-config-url.txt`, `cli-recovery.txt`, [configuration reference](../reference/configuration.md). |
| P2 · Workspace implementation details | The Web document chooser exposed raw review IDs in ordinary rows. Search added UTF-8 byte ranges and revision digests to result names. Both paths opened the right document; that context belongs in inspection rather than every row. **Contract:** single-file commands deliberately ignore workspace storage; in-place presentation can therefore start a separate adjacent review. | `rule/preserve-mental-model`; `web-workspace.json`, [workspace guide](../guides/workspaces.md), [presentation reference](../reference/presentations.md). |

### Strengths and limits

- **Actual handoff:** Web posted on `database` at byte 26; CLI replied to the
  same thread over its URL, and the reply appeared without reload. After
  replacing the source sentence, the original quote and three messages were
  still readable in the TUI and CLI. The Web preserved the unsent reply
  through resize, hiding and showing threads, and a source change. It blocked
  posting until explicit review of the latest revision.
- **Delivery boundary:** On touch, a queued design answer was absent from
  CLI results until **Send review**; it then appeared once and `feedback`
  returned cursor 1, `finished: false`. Retain the preview, explicit commit,
  receipt, and separate finish action.
- **Terminal density and recovery:** A split wide review became a single
  active pane at 80 × 24. Narrowing further and moving between views retained
  a multiline reply and caret position. Private settings enabled deliberate
  recovery after exiting; an unavailable draft store showed **Memory only**.
  Keep direct navigation, the explicit draft modes, monochrome status cues,
  and automatic width/density. One local run measured 6–21 ms for search/move
  and 95–137 ms from Enter to first parsed saved-feedback screen, including
  harness overhead. These aren't product latency guarantees.
- **CLI contracts:** Exact-byte `read`, empty successful JSON results, guarded
  local stdin reply, resumable NDJSON `watch`, and readiness emitted before
  listener exit all worked. Tested input failures used exit 1 with empty
  stdout; feedback timeout used 124. An output failure can happen after a
  write commits. Protected CLI identity followed the authenticated account,
  not an arbitrary author flag.

The Web technical sample rates **14/20** under the Impeccable rubric:
accessibility 2/4 (keyboard discrepancy), responsiveness 3/4 (working reflow,
compact navigation and preview friction), theming 3/4, performance 3/4, and
implementation integrity 3/4. This is a scoped engineering judgment, not a
WCAG or release verdict. At 320 px, the tested preview had no page-level
horizontal overflow. Sample article text contrast was 14.28:1 in light and
14.53:1 in dark; tested Escape returned focus to the preview button. At
360 px, several icon buttons measured 26 × 38 CSS px: above the 24 px AA
minimum, below the 44 px enhanced target. The ordinary loopback page reported
64 ms DOMContentLoaded and 421,470 encoded JS response bytes in one run; it
reported no console errors on the main journey. No field-performance claim.
Visual integrity is coherent: the detector's inset-stripe warnings mark
meaningful active state; repeated border and shadow advisories concern
separate dialog templates, not a simultaneously visible card grid. The URL
scan timed out; source scanning missed one runtime-provided stylesheet.

Not covered: physical touch devices, screen readers, automated axe scan,
WebKit/Firefox, full contrast or large-text conformance, broad performance
profiling, protected Web/TUI sessions, or exhaustive moderation and sync states.
No user research established which activity view is used most, whether users
prefer reorganization, or how often they encounter repeated anchors. Treat
those as hypotheses; compare with real reviewers before making an Activity
layout permanent or demoting a frequently used action.

## Modernization proposal

The table records the approved targets. See [verification](#verification)
for observed results. Keep existing expert paths alongside any shorter
discovery path. Use the same fixtures, initial state, permissions, and
success conditions to compare before and after.

| Work order | Before → proposed workflow | Acceptance criteria |
| --- | --- | --- |
| 1 · Prevent draft loss and restore access (high impact, small to medium scope) | **TUI:** read an unconditional recovery promise → see the actual save state and a cancelable exit warning when the draft exists only in memory. **Web comment:** visit a search result with no ordinary Comment on match action → reuse the presentation's match action; keep Post or Queue specific to the session. **Web load:** loading copy with a header retry → named read failure and recovery in the reading area. **CLI:** scan full help or consult the guide → one command-help invocation per leaf. | Under private and unwritable or unsafe settings, verify Ctrl+C with an unfinished draft. When saved, reopen and restore exactly; when memory-only, cancel exit back to the same draft or deliberately discard it. No prompt for an empty draft. In both Web modes, use a keyboard from exact search hit to composer. Cancel restores meaningful focus; Post writes once, Queue writes nothing shared. A first-read 503 yields visible retry guidance; automatic recovery replaces it without reload. For every top-level review command, help returns success and gives a runnable example, argument order, target type, and output mode without opening a file or connecting. |
| 2 · Make review work readable (medium impact, medium scope) | **Web:** four activity entrances → one **Review activity** entrance with distinct **For me**, **Updates**, and **Remaining work** views. Keep Summary counters in context and disclose maintenance actions beside their object. **Presentation:** preview → scroll past optional fields → send; keep Send reachable while disclosing cover note and recovery on demand. **TUI:** line-scroll or jump → add Page Up/Down in both ordinary panes; prioritize hints and make `settings` find preferences through the existing palette. | Activity reachable in at most two actions from a thread or one direct palette command; thread, draft and focus restore on close. No-work and filtered-to-zero offer different next steps, with no counts or records lost. At 320 × 700, Send review is reachable without scrolling past optional sections; long lists scroll and edit/remove stay reachable. At 52 × 16 and 80 × 24, paging traverses long documents and replies both ways; palette, exit, and draft navigation are discoverable. Resize and pane changes preserve target, draft, caret, and position. Verify monochrome and no added timed input requirements. |
| 3 · Make recovery and context inspectable (medium impact, medium to large scope) | **Placement:** fail an exact reattach to learn candidates → inspect candidates without mutation, then explicitly choose one. **Preferences and targets:** infer effective settings and decode IDs/digests → explain the active identity and scope at point of use and disclose raw evidence only on demand. | Tests cover UTF-8, overlapping matches, candidates beyond eight, and no verified match. Never auto-attach; explicit reattachment preserves thread ID, original quote, messages and status. Ordinary workspace search exposes path and readable context first; all precise evidence stays available. Protected identity, flags, saved values, and URL scope retain existing precedence and permissions. |

The later [Working Margin design](../../DESIGN.md) extends the structural
work with a new palette and document typography, and it uses Proof Strip
for reattachment. The structural and compatibility criteria above still
apply. Keep compact targets at least 24 × 24 CSS px or meet the spacing
exception; favor 44 × 44 for primary touch actions. Verify that essential
keyboard controls and prompts remain visible at 320 px or 52 × 16, as
applicable. Compare the same seeded journeys before and after layout changes.

## Compatibility and approval

- Keep command names, accepted flag positions, defaults, stdout bytes or
  established JSON/NDJSON schema and framing, and exit-code meanings. Prefer
  additive `doct help COMMAND` and document existing leaf help. Expanding
  formerly invalid `COMMAND --help` or changing exact diagnostic strings
  requires an explicit compatibility decision. Prefer new inspection output
  over changing normal search results or diagnosing by attempting a write.
- Don't weaken revision checks, guards, protected roles, image grants, or
  first-write format upgrades. Don't infer a workspace, move sidecars, expose
  previously private data, or change the scope of URL or local operations.
  Preserve deep links, snippets and machine IDs, and terminal shortcuts.
- Keep withdraw, delete thread, remove highlight, purge, accept, resolve,
  and finish distinct. Retain required target-specific safeguards; don't
  replace a durable recovery path with a timed toast. Keep draft, saved
  draft, pending acknowledgement, retry after inspection, and permission
  failure separate. No success status until the outcome is known.

Track the three approved work orders in [core review access](https://github.com/astrojerms/doct/issues/106),
[review readability](https://github.com/astrojerms/doct/issues/108), and
[recovery and context inspection](https://github.com/astrojerms/doct/issues/109).
Validate the activity destinations in working reviews. Work order 3 changes
inspection and guidance, not matching, storage, or defaults. Follow the
[contribution workflow](../../CONTRIBUTING.md#describe-the-change) for behavior
specifications, acceptance evidence, and independent review.

## Verification

| Work order | Observed after the change |
| --- | --- |
| [1 · Core review access](https://github.com/astrojerms/doct/pull/107) | PTY tests restored saved drafts and protected memory-only drafts from accidental exit. Browser journeys exercised keyboard Post and Queue and recovery from a first-read failure. CLI tests exercised task-focused help without changing existing leaf help. |
| [2 · Review readability](https://github.com/astrojerms/doct/pull/112) | Keyboard journeys exercised the single **Review activity** entrance and direct destinations, restored focus and private work, and distinguished no work from no filter matches. In a 320 × 700 CSS px Chromium viewport with one queued comment, Send moved from below the viewport (top at 925 px, 37 px tall) into it (top at 530 px, 44 px tall). PTYs exercised paging, draft recovery, and recipient inspection after shrinking to 20 × 14; [paired terminal captures](https://github.com/astrojerms/doct/issues/81#issuecomment-7879581105) covered 80 × 24 and 128 × 44. |
| [3 · Placement and context](https://github.com/astrojerms/doct/pull/113) | Browser and CLI fixtures exercised overlapping UTF-8 matches beyond the first page, inspected without writing, and preserved the original quote, messages, and status on explicit reattachment. The browser distinguished a source-only match before confirmation. At 320 px, it distinguished paths differing only in spaces with no horizontal overflow. [Acceptance evidence](https://github.com/astrojerms/doct/issues/109#issuecomment-7879507738) includes a byte comparison of legacy CLI read output before and after inspection. |

Independent review and all seven required CI checks passed on each
implementation PR. Existing commands, flags, output formats, defaults,
links, and permission boundaries remain in place; focused help and candidate
inspection are additive. The evidence covers scripted Chromium, Firefox,
and WebKit journeys and terminal fixtures, not physical mobile devices,
screen readers, or how frequently reviewers use each destination.
