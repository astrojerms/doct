# interactive-questions Specification

## Purpose

Let authors ask design questions in ordinary Markdown and reviewers answer them alongside comments. Tie each answer to the exact question and revision without changing the document or granting permission to act.

## Requirements

### Requirement: Discover only explicit questions in Markdown

Question discovery SHALL use the authorized Markdown snapshot's parsed top-level fenced code blocks in source order. Require an explicit matching closing fence and literal `doct-question` as the entire info string after trimming ASCII spaces and tabs. Use the ordinary Markdown rules for backtick and tilde fences, not a search for delimiters in text. Discovery SHALL NOT write either file or require a sidecar.

#### Scenario: Distinguish a question from an example

- **GIVEN** one valid backtick question and one valid tilde question, plus copies inside a longer code fence, a block quote, a list and a discussion
- **WHEN** readers inspect the document
- **THEN** only the two top-level questions appear, in source order; the copies neither supply nor compete for question IDs
- **AND** no indented code block, HTML imitation, extra fence attribute or implicit close at end of file supplies a question

#### Scenario: Retain ordinary discussion choices

- **WHEN** an author adds a question to a document with a named code artifact and a text discussion
- **THEN** the question is readable without doct and the whole source of every fence remains readable, selectable and available for ordinary code and text discussion regardless of question eligibility
- **AND** neither an artifact name nor a selection or discussion ID defines a question or answers one

### Requirement: Read one strict field grammar

A question body SHALL consist of `version: 1`, `id: ID`, `kind: KIND`, `prompt: TEXT`, the kind-specific lines below and optionally `recommend: VALUE`, in that order. Use one flush-left field per source line, exactly one ASCII space after the colon and LF or CRLF line endings. Only `option` may repeat. Reject the entire block for any extra, missing, misplaced, malformed or unsupported line, including blank lines.

#### Scenario: Identify options without interpreting their labels

- **WHEN** a reader inspects the IDs, labels, prompts and free text in a question or answer
- **THEN** interpret values literally, without quoting rules, comments, escapes, interpolation or Markdown expansion
- **AND** question and option IDs must match `[a-z][a-z0-9-]{0,47}` in full, with distinct option IDs within a question
- **AND** each `option: ID LABEL` has a single ASCII space between ID and label; keep declaration order and use IDs, not labels, as values even when labels repeat
- **AND** limit prompts to 1,024 UTF-8 bytes and labels to 256; require all free text to be nonempty valid Unicode on one line
- **AND** reject leading or trailing Unicode White_Space and reject C0 and C1 controls, DEL, U+2028, U+2029 and Unicode Bidi_Control characters anywhere in the text
- **AND** count decoded UTF-8 bytes without trimming, case folding or Unicode normalization

#### Scenario: Match each kind to its fields and values

- **WHEN** an author declares a question or a reviewer supplies a value
- **THEN** require exactly the following kind-specific lines and JSON value type for that question

| `kind` | Required lines after `prompt` | JSON value |
| --- | --- | --- |
| `single` | 2–32 options | One option ID string |
| `multiple` | 2–32 options | A nonempty array of distinct option IDs in declaration order |
| `rank` | 2–32 options | An array containing every option ID once, highest priority first |
| `approve` | None | Boolean `true` for approval or `false` for rejection |
| `parameter` | `type: integer`, `min: N`, `max: N`, in order | Integer from `min` through `max`, inclusive |
| `parameter` | `type: text` | Text up to 1,024 UTF-8 bytes |
| `checklist` | 1–32 options | An array of distinct checked IDs in declaration order, including `[]` for none |
| `clarify` | None | Text up to 4,096 UTF-8 bytes |

#### Scenario: Validate bounds and recommendations

- **WHEN** an author specifies bounds or a recommendation or a reviewer supplies an integer
- **THEN** for integer parameters require signed 32-bit integers with `min` no greater than `max`; accept only `0` or an optional minus followed by a nonzero ASCII digit and zero or more ASCII digits, in source and on the wire
- **AND** require every recommendation to satisfy the same value rules as an answer; write IDs, text and integers literally, booleans as `yes` or `no`, and arrays as IDs separated by a comma and one ASCII space, or `[]` for an empty checklist
- **AND** no recommendation, display order or bound selects an answer

#### Scenario: Read a suggestion without voting

- **WHEN** a question lists `sqlite` then `log` and recommends `sqlite`, and an approval question recommends `no`
- **THEN** the first shows both choices in order with recommendation `"sqlite"` and the second reports `recommend: false`
- **AND** neither reports a reviewer response

#### Scenario: Keep malformed fields inert

- **WHEN** a block repeats `prompt`, adds `action`, omits the version, repeats an option ID, has 33 options, supplies bounds for text or recommends an unknown ID
- **THEN** the full block remains readable but supplies no question, even if its prefix alone would be valid
- **AND** a valid unrelated question remains available

#### Scenario: Preserve text at the limit

- **WHEN** a text parameter contains 512 copies of the two-byte character `é` and a clarification contains 4,096 ASCII letters
- **THEN** both values fit exactly; one more byte, an embedded tab or a trailing space fails validation without shortening the value
- **AND** a literal colon, quotation mark or backslash inside text survives unchanged

### Requirement: Require a complete, unambiguous inventory

A question inventory SHALL include `question_scan` and a `questions` array. Use `complete` for a finished Markdown scan, including zero eligible questions, `unsupported` for non-Markdown input and `incomplete` when the scan cannot establish all bounds or identities. Return `[]` and permit no new answers unless the scan is complete. Collect every ID claim before admitting any question. Exclude every question whose ID has more than one claim.

