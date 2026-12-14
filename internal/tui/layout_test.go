package tui

import (
	"strings"
	"testing"
	"unicode"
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
	want := []string{"Read this", "│ 3. é", "│ 4. two", "a │ b", "a │ b", "x", "", "y"}
	if len(rows) != len(want) {
		t.Fatalf("unexpected rows: %v", rows)
	}
	for i, line := range want {
		if got := layoutText(rows[i]); got != line {
			t.Errorf("row %d: got %q, want %q", i, got, line)
		}
	}
	if rows[0].Cells[0].Style != "heading" || rows[0].Cells[5].Style != "strong" || rows[1].Cells[5].Style != "code" || rows[7].Cells[0].Style != "code" {
		t.Errorf("missing styles: %v", rows)
	}
	for _, point := range [][2]int{{1, 0}, {1, 2}, {4, 2}, {6, 0}, {-1, 0}, {0, -1}, {8, 0}, {7, 1}} {
		if _, _, err := rows.Range(0, 0, point[0], point[1]); err == nil {
			t.Errorf("accepted unsupported endpoint %v", point)
		}
	}
	start, end, err := rows.Range(4, 0, 4, 4)
	if err != nil || source[start:end] != "a | b" || start != strings.LastIndex(source, "a | b") {
		t.Errorf("repeated table row [%d,%d): %v", start, end, err)
	}
}

func TestLayoutSparseTableSeparators(t *testing.T) {
	const source = "a|b|c|d\n---|---|---|---\nx\ny |   | z\n| | q |\nend"
	rows := Layout(source, 14, false)
	want := []string{"a │ b │ c │ d", "x", "y │  │ z", " │ q", "end"}
	if len(rows) != len(want) {
		t.Fatalf("unexpected wrapped rows: %v", rows)
	}
	for i, line := range want {
		if got := layoutText(rows[i]); got != line {
			t.Errorf("row %d: got %q, want %q", i, got, line)
		}
	}
	start, end, err := rows.Range(2, 0, 3, 3)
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
