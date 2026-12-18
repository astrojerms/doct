//go:build darwin || linux

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
)

func TestRemovedRowsKeepFencedCodeContext(t *testing.T) {
	before := "Intro\n\n```text\nkeep\n**literal** [link](destination)\nend\n```\n"
	after := strings.Replace(before, "**literal** [link](destination)\n", "", 1)
	_, edits := revision.Changes([]byte(before), []byte(after))
	body := renderComparison(before, after, edits, 80)
	shown := plainView(strings.Join(body.lines, "\n"))
	if !strings.Contains(shown, "- │ **literal** [link](destination)") {
		t.Fatalf("removed code must keep literal Markdown:\n%s", shown)
	}
}

func TestRawComparisonPagesDeletedSource(t *testing.T) {
	deleted := strings.Repeat("x", (16<<10)-1) + "界OLD-TAIL\r\n"
	m := reviewedModel(t, "Intro\n\n"+deleted)
	markPass(t, m.target, "Ada")
	saveExternally(t, m, "Intro\n\n")
	deliver(t, m, runes("O"))
	deliver(t, m, runes("t"))
	requireScreen(t, m, "- bytes ")
	for {
		if strings.Contains(screenText(m), `界OLD-TAIL\r\n"`) {
			return
		}
		if m.compare.top == m.lastComparePage() {
			t.Fatal("paging reached the end without the deleted source past 16 KiB")
		}
		m.compareCommand("pgdown")
	}
}

func TestRawComparisonExactAcrossPages(t *testing.T) {
	before := strings.Repeat("x", (16<<10)-1) + "界\\\r\n"
	after := strings.Repeat("y", 17<<10) + "\x1b[9mnew\u202e\n"
	edit := revision.InlineEdit{
		Kind: "changed", Coarse: true,
		Before: revision.Range{End: len(before)},
		After:  revision.Range{End: len(after)},
	}
	body := rawComparison(before, after, []revision.InlineEdit{edit}, 71).
		withMargins([]string{"header"}, []string{"remaining work"})
	var text strings.Builder
	for start := 0; start < body.len(); start += 17 {
		rows := body.appendRows(nil, start, min(start+17, body.len()))
		for _, row := range rows {
			text.WriteString(plainView(row))
		}
	}
	want := fmt.Sprintf("- bytes 0–%d %q+ bytes 0–%d %q- line 1 %q+ line 1 %qremaining work",
		len(before), before, len(after), after, before, after)
	if !strings.HasPrefix(text.String(), "header") || !strings.HasSuffix(text.String(), want) {
		t.Fatal("paging lost or altered source bytes, line endings, or surrounding work")
	}
}

func TestRawComparisonKeepsClusterAcrossPageBoundary(t *testing.T) {
	cluster := "e\u0301"
	before := strings.Repeat("x", rawPageBytes-1) + cluster + " end"
	_, edits := revision.Changes([]byte(before), nil)
	body := rawComparison(before, "", edits, 79)
	rows := body.appendRows(nil, 0, body.len())
	if strings.Count(strings.Join(rows, "\n"), cluster) != 2 {
		t.Fatal("paging split a combining mark from its base in the edit or context")
	}

	// A single cluster can be larger than an entire page.
	before = "e" + strings.Repeat("\u0301", rawPageBytes)
	_, edits = revision.Changes([]byte(before), nil)
	body = rawComparison(before, "", edits, 79)
	shown := strings.Join(body.appendRows(nil, 0, body.len()), "")
	if !strings.Contains(shown, strconv.QuoteToASCII(before)) {
		t.Fatal("oversized cluster was not available as one exact escaped quote")
	}
}

func TestRawComparisonOneColumnWideGlyph(t *testing.T) {
	before := "界"
	_, edits := revision.Changes([]byte(before), nil)
	body := rawComparison(before, "", edits, 1)
	shown := strings.Join(body.appendRows(nil, 0, body.len()), "")
	if !strings.Contains(shown, "- bytes 0–3 "+strconv.QuoteToASCII(before)) {
		t.Fatalf("source did not survive narrow wrapping: %s", shown)
	}
}
