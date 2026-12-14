package insight_test

import (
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
