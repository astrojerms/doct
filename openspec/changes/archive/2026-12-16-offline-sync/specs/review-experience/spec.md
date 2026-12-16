## ADDED Requirements

### Requirement: Inspect presence without interrupting review

The browser SHALL provide discoverable, keyboard- and touch-accessible presence controls and a named current list. Expose joined, disconnected and left states without relying on color. Browser and terminal SHALL keep participation distinct from authors, assignments and unread activity. Changes to presence alone SHALL NOT interrupt typing, move focus, alter selections or acknowledge discussions.

#### Scenario: Choose to appear in a narrow browser

- **WHEN** a reviewer finds presence through the command palette, inspects the proposed name and audience and cancels
- **THEN** focus returns without joining, even with optional confirmations disabled
- **AND** the reviewer can join, inspect all names and leave by touch or keyboard with visible focus and accessible state

#### Scenario: Receive a list change while composing

- **WHEN** a participant joins with a name containing markup while another reviewer types a multiline reply
- **THEN** the name is inert text, the draft, caret and target stay in place and the unread list is unchanged
- **AND** routine refreshes do not repeatedly announce an unchanged list
