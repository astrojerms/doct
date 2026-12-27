package tui

import (
	"strings"
	"testing"
	"unicode"

	"github.com/astrojerms/doct/internal/markdown"
	"github.com/rivo/uniseg"
)

func layoutText(row Row) string {
	var line strings.Builder
	for _, cell := range row.Cells {
		line.WriteString(cell.Text)
	}
	return line.String()
}

func TestLayoutWrappedCoordinates(t *testing.T) {
	const source = "ée\u0301👩‍💻界\r\na\tb\n界\tx"
	for _, raw := range []bool{false, true} {
		rows := Layout(source, 4, raw)
		want := []string{"ée\u0301👩‍💻", "界", "a   ", "b", "界  ", "x"}
		if len(rows) != len(want) {
			t.Fatalf("raw=%t: got %v", raw, rows)
		}
		for i, text := range want {
			if got := layoutText(rows[i]); got != text {
				t.Errorf("raw=%t row %d: got %q, want %q", raw, i, got, text)
			}
		}
		for _, tc := range []struct{ r, c, start, end, width int }{
			{0, 0, 0, 2, 1}, {0, 1, 2, 5, 1}, {0, 2, 5, 16, 2}, {1, 0, 16, 19, 2},
			{2, 1, 22, 23, 3}, {3, 0, 23, 24, 1}, {4, 1, 28, 29, 2}, {5, 0, 29, 30, 1},
		} {
			start, end, err := rows.Range(tc.r, tc.c, tc.r, tc.c)
			if err != nil || start != tc.start || end != tc.end || rows[tc.r].Cells[tc.c].Width != tc.width {
				t.Errorf("raw=%t: want %+v, got row %v, err %v", raw, tc, rows[tc.r], err)
			}
		}
		start, end, err := rows.Range(4, 1, 0, 2)
		if err != nil || source[start:end] != "👩‍💻界\r\na\tb\n界\t" {
			t.Errorf("raw=%t: reversed wrapped selection [%d,%d): %v", raw, start, end, err)
		}
	}
}

func TestLayoutHiddenMarkup(t *testing.T) {
	const source = "é go *go*\r\n[go](u) \\! Z"
	rows := Layout(source, 60, false)
	if len(rows) != 2 || layoutText(rows[0]) != "é go go" || layoutText(rows[1]) != "go ! Z" || rows[0].Cells[5].Style != "em" || rows[1].Cells[0].Style != "link" {
		t.Fatalf("unexpected rendering: %v", rows)
	}
	for _, tc := range []struct {
		r1, c1, r2, c2, start int
		quote                 string
	}{
		{0, 5, 0, 6, 7, "go"},
		{1, 0, 0, 3, 4, "o *go*\r\n[g"},
		{1, 1, 1, 5, 14, "o](u) \\! Z"},
	} {
		start, end, err := rows.Range(tc.r1, tc.c1, tc.r2, tc.c2)
		if err != nil || start != tc.start || source[start:end] != tc.quote {
			t.Errorf("want %+v, got [%d,%d), err %v", tc, start, end, err)
		}
	}
	if _, _, err := rows.Range(1, 3, 1, 5); err == nil {
		t.Error("accepted transformed escape as an endpoint")
	}
	raw := Layout(source, 60, true)
	start, end, err := raw.Range(1, 3, 1, 9)
	if err != nil || source[start:end] != "](u) \\!" {
		t.Errorf("raw syntax selection [%d,%d): %v", start, end, err)
	}
}

