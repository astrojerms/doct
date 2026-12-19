## ADDED Requirements

### Requirement: Answer design questions from the keyboard

`doct tui` SHALL explain question navigation in `?` help and offer it through the `:` palette. Identify the question in the document and provide a scrollable keyboard editor in an open presentation. Show focus, current choices, order, validation, private state and available actions without requiring color, graphics or a mouse. Keep raw source, mapped selections and ordinary commands distinct from the editor.

#### Scenario: Review a long question in one pane

- **WHEN** a reviewer locates the second of two similar prompts, toggles raw and rendered source, orders a long ranking, resizes to 80×24 and adds a multiline explanation
- **THEN** all choices, ranks and editing actions stay reachable, the selected question, order and caret survive reflow and `Ctrl+J` inserts a real newline
- **AND** pasted text and shortcut letters in a text field never trigger commands, queue, send or finish, and untrusted labels and input never emit terminal controls

#### Scenario: Keep controls distinct from document commands

- **WHEN** a reviewer uses the palette to choose a parameter, enters an invalid integer, corrects it and queues the answer without a mouse or color
- **THEN** the reviewer can identify the bounds, error, corrected value and unsent state before returning to the exact fence
- **AND** `v` still selects the original text and `Y` still addresses the code artifact independently, never the generated controls

#### Scenario: Revise before sending

- **WHEN** a reviewer queues a negative approval and a comment, opens `V` and edits the answer with `e`
- **THEN** the preview shows both items in order, cancellation retains the original answer, and `d` with confirmation removes just the chosen item
- **AND** `s` requires the displayed preview; the terminal requests the source snapshot with `Doct-Work: 1` and `Doct-Questions: 1` and submits on one connection per attempt, without redial, redirect or automatic retry
