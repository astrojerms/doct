## Decision

Preserve the existing whole-fence `code` target and its identity (exact fence or a unique adjacent `<!-- id: NAME -->`). Add a discovery format for a recognized rich fence and typed children. Browser geometry only locates a rendered child; its exact original bytes, authored identity and approved revision come from the same parser used by CLI and MCP. Existing passive revision exports, diagram zoom and image grants remain the paths to compare and annotate wireframes.

## Precise subsets

- `d2`: flat ASCII identifiers, node declarations, one `->` connection per statement, optional plain or quoted labels, `#` comments, and `direction: right|left|down|up`. Draw through the existing flow graph. Nested objects, style and imports are source-only.
- `math`: one expression per nonblank line. Identifiers, numbers, operators, braced groups, scripts, fractions, roots and fixed Greek commands produce passive MathML. Unknown commands, raw markup and expansions are source-only. Each expression uses its unmodified logical text as content evidence.
- `chart-csv`: CSV header `id,label,value`; `chart-json`: inline JSON array of objects with these same fields. Plot finite signed values as horizontal bars with a zero reference, labels and exact numbers. Choose by stable data ID. Invalid rows make the whole preview unavailable, while duplicate valid IDs cannot identify a unique record.
- `openapi`: inline OpenAPI 3.0/3.1 JSON objects with `paths`, standard HTTP method objects, inline `requestBody` and `responses` content examples. Show operations with `example` and named `examples` containing `value`; identify by method, path, request/response, status and media type, and name if relevant. A specification with unresolved references or external examples is source-only. Do not run requests, fetch schemas, or interpret callbacks. Other passive metadata may stay source-only.

## Selection mapping

The source inventory reports the rich format but keeps the parent reference
`{"kind":"code","key":...}`. Node and edge choices use their D2 identifiers
or exact relationship evidence; chart values use the authored data ID;
equations use their original logical text; and API operations and examples
include their structural keys. Do not resolve by label, source order,
drawing index, or an example found under another operation.

Map each complete member's half-open span from logical fence bytes back to
the original Markdown source. A preview host can keep a render-local index,
but it cannot supply source coordinates or grant eligibility. An unavailable
model retains its selectable whole-fence code target and plain source; it
doesn't expose any typed member.

## Boundaries

Each fence has at most 64 KiB of logical text and 128 reviewable child records. Bound JSON and expression nesting to 16, render at most 32 technical fences per document, and cap added output across the document. A capped or unsupported construct contributes no member choices, never a selectable prefix. Count authored names independently so a malformed duplicate cannot establish uniqueness. Keep the complete Markdown and original byte ranges despite CRLF, escaped content, or a narrow screen.

Persist new member kinds in review format 9 only. Keep immediate and batched targets under the existing source-revision and permission guards. Use the verification of both the original target and full snapshot when available. Review format 8 question answers remain valid when the same file upgrades to format 9.