func TestLayoutStylesAndDecorations(t *testing.T) {
	const source = "# Read **this**\n\n> 3. `é`\n> 4. *two*\n\n| a | b |\n|---|---|\n| a | b |\n\n```\nx\n\ny\n```"
	rows := Layout(source, 60, false)
	want := []string{"Read this", "━━━━━━━━━", "│ 3. é", "│ 4. two", "a │ b", "──┼──", "a │ b", "╭─ Code", "│ x", "│ ", "│ y"}
	if len(rows) != len(want) {
		t.Fatalf("unexpected rows: %v", rows)
	}
	for i, line := range want {
		if got := layoutText(rows[i]); got != line {
			t.Errorf("row %d: got %q, want %q", i, got, line)
		}
	}
	if rows[0].Cells[0].Style != "h1" || rows[0].Cells[5].Style != "strong" || rows[2].Cells[5].Style != "code" || rows[4].Cells[0].Style != "th" || rows[10].Cells[2].Style != "pre" {
		t.Errorf("missing styles: %v", rows)
	}
	for _, point := range [][2]int{{1, 0}, {2, 0}, {2, 2}, {5, 0}, {6, 1}, {7, 0}, {9, 0}, {-1, 0}, {0, -1}, {11, 0}, {10, 3}} {
		if _, _, err := rows.Range(0, 2, point[0], point[1]); err == nil {
			t.Errorf("accepted unsupported endpoint %v", point)
		}
	}
	start, end, err := rows.Range(6, 0, 6, len(rows[6].Cells)-1)
	if err != nil || source[start:end] != "a | b" || start != strings.LastIndex(source, "a | b") {
		t.Errorf("repeated table row [%d,%d): %v", start, end, err)
	}
}

func TestLayoutSparseTableSeparators(t *testing.T) {
	const source = "a|b|c|d\n---|---|---|---\nx\ny |   | z\n| | q |\nend"
	rows := Layout(source, 15, false)
	want := []string{"a   │ b │ c │ d", "────┼───┼───┼──", "x   │ · │ · │ ·", "y   │ · │ z │ ·", "·   │ q │ · │ ·", "end │ · │ · │ ·"}
	if len(rows) != len(want) {
		t.Fatalf("unexpected wrapped rows: %v", rows)
	}
	for i, line := range want {
		if got := layoutText(rows[i]); got != line {
			t.Errorf("row %d: got %q, want %q", i, got, line)
		}
	}
	start, end, err := rows.Range(3, 0, 4, 1)
	if err != nil || source[start:end] != "y |   | z\n| | q" {
		t.Errorf("selection across empty columns [%d,%d): %v", start, end, err)
	}
}

func TestLayoutTransformedGrapheme(t *testing.T) {
	for _, source := range []string{"e&#x301;z", "*e*\u0301z"} {
		rows := Layout(source, 1, false)
		if len(rows) != 2 || len(rows[0].Cells) != 1 || rows[0].Cells[0].Text != "e\u0301" {
			t.Fatalf("%q: grapheme split across runs: %v", source, rows)
		}
		if _, _, err := rows.Range(0, 0, 1, 0); err == nil {
			t.Errorf("%q: accepted a partly mapped grapheme", source)
		}
		start, end, err := rows.Range(1, 0, 1, 0)
		if err != nil || start != len(source)-1 || end != len(source) {
			t.Errorf("%q: lost mapping after transformation: %v", source, rows)
		}
	}
}

func TestLayoutTerminalSafety(t *testing.T) {
	const controls = "\x1b]52;c;abc\a\x7f\u009b2J\u202e\u2066\u2028\u2029\x00"
	unsafe := func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029'
	}
	if got := Safe("👩‍💻\n\r\t" + controls); strings.IndexFunc(got, unsafe) >= 0 || !strings.HasPrefix(got, "👩‍💻") {
		t.Errorf("unsafe single-line text: %q", got)
	}
	for _, raw := range []bool{false, true} {
		rows := Layout("a"+controls+"&#27;[31m\n\n<script>hidden()</script>", 60, raw)
		for _, row := range rows {
			line := layoutText(row)
			if strings.IndexFunc(line, unsafe) >= 0 || !raw && strings.Contains(line, "hidden") {
				t.Errorf("raw=%t: unsafe row %q", raw, line)
			}
		}
		if _, _, err := rows.Range(0, 0, 0, 1); err == nil {
			t.Errorf("raw=%t: accepted replacement for ESC as an endpoint", raw)
		}
	}
}

