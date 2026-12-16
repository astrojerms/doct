## ADDED Requirements

### Requirement: Share artifact discussions without transferring authority

Opt-in discussion copies SHALL retain visible artifact identities, original source evidence and current uncertainty without disclosing hidden targets or private histories. Keep the v1 archive inventory and existing image grants independent of discussion. Neither a stored target nor sharing an asset SHALL authorize a read of a referenced file.

#### Scenario: Reopen an editable design without the sender's files

- **GIVEN** discussions on a table, diagram elements and a submitted image region with a reply
- **WHEN** the sender packs with `--with-discussions --asset img/plan.png` and another reviewer unpacks and serves the design
- **THEN** the v5 review retains the original targets, IDs, replies and delivery evidence, but the region remains unverified without an explicit viewing grant
- **AND** granting the unpacked bytes verifies the same region and the recipient can reply in the existing thread
- **AND** omitting the asset from the package never copies the image via the target

#### Scenario: Strip deleted selections in a sharing copy

- **GIVEN** a hidden submitted thread whose distinctive element identity and quote are no longer in the document
- **WHEN** a reviewer packs with discussions and examines all entries after decompression
- **THEN** neither the selection nor its recovery payload survives, even in delivery history; non-content binding evidence remains and the original local recovery is untouched
- **AND** omitting discussions excludes all sidecar evidence; an invalid v5 sidecar cannot be packed with discussions or unpacked into a new directory

#### Scenario: Follow a target in a standalone reading copy

- **WHEN** a reviewer exports with discussions after a diagram rearrangement, with an explicitly granted matching image and a second unverified region
- **THEN** offline readers can distinguish the selected element and verified region, follow their active marks and read the original context of the unplaced region without a guessed mark
- **AND** suppressed marks stay absent, hidden target data is absent even from embedded data and exporting without discussions includes no selections

### Requirement: Merge artifact identities intact

Merge SHALL preserve v5 when required and compare immutable artifact selections by value, including their original anchors. Retain compatible discussion changes and delivery evidence without resolving against current files. Reject changes to a base target, loss of binding evidence or conflicting selections under one ID, even when the same bytes were quoted.

#### Scenario: Combine independent work across versions

- **GIVEN** a v4 base, one branch submitting two different regions of the same image and another replying to an existing text thread
- **WHEN** the driver merges in either direction
- **THEN** the v5 result preserves both distinct selections, their submission order and the reply exactly once without needing the image
- **AND** subsequent independent replies to one shared artifact thread merge without duplicating it or altering its selection

#### Scenario: Refuse to rewrite an artifact discussion

- **WHEN** an input changes an existing element key, rectangle or image digest, converts between artifact and text or changes a submitted target binding
- **THEN** merge conflicts without replacing any input, even when both branches repeat the rewrite
- **AND** merging compatible stripped or purged history with an older copy cannot reintroduce a removed selection or recovery payload
