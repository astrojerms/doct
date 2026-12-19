//go:build darwin || linux

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
	tea "github.com/charmbracelet/bubbletea"
)

func TestComparisonRemovalPaint(t *testing.T) {
	before, after := "Ship the old plan.\n", "Ship the plan.\n"
	_, edits := revision.Changes([]byte(before), []byte(after))
	body := renderComparison(before, after, edits, 80)
	for _, p := range []*palette{mono, darkIndexed, lightRGB} {
		view := paint(strings.Join(body.lines, "\n"), 80, p)
		if !strings.Contains(view, "\x1b[9mold \x1b[0m") || strings.Count(view, "\x1b[9m") != 1 {
			t.Errorf("only the removed word should be struck: %q", view)
		}
		plain := plainView(view)
		if !strings.Contains(plain, "removed · not in current source") || !strings.Contains(plain, "- Ship the old plan.") {
			t.Errorf("missing deletion cues without styles: %s", plain)
		}
	}
}

func TestComparisonUnmappedEdits(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"Some *text* here\n", "Some **text** here\n"},
		{"Some **text** here\n", "Some *text* here\n"},
		{"[Read](old) now", "[Read](new) now"},
		{"Use &amp; here", "Use &#38; here"},
		{"1&#46;2&#46;3", "1.2.3"},
		{"1.2.3", "1&#x2E;2&period;3"},
		{"1&#46;&#46;2&#46;&#46;3", "1..2..3"},
		{"1\\.2\\.3", "1.2.3"},
		{"a&eacute;b&eacute;c", "aébéc"},
		{"a &amp; b &amp; c", "a & b & c"},
		{"[1&#46;2&#46;3](old)", "[1.2.3](new)"},
		{"a &amp; old &amp; b", "a & new & b"},
		{"a e&#x301;b&#x301;c", "a éb́c"},
		{"A B", "A  B"},
		{"A\r\nB", "A\nB"},
		{"Keep.\n\nOld.\n\n---\n\nNext.\n", "Keep.\n\n---\n\nNext.\n"},
	} {
		_, edits := revision.Changes([]byte(tc.before), []byte(tc.after))
		body := renderComparison(tc.before, tc.after, edits, 90)
		view := strings.Join(body.lines, "\n")
		if !strings.Contains(view, "source change · rendered position not shown · t raw") ||
			strings.Contains(view, removedStyle) || strings.Contains(view, addedStyle) {
			t.Errorf("%q → %q: expected only a source warning, got %q", tc.before, tc.after, view)
		}
	}
}

func TestComparisonPartiallyMappedEdits(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"Choose **old** today.", "Choose new today."},
		{"Choose old today.", "Choose **new** today."},
		{"Choose [old](secret) today.", "Choose [new](other) today."},
	} {
		_, edits := revision.Changes([]byte(tc.before), []byte(tc.after))
		body := renderComparison(tc.before, tc.after, edits, 90)
		view := strings.Join(body.lines, "\n")
		if !strings.Contains(view, "source change") || !strings.Contains(view, "t raw") ||
			!strings.Contains(view, removedStyle+"old"+reset) || !strings.Contains(view, addedStyle+"new"+reset) ||
			strings.Contains(view, "secret") || strings.Contains(view, "other") {
			t.Errorf("%q → %q: missing mapped runs or hidden source warning: %q", tc.before, tc.after, view)
		}
	}
}

func TestComparisonWholeTransforms(t *testing.T) {
	for _, tc := range []struct{ before, after, removed, added string }{
		{"1&#46;2&#46;3", "1.9.3", ".2.", ".9."},
		{"1.9.3", "1&#46;2&#46;3", ".9.", ".2."},
		{"1\\.2&#46;3", "1.9.3", ".2.", ".9."},
		{"[R&amp;D](hidden&#46;path)", "", "R&D", ""},
	} {
		_, edits := revision.Changes([]byte(tc.before), []byte(tc.after))
		body := renderComparison(tc.before, tc.after, edits, 100)
		view := strings.Join(body.lines, "\n")
		if !strings.Contains(view, "source change") || strings.Contains(view, "hidden&#46;path") ||
			!strings.Contains(view, removedStyle+tc.removed+reset) ||
			tc.added != "" && !strings.Contains(view, addedStyle+tc.added+reset) {
			t.Errorf("%q → %q: missing whole rendered runs or source warning: %q", tc.before, tc.after, view)
		}
	}
}