func TestLayoutNarrowViewport(t *testing.T) {
	for _, raw := range []bool{false, true} {
		if rows := Layout("", 0, raw); len(rows) != 1 || len(rows[0].Cells) != 0 {
			t.Errorf("raw=%t: empty document rows %v", raw, rows)
		}
		rows := Layout("界\tz", 1, raw)
		if len(rows) != 3 || rows[0].Cells[0].Width != 1 || rows[1].Cells[0].Width != 1 || rows[2].Cells[0].Start != 4 {
			t.Fatalf("raw=%t: narrow rows %v", raw, rows)
		}
		if _, _, err := rows.Range(0, 0, 0, 0); err == nil {
			t.Errorf("raw=%t: accepted clipped glyph as an endpoint", raw)
		}
	}
}

// Verify both the visual budget and the source-order invariant used to
// binary-search for a cursor after reflow, including decoration-only rows.
func checkLayout(t *testing.T, rows Rows, source string, width int) {
	t.Helper()
	through := 0
	for r, row := range rows {
		used := 0
		for c, ch := range row.Cells {
			if ch.Width <= 0 || ch.Width != uniseg.StringWidth(ch.Text) || ch.Text != Safe(ch.Text) {
				t.Fatalf("row %d, cell %d: invalid terminal cell %+v", r, c, ch)
			}
			used += ch.Width
			if ch.Start < 0 {
				if ch.End != -1 {
					t.Fatalf("partly mapped stop: %+v", ch)
				}
				continue
			}
			if ch.Start < through || ch.End <= ch.Start || ch.End > len(source) || ch.Style == "marker" {
				t.Fatalf("row %d after byte %d: invalid interval %+v", r, through, ch)
			}
			s := source[ch.Start:ch.End]
			if s != ch.Text && !(s == "\t" && ch.Text == strings.Repeat(" ", ch.Width)) {
				t.Fatalf("cell %+v mapped to %q", ch, s)
			}
			through = ch.End
		}
		if used > width || through != row.through {
			t.Fatalf("row %d: width %d (limit %d), through %d (want %d)", r, used, width, row.through, through)
		}
	}
}

func TestLayoutRepeatedWrappedSelection(t *testing.T) {
	const source = "Café one database per worker; one database per worker."
	for _, compact := range []bool{true, false} {
		for _, width := range []int{9, 17, 38, 80} {
			rows := layoutPage("", source, width, false, compact, nil)
			checkLayout(t, rows, source, width)
			var stops [][2]int
			var joined strings.Builder
			for r, row := range rows {
				joined.WriteString(layoutText(row))
				for c, ch := range row.Cells {
					if ch.Start < 0 {
						t.Fatalf("width %d: unmapped prose stop %+v", width, ch)
					}
					stops = append(stops, [2]int{r, c})
				}
			}
			if joined.String() != source {
				t.Fatalf("width %d lost prose: %q", width, joined.String())
			}
			first, last := stops[30], stops[52]
			if width < 40 && first[0] == last[0] {
				t.Fatalf("width %d: expected a wrap within the second phrase", width)
			}
			start, end, err := rows.Range(last[0], last[1], first[0], first[1])
			if err != nil || start != 31 || source[start:end] != "one database per worker" {
				t.Fatalf("width %d: reversed second phrase [%d,%d): %v", width, start, end, err)
			}
		}
	}
}

func TestLayoutWordsAcrossStyles(t *testing.T) {
	const source = "Look da**ta**base\r\n界e\u0301\t*go*"
	rows := Layout(source, 9, false)
	checkLayout(t, rows, source, 9)
	if len(rows) != 3 || layoutText(rows[0]) != "Look " || layoutText(rows[1]) != "database" || rows[1].Cells[2].Style != "strong" {
		t.Fatalf("split styled word: %v", rows)
	}
	start, end, err := rows.Range(2, 4, 0, 4)
	if err != nil || source[start:end] != " da**ta**base\r\n界e\u0301\t*go" {
		t.Fatalf("wrap, markup, tab and CRLF selection [%d,%d): %v", start, end, err)
	}

	// A long unbroken identifier must never split, duplicate or omit a stop.
	long := "id " + strings.Repeat("界e\u0301👩‍💻", 2048)
	rows = Layout(long, 11, false)
	checkLayout(t, rows, long, 11)
	var joined strings.Builder
	for _, row := range rows {
		for _, ch := range row.Cells {
			switch ch.Text {
			case "i", "d", " ", "界", "e\u0301", "👩‍💻":
			default:
				t.Fatalf("split grapheme %q", ch.Text)
			}
			joined.WriteString(ch.Text)
		}
	}
	if joined.String() != long {
		t.Error("identifier changed at a wrap")
	}
}

