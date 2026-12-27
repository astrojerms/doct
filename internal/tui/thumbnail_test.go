package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
	tea "github.com/charmbracelet/bubbletea"
)

func panelModel(t *testing.T, source string) *model {
	t.Helper()
	data, err := os.ReadFile("../../docs/examples/img/queue.svg")
	if err != nil {
		t.Fatal(err)
	}
	return thumbnailModel(t, source, data)
}

func thumbnailModel(t *testing.T, source string, data []byte) *model {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "")
	t.Setenv("NO_COLOR", "")
	t.Setenv("LC_ALL", "C.UTF-8")
	img, err := asset.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	m := newModel(t.Context(), localModel(t, source).target, "Ada")
	m.reader.Theme = "dark"
	m.images = asset.Set{"panel.svg": img}
	deliver(t, m, connectionMsg{true})
	return m
}

func previewText(rows Rows) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(layoutText(row))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestThumbnailToggleKeepsSourceAndSelection(t *testing.T) {
	const source = "Café\r\n\r\n![Job 42](panel.svg)\r\n\r\nJob 42 again."
	m := panelModel(t, source)
	if got := previewText(m.rows); !strings.Contains(got, "Running") || !strings.Contains(got, "Preview: local snapshot") {
		t.Fatal(got)
	}
	for r, row := range m.rows {
		if line := layoutText(row); strings.Contains(line, "Running") || strings.Contains(line, "Preview:") {
			for c := range row.Cells {
				if _, _, err := m.rows.Range(r, c, r, c); err == nil {
					t.Fatalf("generated cell became selectable: %q", line)
				}
			}
		}
	}
	start := strings.Index(source, "Job")
	mark, ok := m.atByte(start)
	if !ok || cell(m.rows, mark).Start != start {
		t.Fatal("missing mapped description")
	}
	m.mark = &mark
	m.cursor, _ = m.atByte(strings.LastIndex(source, "42") + 1)
	for _, step := range []struct {
		command, status string
		shown           bool
	}{
		{"image previews", "hidden", false},
		{"image previews", "local snapshot", true},
		{"Theme: system", "choose light or dark", false},
		{"Theme: light", "local snapshot", true},
	} {
		enterField(t, m, ":"+step.command)
		got := previewText(m.rows)
		if !strings.Contains(got, "Preview: "+step.status) || strings.Contains(got, "Running") != step.shown {
			t.Fatalf("%s:\n%s", step.command, got)
		}
	}
	deliver(t, m, runes("cUnsent"))
	deliver(t, m, tea.WindowSizeMsg{Width: 38, Height: 18})
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 44})
	if d := m.draft; d == nil || d.stale || d.Body != "Unsent" || d.Start == nil || *d.Start != start || d.Quote != "Job 42](panel.svg)\r\n\r\nJob 42" {
		t.Fatalf("lost draft or inserted generated text into quote: %+v", d)
	}
}

func TestThumbnailMultilineDescription(t *testing.T) {
	const source = "![Job 42\nis running](panel.svg)\n\nAfter"
	m := panelModel(t, source)
	for _, hidden := range []bool{false, true} {
		m.hidePreviews = hidden
		rows := layoutPage(m.view.Path, source, 70, false, true, m.previews())
		got := previewText(rows)
		if !strings.HasPrefix(got, "[Image] Job 42\nis running\nPreview: ") || strings.Contains(got, "Running") == hidden || !strings.HasSuffix(got, "After\n") {
			t.Errorf("hidden=%t: interrupted description or misplaced preview:\n%s", hidden, got)
			continue
		}
		start, end, err := rows.Range(0, 8, 1, len(rows[1].Cells)-1)
		if err != nil || source[start:end] != "Job 42\nis running" {
			t.Errorf("description range [%d,%d): %v", start, end, err)
		}
	}
}

func TestThumbnailDescriptionEndsOnBreak(t *testing.T) {
	const source = "![First](other.svg) ![**Job** 42  \nis running\n](https://example.org)\n\nAfter"
	got := previewText(Layout(source, 70, false))
	if got != "[Image] First [Image] Job 42\nis running\nImage 1 · Preview: needs --asset\nImage 2 · Preview: not a local image\nAfter\n" {
		t.Fatalf("expected both statuses after the complete description and before the next paragraph:\n%s", got)
	}
}

