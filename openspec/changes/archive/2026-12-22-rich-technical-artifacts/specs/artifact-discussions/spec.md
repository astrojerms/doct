## ADDED Requirements

### Requirement: Discuss bounded technical evidence across clients

Technical artifact members SHALL use a unique compatible parent, typed identity, and exact original source bytes. Browser and TUI choices SHALL agree with CLI and MCP discovery. Whole-fence code targets SHALL retain their prior meaning. Versions before format 9 SHALL NOT contain a new technical member.

#### Scenario: Compare designs and pinpoint a detail

- **GIVEN** two checkpointed designs containing a flat D2 diagram with repeated display labels and a wireframe image admitted by an explicit grant
- **WHEN** a reviewer compares the designs side by side, zooms a browser diagram, selects one node or edge, and annotates a wireframe rectangle
- **THEN** they can choose the same diagram item before and after zooming and identify the rectangle independently of its size on screen
- **AND** a narrow terminal exposes the same choices and their source evidence without needing graphics

#### Scenario: Discuss a specific expression, value and example

- **GIVEN** a Markdown review containing formatted math, charts from inline CSV and JSON, and inline OpenAPI 3 JSON with request and response examples
- **WHEN** a reviewer creates a discussion about an equation, chart record, operation or example and a CLI or MCP reader opens it
- **THEN** the reader can identify exactly the same expression, data record, method and path, or request or response example and original bytes without interpreting pixels
- **AND** source-only access discloses no additional local resources and requires no network

#### Scenario: Refuse false placement after edits

- **GIVEN** a rich member discussion in a uniquely named fence
- **WHEN** the author moves and reorders the fence or its valid members
- **THEN** the discussion attaches only while its parent and identifiable member remain unique and supported
- **AND** duplication, deletion, or unverifiable content is unplaced with a reason across browser, TUI, CLI and MCP; original quote and revision do not change

#### Scenario: Keep prior whole-fence discussions

- **GIVEN** a supported technical fence that already has a whole-fence code discussion from an older client
- **WHEN** a new client displays its rich preview or a text-only fallback
- **THEN** the original whole-fence target, quote and discussion ID still resolve under the existing code rules
- **AND** a newly selected member does not replace that whole-fence target

#### Scenario: Connect clients across the preview upgrade

- **GIVEN** a document with technical fences and discussions compatible with an earlier client
- **WHEN** a newer source client connects to an earlier listener, or an earlier source client connects to a newer listener
- **THEN** they can inspect the same whole-fence code targets without silently inventing technical member choices
- **AND** a client that cannot faithfully read a published member receives a compatibility diagnostic rather than a misleading partial review

#### Scenario: Upgrade only on a committed member

- **WHEN** a user reads, compares, drafts, rejects a stale write, or publishes a previously supported whole-fence target
- **THEN** the review format remains unchanged by technical preview support
- **AND** the first committed technical member, immediate or batched, writes version 9 and preserves prior discussions and answers; older clients decline this newer format without changing the review
