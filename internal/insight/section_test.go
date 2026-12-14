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