func TestLayoutSectionSpacingAndNesting(t *testing.T) {
	const source = "# A\n## B\n### C\n#### D\n##### E\n###### F\n\nFirst\nline\n\nSecond\n\n> - parent\n>   - nested words continue"
	for _, compact := range []bool{true, false} {
		rows := layoutPage("", source, 17, false, compact, nil)
		checkLayout(t, rows, source, 17)
		index := 0
		for i, style := range []string{"h1", "h2", "h3", "h4", "h5", "h6"} {
			label := []string{"A", "▌ B", "◆ C", "  ▸ D", "    ▸ E", "      ▸ F"}[i]
			if layoutText(rows[index]) != label || rows[index].Cells[len(rows[index].Cells)-1].Style != style {
				t.Fatalf("missing %s level cue on row %d: %v", style, index, rows[index])
			}
			index++
			if i == 0 {
				if layoutText(rows[index]) != "━" {
					t.Fatal("title lacks its rule")
				}
				index++
			}
			if !compact {
				if len(rows[index].Cells) != 0 || rows[index].origin != -1 {
					t.Fatalf("missing unmapped gap after %s: %v", style, rows[index])
				}
				index++
			}
		}
		want := "First\nline\nSecond\n│ • parent\n│   • nested \n│     words \n│     continue"
		if !compact {
			want = strings.ReplaceAll(want, "\nSecond\n", "\n\nSecond\n\n")
		}
		var lines []string
		for _, row := range rows[index:] {
			lines = append(lines, layoutText(row))
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Fatalf("compact=%t: got %q, want %q", compact, got, want)
		}
	}
}

func TestLayoutSectionLabelAndQuote(t *testing.T) {
	const source = "## Claim #42\n\n> a [link](hidden) wraps here"
	rows := Layout(source, 11, false)
	checkLayout(t, rows, source, 11)
	if layoutText(rows[0]) != "▌ Claim #42" {
		t.Fatalf("heading: %q", layoutText(rows[0]))
	}
	start, end, err := rows.Range(0, 2, 0, 10)
	if err != nil || source[start:end] != "Claim #42" {
		t.Fatalf("literal # in heading: [%d,%d) %v", start, end, err)
	}
	for _, row := range rows[1:] {
		if !strings.HasPrefix(layoutText(row), "│ ") || row.Cells[2].Style != "quote" {
			t.Fatalf("lost quotation across a wrap: %v", row)
		}
	}
	if len(rows) < 3 || rows[1].Cells[4].Style != "link" {
		t.Fatalf("lost link in wrapped quote: %v", rows)
	}
}

func TestLayoutCodeTokens(t *testing.T) {
	for _, tc := range []struct{ language, code, style string }{
		{"python", "def demo():", "keyword"},
		{"typescript", "interface Sample", "keyword"},
		{"javascript", "// example", "comment"},
		{"json", "42", "number"},
		{"shell", "echo test", "keyword"},
		{"sql", "'query'", "string"},
		{"yaml", "ready: true", "keyword"},
		{"unknown", "return false", "pre"},
		{"go", strings.Repeat("return ", 2049), "pre"},
	} {
		source := "```" + tc.language + "\n" + tc.code + "\n```"
		rows := Layout(source, 24, false)
		checkLayout(t, rows, source, 24)
		if layoutText(rows[0]) != "╭─ "+tc.language || rows[1].Cells[2].Style != tc.style {
			t.Errorf("%s panel: %v", tc.language, rows[:2])
		}
	}

	const source = "```go\r\n\treturn false\r\n\treturn false\r\n\r\n// 界e\u0301 👩‍💻\r\n```"
	for _, width := range []int{7, 23} {
		rows := Layout(source, width, false)
		checkLayout(t, rows, source, width)
		start := strings.LastIndex(source, "return false")
		end := strings.Index(source, "\r\n```")
		var first, last point
		for r, row := range rows {
			for c, ch := range row.Cells {
				if ch.Start == start {
					first = point{r, c}
				}
				if ch.End == end {
					last = point{r, c}
				}
			}
		}
		a, b, err := rows.Range(first.row, first.col, last.row, last.col)
		if err != nil || a != start || b != end || cell(rows, first).Style != "keyword" || cell(rows, last).Style != "comment" {
			t.Fatalf("width %d: styled second occurrence [%d,%d) want [%d,%d), %v", width, a, b, start, end, err)
		}
	}
}

