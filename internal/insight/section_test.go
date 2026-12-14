package insight_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/insight"
)

func TestExactSections(t *testing.T) {
	const (
		lead   = "é\r\n\r\n"
		title  = "  # Title *one* ###\r\n```markdown\r\n## fenced\r\n```\r\n"
		first  = "### Repeat\r\n\r\n    # code\r\n"
		deep   = "###### Deep\r\n\r\n"
		second = "Repeat\r\n---\r\nbody  \r\n\r\n"
		last   = "End\r\n===\r\nfinal"
		source = lead + title + first + deep + second + last
	)
	want := []struct {
		heading string
		level   int
		text    string
	}{
		{"Title *one*", 1, title + first + deep + second},
		{"Repeat", 3, first + deep},
		{"Deep", 6, deep},
		{"Repeat", 2, second},
		{"End", 1, last},
	}
	got := insight.Outline(source)
	if len(got) != len(want) {
		t.Fatalf("outline: %+v", got)
	}
	shifted := insight.Outline("# Another\n" + source)
	seen := make(map[string]bool)
	for i, w := range want {
		s := got[i]
		start := strings.Index(source, w.text)
		if s.Heading != w.heading || s.Level != w.level || s.Start != start || s.End != start+len(w.text) {
			t.Errorf("section %d: %+v; want %q level %d at [%d,%d)", i, s, w.heading, w.level, start, start+len(w.text))
		}
		if s.ID == "" || seen[s.ID] || shifted[i+1].ID != s.ID {
			t.Errorf("empty, duplicate or unstable section ID: %q", s.ID)
		}
		seen[s.ID] = true
		if text, err := insight.ReadSection(source, s.ID); err != nil || text != w.text {
			t.Errorf("section %q: %q, %v; want %q", s.ID, text, err, w.text)
		}
	}
	if text, err := insight.ReadSection(source, "preamble"); err != nil || text != lead {
		t.Errorf("preamble: %q, %v", text, err)
	}
	if _, err := insight.ReadSection(source, "Repeat"); err == nil {
		t.Error("accepted an ambiguous heading instead of its ID")
	}
}

func TestSectionLineEndings(t *testing.T) {
	for _, tc := range []struct{ name, lead, title, child string }{
		{"mixed", "Intro\r~~~md\n# Example\n~~~\n", "# Real\n", ""},
		{"cr", "é\r~~~md\r# Example\r~~~\r", "  # Real\r", "Child\r---\rbody\r"},
		{"lf", "é\n~~~md\n# Example\n~~~\n", "  # Real\n", "Child\n---\nbody\n"},
		{"crlf", "é\r\n~~~md\r\n# Example\r\n~~~\r\n", "  # Real\r\n", "Child\r\n---\r\nbody\r\n"},
		{"combined", "é\r\n~~~md\r# Example\n~~~\r", "  # Real\r\n", "Child\r---\nbody"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.lead + tc.title + tc.child
			outline := insight.Outline(source)
			chunks := []string{tc.lead, tc.title}
			if tc.child != "" {
				chunks = append(chunks, tc.child)
			}
			if len(outline) != len(chunks)-1 {
				t.Fatalf("outline: %+v", outline)
			}
			for i, s := range outline {
				start := len(tc.lead)
				if i == 1 {
					start += len(tc.title)
				}
				if s.Heading != []string{"Real", "Child"}[i] || s.Level != i+1 || s.Start != start || s.End != len(source) {
					t.Errorf("heading %d: %+v", i, s)
				}
				if text, err := insight.ReadSection(source, s.ID); err != nil || text != source[start:] {
					t.Errorf("section %d: %q, %v; want %q", i, text, err, source[start:])
				}
			}
			snapshot := changes(t, view(source), "")
			if len(snapshot.Sections) != len(chunks) {
				t.Fatalf("snapshot: %+v", snapshot.Sections)
			}
			offset := 0
			for i, want := range chunks {
				s := snapshot.Sections[i]
				if s.Start != offset || s.End != offset+len(want) || s.Markdown != want {
					t.Errorf("chunk %d: %+v; want %q at %d", i, s, want, offset)
				}
				offset += len(want)
			}
		})
	}
}

