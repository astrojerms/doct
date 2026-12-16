// Package revisiontext renders local revisions as terminal-safe plain text.
package revisiontext

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/revision"
)

// Safe keeps a field on one line. Escape literal backslashes as well, so a
// visible escape cannot be mistaken for the corresponding control character.
func Safe(s string) string {
	if strings.IndexFunc(s, needsEscape) < 0 {
		return s
	}
	var b strings.Builder
	writeSafe(&b, s)
	return b.String()
}

func needsEscape(r rune) bool {
	return r == '\\' || r == utf8.RuneError || !strconv.IsPrint(r)
}

// Preserve printable Markdown (including quotes) verbatim. Quote just the
// nonprintable bytes/runes using Go escapes, directly into the report.
func writeSafe(b *strings.Builder, s string) {
	start := 0
	for i, r := range s {
		if !needsEscape(r) {
			continue
		}
		b.WriteString(s[start:i])
		_, n := utf8.DecodeRuneInString(s[i:])
		start = i + n
		var buf [12]byte // "\U00000000"
		q := strconv.AppendQuote(buf[:0], s[i:start])
		b.Write(q[1 : len(q)-1])
	}
	b.WriteString(s[start:])
}

// Show labels the selected revision, which may not be the one on disk.
func Show(v revision.Version) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Markdown: %s\nRevision: %s\n", Safe(v.Selector), Safe(v.Revision))
	b.WriteString("Controls and trailing spaces escaped. Use --json for exact source.\n\n")
	if v.Markdown == "" {
		b.WriteString("(empty Markdown)\n")
	} else {
		source(&b, "", v.Markdown)
	}
	return b.String()
}

// Every physical line gets a suffix, even if only its terminator changed.
// A lone CR is source content, not a line break.
func source(b *strings.Builder, prefix, text string) {
	// Reserve the per-line markers too: a block can have millions of short lines.
	b.Grow(len(text) + strings.Count(text, "\n")*(len(prefix)+len(" [LF]")))
	for line := range strings.Lines(text) {
		ending := " [no final newline]\n"
		if strings.HasSuffix(line, "\r\n") {
			line, ending = line[:len(line)-2], " [CRLF]\n"
		} else if strings.HasSuffix(line, "\n") {
			line, ending = line[:len(line)-1], " [LF]\n"
		}
		b.WriteString(prefix)
		body := strings.TrimRight(line, " ")
		writeSafe(b, body)
		for range len(line) - len(body) {
			b.WriteString(`\x20`)
		}
		b.WriteString(ending)
	}
}
