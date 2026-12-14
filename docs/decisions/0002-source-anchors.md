# ADR 0002: Select Markdown bytes and require evidence to relocate

**Status:** Accepted for the internal source model. This does not define a sidecar schema, command or rendered selection API.

## Context

A discussion should follow a passage past an inserted heading or a paragraph move, without jumping to an unrelated use of the same words. An external editor need not supply its edit history. The previous file may be unavailable when a reviewer returns.

## Evidence

The [relocation examples](../../internal/anchor/anchor_test.go) label the original selection, the author's intended target after the edit (or removal), and the safe result expected without the old file. The labels precede the algorithm comparison. For example, inserting a copy *before* a paragraph leaves the old position pointing at the wrong copy. Deleting the first of two identical paragraphs leaves one exact match, also wrong for a comment about the first.

`go test -v ./internal/anchor -run '^TestRelocation$'` reports these outcomes on 20 cases, including one unchanged revision. The original passage survives in 14 and is gone in six.

| Method | Correct placement | Wrong placement | Ambiguous | Lost | Correctly detached after removal |
| --- | ---: | ---: | ---: | ---: | ---: |
| Reuse the byte range if in bounds | 4 | 15 | 0 | 0 | 1 |
| Map one inferred edit with the previous snapshot | 8 | 4 | 0 | 4 | 4 |
| Exact quote and bounded context, no previous snapshot | 8 | 0 | 3 | 3 | 6 |

A wrong placement includes attaching to a different passage after removal. Lost means detaching a surviving target, counted separately from flagging multiple matches. The mapping baseline keeps the longest common byte prefix and non-overlapping suffix, shifting ranges in the suffix and declining ranges across the inferred replacement. It can handle an insertion, but a shared prefix can be a newly inserted copy. This is not a comparison with a full multi-edit diff or an editor's actual change log.

## Decision

Choose exact source matching with context. It placed **8 of 14** surviving passages, including the paragraph and section moves, with **no wrong placements** on these examples. The three ambiguous cases need a choice between copies. The three lost targets were a surviving copy after another was deleted, a rewritten sentence and a quote surrounded only by punctuation. Prefer manual review in those cases.

- Select a nonempty, valid UTF-8 substring of the Markdown, including any syntax, whitespace and original line endings. Use zero-based byte offsets, end exclusive. Do not normalize text. Source selections may split a grapheme but not a UTF-8 encoding. These are not browser or terminal positions.
- Keep the original content revision, start and quote. If the quote occurs more than once, require an explicit matching start. Count overlapping matches. On the original revision, check the quote at that start, even for a repeated quote.
- Only for an originally unique quote, consider up to 32 bytes on either side. Prefer the parts on the same lines as the selection boundaries if either contains a letter or number; otherwise use the full windows. If neither contains a letter or number, retain no relocation evidence. Keep the two byte counts and a SHA-256 digest of the contiguous window including the quote, not a copy of the surrounding text or the previous document.
- On a different revision, multiple exact occurrences are **ambiguous**, even if one is at the old start. No match is **detached**. A single match is **attached** only with a matching original context digest; otherwise it is **detached**. Thus an originally repeated quote cannot silently follow the last surviving copy. Only an attached result has current coordinates. Keep the original evidence for manual reattachment regardless of the result.

## Consequences

The window bounds the evidence and lets a moved sentence retain its neighbors. It is a heuristic, not proof of identity. An unrelated replacement with the same quote and local bytes can pass; an edit inside the window can prevent a correct match. The counts describe this small corpus, not an error rate for arbitrary documents. Changing the rule requires checking both wrong placements and coverage.

The caller supplies the revision for the exact snapshot. Structural validation cannot establish history or authenticate review data. As in [ADR 0001](0001-markdown-and-discussions.md), the quote itself can disclose deleted text; hashing nearby bytes avoids copying them verbatim but does not make predictable text secret.
