# ADR 0003: Keep rendered coordinates out of source selections

**Status:** Internal decision for v0.1. At the time, neither the browser nor
the terminal supported selections. The experiment below used labeled views,
not running clients.

**Current implementation:** Both the [browser](../architecture.md#browser-rendering-and-selections)
and [terminal](../architecture.md#interactive-terminal) now map rendered
selections to source bytes. The experiment's counts describe only its fixtures.

## Decision

Use an exact, nonempty UTF-8 substring of the original Markdown. A zero-based byte start can distinguish repeated quotes. The end is exclusive. Interpret offsets against the selected snapshot, without normalizing Unicode or line endings. These are the same bytes that determine the revision. Neither UTF-16 offsets nor terminal columns identify that substring reliably.

## Experiment

The [selection fixtures](../../../internal/anchor/coordinates_test.go) label
three short Markdown examples by hand. Each span pairs original bytes with
visible text and a cell width. Hidden syntax has no visible width.

- The text model counts UTF-16 code units in a flattened stream and preserves
  tabs in the text.
- The screen model tracks zero-based terminal rows and columns and uses
  four-column tab stops. The experiment maps CRLF to one LF and starts a new
  row at LF.
- The labels supply grapheme breaks and widths, not a parser or a general
  Unicode algorithm.

The expected quotes, highlights and coordinates are specified separately from the span labels. Results on these examples:

- **7 of 7 selections** recovered both exact source boundaries through each view and highlighted the expected text. These cover composed and decomposed accents, a joined emoji, a wide character, tabs across LF and two ranges crossing Markdown syntax and CRLF. For example, `👩‍💻` occupies 11 source bytes, five UTF-16 units and two labeled cells.
- **5 of 5 ambiguous boundaries** had two candidate source offsets in both views. In `A *ok*`, the boundary before the visible `o` could be byte 2 or 3. Closing emphasis, link brackets and destination, and an escape backslash also collapsed boundaries. Crossing syntax can be reversible even when selecting exactly the styled word is not.
- **8 of 8 unsupported boundary cases** had no mapping at the labeled splits: inside a UTF-8 encoding, a decomposed accent, surrogate pairs, a joined emoji, a wide glyph, expanded tabs, CRLF or hidden link syntax. No case required rounding or accepting a wrong position.

## Consequences

A source quote can be valid UTF-8 yet split a displayed grapheme. The design
called for a client to decline a rendered selection unless both endpoints
map uniquely and the exact highlight round-trips. It must retain source spans
through rendering and test real DOM node offsets, whitespace handling, terminal
widths, wrapping, and grapheme boundaries.

Node identity may distinguish positions lost by flattening. Other renderers
may discard more information. The examples don't establish coverage on
arbitrary Markdown or change the source reader.
