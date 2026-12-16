## ADDED Requirements

### Requirement: Separate presence from presentation feedback

A live `present` or `resume` listener SHALL offer the same voluntary presence as open loopback review, confined to that running presentation. Neither the presenter nor a feedback author is automatically present. Presence SHALL NOT disclose queued feedback, advance delivery, signal finish, wake a waiting host with feedback or persist in session records.

#### Scenario: Review together before sending

- **GIVEN** a waiting host and a browser reviewer with queued comments and a private cover note
- **WHEN** that reviewer and a terminal reader join, inspect the list and leave
- **THEN** only the joined display names appear during participation, not the presenter by default, unsent text or queue counts
- **AND** the browser retains its queue, the feedback cursor stays unchanged and the host continues waiting

#### Scenario: Resume the same conversation

- **WHEN** a presentation stops with participants and the host resumes it at the same address
- **THEN** committed feedback remains available but the new listener has no participants until reviewers deliberately join again
