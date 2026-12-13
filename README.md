# doct

doct is a local-first tool for Markdown discussions between humans and agents.
+
+The CLI is currently read-only. You can inspect a Markdown file and identify
+the exact revision you're discussing. Selection-based comments, replies and
+live collaboration are [planned](docs/), not available yet.
+
+## Read a document
+
+From the repository root with Go 1.25 or later:
+
+```sh
+go run ./cmd/doct read README.md
+go run ./cmd/doct read --json README.md
+```
+
+`doct read [--json] PATH` takes one local UTF-8 file. By default it prints the
+original bytes, preserving line endings and any missing final newline. Use
+`--json` to get one object with three fields:
+
+| Field | Meaning |
+| --- | --- |
+| `path` | The path exactly as supplied |
+| `revision` | `sha256:` followed by the lowercase hexadecimal SHA-256 digest of the file bytes |
+| `markdown` | The original text |
+
+Compare revisions to check whether the content changed. Identical files have
+the same revision, so don't use it as a document ID.
+
+The command doesn't modify the file, create a sidecar or read from stdin.
+On bad arguments, an unreadable file or invalid UTF-8, it writes a diagnostic
+to stderr, leaves stdout empty and exits nonzero.
+
+See [Contributing](CONTRIBUTING.md) for development and testing instructions.
