## MODIFIED Requirements

### Requirement: Find the discussed source again

Browser and exported discussion views SHALL project attached text marks on the corresponding original source text across syntax highlighting and diagram source controls. Following a text discussion SHALL bring its projectable passage into view even when its source was collapsed. Generated graphics and captions SHALL NOT stand in for a source passage.

#### Scenario: Return to a diagram statement

- **GIVEN** a discussion on the second occurrence of a label in Mermaid source, also shown in the drawing
- **WHEN** the reader follows the thread after reload and again in a standalone export with discussions
- **THEN** the corresponding source occurrence is visible and marked, not the first occurrence or a generated label

#### Scenario: Reattach across syntax colors

- **GIVEN** two identical multiline code fragments containing accented text, indentation and CRLF
- **WHEN** a reviewer reattaches a thread across highlighted tokens in the second fragment and reopens the review
- **THEN** only that range in the second fragment is marked, including in a subsequent discussion export

#### Scenario: Separate a diagram from its source

- **GIVEN** a typed discussion of an edge and a text discussion of its statement
- **WHEN** a reader follows the text thread and then the edge thread
- **THEN** the text mark still identifies only the mapped passage and the edge discussion identifies the relationship, not a second text highlight
- **AND** a missing relationship cannot borrow the text mark as evidence of placement