func TestThumbnailCaptionBudget(t *testing.T) {
	const limit = 4096
	source := strings.Repeat("![](a)\n\n", limit+3) + "![Still **visible**](a)\n\nAfter"
	rows := Layout(source, 70, false)
	got := previewText(rows)
	if n := strings.Count(got, "Preview limit"); n != 1 {
		t.Errorf("got %d limit explanations, want one for all remaining images", n)
	}
	if !strings.HasSuffix(got, "[Image] Still visible\nAfter\n") {
		t.Fatal("expected the remaining description and following prose without another explanation")
	}
	r := len(rows) - 2
	start, end, err := rows.Range(r, 8, r, len(rows[r].Cells)-1)
	if err != nil || source[start:end] != "Still **visible" {
		t.Fatalf("over-budget description range [%d,%d): %v", start, end, err)
	}
}

func TestThumbnailFallbacks(t *testing.T) {
	const source = "![Job 42](panel.svg)"
	m := panelModel(t, source)
	for _, tc := range []struct{ key, value, want string }{
		{"NO_COLOR", "1", "needs 256 colors"},
		{"TERM", "dumb", "needs 256 colors"},
		{"TERM", "xterm", "needs 256 colors"},
		{"LC_ALL", "C", "needs UTF-8"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			got := previewText(layoutPage(m.view.Path, source, 70, false, false, m.previews()))
			if !strings.Contains(got, "Job 42") || !strings.Contains(got, "Preview: "+tc.want) || strings.Contains(got, "Running") {
				t.Fatal(got)
			}
		})
	}
	remote := newModel(t.Context(), "https://localhost", "Ada")
	got := previewText(layoutPage(remote.view.Path, source, 70, false, false, remote.previews()))
	if !strings.Contains(got, "Job 42") || !strings.Contains(got, "Preview: unavailable over URL") {
		t.Fatal(got)
	}
}

func TestThumbnailUnsupportedDrawingPreservesDescription(t *testing.T) {
	m := thumbnailModel(t, "![Triangle](panel.svg)", []byte(`<svg width="100" height="50"><polygon points="10,10 20,10 15,20" fill="#f00"/></svg>`))
	got := previewText(m.rows)
	if !strings.Contains(got, "Triangle") || !strings.Contains(got, "Preview: unsupported") || strings.Contains(got, "local snapshot") {
		t.Fatal(got)
	}
}

func TestThumbnailPageBudgetCountsRepeatedPlacements(t *testing.T) {
	const ref = "![Job 42](panel.svg)\n\n"
	const tail = "Still here"
	m := panelModel(t, strings.Repeat(ref, 48)+tail)
	got := previewText(m.rows)
	if !strings.Contains(got, "Running") || !strings.Contains(got, "Preview: page limit reached") || !strings.HasSuffix(got, tail+"\n") {
		t.Fatal("expected rendered and budget-limited placements followed by intact prose")
	}
	point, found := m.atByte(len(m.view.Markdown) - len(tail))
	if !found || cell(m.rows, point).Text != "S" {
		t.Fatal("following paragraph is no longer selectable")
	}
	enterField(t, m, ":image previews")
	enterField(t, m, ":image previews")
	if previewText(m.rows) != got {
		t.Fatal("page budget changed after hiding and restoring cached thumbnails")
	}
}

func TestThumbnailHiddenRegionKeepsLaunchEvidence(t *testing.T) {
	m := panelModel(t, "![Job 42](panel.svg)")
	enterField(t, m, ":image previews")
	enterField(t, m, "YR7000,3000,3000,3000")
	deliver(t, m, runes("Timer"))
	deliver(t, m, tea.WindowSizeMsg{Width: 38, Height: 16})
	deliver(t, m, tea.WindowSizeMsg{Width: 128, Height: 44})
	d := m.draft
	if d == nil || d.stale || d.Target.Kind != "region" || d.Body != "Timer" || d.Target.Image.SHA256 != m.images["panel.svg"].SHA256() {
		t.Fatalf("lost region evidence: %+v", d)
	}
	r := d.Target.Rect
	if r.X != 7000 || r.Y != 3000 || r.Width != 3000 || r.Height != 3000 {
		t.Fatalf("thumbnail geometry affected region: %+v", r)
	}
}

func TestThumbnailOnlyFromMatchingMarkdownImage(t *testing.T) {
	m := panelModel(t, "![Other](other.svg)\n\n![External](https://example.org/panel.svg)\n\n![Outside](../panel.svg)\n\n[Link](panel.svg)\n\n<img src=\"panel.svg\">\n\n`![Code](panel.svg)`")
	got := previewText(m.rows)
	for _, label := range []string{"Other", "External", "Outside", "Preview: needs --asset", "Preview: not a local image"} {
		if !strings.Contains(got, label) {
			t.Errorf("missing %q: %s", label, got)
		}
	}
	if strings.Contains(got, "Running") || strings.Contains(got, "local snapshot") {
		t.Fatalf("previewed an ungranted or non-image reference: %s", got)
	}
}