func TestLayoutDiagramDrawingAndFallback(t *testing.T) {
	const source = "```mermaid\r\nflowchart LR\r\n%% comment\r\nA[Ready] --> B[Done]\r\n```\r\n\r\nAfter"
	for _, width := range []int{6, 74} {
		rows := Layout(source, width, false)
		checkLayout(t, rows, source, width)
		var visible strings.Builder
		for _, row := range rows[:len(rows)-1] {
			visible.WriteString(strings.TrimPrefix(layoutText(row), "│ "))
			if width == 74 {
				if !row.drawing || !row.panel || row.media.start != 0 || row.media.end < strings.Index(source, "Done") {
					t.Fatalf("lost drawing navigation: %v", row)
				}
				for _, ch := range row.Cells {
					if ch.Start >= 0 {
						t.Fatalf("drawing supplied an endpoint: %+v", ch)
					}
				}
			}
		}
		text := visible.String()
		if layoutText(rows[len(rows)-1]) != "After" || strings.Count(text, "Ready") != 1 || strings.Count(text, "Done") != 1 {
			t.Fatalf("width %d: incomplete or duplicate drawing: %q", width, text)
		}
		if width == 74 {
			if !strings.Contains(text, "Flowchart · t source") || strings.Contains(text, "comment") {
				t.Fatalf("drawing: %q", text)
			}
		} else if !strings.Contains(text, "cannot fit") || !strings.Contains(text, "%% comment") {
			t.Fatalf("narrow fallback: %q", text)
		}
	}
}

func TestLayoutDiagramBudgetPreservesSource(t *testing.T) {
	const source = "```mermaid\nflowchart LR\nA --> B\n```\n\nAfter"
	doc := markdown.Terminal([]byte(source), nil)
	p := pageLayout{doc: &doc, width: 74, compact: true, drawn: maxDrawingCells - 1}
	rows := p.renderFragment(doc.HTML)
	checkLayout(t, rows, source, p.width)
	if !strings.Contains(layoutText(rows[0]), "preview limit") || rows[0].drawing || layoutText(rows[len(rows)-1]) != "After" {
		t.Fatalf("expected a complete source fallback followed by prose: %v", rows)
	}
	a, b, err := rows.Range(1, 2, 2, len(rows[2].Cells)-1)
	if err != nil || source[a:b] != "flowchart LR\nA --> B" {
		t.Fatalf("diagram source after limit [%d,%d): %v", a, b, err)
	}
}

func TestLayoutDiagramLimitReportedOnce(t *testing.T) {
	const empty = "~~~mermaid\n~~~\n"
	const full = "~~~mermaid\nflowchart LR\nA --> B\n~~~\n"
	for _, tc := range []struct {
		name, prefix string
		drawn        int
	}{
		{"attempts", strings.Repeat(empty, 77), 0},
		{"cells", full, maxDrawingCells - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.prefix + full + "~~~go\nreturn\n~~~\n\nAfter"
			doc := markdown.Terminal([]byte(source), nil)
			p := pageLayout{doc: &doc, width: 80, compact: true, drawn: tc.drawn}
			rows := p.renderFragment(doc.HTML)
			checkLayout(t, rows, source, p.width)
			var warnings, labels int
			for _, row := range rows {
				if strings.Contains(layoutText(row), "preview limit") {
					warnings++
				}
				if warnings > 0 && len(row.Cells) > 0 && row.Cells[0].Style == "label" {
					labels++
				}
			}
			if warnings != 1 || labels != 2 { // One warning and the ordinary Go caption.
				t.Errorf("got %d limit explanations and %d captions from first overflow", warnings, labels)
			}
			i := len(rows) - 5
			a, b, err := rows.Range(i, 2, i+1, len(rows[i+1].Cells)-1)
			if err != nil || a != strings.LastIndex(source, "flowchart LR") || source[a:b] != "flowchart LR\nA --> B" {
				t.Fatalf("missing final diagram source [%d,%d): %v", a, b, err)
			}
			if !strings.Contains(layoutText(rows[i+2]), "go") || layoutText(rows[i+3]) != "│ return" || layoutText(rows[i+4]) != "After" {
				t.Fatal("lost code or prose after diagram limit")
			}
		})
	}
}