func TestTabIndentedSections(t *testing.T) {
	const before = "# Before\n"
	const after = "# After\n"
	for _, tc := range []struct{ name, prefix, section, label, tail string }{
		{"quoted setext", "", "> Title\n> \t===\n", "Title", after},
		{"quoted empty ATX", "", "> \t#", "", ""},
		{"quote marker consumes one column", "", ">\t # Title\n", "Title", after},
		{"nested quotes", "", ">\t>\t# Nested\n", "Nested", after},
		{"list continuation", "", "- Title\n  \t===\n", "Title", after},
		{"list residual indent", "", "- Title\n\t ===\n", "Title", after},
		{"ordered list and quote", "", "1.\t> \t# A\tB\r\n", "A\tB", after},
		{"multiline setext", "", "> 123\tA\r> B\tC\r> \t===\r", "123\tA\nB\tC", after},
		{"quoted fence", "> \t~~~\n> \t# Hidden\n> Title\n> \t===\n> \t~~~\n", "> \t# Visible\n", "Visible", after},
		{"four residual columns", ">\t  # Code\n", "> # Visible\n", "Visible", after},
		{"overindented underline", "> Text\n> \t  ===\n", "> # Visible\n", "Visible", after},
		{"one column tab", "", " > \tTitle\n > \t===\n", "Title", after},
		{"tab at column four", "> > \t# Code\n", "> > # Visible\n", "Visible", after},
		{"list fence", "- ~~~\n  \t# Hidden\n\t~~~\n", "  \t# Visible\n", "Visible", after},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chunks := []string{before + tc.prefix, tc.section}
			if tc.tail != "" {
				chunks = append(chunks, tc.tail)
			}
			source := strings.Join(chunks, "")
			outline := insight.Outline(source)
			snapshot := changes(t, view(source), "")
			if len(outline) != len(chunks) || len(snapshot.Sections) != len(chunks) {
				t.Fatalf("outline: %+v; snapshot: %+v", outline, snapshot.Sections)
			}
			offset := 0
			for i, want := range chunks {
				s := outline[i]
				if s.Heading != []string{"Before", tc.label, "After"}[i] || s.Level != 1 || s.Start != offset || s.End != offset+len(want) {
					t.Errorf("heading %d: %+v", i, s)
				}
				if got, err := insight.ReadSection(source, s.ID); err != nil || got != want {
					t.Errorf("section %d: %q, %v; want %q", i, got, err, want)
				}
				if c := snapshot.Sections[i]; c.Start != offset || c.End != offset+len(want) || c.Markdown != want {
					t.Errorf("chunk %d: %+v; want %q", i, c, want)
				}
				offset += len(want)
			}
		})
	}
}

func TestTableBeforeThematicBreak(t *testing.T) {
	for _, tc := range []struct{ name, costs, next string }{
		{"table", "## Costs\n\n| Item | Price |\n| --- | --- |\n| Plan | 5 |\n---\n", "## Next\n"},
		{"caption", "## Costs\nPrices:\n| Item | Price |\n| --- | --- |\n| Plan | 5 |\n---\n", "## Next\n"},
		{"caption and header only", "## Costs\nFor 5 users:\nItem | Price\n--- | ---\n---\n", "Next\n---\n"},
		{"adjacent prose", "## Costs\nPlans\nand prices:\nItem | Price\n--- | ---\nPlan | 5\nNote\n---\n", "Next\n---\n"},
		{"escaped pipe", "## Costs\nPrices:\n| Pattern |\n| --- |\n| `a\\|5` |\n---\n", "## Next\n"},
		{"quoted caption", ">\t## Costs\r\n>\tCoût:\r\n>\tItem | Price\r\n>\t--- | ---\r\n>\tPlan | 5\r\n>\t---\r\n", ">\tNext\r\n>\t---"},
		{"quoted tabs and CR", ">\t## Costs\r>\r>\t| Item | Price |\r>\t| --- | --- |\r>\t| Plan | 5 |\r>\t---\r", ">\t## Next\r"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.costs + tc.next
			outline := insight.Outline(source)
			if len(outline) != 2 || outline[0].Heading != "Costs" || outline[0].Level != 2 ||
				outline[0].Start != 0 || outline[0].End != len(tc.costs) ||
				outline[1].Heading != "Next" || outline[1].Level != 2 ||
				outline[1].Start != len(tc.costs) || outline[1].End != len(source) {
				t.Fatalf("outline: %+v", outline)
			}
			if text, err := insight.ReadSection(source, outline[0].ID); err != nil || text != tc.costs {
				t.Errorf("Costs: %q, %v; want %q", text, err, tc.costs)
			}
			snapshot := changes(t, view(source), "")
			if len(snapshot.Sections) != 2 || snapshot.Sections[0].Section != outline[0] ||
				snapshot.Sections[0].Markdown != tc.costs || snapshot.Sections[1].Markdown != tc.next {
				t.Fatalf("snapshot: %+v", snapshot.Sections)
			}
			edited := strings.Replace(tc.costs, "5", "12", 1)
			d := changes(t, view(edited+tc.next), snapshot.Cursor)
			if len(d.Sections) != 1 || d.Sections[0].ID != outline[0].ID || d.Sections[0].Markdown != edited ||
				d.Sections[0].End != len(edited) || len(d.RemovedSections) != 0 {
				t.Errorf("price edit: %+v; removed: %v", d.Sections, d.RemovedSections)
			}
		})
	}
}

func TestHeadingsAdjacentToTable(t *testing.T) {
	const table = "Prices:\nItem | Price\n--- | ---\nPlan | 5\n"
	for _, tc := range []struct{ name, before, next, label string }{
		{"atx", table, "## Next", "Next"},
		{"setext", table + "\n", "Next\n---", "Next"},
		{"pipe in heading", table + "\n", "Next | Step\n---", "Next | Step"},
		{"not a table", "", "Prices:\nItem | Price | Tax\n--- | ---\n---", "Prices:\nItem | Price | Tax\n--- | ---"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.before + tc.next
			got := insight.Outline(source)
			if len(got) != 1 || got[0].Heading != tc.label || got[0].Level != 2 ||
				got[0].Start != len(tc.before) || got[0].End != len(source) {
				t.Fatalf("outline: %+v", got)
			}
		})
	}
}

func TestReferenceDefinitionBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, prefix, title, label string }{
		{"definition only", "[id]: /a\n", "", ""},
		{"consecutive definitions", "[1]: /a\n[2]: /b\n", "", ""},
		{"setext", "[id]: /a\n", "Title\n", "Title"},
		{"tables disabled", strings.Repeat("|", 33) + "\n\n[id]: /a\n", "Title\n", "Title"},
		{"quoted multiline", ">\t[a\\]b]: <a b>\r\n>\t'one\r\n>\ttwo'\r\n", ">\tTitle\r\n", "Title"},
		{"multiline label and destination", "[one\ntwo]:\n/path(a) (title)\n", "First\nSecond\n", "First\nSecond"},
		{"escaped delimiters", "[a]: <b\\>c> \"a\\\"b\"\n[b]: /c\\)\n", "Title\n", "Title"},
		{"invalid title on next line", "[id]: /a\n", "\"Title\" text\n", "\"Title\" text"},
		{"invalid definition", "[id]: /a\n", "[bad]: /b extra\n", "[bad]: /b extra"},
		{"empty label", "", "[ ]: /a\n", "[ ]: /a"},
		{"nested label", "", "[[id]]: /a\n", "[[id]]: /a"},
		{"incomplete destination", "", "[id]: <a\n", "[id]: <a"},
		{"unterminated title", "", "[id]: /a \"title\n", "[id]: /a \"title"},
		{"not a prefix", "", "Before\n[id]: /a\n", "Before\n[id]: /a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bar := "---\n"
			if strings.HasPrefix(tc.title, ">") {
				bar = ">\t---\r\n"
			}
			source := tc.prefix + tc.title + bar
			got := insight.Outline(source)
			if tc.title == "" {
				if len(got) != 0 {
					t.Fatalf("definitions became headings: %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Heading != tc.label || got[0].Level != 2 ||
				got[0].Start != len(tc.prefix) || got[0].End != len(source) {
				t.Fatalf("outline: %+v", got)
			}
			if text, err := insight.ReadSection(source, got[0].ID); err != nil || text != tc.title+bar {
				t.Errorf("section: %q, %v", text, err)
			}
		})
	}
}

func BenchmarkOutlineReferenceDefinitions(b *testing.B) {
	for _, count := range []int{256, 1024, 4096} {
		var footer strings.Builder
		for i := range count {
			footer.WriteString("[" + strconv.Itoa(i) + "]: /a\n")
		}
		for _, suffix := range []string{"", "Title\n---\n"} {
			name := "footer"
			if suffix != "" {
				name = "setext"
			}
			b.Run(name+"/"+strconv.Itoa(count), func(b *testing.B) {
				source := footer.String() + suffix
				b.SetBytes(int64(len(source)))
				for b.Loop() {
					got := insight.Outline(source)
					if suffix == "" && len(got) != 0 || suffix != "" && (len(got) != 1 || got[0].Start != footer.Len()) {
						b.Fatalf("outline: %+v", got)
					}
				}
			})
		}
	}
}

func BenchmarkOutlineEscapedPipeTable(b *testing.B) {
	for _, rows := range []int{256, 1024, 4096} {
		b.Run(strconv.Itoa(rows), func(b *testing.B) {
			source := "## Patterns\n| Pattern |\n| --- |\n" + strings.Repeat("| `a\\|b` |\n", rows) + "---\n"
			b.SetBytes(int64(len(source)))
			for b.Loop() {
				got := insight.Outline(source)
				if len(got) != 1 || got[0].Heading != "Patterns" || got[0].End != len(source) {
					b.Fatalf("outline: %+v", got)
				}
			}
		})
	}
}

func TestTableWidthGuard(t *testing.T) {
	for _, pipes := range []int{32, 33} {
		table := strings.Repeat("a|", pipes) + "b\n" + strings.Repeat("---|", pipes) + "---\nx\n"
		outline := insight.Outline(table + "---\n")
		if pipes == 32 {
			if len(outline) != 0 {
				t.Errorf("bounded table became a heading: %+v", outline)
			}
		} else if len(outline) != 1 || outline[0].Level != 2 || outline[0].Heading != strings.TrimSpace(table) {
			t.Errorf("expected ordinary setext parsing for wide table: %+v", outline)
		}
	}
}

func TestContainerAndEmptyHeadings(t *testing.T) {
	const source = "> ## Quoted\n> text\n\n>\t#\n>\t#"
	sections := insight.Outline(source)
	if len(sections) != 3 {
		t.Fatalf("outline: %+v", sections)
	}
	for i, want := range []string{"> ## Quoted\n> text\n\n", ">\t#\n", ">\t#"} {
		if got, err := insight.ReadSection(source, sections[i].ID); got != want || err != nil {
			t.Errorf("section %d: %q, %v; want %q", i, got, err, want)
		}
	}
}
