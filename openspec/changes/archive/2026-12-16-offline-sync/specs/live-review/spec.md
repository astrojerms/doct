## MODIFIED Requirements

### Requirement: Serve separate reviews under one workspace origin

`doct workspace ROOT serve` SHALL keep listener, TLS, origin, request, rendering and login protections. Serve the navigator at `/`, `GET /api/workspace` for the tree, `POST /api/workspace` for bounded JSON `list`, `search` or `inbox`, and `GET /d/ID/api/document`, `POST /d/ID/api/threads`, `POST /d/ID/api/presence` and `GET /d/ID/api/events` for an exact canonical ID. Bind responses to that document and session. No file server, default document or global selection.

#### Scenario: Keep two clients independent

- **WHEN** one client inspects A and another opens B under the same server, then both post to equal thread IDs
- **THEN** each receipt identifies the intended review, instance and revision and each event stream refers only to its own review
- **AND** neither connection changes where the other reads or writes

#### Scenario: Reject alternate paths to data

- **WHEN** a caller tries a basename, ID prefix, noncanonical escaped or traversing route, legacy unscoped review endpoint, foreign origin, query-string credentials or arbitrary path argument
- **THEN** no review, path, credential, redirect to file content or mutation is available through that request
- **AND** sending a document link never changes the origin to which a client sends a credential

#### Scenario: Reject a mismatched presence request

- **WHEN** a reviewer allowed both documents sends a presence request for A to B's route
- **THEN** neither list is disclosed or changed, even with identical source bytes

## ADDED Requirements

### Requirement: Bind presence to the inspected live review

`POST /api/presence` and its workspace equivalent SHALL accept bounded JSON to join, refresh or leave under existing host, origin, transport and credential protections. Check the displayed instance, document ID (including uninitialized), current authority and actual binding before participation or disclosure. Only the joining client may refresh or end its participation. Do not expose another client's private identifiers or allow caching of lists.

#### Scenario: Reject a request outside the client boundary

- **WHEN** a caller uses a foreign origin, wrong host, form submission, oversized request or missing instance
- **THEN** no participant information is returned or participation established or changed
- **AND** a redirect cannot forward presence or credentials to another destination

#### Scenario: Keep participation separate from source revisions

- **WHEN** an editor saves new source in the same review while reviewers are joined
- **THEN** participation survives the ordinary refresh without rejoining
- **AND** replacing the listener or review ID, including first initialization, invalidates old participation even if the source bytes match

#### Scenario: Isolate clients sharing a login

- **WHEN** another tab tries to use only the shared login, displayed name and public list details to renew or remove a joined tab
- **THEN** it cannot act for that tab or obtain a list without joining

### Requirement: Bound participation without disrupting reviews

Presence SHALL bound active entries, display names and list size. Refuse excess participation explicitly rather than silently truncating identities, dropping current participants or disabling ordinary review. Allow new joins again when capacity becomes available.

#### Scenario: Reach capacity

- **WHEN** a new client tries to join a full list
- **THEN** the client sees that joining failed, existing participants can still refresh or leave and everyone can still review
- **AND** after an entry expires the client can deliberately try again

### Requirement: Enforce current human access to presence

Protected human readers, commenters and editors SHALL be able to participate within their current document access without changing discussion or source permissions. Refuse bearer agents. Recheck access even without review activity. End affected participation on logout, login replacement, expiry or revocation and discard protected lists on detected session loss. Do not wait for presence expiry to enforce known access loss.

#### Scenario: Join with read access

- **WHEN** a protected reader joins from a browser and a human commenter joins by terminal bearer credentials with an alternate display preference
- **THEN** both see only the authenticated names and the reader still cannot post or change the review
- **AND** invalid or mixed credentials return 401 and a valid agent grant for the document returns 403 without list data or participation

#### Scenario: Lose a login while idle

- **WHEN** a joined browser's only login expires, signs out or is replaced in another tab
- **THEN** the next authorized list omits that participation, the old browser cannot refresh it and the replacement inherits neither the list nor the opt-in

#### Scenario: Revoke access without editing the document

- **WHEN** the protected server detects an access file change while browser and terminal participants are idle
- **THEN** neither can keep viewing or renewing presence and restoring the file cannot restore access or participation