#### Scenario: Count all candidates before offering answers

- **WHEN** a reader scans Markdown for limits and duplicate IDs
- **THEN** count every top-level fenced block whose first info word is `doct-question` ignoring ASCII case, split on ASCII spaces and tabs, including unsupported, invalid and unclosed candidates
- **AND** limit discovery to 16 MiB of source, 64 candidate blocks, 8,192 bytes per candidate and 131,072 candidate bytes in total, inclusive; exceeding any limit makes the scan incomplete
- **AND** count candidate bytes as for `quote`, using the remaining source through EOF without its final line separator for an unclosed candidate

#### Scenario: Detect claims without relaxing admission

- **WHEN** a candidate line begins with `id` and a colon, allowing ASCII spaces or tabs before and between them and after the colon
- **THEN** count the next space- or tab-delimited token as a claim if it matches the ID grammar, ignoring ASCII case in the key and token for this exclusion check only
- **AND** never use a relaxed match to admit a block

#### Scenario: Refuse a duplicate hidden by an error

- **GIVEN** valid questions `storage` and `retries`
- **WHEN** a later candidate claims `storage` after an unknown field, in a second ID line, as `ID: Storage`, under a future version or before an omitted closer
- **THEN** neither claimant for `storage` is answerable and `retries` remains available on a complete scan

#### Scenario: Do not trust a prefix

- **WHEN** a 65th candidate appears, a candidate exceeds 8,192 bytes, their combined size exceeds 131,072 bytes or a parser limit prevents determining all candidate boundaries
- **THEN** `question_scan` is `incomplete`, even when the first block looks valid
- **AND** the original source and ordinary review remain available without any answer controls

#### Scenario: Distinguish unsupported input from no questions

- **WHEN** a reader compares existing HTML containing a sample block with ordinary Markdown containing no candidates
- **THEN** both inventories are empty, with `unsupported` for HTML and `complete` for the Markdown

### Requirement: Bind typed values to exact question evidence

An `answer` SHALL contain exactly `question_id`, `digest`, `kind` and `value`. Match the inventory entry's `id`, `digest` and `kind` and validate `value` by the table above. Require the opener's exact `start` and `quote` and the batch's reviewed `revision` for a new answer. Never infer, reorder, coerce or substitute an answer. An answer is feedback only, not a review request response, a proposal decision or permission to act.

#### Scenario: Inspect a question definition

- **WHEN** a reader inspects an inventory entry on the enclosing snapshot's `revision`
- **THEN** it reports `version` as the number `1`, `id`, `kind`, `prompt`, `start`, `end`, `quote` and `digest`
- **AND** it includes `options` as ordered `{id, label}` objects only for option kinds, `type` only for parameters, numeric `min` and `max` only for integer parameters and typed `recommend` only when authored
- **AND** `[start, end)` counts zero-based UTF-8 bytes from the first opening fence marker through the closing line, excluding only that line's terminating LF or CRLF
- **AND** `quote` is that exact slice, including interior line endings and any closing-line whitespace; `digest` is `sha256:` followed by 64 lowercase hexadecimal digits of SHA-256 over those bytes

#### Scenario: Reject an ambiguous encoding

- **WHEN** an answer contains missing, null, duplicate, mis-cased, extra or wrongly typed fields, invalid Unicode or noncanonical values
- **THEN** reject the answer without substituting defaults or recovering a partial value

#### Scenario: Identify the source rather than the rendering

- **GIVEN** multibyte prose before an indented opening fence, CRLF inside the question and a closing fence with trailing spaces at EOF
- **WHEN** clients compare the question with the source
- **THEN** `start` excludes the opening indentation, `end` equals the file byte length, and hashing the exact slice reproduces `digest`
- **AND** changing only the interior line endings changes the digest; adding a final newline changes the revision even without changing the digest

#### Scenario: Distinguish rejection, zero and no checks from no answer

- **WHEN** a reviewer explicitly rejects an approval, chooses zero within the retry bounds and confirms no items checked
- **THEN** those answers carry `false`, `0` and `[]` respectively; a skipped question has no answer object
- **AND** `null`, `"false"`, `"0"`, `-0`, `1.0`, `1e0`, out-of-range integers and an empty multiple-choice answer cannot stand in for valid values

#### Scenario: Validate identities and order

- **GIVEN** options `a`, `b`, `c` in that order
- **WHEN** a reviewer ranks `c`, `a`, `b` and selects `c` then `a` in a multiple-choice question
- **THEN** the rank value is `["c","a","b"]` and the multiple-choice value is `["a","c"]`
- **AND** a submitted `["c","a"]` is neither a complete rank nor a canonical multiple-choice value; repeated IDs, labels instead of IDs and unknown IDs also fail

#### Scenario: Reject a stale answer without guessing

- **WHEN** a new answer names the right ID but has the wrong digest, kind, byte start, quote or reviewed revision
- **THEN** it cannot be applied to that question, even if the old choices still exist or the old quote appears elsewhere

### Requirement: Keep question content passive

Question fields, recommendations and answers SHALL remain untrusted data. Never execute commands or scripts, evaluate templates, render supplied markup as controls, emit supplied terminal controls, fetch a resource, grant file access, change permissions or apply edits from them. Limit answer controls to explicit private presentation feedback. Keep reading, exporting, comparing and discussing source possible without activating the questions.

#### Scenario: Read instructions as text

- **WHEN** a prompt contains HTML, a label names a local image, a recommendation contains a URL and a reviewer approves a command described in prose
- **THEN** doct displays literal text without running code, opening files, making requests or changing the document
- **AND** the approval authorizes neither execution nor implementation
