# ADR 0002: Select Markdown bytes and require evidence to relocate

**Status:** Accepted for the internal source model. This decision doesn't
define a sidecar schema, command, or rendered selection API.

**Current implementation:** See [text placement](../architecture.md#text-placement)
for how the clients use this evidence and [ADR 0003](0003-rendered-coordinates.md)
for the distinction between source bytes and visible positions. [Artifact
discussions](../architecture.md#artifact-identity-and-source-evidence) use a
separate identity check, not text relocation.

## Context

A discussion should follow a passage past an inserted heading or a paragraph move, without jumping to an unrelated use of the same words. An external editor need not supply its edit history. The previous file may be unavailable when a reviewer returns.

## Evidence

The [relocation examples](../../../internal/anchor/anchor_test.go) label the
original selection, the author's intended target after the edit (or removal),
and the safe result expected without the old file. The labels precede the
algorithm comparison. Two cases illustrate the risk:

- Inserting a copy *before* a paragraph leaves the old position pointing at
  the wrong copy.
- Deleting the first of two identical paragraphs leaves one exact match, also
  wrong for a comment about the first.

The experiment used 20 cases, including one unchanged revision. The original
passage survives in 14 and is gone in six. To run the comparison from the
repository root:

```sh
go test -v ./internal/anchor -run '^TestRelocation$'
```

| Method | Correct placement | Wrong placement | Ambiguous | Lost | Correctly detached after removal |
| --- | ---: | ---: | ---: | ---: | ---: |
| Reuse the byte range if in bounds | 4 | 15 | 0 | 0 | 1 |
| Map one inferred edit with the previous snapshot | 8 | 4 | 0 | 4 | 4 |
| Exact quote and bounded context, no previous snapshot | 8 | 0 | 3 | 3 | 6 |

**Wrong placement** includes attaching to a different passage after removal.
**Lost** means detaching a surviving target, counted separately from flagging
multiple matches as ambiguous.

The mapping baseline keeps the longest common byte prefix and non-overlapping
suffix, shifting ranges in the suffix and declining ranges across the inferred
replacement. It can handle an insertion, but a shared prefix can be a newly
inserted copy. This isn't a comparison with a full multi-edit diff or an
editor's actual change log.

## Decision

Choose exact source matching with context. It placed **8 of 14** surviving passages, including the paragraph and section moves, with **no wrong placements** on these examples. The three ambiguous cases need a choice between copies. The three lost targets were a surviving copy after another was deleted, a rewritten sentence and a quote surrounded only by punctuation. Prefer manual review in those cases.

### Selection evidence

1. Select a nonempty, valid UTF-8 substring of the Markdown, including any
   syntax, whitespace, and original line endings. Use zero-based byte offsets
   with an exclusive end. Don't normalize text. Source selections may split a
   grapheme but not a UTF-8 encoding. These aren't browser or terminal positions.
2. Keep the original content revision, start, and quote. Count overlapping
   matches. If the quote occurs more than once, require an explicit matching
   start.
3. Only for an originally unique quote, consider up to 32 bytes on either
   side. Prefer the parts on the same lines as the selection boundaries if
   either contains a letter or number. Otherwise, use the full windows. If
   neither contains a letter or number, retain no relocation evidence.
4. When retaining context, store the two byte counts and a SHA-256 digest of
   the contiguous window including the quote, not a copy of the surrounding
   text or the previous document.

### Placement after an edit

On the original revision, check the quote at the recorded start, even for a
repeated quote. On a different revision, use these rules:

| Exact occurrences now | Result |
| --- | --- |
| None | `detached` |
| One, with a matching original context digest | `attached` |
| One, without a matching original context digest | `detached` |
| More than one, even if one is at the old start | `ambiguous` |

An originally repeated quote can't silently follow the last surviving copy.
Only an attached result has current coordinates. Keep the original evidence
for manual reattachment regardless of the result.

## Consequences

The window bounds the evidence and lets a moved sentence retain its neighbors. It is a heuristic, not proof of identity. An unrelated replacement with the same quote and local bytes can pass; an edit inside the window can prevent a correct match. The counts describe this small corpus, not an error rate for arbitrary documents. Changing the rule requires checking both wrong placements and coverage.

The caller supplies the revision for the exact snapshot. Structural validation cannot establish history or authenticate review data. As in [ADR 0001](0001-markdown-and-discussions.md), the quote itself can disclose deleted text; hashing nearby bytes avoids copying them verbatim but does not make predictable text secret.
