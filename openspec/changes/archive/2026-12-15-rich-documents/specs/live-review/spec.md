## MODIFIED Requirements

### Requirement: Serve one local review

`doct serve PATH [--asset RELATIVE ...] [--addr HOST:PORT] [--access FILE --cert CERT --key KEY]` SHALL default to open HTTP at `127.0.0.1:7331` and print the listening base URL as the first stdout line. Open HTTP SHALL be loopback-only. An authenticated listener SHALL require all three security options and serve HTTPS, including on loopback. Expose only the browser client and selected review. Reading SHALL NOT create a sidecar or modify source.

#### Scenario: Start on an available port

- **GIVEN** `plan.md` has no review
- **WHEN** a reviewer starts `doct serve plan.md --addr 127.0.0.1:0` and opens the printed URL
- **THEN** the URL contains the assigned port and the browser displays the document without threads
- **AND** `GET /api/document` returns JSON with `path` equal to `plan.md`, exact `markdown`, its `revision`, rendered `html`, empty `document_id` and `threads` equal to `[]`
- **AND** no files change

#### Scenario: Reject exposure beyond the session

- **WHEN** a user requests a wildcard listener, non-loopback HTTP, an incomplete set of security options, invalid access configuration or a certificate that does not match the listener host
- **THEN** startup fails without advertising a session or falling back to open HTTP

#### Scenario: Do not serve the working directory

- **WHEN** a caller requests an unrelated file beside the document through the server
- **THEN** the server does not return that file

#### Scenario: Protect a loopback session too

- **GIVEN** a private access file and a trusted certificate and key for `127.0.0.1`
- **WHEN** the owner supplies all three options and `--addr 127.0.0.1:0`
- **THEN** the printed URL uses `https` and the assigned port
- **AND** neither document, discussion nor event data is available without authentication

### Requirement: Select rendered passages on a specific revision

The browser SHALL offer Comment and Highlight to authorized reviewers on a rendered selection through visible controls and a context menu. It SHALL select the nonempty exact Markdown or HTML source range between mapped endpoints on the displayed revision, using zero-based UTF-8 byte offsets and an exclusive end. Preserve ranges across syntax highlighting. Decline unsupported endpoints rather than guess or search for the visible string.

#### Scenario: Comment on the second occurrence

- **GIVEN** the source `é go *go*`
- **WHEN** a reader selects the emphasized `go`, chooses Comment and posts a message
- **THEN** the comment anchors `go` at byte 7 and the browser highlights only that occurrence
- **AND** the margin shows the quote, author and message

#### Scenario: Highlight across formatting

- **GIVEN** the source `a *bold* word`
- **WHEN** a reviewer highlights from the start of `a` through the end of `word`
- **THEN** the open thread has no messages and quotes `a *bold* word`, including the intervening syntax

#### Scenario: Decline an unmapped endpoint

- **WHEN** an endpoint cannot be mapped reliably to a source byte boundary
- **THEN** the browser does not create or move a thread and indicates that the selection cannot be used

#### Scenario: Annotate a literal HTML text run

- **GIVEN** `notes.html` contains `<p>é go <strong>go</strong></p>`
- **WHEN** a reviewer selects the bold `go` and comments
- **THEN** `notes.html.doct.json` anchors `go` at byte 17, the preview highlights only that occurrence and the HTML file is unchanged

#### Scenario: Cross an HTML entity and tags

- **GIVEN** `plan.htm` contains `<p>A &amp; <em>B</em> C</p>`
- **WHEN** a reviewer selects from the start of `A` through the end of `C`
- **THEN** the exact quote is `A &amp; <em>B</em> C`, not the decoded display string
- **AND** a boundary inside text with no reliable source mapping is not silently rounded

#### Scenario: Reattach across colored code tokens

- **GIVEN** a Go block with multibyte text followed by two identical `return worker` lines separated by CRLF
- **WHEN** a reviewer reattaches a thread to the second `return worker` across the keyword and identifier
- **THEN** the stored range starts at the second keyword's UTF-8 byte offset and quotes exactly `return worker` on the original revision

#### Scenario: Discuss diagram source rather than generated text

- **GIVEN** two Mermaid statements with identical visible labels
- **WHEN** a reviewer comments on the second label in the displayed source
- **THEN** the thread targets that occurrence in the Markdown and generated labels or image pixels cannot supply selection endpoints

## ADDED Requirements

### Requirement: Limit image access to the authorized document view

Live file views SHALL use only the image bytes granted at launch for that listener. Apply the document's access checks before disclosing images. Do not offer file routes, grant discovery or client-selected paths. Keep images out of source-only responses and events. Workspace serving SHALL NOT accept image grants or infer them from workspace access.

#### Scenario: Refresh without reopening a granted path

- **GIVEN** `doct serve notes/plan.md --asset img/map.png` and a document referencing that image
- **WHEN** the file is replaced after launch and the author saves the Markdown with an additional reference to an ungranted sibling
- **THEN** a fresh browser still sees the original map and no sibling image
- **AND** removing the map reference removes its payload from the next snapshot

#### Scenario: Refresh a discussion without downloading unchanged images

- **GIVEN** a browser has the rendered article and `Doct-Article` value from a single-document snapshot
- **WHEN** it sends that value back in one `Doct-Article` header after a reply but no change to the instance, document ID, path or revision
- **THEN** the authorized snapshot includes the current source, reply and controls without resending `html` or its image data
- **AND** a missing, repeated or stale value cannot suppress rendering, even at the same URL after a restart

#### Scenario: Read a protected image without gaining file access

- **WHEN** an authenticated HTTPS reader opens the rendered snapshot and requests the granted image by path
- **THEN** the snapshot shows the image but the direct request discloses no file
- **AND** unauthenticated, revoked or out-of-scope requests cannot retrieve image data even with the exact name

#### Scenario: Read only the original source

- **WHEN** a client requests `GET /api/document` with `Doct-View: source` for an illustrated design
- **THEN** the exact Markdown and revision match the browser snapshot without rendered images, diagrams or highlighted markup

#### Scenario: Keep workspace documents separate

- **WHEN** a workspace document references a local image beside another authorized document
- **THEN** even a reader of both sees no image payload and `doct workspace ROOT serve --asset img/map.png` fails without advertising a listener