func TestComparisonRemovedSectionKeepsMappedRows(t *testing.T) {
	before := "Stay.\n\n## Notes\n\nSee [guide](private).\n"
	after := "Stay.\n"
	_, edits := revision.Changes([]byte(before), []byte(after))
	body := renderComparison(before, after, edits, 100)
	view := plainView(strings.Join(body.lines, "\n"))
	if !strings.Contains(view, "removed · not in current source") || !strings.Contains(view, "source change") ||
		!strings.Contains(view, "Notes") || !strings.Contains(view, "- See guide.") || strings.Contains(view, "private") {
		t.Fatalf("expected visible removed section and a source warning: %s", view)
	}
}

func TestComparisonFullReturnsToSelectedChange(t *testing.T) {
	const after = "Start new.\n\nMiddle.\n\nEnd two.\n"
	m := connectedModel(t, connectedView("one", "Start old.\n\nMiddle.\n\nEnd one.\n"))
	deliver(t, m, runes("O"))
	deliver(t, m, runes("K"))
	deliver(t, m, snapshotMsg{view: connectedView("one", after)})
	deliver(t, m, runes("un"))
	requireScreen(t, m, "Comparison · Change 2/2")
	deliver(t, m, runes("F"))
	requireScreen(t, m, "Full current document", "End two.")
	deliver(t, m, runes("t"))
	deliver(t, m, tea.WindowSizeMsg{Width: 100, Height: 26})
	deliver(t, m, runes("F"))
	requireScreen(t, m, "Comparison · Change 2/2", `"two"`)
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if at := cell(m.rows, m.cursor).Start; at != strings.Index(after, "two") {
		t.Fatalf("Enter returned to byte %d, not the second change", at)
	}
}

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

func TestComparisonDeletionBoundaries(t *testing.T) {
	const goBlock = "```go\nkeep\n```\n"
	const pythonBlock = "```python\nnext\n```\n"
	for _, tc := range []struct {
		name, left, deleted, right string
		want                       []string
	}{
		{"last code line", "```go\nkeep\n", "old\n", "```\n" + pythonBlock,
			[]string{"╭─ go", "│ keep", "- │ old", "╭─ python", "│ next"}},
		{"before generated rule", "```go\nkeep\n", "old\n", "```\n---\n" + pythonBlock,
			[]string{"│ keep", "- │ old", "──", "╭─ python", "│ next"}},
		{"first code line", goBlock + "```python\n", "old\n", "next\n```\n",
			[]string{"│ keep", "╭─ python", "- │ old", "│ next"}},
		{"only code line", "```go\r\n", "old\r\n", "```\r\n" + pythonBlock,
			[]string{"╭─ go", "- │ old", "╭─ python", "│ next"}},
		{"before first block", "", "Old prose.\n\n", goBlock,
			[]string{"- Old prose.", "╭─ go", "│ keep"}},
		{"between blocks", goBlock, "Old prose.\n", pythonBlock,
			[]string{"│ keep", "- Old prose.", "╭─ python", "│ next"}},
		{"after last caption", goBlock + "```python\n```\n", "Old prose.\n", "",
			[]string{"│ keep", "╭─ python", "- Old prose."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := tc.left+tc.deleted+tc.right, tc.left+tc.right
			_, edits := revision.Changes([]byte(before), []byte(after))
			body := renderComparison(before, after, edits, 90)
			shown := plainView(strings.Join(body.lines, "\n"))
			rest := shown
			for _, part := range tc.want {
				var ok bool
				if _, rest, ok = strings.Cut(rest, part); !ok {
					t.Fatalf("expected %q in order:\n%s", tc.want, shown)
				}
			}
		})
	}
}

func TestComparisonDeletionInsideEntity(t *testing.T) {
	before, after := "a&am!Xp;b", "a&amp;b"
	_, edits := revision.Changes([]byte(before), []byte(after))
	body := renderComparison(before, after, edits, 90)
	view := strings.Join(body.lines, "\n")
	if !strings.Contains(view, "source change · rendered position not shown · t raw") || strings.Contains(view, removedStyle) {
		t.Fatalf("painted a removal inside a decoded entity: %s", view)
	}
	raw := rawComparison(before, after, edits, 90)
	shown := plainView(strings.Join(raw.appendRows(nil, 0, raw.len()), "\n"))
	if !strings.Contains(shown, `- bytes 4–6 "!X"`) || !strings.Contains(shown, `+ bytes 4–4 ""`) {
		t.Fatalf("missing exact removal and insertion point: %s", shown)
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