func TestLayoutLiteralCodeAndRaw(t *testing.T) {
	const source = "```\r\n  a bcdefghij\r\n\r\n\tz\r\n```\r\n"
	for _, raw := range []bool{true, false} {
		for _, compact := range []bool{true, false} {
			rows := layoutPage("", source, 7, raw, compact, nil)
			checkLayout(t, rows, source, 7)
			want := []string{"╭─ Code", "│   a b", "│ cdefg", "│ hij", "│ ", "│     z"}
			if raw {
				want = []string{"```", "  a bcd", "efghij", "", "    z", "```"}
			}
			if len(rows) != len(want) {
				t.Fatalf("raw=%t: unexpected line count: %v", raw, rows)
			}
			for i, row := range rows {
				if got := layoutText(row); got != want[i] {
					t.Fatalf("raw=%t row %d: got %q, want %q", raw, i, got, want[i])
				}
				if row.panel == raw {
					t.Fatalf("raw=%t: incorrect panel at row %d", raw, i)
				}
				for c, ch := range row.Cells {
					style := "pre"
					switch {
					case raw:
						style = "plain"
					case i == 0:
						style = "label"
					case c < 2:
						style = "edge"
					}
					if ch.Style != style {
						t.Fatalf("raw=%t: incorrect style %+v", raw, ch)
					}
				}
			}
		}
	}
}

func TestLayoutDiagramSource(t *testing.T) {
	for _, example := range []struct{ header, kind string }{
		{"graph LR", "Flowchart"},
		{"flowchart TD", "Flowchart"},
		{"sequenceDiagram", "Sequence diagram"},
		{"stateDiagram-v2", "State diagram"},
		{"erDiagram", "Entity-relationship diagram"},
		{"unknownDiagram", "Mermaid"},
	} {
		// A malformed tail must not hide even part of the example. A
		// similar declaration in a non-Mermaid block stays plain code.
		source := "~~~mermaid\r\n%% comment\r\n" + example.header + "\r\n\tA -->\r\n~~~\r\n\r\n```\r\nsequenceDiagram\r\n```"
		rows := Layout(source, 74, false)
		checkLayout(t, rows, source, 74)
		var lines []string
		for _, row := range rows {
			lines = append(lines, layoutText(row))
		}
		want := example.kind + " · source (unsupported or too large)\n│ %% comment\n│ " + example.header + "\n│     A -->\n╭─ Code\n│ sequenceDiagram"
		if strings.Join(lines, "\n") != want {
			t.Fatalf("%s: expected %q, got %q", example.header, want, lines)
		}
		if _, _, err := rows.Range(0, 0, 1, 0); err == nil {
			t.Fatal("accepted a diagram caption as a selection endpoint")
		}
		start, end, err := rows.Range(2, 2, 3, len(rows[3].Cells)-1)
		if err != nil || source[start:end] != example.header+"\r\n\tA -->" {
			t.Fatalf("diagram range [%d,%d): %v", start, end, err)
		}
	}
}

