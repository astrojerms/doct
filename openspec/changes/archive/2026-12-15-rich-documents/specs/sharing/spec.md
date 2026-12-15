## ADDED Requirements

### Requirement: Grant local images for one reading session or export

For a Markdown file, `serve`, in-place `present` and `resume`, and `export --html` SHALL accept repeated `--asset RELATIVE` to share PNG, JPEG and passive SVG images. Resolve only explicitly granted portable regular files beneath the document directory, without following links. Validate all grants before announcing a session or publishing output. Bound file count, total bytes, decoded dimensions, vector complexity and repeated image output.

#### Scenario: Take an editable design to another workspace

- **GIVEN** a v1 `.doct` archive packed with `--asset img/plan.png --asset img/site.jpg --asset img/wire.svg` but not the referenced `private.png`
- **WHEN** a recipient unpacks it on another machine and serves the restored Markdown offline
- **THEN** all three selected files retain their original paths and bytes, `private.png` is absent and the inventory grants no display permission
- **AND** repeating those three options on `serve` displays the plan, photo and wireframe without the sender's files or any network dependency

#### Scenario: Reject an unsafe grant as a whole

- **WHEN** one grant is missing, unreadable, nonportable, colliding, absolute, traversing, a URL, a special file, reached through a symlink, hard-linked or an alias of source, review, journal, private storage or session credentials
- **THEN** the command fails without sharing even valid images or disclosing asset paths, contents or credentials in diagnostics

#### Scenario: Check content before trusting a file name

- **WHEN** a grant includes a malformed or unsupported image, an oversized raster, excessive vector detail or too many files or bytes in total
- **THEN** the command fails before sharing anything, even if the name has a supported suffix and the document never references that file

#### Scenario: Admit only passive wireframes

- **WHEN** an SVG grant contains scripts, event handlers, animation, stylesheets, foreign content, external entities or resource loads
- **THEN** the command rejects the grant without executing content, reading dependencies or making a request
- **AND** an ordinary wireframe with shapes, lines and text displays as an isolated image, never as supplied page markup

### Requirement: Keep image references separate from permission

Live and exported views SHALL display only granted images referenced as images in the current Markdown document. References SHALL NOT cause file access or network requests. For missing, ungranted, unsafe or over-budget images, show readable alternative text or an unavailable-image indication, not a destination substituted for a description. Keep supplied HTML and discussion content outside this permission.

#### Scenario: Read an untrusted design without probing destinations

- **WHEN** Markdown names an ungranted neighbor, a nonexistent image, a traversal, an absolute path, a remote or protocol-relative URL and a `data:` image
- **THEN** their descriptions remain readable without opening a file or contacting a destination, even if the neighbor exists or a granted file has the same basename
- **AND** a missing description still leaves a visible fallback without revealing whether a file exists

#### Scenario: Omit unused grants even with discussions

- **GIVEN** granted images named only in an ordinary link, raw HTML, fenced example, proposal or reply
- **WHEN** a reader inspects a live snapshot or the entire HTML export with discussions
- **THEN** none of those image payloads or a separate inventory of the grants is present

#### Scenario: Repeat a large image beyond the rendering limit

- **WHEN** a document repeats a permitted image enough times to exceed the output budget if copied for every use
- **THEN** the reading copy stays bounded, each reference has an image or description and text following the references remains readable

## MODIFIED Requirements

### Requirement: Export an offline reading copy

`doct export PATH --html -o NEW.html [--asset RELATIVE ...] [--with-discussions]` SHALL render one local document into a new standalone, read-only HTML page. The page SHALL need no server or external resources and SHALL NOT execute markup or scripts supplied by the document or discussion. Without `--with-discussions` export SHALL NOT load or embed the review. Neither mode SHALL modify the source, initialize a review or replace an existing file.

#### Scenario: Send only the reading copy

- **GIVEN** the sidecar contains a distinctive private message and a quote removed from the source
- **WHEN** the author exports without `--with-discussions`
- **THEN** neither string nor any review metadata is present in the exported file
- **AND** an unreadable review does not prevent a document-only export

#### Scenario: Read and navigate the discussion offline

- **GIVEN** a review with attached, ambiguous and detached threads, including a resolved thread and a proposal
- **WHEN** a recipient opens the opt-in export offline on a narrow screen
- **THEN** they can filter by status or placement, visit threads and read quotes, authors, full messages, assignments and proposals with decisions
- **AND** they can jump to headings and navigate between a highlighted passage and its thread with the keyboard or pointer without a server
- **AND** unplaced threads remain accessible without guessed highlights

#### Scenario: Open hostile content

- **WHEN** a recipient opens an export containing untrusted HTML input, a remote resource reference and a reply containing closing tags and script text
- **THEN** no supplied code executes, no remote resource is fetched and the reply is readable as text

#### Scenario: Export before reviewing

- **WHEN** an author exports with `--with-discussions` and no sidecar exists
- **THEN** the page has no threads and the source directory gains no sidecar

#### Scenario: Send one file with illustrations

- **GIVEN** a design with a diagram, highlighted code, a table, two local illustrations and an unreadable sidecar
- **WHEN** the author runs `doct export notes/design.md --html --asset img/photo.jpeg --asset img/layout.svg -o design.html` and sends only `design.html`
- **THEN** the recipient can read the rendered design, both illustrations and diagram source offline without access to the original directory or review
