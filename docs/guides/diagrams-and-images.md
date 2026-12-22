# Review an illustrated design offline

When a worker stops responding, can the queue safely accept a late result?
Trace a [stalled job](../examples/queue.md) through four diagrams, a Go
example, and a [status panel](../examples/img/queue.svg). Then ask a question
on one arrow, not just the line of Markdown that draws it. Neither client
needs a Mermaid installation.

- **Review the example:** [Try the terminal](#try-the-terminal) offline or
  [hand off a copy](#try-the-handoff) and open it in a browser.
- **Comment on a specific part:** [Choose a target](#choose-a-target) or
  [select a region of an image](#select-a-region).
- **Prepare your own document:** [Name the parts](#keep-selections-distinct),
  [write a diagram](#write-a-diagram), or
  [choose the images readers can see](#choose-the-images-readers-can-see).

Both exercises assume Linux or macOS, [doct v0.17.0 or later](../../README.md#install-or-upgrade),
and a shell at the repository root. **Before posting artifact comments**,
upgrade all readers of the review to v0.13.0 or later. Saving one writes a
[version 5 sidecar](../reference/storage.md#storage-and-safety) that v0.12.0
can't open.

## Try the terminal

Copy just the example and the panel to a fresh directory. No server or
account is needed. The `--asset` option lets doct read that one image.
Use a physical directory path: doct refuses image grants through symlinks,
even in parent directories.

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
mkdir "$work/img" || exit 1
cp docs/examples/queue.md "$work/" || exit 1
cp docs/examples/img/queue.svg "$work/img/" || exit 1
doct tui "$work/queue.md" --asset img/queue.svg --author Jo
```

### Trace the two checks

1. Look for the running badge and timer bar or the
   [preview status](#terminal-image-previews). Job 42 has 18 seconds left.
   Press `:`, type `image previews`, and choose **Hide image previews**.
   Repeat for **Show image previews**.
2. Read the table. The queue discards a late result from a previous worker.
   To see how it decides, press `o`, use the arrows to choose **Which result
   wins?**, and press Enter.
3. Move down with `j` to the flowchart. Follow **Check** A (expiry) to
   **Check** B (token). From **Current claim?**, **yes** leads to **Save
   result**, **no** to **Discard result**. If the drawing doesn't fit, try
   [Reader](terminal.md#choose-a-reading-view) or widen the terminal.
4. Press `t` on the drawing to inspect `A[Check] --> B[Check]`, then `t`
   again to return. Compare the two `return false` lines in the Go panel.

![The terminal's Reader view shows Check A and Check B leading to the save or discard decision, followed by the Go code for the checks.](../images/terminal-diagram.png)

### Ask about the arrow

1. Press `Y` and use `n` / `p` to find `compare` from A to B in `verify`.
   Check the target and press Enter to start a comment.
2. Type `Can we skip this on expiry?` and press Enter to post (`y` if
   prompted). The discussion is saved beside your copy, not in the repository.
3. Visit the thread with `]`. Press `r` and start typing a reply. Switch
   panes with Tab, cycle Review → Focus → Reader with Ctrl-L, and resize the
   window. Your draft stays on that arrow, separate from posted messages.
4. Press Esc to cancel the reply or Enter to send it (`y` if prompted).
   In normal mode, press `?` for help or `q` to quit.

Reopen with `NO_COLOR=1 doct tui "$work/queue.md" --asset img/queue.svg`
to read without colors. Omit `--asset img/queue.svg` to withhold the image
entirely. The four Unicode drawings don't need an image grant.

## Try the handoff

Package the Markdown and one wireframe, unpack the archive in a fresh
directory, and start a browser review. To use another machine, transfer only
`queue.doct` and start at `doct unpack` in an empty physical directory there.
Inspect unfamiliar files as data before sharing them.

**Use a trusted machine.** The default listener is open loopback HTTP. Anyone
with port access can read and change the discussion. Don't forward the port.

```sh
work=$(mktemp -d) || exit 1
work=$(cd "$work" && pwd -P) || exit 1
doct pack docs/examples/queue.md -o "$work/queue.doct" --asset img/queue.svg
cd "$work" || exit 1
doct unpack queue.doct -o copy
doct serve copy/queue.md --asset img/queue.svg --addr 127.0.0.1:0
```

### Compare the browser and terminal

1. Open the printed URL. Check that job 42 has **18 seconds** left. Follow
   both branches from **Current claim?**, the queue's reply, the timeout
   back to **Queued**, and the one-to-many relationship from queue to job.
   Narrow the window and scroll wide blocks to see the last column or label.
2. Enter an **Author**. Open **Artifacts** and start separate discussions
   on nodes A and B using the [target examples](#choose-a-target). Check
   the selection before **Post comment**. Reopen the threads to compare
   their targets, even though both nodes say **Check**.
3. In a second terminal, run `doct tui URL`, replacing `URL` with the
   printed base URL. Use `[` and `]` to visit the threads and `m` for
   details. Press Esc to return.
4. Press `r` on an open thread to start a reply. Type your reply and press
   Enter to send (`y` if prompted), or Esc to cancel.
5. If only the discussion is visible, press Tab to return to the document.
   In normal mode, press `t` to see the original fences and image reference.
   Press `q` to quit.

![In the browser, the flowchart branches from Current claim? to Save result or Discard result. The Mermaid source is collapsed above the Go example.](../images/browser-diagram.png)

A terminal connected by URL uses the server's verification of image regions
but never downloads the panel. Compare `doct threads URL --json` or
[ask another question without a browser](../integrations/agents.md#ask-about-an-artifact).
See the [browser](../reference/keyboard-shortcuts.md#browser-keys) and
[terminal](../reference/keyboard-shortcuts.md#terminal-keys) shortcuts for
navigation.

### Export a reading copy

1. Stop the server with Ctrl-C. In the same directory, run:

   ```sh
   doct export copy/queue.md --html --with-discussions --asset img/queue.svg -o review.html
   ```

2. Open `review.html` offline. Use **Show target** on an artifact thread.
   If you also posted a text comment, use **Show passage** on that thread.
3. Run `doct serve copy/queue.md --addr 127.0.0.1:0` **without** the grant.
   Open the new URL. The four diagrams still draw, but the panel is text
   only. If you discussed a [region](#select-a-region), the rectangle is
   unverified. You can still read and answer the question.
4. Press Ctrl-C to stop the server.

For [queued feedback](../getting-started/working-with-agents.md#send-a-review)
instead of immediate posts, use `doct present copy/queue.md --asset img/queue.svg`
in place of `serve`. A queued reply needs a verified, attached target.
Upgrade all readers to v0.19.0 or later before sending one (format 6).
After stopping, use `doct sessions` to find the ID and
`doct resume REVIEW_ID --asset img/queue.svg` to show the panel again.

## Review a technical design

Try the [architecture review](../examples/architecture-review.md). Compare
two designs with a [standalone revision comparison](revision-history.md#try-a-design-review),
or open a live review to comment. Zoom a D2 drawing in the browser before
choosing a node or edge. Use **Artifacts** in the browser or `Y` in a narrow
terminal to find the same item without relying on the drawing. To annotate
the wireframe, grant `img/queue.svg` explicitly and [select a region](#select-a-region).

| Fence | What you can review |
| --- | --- |
| `d2` | Flat nodes, directed connections, plain or quoted labels, and `direction: right`, `left`, `down`, or `up`. IDs are case-insensitive. Use `#` for a comment. Deletion overrides are source-only; quote `"null"` to use it as a label. |
| `math` | One expression per nonblank line. Use groups, subscripts, superscripts, `\frac{a}{b}`, `\sqrt{x}`, and supported Greek symbols. |
| `chart-csv`, `chart-json` | Labeled bar charts with finite, signed values. Use the CSV header `id,label,value` or a JSON array of objects with those fields. Use a different `id` for each record. |
| `openapi` | Inline OpenAPI 3.0 or 3.1 JSON. Review methods in `paths`, and their inline request or response examples under `content`. Use `example` or named `examples` with `value`. |

The OpenAPI preview shows method, path, role, status, media type, and
example content. Other metadata, such as servers, parameters, schemas,
and security definitions, stays in source. This isn't an OpenAPI validator.

Add `<!-- id: NAME -->` immediately before each fence to let a discussion
follow it across edits. When something moves, doct uses the original member
identity, not the drawing position. A duplicate or missing member stays
unplaced. If a preview is unsupported, malformed, too large, or contains
an external reference, you can still read and discuss the source. Doct
doesn't retrieve references or run example requests.

[Upgrade everyone sharing the review](../getting-started/installation.md#upgrade-a-shared-review)
before **posting or sending the first technical member comment**. This
writes [format 9](../reference/storage.md#review-format-versions). Opening
a preview, drafting, or discussing a whole fence doesn't require format 9.

## Choose a target

An **artifact** is a diagram, image reference, table, or code block. You can
discuss the whole artifact, an individual part such as an arrow, or the
source text. A comment on an arrow follows its identity; a text comment
quotes the characters you selected.

- **Browser:** Open **Artifacts** and search. Move to a choice with Tab or
  Down and press Enter. You can also click a shape or arrow directly. A
  marked one takes you to its discussion. Use the list to start another.
- **Terminal:** Press `Y`, then `n` / `p` to step through artifacts and
  their parts. Use `j` / `k` to scroll and Enter to start a comment. The
  target list works even when the drawing doesn't fit. To verify an image
  locally, use `doct tui copy/queue.md --asset img/queue.svg`.

| In the [example](../examples/queue.md) | Ask about… |
| --- | --- |
| Whole flowchart `verify` | “Do both checks run in one transaction?” |
| Node `B`, the **Check** that compares tokens | “What if the token is empty?” Node `A` checks expiry instead. |
| Arrow `compare` from `A` to `B` | “Can we skip the comparison on expiry?” |
| Participant `W` in `claims` | “Does the worker keep the token after restart?” |
| Whole image `panel` | “Should operators see this screen at all?” No image grant is needed to discuss the reference. |
| Region of `panel` | “Is **Attempt 2** clear?” Select the area around the attempt count. |
| Table `actions` or code block `guard` | “Does this cover all outcomes?” |
| Text, not an artifact | Select the second `return false` in the Go sample, or open the diagram source and select `Busy --> Queued`. In the terminal use `v`, movement and `c`. |

### Discuss the source text

To comment on the word **Check** rather than node B or its incoming arrow:

1. In the terminal, press `t` on the drawing. Move to the `C` in the second
   `Check`.
2. Press `v`, then Right four times, then `c`. Check that the quote covers
   exactly five source characters.
3. Type your comment and press Enter (`y` if prompted). To ask for a formal
   review or suggest replacement text, use this open, attached text thread,
   not the artifact thread.

Following a text thread or search hit hidden by a drawing reveals the actual
statement. Generated labels, arrows, and thumbnails aren't text boundaries.

### Select a region

To ask about **Attempt 2**, start with the verified panel from either
exercise. Select the area in one client:

- **Browser:** Drag inside the picture or choose its region in **Artifacts**.
  Check `x`, `y`, width, and height, then choose **Use region**.
- **Terminal:** Press `Y`, move to the verified image, press `R`, type
  `7000,3000,3000,3000`, and press Enter.

These four integers enclose the attempt count. They are ten-thousandths of
the oriented picture, not screen pixels. From the top left, go 70% right
and 30% down, then cover 30% of each dimension. Width and height must be
positive. The right and bottom edges can't exceed 10000.

Post the question, zoom or resize, and follow the discussion again. The
browser mark stays on the same area. In the terminal, check the rectangle,
not the position of a cell in the thumbnail.

## Keep selections distinct

Give a drawing a unique name and use stable IDs for its parts. These
comments are optional in ordinary Markdown. Put a single `%% id: NAME`
inside the fence on its own line, and `%% edge: NAME` directly before
a **single** connection, not a chain. For example, even two otherwise
identical messages can have separate discussions:

````markdown
```mermaid
sequenceDiagram
    %% id: delivery
    participant W as Worker
    participant Q as Queue
    %% edge: first
    W->>Q: Save
    %% edge: retry
    W->>Q: Save
```

<!-- id: primary -->
![First view](img/queue.svg)

<!-- id: backup -->
![Second view](img/queue.svg)
````

For each image, fenced code block or pipe table, place `<!-- id: NAME -->`
alone on the line immediately above it, with no blank line. Use a different
name for each artifact in the document and for each named edge within a
drawing. Names are case-sensitive: start with an ASCII letter or `_`, then
use ASCII letters, digits, `_` or `-`, up to 64 characters total. Keep names
with their objects when moving them; don't reuse a name for a replacement.

- **Inside a drawing**, choose nodes by ID, not by caption. This includes
  named states and entities. A sequence participant keeps its ID when its
  alias changes. Declare each once, then reuse its ID. An unnamed edge
  needs unique ordered endpoints, connection type (including cardinality)
  and label together. This also applies to transitions, relationships and
  messages. Name **both** identical edges, not just one.
- **Without an artifact name**, a drawing needs a unique structure: same
  family, IDs and relationships, regardless of statement order or layout.
  An unnamed table or code block needs an exact source match; an unnamed
  image needs a unique matching local path. A named copy can still make
  an unnamed match ambiguous. Name identical artifacts before review.

### If a discussion loses its mark

Try this on your disposable copy after commenting on node B or its incoming
arrow:

1. Move the flowchart, change `LR` to `TD`, and rename `B[Check]` to
   `B[Compare]`. Save and follow the thread. The current source moves, but
   the reviewed revision and statement stay fixed.
2. Duplicate the whole drawing, including `%% id: verify`. Save again.
   Neither copy wins, even at the old position.
3. Remove both drawings, then restore just the original. Check whether
   the thread follows the unique match again.

| What you see | What to check |
| --- | --- |
| `ambiguous` | Competing parent names or structures, conflicting declarations, duplicate connections. Inspect **all** candidates, not the closest one. |
| `detached` | A missing name, changed structure, unsupported diagram or missing member. Restoring a unique match can restore placement; changing the source needs separate permission. |
| Unverified or changed image | Check the exact relative path and grant. New bytes, even a metadata change, break verification. Restart with the original bytes explicitly granted to verify again. An existing listener keeps its snapshot. |
| Attached but unmarked | Check whether the highlight was deliberately removed. Resolution and placement are separate. |

Unplaced threads retain the original selection and conversation. Reply
by thread ID; don't pick a similar label or reattach to a line of text.
For a different target, start another discussion. For a review request
or wording change, select the source passage separately.

## Write a diagram

Give each drawing a question to answer. Put one statement per line in a
`mermaid` fence. Use short, distinct identifiers within a diagram, even
when two steps have the same visible label. Put `%%` comments on their own
lines. For instance:

````markdown
```mermaid
flowchart LR
    Start[Claim job] --> Check{Expired?}
    Check -->|yes| Retry[Requeue]
    Check -->|no| Save[Save result]
```
````

### Supported Mermaid syntax

See the [complete examples](../examples/queue.md) for each family:

- **Flow:** `flowchart` or `graph` with `LR`, `RL`, `TD`, `TB` or `BT`.
  Try `A`, `A[Box]`, `A(Rounded)`, `A([Stadium])`, `A((Circle))` or
  `A{Question}`. Put the opening quote directly after the shape delimiter
  or pipe, as in `A["Save result"] -->|"if ready"| B`. Chain steps with
  `-->`, branch by reusing an ID, or point back to an earlier step. Other
  connectors include `---`, `-.->`, `==>` and `-- text -->`.
- **Sequence:** `sequenceDiagram` with `participant W as Worker`, `actor`
  or participants introduced by a message. Use `W->>Q: Claim` and
  `Q-->>W: Saved`. Other arrows include `->`, `-->`, `-x`, `--x`, `-)`
  and `--)`. Pair `->>+` and `-->>-` or `activate Q` and `deactivate Q`.
  Add `Note right of Q: Timer`, `Note left of W: Wait` or `Note over W,Q: Retry`.
- **State:** `stateDiagram-v2` or `stateDiagram`. Name a state with
  `state "In progress" as Busy`. Enter with `[*] --> Busy`, transition
  with `Busy --> Queued: timeout` and exit with `Busy --> [*]`.
- **Data:** `erDiagram`. In `QUEUE ||--o{ JOB : contains`, the left end
  means exactly one, the right zero or more. Other right ends are `o|`
  (zero or one) and `|{` (one or more); mirror them on the left. Use `--`
  or `..`. Between entity braces, give one type and field per line, then
  optional `PK`, `FK` or `UK` keys and a quoted comment.

### Diagram limits

| Per diagram | Maximum |
| --- | --- |
| Source | 32 KiB and 128 statements |
| Nodes and edges | 48 nodes and 80 edges |
| Sequence | 16 participants and 80 events |
| Data | 96 fields |

Start IDs with an ASCII letter or `_`, then use letters, digits, or `_`
(up to 64 ASCII characters).
Flow and data IDs can also use single internal hyphens. Avoid keywords
such as `end` and `accDescr`. For a state labeled **In-Progress**, write
`state "In-Progress" as In_Progress` and use `In_Progress` in transitions.
Use plain labels (up to 128 characters). Quote flow labels that start with
punctuation, and quote multiword data aliases and relationship labels.

Complex layouts can reach drawing limits sooner. Unsupported syntax,
directives, actions, markup or an unfinished statement can leave the
**whole block** as source. Split large diagrams rather than relying on a
partial picture.

In a terminal, a diagram also has to fit the reading column and leave
room to route every connection clearly. Try widening the window, switching
to **Reader** or shortening labels. A drawing can use up to 160 columns
by 128 lines; the document allows 131,072 drawing cells in all. If a
drawing can't be shown, read the explanation and the complete source.
A layout limit doesn't remove otherwise valid [targets](#choose-a-target).

## Compare code and tables

Use a pipe table with a header and separator row. Keep units in the header
and give long examples their own fenced block. The terminal aligns values
under headers where they fit and keeps row and column labels with values
when they don't. Selecting across cells quotes the intervening Markdown
pipes, not display padding.

For syntax coloring in the terminal, browser or standalone HTML, label
the fence `go`, `python`, `javascript`, `typescript`, `json`, `bash`,
`sql` or `yaml`. Short names include `py`, `js`, `ts`, `sh` and `yml`.
Unknown languages and fences over 64 KiB or 2,048 colored tokens stay
plain. A document allows up to 64 Mermaid blocks and 32,768 colored
tokens. HTML drawings also have a 4 MiB limit. Beyond the preview limits,
read and discuss the original text instead.
Keep the document within 1,024 artifacts and 4,096 naming hints.
Beyond these limits doct won't assume a match in a partial list is unique.
More than 64 Mermaid blocks can also prevent placing unnamed drawings.
HTML documents and discussion bodies don't supply artifact targets.

## Choose the images readers can see

Write descriptions that explain what matters without the picture. For a
`notes/plan.md` beside an `img` directory, for example:

```markdown
![The claim timer sits above the retry button.](img/panel.png)
![The wall display is visible from the loading bay.](img/site.jpg)
![Job 42 is running on its second attempt.](img/queue.svg)
```

**Before you pack or grant images**, check for secrets, including photo
metadata. Packing sends the original files, even unused ones. Remove sensitive
metadata (including EXIF in JPEG and PNG) and share only what's safe for
every reader.

With those three files in `notes/img/`, select them for transport, then
choose which files to display independently at the destination. Unpacking
neither sanitizes nor grants files. Use a trusted machine and don't forward
the open HTTP port.

```sh
doct pack notes/plan.md -o plan.doct --asset img/panel.png --asset img/site.jpg --asset img/queue.svg
doct unpack plan.doct -o received
doct serve received/plan.md --asset img/panel.png --asset img/site.jpg --asset img/queue.svg
```

### When to repeat an image grant

[Archive limits](sharing.md#pack-an-editable-copy) differ from viewing
limits. A grant applies to one operation, not every future use of a file.

- [**Saving a design**](revision-history.md) can retain original files
  privately. Grant images separately for each checkpoint, source edit,
  comparison with `current` or restore. Comparisons don't add checkpoints.
  Only referenced, granted images are recorded. Restoring Markdown never
  replaces the image files.
- **Viewing takes a snapshot** at launch. Repeat `--asset` for each approved
  file on local single-file `tui`, single-file `serve`, in-place `present`
  or `resume`, or `export --html`. Only matching images appear, but a later
  edit can reference any grant. Restart to change the images. Workspaces,
  stdin, and temporary or managed presentations don't accept grants.
  HTML input, links, and discussions can't load them.
- **Verifying a region is a separate choice for each process.** Use the
  same explicit grants on local single-file `artifacts`, `comment`,
  `thread`, `threads`, `tui` and `mcp`, and on in-place
  [feedback reads](../integrations/agent-hosts.md#answer-a-question-about-a-drawing).
  URLs use only the listener's snapshot. A saved rectangle identifies the
  path and SHA-256 of the original file, not the preview. It doesn't contain
  the picture or grant access. Never turn a path from feedback into a grant.

### Image paths and limits

Match the exact relative name, including case, starting at the Markdown
directory. Use [portable paths](sharing.md#pack-an-editable-copy) with `/`;
avoid hidden names, `./`, `..`, `%`, queries, and fragments. Don't grant
symlinks, hard links, workspace configuration, private storage, source,
review, recovery, or credential files.

| Scope | Viewing limits |
| --- | --- |
| Formats | Valid PNG, JPEG, or [passive SVG](#draw-a-passive-svg-wireframe) |
| Each file | 8 MiB, 8,192 pixels per side, and 16,777,216 pixels total |
| Combined grants | 32 images, 16 MiB, and 67,108,864 pixels |
| Image references considered | First 4,096, including ungranted references |
| Displayed on a page | 128 placements, 67,108,864 pixels, or 24 MiB encoded, whichever comes first |

**A bad grant stops the command**, even if unused. If any selected file is
missing, linked, malformed, unsupported, or over the limits, correct the
selection or omit it. Nothing is served or exported.

A **reference alone** never opens a file or fetches a URL. Unavailable or
ungranted images, remote references, and repetitions beyond the page limits
leave descriptions or an unavailable cue. The original Markdown can still
disclose the destination to readers.

### Preview metadata and color

- **PNG:** Previews keep `sRGB`, `gAMA`, `cHRM`, and four-byte RGB `cICP`
  color declarations (including Display P3). Browser color support varies.
  Previews omit PNG text, EXIF, and embedded ICC profiles. Use sRGB if color
  depends on a profile. Rotated or mirrored PNGs must also fit within 8 MiB
  after applying EXIF orientation.
- **JPEG:** Previews keep only the orientation from EXIF and omit XMP. Other
  JPEG metadata, including embedded color profiles and comments, remains
  visible.

### Terminal image previews

`doct tui PATH --asset RELATIVE` opts into thumbnails of matching Markdown
images. Use a Unicode terminal with 256 colors or truecolor and
[light or dark appearance](../reference/configuration.md#reading-preferences). Thumbnails
use ordinary colored cells, not a terminal graphics protocol. They're an
approximation; inspect fine detail in the browser with an approved grant.

- Press `:`, search for `image previews` and press Enter to hide or show
  them for this session. This neither changes the grant nor reloads the
  file. Restart with a fresh grant to see a replacement. Invalid grants
  still stop startup, even in monochrome.
- System, reduced color, `NO_COLOR=1`, `TERM=dumb` or a non-UTF-8 locale
  leaves a description and status instead. For thumbnails, doct checks
  `LC_ALL`, then `LC_CTYPE`, then `LANG`. An explicit `C` or `POSIX`
  locale disables them; with none set, doct assumes Unicode.
- Thumbnails need at least 8 columns and use at most 68 columns by 14
  rows each. The page limits above apply, plus a total of 16,384 thumbnail
  cells per document. Unsupported or excess images keep their descriptions,
  as do ungranted files and remote references.
  `doct tui URL` never takes a local grant or downloads thumbnails.
  Workspaces don't accept image grants either.
- For an SVG thumbnail, prefer opaque solid fills, simple rectangles,
  circles, ellipses, stroked lines and short, well-spaced text. A valid
  [passive SVG](#draw-a-passive-svg-wireframe) can still be too complex
  for terminal cells. Avoid paths, polygons, `tspan`, translucent fills
  and crowded labels for this view.
- Hiding a thumbnail doesn't prevent [numeric region selection](#choose-a-target)
  on a verified image. Without evidence, discuss the reference or reply
  to an existing open region thread instead. Seeing a thumbnail doesn't
  grant posting permission.

## Draw a passive SVG wireframe

Start with the [queue panel](../examples/img/queue.svg). Use an `svg` root
with `width`, `height`, `viewBox` and optional standard SVG `xmlns`.
Group shapes with `g`. Use `title` and `desc` for plain descriptions.

| Element | Geometry or content |
| --- | --- |
| `rect` | `x`, `y`, `width`, `height`; `rx`, `ry` for rounded corners |
| `circle`, `ellipse` | `cx`, `cy`; `r` for circles or `rx`, `ry` for ellipses |
| `line` | `x1`, `y1`, `x2`, `y2` |
| `polygon`, `polyline` | `points` with up to 1,024 coordinate pairs each |
| `path` | `d`, for example `M 8 12 L 16 20 L 32 4` |
| `text`, `tspan` | Plain text; position with `x`, `y`, `dx`, `dy` |

Use decimal coordinates from −32,768 to 32,768 without exponents. Paths
support `M L H V C S Q T A Z`, lowercase relative forms and implicit
repeats. Write arc flags as `0` or `1`. Keep to 1,024 segments per path
and 8,192 across the file.

- Set `fill` and `stroke` to hex colors, basic names such as `black` or
  `white`, or `none`. Use `opacity`, `fill-opacity`, `stroke-opacity`,
  `stroke-width`, `stroke-linecap` and `stroke-linejoin` for detail.
- Use `font-size`, `font-weight`, `text-anchor` and `font-family` (`serif`,
  `sans-serif` or `monospace`). Keep all text together within 64 KiB.
- Omit transforms, markers, CSS, `style`, URLs, external resources, foreign
  content, events, animation and scripts. Keep the file within 512 KiB,
  2,048 elements and 16 nesting levels (1 MiB after re-encoding).