func TestLayoutIllustratedDesign(t *testing.T) {
	const controls = "\x1b]0;bad\a\u009b2J\u202e"
	const source = "![Search **panel**](mock.png) ![](https://invalid.example/private.png)\n\n" +
		"> - ~~~mermaid\n>   sequenceDiagram\n>   A->>B: " + controls + "retry\n>   ~~~\n\n" +
		"| View | State |\n| --- | --- |\n| ![\u009b2J\u202eAccount](local.svg) | Ready |"
	for _, width := range []int{1, 8, 19, 76} {
		for _, compact := range []bool{false, true} {
			checkLayout(t, layoutPage("", source, width, false, compact, nil), source, width)
		}
		checkLayout(t, Layout(source, width, true), source, width)
	}
	rows := Layout(source, 76, false)
	if got := strings.TrimSpace(layoutText(rows[0])); got != "[Image] Search panel [Image] No description" {
		t.Fatalf("missing image fallback or exposed destination: %q", got)
	}
	if _, _, err := rows.Range(0, 0, 0, 8); err == nil {
		t.Fatal("image cue supplied a selection endpoint")
	}
	start, end, err := rows.Range(0, 8, 0, 19)
	if err != nil || start != 2 || source[start:end] != "Search **panel" {
		t.Fatalf("image description range [%d,%d): %v", start, end, err)
	}
	for _, r := range []int{1, 2, len(rows) - 1} {
		if !strings.Contains(layoutText(rows[r]), "Preview: ") || rows[r].media.end <= rows[r].media.start {
			t.Errorf("missing image status or navigation on row %d: %q", r, layoutText(rows[r]))
		}
	}
	if got := layoutText(rows[len(rows)-2]); !strings.Contains(got, "[Image]") || !strings.Contains(got, "Account") || !strings.Contains(got, "Ready") {
		t.Fatalf("lost table content around an image: %q", got)
	}
}

func TestLayoutAlignedAndStackedTable(t *testing.T) {
	const source = "| Name | Quantity | Note |\r\n|---|---|---|\r\n| 界 |  | e\u0301 |\r\n| A | longer | X |\r\n| A | longer | X |"
	for _, width := range []int{22, 18, 8, 2} {
		rows := layoutPage("", source, width, false, false, nil)
		checkLayout(t, rows, source, width)
		var lines []string
		var a, last [2]int
		for r, row := range rows {
			lines = append(lines, layoutText(row))
			for c, ch := range row.Cells {
				if ch.Start < 0 {
					if _, _, err := rows.Range(r, c, r, c); err == nil {
						t.Fatalf("accepted table decoration %+v", ch)
					}
				} else if ch.Text == "A" {
					a = [2]int{r, c}
				} else if ch.Text == "r" {
					last = [2]int{r, c}
				}
			}
		}
		if width == 22 && (lines[2] != "界   │ ·        │ e\u0301" || lines[3] != "A    │ longer   │ X") {
			t.Fatalf("misaligned table: %q", lines)
		}
		if width == 18 {
			text := strings.Join(lines, "\n")
			for _, part := range []string{"Columns\n1  Name\n2  Quantity", "Row 1\n1 Name      界\n2 Quantity  —\n3 Note      e\u0301", "Row 3\n1 Name      A\n2 Quantity  longer"} {
				if !strings.Contains(text, part) {
					t.Fatalf("missing %q from %q", part, text)
				}
			}
		}
		start, end, err := rows.Range(a[0], a[1], last[0], last[1])
		if err != nil || start != strings.LastIndex(source, "A | longer") || source[start:end] != "A | longer" {
			t.Fatalf("width %d: second row [%d,%d): %v", width, start, end, err)
		}
	}
}

func TestLayoutLargeColumnAndHostileContent(t *testing.T) {
	const width = 4096
	header := strings.Repeat("a", width-4)
	source := header + "|B\n---|---\n" + strings.Repeat("x|y\n", 512)
	rows := Layout(source, width, false)
	checkLayout(t, rows, source, width)
	if len(rows) != 514 {
		t.Fatalf("miswrapped sparse table: %d rows", len(rows))
	}
	for _, row := range rows[2:] {
		if len(row.Cells) > 6 || row.Cells[0].Text != "x" || row.Cells[len(row.Cells)-1].Text != "y" {
			t.Fatalf("alignment padding required extra cursor stops: %d", len(row.Cells))
		}
	}

	const controls = "\x1b]52;c;abc\a\u009b2J\u202e"
	body := "## " + controls + "title\n\n|A|B|\n|---|---|\n|" + controls + "|**ok**|\n\n<script>inert</script>"
	for _, w := range []int{1, 8, 72} {
		checkLayout(t, layoutPage("", body, w, false, false, nil), body, w)
		reply := layoutHTML(markdown.Comment([]byte(body)), w, controls)
		checkLayout(t, reply, "", w) // comment text and attribution must stay unmapped
	}
}
