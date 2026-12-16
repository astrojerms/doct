# presence Specification

## Purpose

Let browser and terminal reviewers choose to share their name and see who else has joined the same live document. Distinguish current participants from past contributors without sharing private activity or keeping an attendance history.

## Requirements

### Requirement: Choose whether to be present

Browser and terminal reviewers SHALL explicitly join presence for one live document to share their name and see the current list. Show the name and audience before joining. Allow leaving without leaving the review. Neither participation nor viewing the list is required to read, contribute or receive review changes. Do not remember consent across openings, identities or documents.

#### Scenario: Review without joining

- **GIVEN** a browser and terminal opening the same review with saved names
- **WHEN** one posts a comment, the other reads it and both reconnect to the review
- **THEN** neither makes presence requests, receives participant details or appears on the list

#### Scenario: Distinguish current participants from contributors

- **GIVEN** an earlier reply by Lee and a silent reader Jo
- **WHEN** Jo joins from the terminal and Sam joins from the browser
- **THEN** both see Jo and Sam as current, can recognize their own entry and do not see Lee as present
- **AND** when Sam leaves, Jo's list updates without a reload and Sam can still read Lee's reply and receive new comments

### Requirement: Identify participants without inferring identity

Protected presence SHALL identify human participants by their authenticated names, showing one entry per account while any joined client remains. Open loopback SHALL distinguish joined clients and label their display names as unverified. Do not disclose device, network, role, login, activity or contact details beyond the shared name and the distinction needed to recognize entries. Presence conveys no review authority or proof of authorship.

#### Scenario: Leave from just one tab

- **WHEN** the same protected user joins in two tabs and a terminal and leaves from both tabs
- **THEN** others still see that name once, without a session count, until the terminal also leaves or loses presence

#### Scenario: Share a name on loopback

- **WHEN** two open clients join as Jo
- **THEN** each can distinguish its entry from the other without claiming two verified people or tying either to Jo's earlier posts
- **AND** changing the display name ends that client's participation without advertising a new name until another explicit join

### Requirement: Show only fresh participation

While joined, clients SHALL refresh presence without manual action. A confirmed leave takes effect on the next list read. Expire absent clients within 60 seconds of their last successful contact. Mark an unavailable list as such rather than presenting stale names or implying nobody is present. Only still-current participation may resume automatically after a connection interruption. Never let a late update revive a departed entry or cancel a later join.

#### Scenario: Reconnect during a brief outage

- **WHEN** a joined client loses contact, another participant leaves and connectivity returns before expiry
- **THEN** the client stops showing the old list as current and recovers a fresh list without duplicating itself or the departed participant

#### Scenario: Disconnect without leaving

- **WHEN** a joined client goes silent for a minute and then reconnects
- **THEN** fresh lists omit that client even without discussion activity, and it can explicitly rejoin once to see current participants
- **AND** a delayed refresh or leave from the old participation cannot alter the new one

#### Scenario: Leave during an outage

- **WHEN** a reviewer leaves while unreachable and connectivity returns
- **THEN** renewal stops locally, the client does not rejoin and any unconfirmed entry expires within the original limit

### Requirement: Keep participation transient and quiet

Presence SHALL share no typing, drafts, selections, reading position or actions. Keep requests small, bounded and independent of input and document size. Send no participant data through ordinary snapshots, change notifications or review tools. Presence alone SHALL NOT initialize or change a review, publish work, create durable records or trigger document refreshes.

#### Scenario: Compose in a joined review

- **WHEN** a participant selects text, types a private reply, searches and scrolls while another watches
- **THEN** presence traffic reveals none of those inputs or actions and does not increase with keystrokes
- **AND** no participant change causes the clients to download the document again or report unread work

#### Scenario: Join before the first discussion

- **WHEN** two reviewers join and leave a served document without a sidecar
- **THEN** each can see the other while joined, the source remains unchanged and no review is created
- **AND** restarting the listener at the same address restores no names, consent or prior participation
