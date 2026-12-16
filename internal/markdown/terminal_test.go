package markdown

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
)

func TestTerminalCodeLabelsAndEndpoints(t *testing.T) {
	const line = "\treturn false"
	const example = "// Café e\u0301\r\n" + line + "\r\n\r\n" + line + "\r\n"
	const source = "~~~Go\tignored\r\n" + example + "~~~\r\n\r\n" +
		"~~~C++\nreturn false\n~~~\n\n~~~go\"onload=bad\n</code><img>\n~~~\n\n~~~go\x1b[31m\nreturn false\n~~~\n"
	view := Terminal([]byte(source), nil)
	root := previewDOM(t, source, view.HTML)
	blocks := elements(root, "pre")
	if len(blocks) != 4 || contents(blocks[0]) != strings.ReplaceAll(example, "\r\n", "\n") || contents(blocks[2]) != "</code><img>\n" {
		t.Fatal("lost indentation, blank lines or literal example text")
	}
	for i, want := range []string{"Go", "C++", "", ""} {
		if got := attr(blocks[i], "data-language"); got != want {
			t.Errorf("language %d: got %q, want %q", i, got, want)
		}
	}
	for _, unsafe := range []string{"onload", "ignored", "\x1b", "<img"} {
		if strings.Contains(view.HTML, unsafe) {
			t.Errorf("unsafe markup or fence attribute: %q", unsafe)
		}
	}
	var starts []string
	for _, span := range elements(root, "span") {
		if attr(span, "class") == "tok-keyword" && contents(span) == "return" {
			starts = append(starts, attr(span.FirstChild, "data-start"))
		}
	}
	if !slices.Equal(starts, []string{strconv.Itoa(strings.Index(source, "return")), strconv.Itoa(strings.Index(source, line+"\r\n~~~") + 1)}) {
		t.Fatalf("wrong colored occurrences of return: %v", starts)
	}
}

func TestTerminalDiagramRanges(t *testing.T) {
	const first = "~~~~mermaid\r\n> flowchart LR\r\n> %% comment\r\n> A[Run] --> B[Run]\r\n> ~~~~~"
	const broken = "~~~mermaid\nflowchart LR\nA --> B\nB -->\n~~~"
	const last = "```mermaid\nflowchart RL\nA[Run] --> B[Run]"
	const source = "Café\r\n\r\n> " + first + "\r\n\r\n" + broken + "\n\n" + last
	view := Terminal([]byte(source), nil)
	root := previewDOM(t, source, view.HTML)
	blocks := elements(root, "pre")
	if len(blocks) != 3 || len(view.Diagrams) != 3 || len(elements(root, "svg")) != 0 || strings.Count(contents(root), "A[Run]") != 2 {
		t.Fatal("expected one copy of the mapped source per drawing, without web graphics")
	}
	for i, quote := range []string{first, broken, last} {
		start := strings.Index(source, quote)
		block := view.Diagrams[start]
		if block.Start != start || block.End != start+len(quote) || attr(blocks[i], "data-artifact-start") != strconv.Itoa(start) || attr(blocks[i], "data-diagram") != string(diagram.Flowchart) {
			t.Fatalf("wrong range or family for diagram %d: %+v", i, block)
		}
		if i == 1 {
			if block.Diagram != nil || !strings.HasSuffix(contents(blocks[i]), "B -->\n") {
				t.Fatal("partial diagram admitted or missing rejected statement")
			}
			continue
		}
		want := diagram.LR
		if i == 2 {
			want = diagram.RL
		}
		d := block.Diagram
		if d == nil || d.Direction != want || len(d.Edges) != 1 || d.Edges[0].From != "A" || d.Edges[0].To != "B" {
			t.Fatalf("lost distinct diagram or repeated label identity: %+v", d)
		}
	}
}

func TestTerminalImageEvidence(t *testing.T) {
	const head = "<img src=\"ui/panel.svg\" data-artifact-start=\"777\">\n\n[link](ui/panel.svg) "
	refs := []string{"![**Café**][panel]", "![](<ui/panel.svg> \"private\")", "![Outer ![Inner](ui/panel.svg)](other.svg)", "![Remote](https://example.invalid/track)", "![Alias](../ui/panel.svg)"}
	source := head + strings.Join(refs, " ") + "\n\n[panel]: ui/panel.svg\n"
	image := panel(t)
	view := Terminal([]byte(source), asset.Set{"ui/panel.svg": image})
	root := previewDOM(t, source, view.HTML)
	for _, hidden := range []string{"ui/panel", "other.svg", "example.invalid", "private", "<img", "data:image", image.SHA256(), "777"} {
		if strings.Contains(view.HTML, hidden) {
			t.Errorf("leaked destination or forged markup: %q", hidden)
		}
	}
	var hosts []string
	for _, span := range elements(root, "span") {
		if attr(span, "class") == "document-image" {
			hosts = append(hosts, attr(span, "data-artifact-start"))
		}
	}
	if len(view.Images) != len(refs) || len(hosts) != len(refs) || !strings.Contains(contents(root), "Outer Inner") {
		t.Fatal("expected only outer image references and their descriptions")
	}
	for i, ref := range refs {
		start := strings.Index(source, ref)
		got := view.Images[start]
		if hosts[i] != strconv.Itoa(start) || got.Start != start || got.End != start+len(ref) || got.Local != (i < 3) || got.HasAlt != (i != 1) || got.Limited {
			t.Fatalf("wrong image reference or caption at %d", i)
		}
		if i < 2 && got.Image != image || i >= 2 && got.Image != (asset.Image{}) {
			t.Fatalf("wrong snapshot at %d", i)
		}
	}
	if next := Terminal([]byte(source), nil); next.Images[len(head)].Image != (asset.Image{}) {
		t.Fatal("later projection inherited a prior grant")
	}
}

func TestTerminalWholePreviewBudgets(t *testing.T) {
	const ref = "![Panel](a.svg) "
	const flow = "~~~mermaid\nflowchart LR\nA --> B\n~~~\n"
	images := strings.Repeat(ref, maxPlacements+1) + "\n\n"
	large := "~~~mermaid\nflowchart LR\nA --> B\n%% " + strings.Repeat("x", diagram.MaxSource) + "\n~~~\n"
	code := "~~~go\nreturn " + strings.Repeat("x", maxHighlightBytes) + "\n~~~\n"
	source := images + large + strings.Repeat(flow, maxDiagrams) + code + "\nAfter"
	img := panel(t)
	view := Terminal([]byte(source), asset.Set{"a.svg": img})
	before, after := view.Images[(maxPlacements-1)*len(ref)], view.Images[maxPlacements*len(ref)]
	if before.Image != img || after.Image != (asset.Image{}) || !after.Limited || strings.Count(view.HTML, ">Panel</span>") != maxPlacements+1 {
		t.Fatal("lost description or failed to stop repeated image preview")
	}
	last := len(images) + len(large) + (maxDiagrams-1)*len(flow)
	if view.Diagrams[len(images)].Diagram != nil || view.Diagrams[last-len(flow)].Diagram == nil || view.Diagrams[last].Diagram != nil {
		t.Fatal("admitted an incomplete diagram or failed to bound drawing attempts")
	}
	if strings.Count(view.HTML, "A --&gt; B") != maxDiagrams+1 || strings.Contains(view.HTML, "tok-") || !strings.Contains(view.HTML, ">After</span>") {
		t.Fatal("preview limits truncated source or partially highlighted a block")
	}
}
