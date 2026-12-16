package markdown

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
)

func checkArtifactHooks(t *testing.T, source string, images asset.Set, entries []Artifact) {
	t.Helper()
	root := previewDOM(t, source, Rich([]byte(source), images))
	i := 0
	for node := range root.Descendants() {
		if value := attr(node, "data-artifact-start"); value != "" {
			if i >= len(entries) || value != strconv.Itoa(entries[i].Start) {
				t.Fatalf("preview host %d at %s disagrees with inventory: %+v", i, value, entries)
			}
			entry := entries[i]
			switch entry.Kind {
			case "image":
				if node.Data != "span" || (len(elements(node, "img")) == 1) != (entry.SHA256 != "") {
					t.Fatalf("inventory and preview disagree about image %d", i)
				}
			case "table":
				if node.Data != "div" || len(elements(node, "table")) != 1 {
					t.Fatal("table lost its host")
				}
			case "code":
				if node.Data != "pre" {
					t.Fatal("code lost its host")
				}
			default:
				if (len(elements(node, "svg")) == 1) != (len(entry.Elements) != 0) {
					t.Fatalf("inventory and preview disagree about drawing %d", i)
				}
			}
			i++
		}
	}
	if i != len(entries) {
		t.Fatalf("%d preview hosts, %d entries", i, len(entries))
	}
}

func TestArtifactNestedOriginalRanges(t *testing.T) {
	const heading = "# Café 界\r\n\r\n"
	const drawing = "~~~~ mermaid\r\n> flowchart LR\r\n> %% id: routes\r\n>   A[Run] --> B[Run]; B --> C\r\n> ~~~~~"
	const code = "```go\r\n  var café = 1\r\n  ```"
	const table = "| Col | Item |\r\n> |-----|------|\r\n> | x | ![Plan](a.png) |"
	const src = heading + "> " + drawing + "\r\n\r\n- <!-- id: example -->\r\n  " + code + "\r\n\r\n> <!-- id: data -->\r\n> " + table + "\r\n"
	entries, complete := Artifacts([]byte(src), nil)
	if !complete || len(entries) != 4 {
		t.Fatalf("unexpected inventory: %+v", entries)
	}
	for i, want := range []struct{ kind, name, quote string }{
		{"flowchart", "routes", drawing}, {"code", "example", code}, {"table", "data", table}, {"image", "", "![Plan](a.png)"},
	} {
		e := entries[i]
		if e.Kind != want.kind || e.Name != want.name || src[e.Start:e.End] != want.quote || !strings.Contains(e.Description, "Café") {
			t.Errorf("entry %d: %+v quoted %q; want %+v", i, e, src[e.Start:e.End], want)
		}
	}
	var edges []string
	for _, e := range entries[0].Elements {
		if e.Kind == "edge" {
			edges = append(edges, src[e.Start:e.End])
		}
	}
	if !slices.Equal(edges, []string{"A[Run] --> B[Run]", "B --> C"}) {
		t.Fatalf("container prefixes or CRLF corrupted statements: %q", edges)
	}
	checkArtifactHooks(t, src, nil, entries)
}

func TestArtifactImageSyntaxAndPrivacy(t *testing.T) {
	refs := []string{`![](<ui/front panel.svg> "hidden (title)")`, "![**Café** &amp; tea][front]", "![front][]", "![front]", "![front]", "![Outer ![Inner](ignored.svg)](a.png)", "![multi](\r\na.png\r\n\"title\")"}
	const before = "<img data-artifact-start=\"777\" src=\"a.png\">\n\n![External](https://example.org/p.png) `![fake](a.png)` \\![no](a.png)\n\n"
	source := before + strings.Join(refs, " and ") + "\n\n[front]: <ui/front panel.svg>\n"
	image := panel(t)
	images := asset.Set{"ui/front panel.svg": image, "ignored.svg": image, "unused.svg": image}
	entries, complete := Artifacts([]byte(source), images)
	if !complete || len(entries) != len(refs) {
		t.Fatalf("unexpected inventory: %+v", entries)
	}
	start := len(before)
	for i, ref := range refs {
		e := entries[i]
		if e.Start != start || source[e.Start:e.End] != ref || e.Kind != "image" {
			t.Fatalf("image %d: %+v quoted %q; want %q at %d", i, e, source[e.Start:e.End], ref, start)
		}
		if i < 5 && (e.Path != "ui/front panel.svg" || e.SHA256 != image.SHA256()) || i >= 5 && (e.Path != "a.png" || e.SHA256 != "") {
			t.Fatalf("wrong evidence at %d: %+v", i, e)
		}
		start += len(ref) + len(" and ")
	}
	if !strings.Contains(entries[1].Description, "Café & tea") || !strings.Contains(entries[5].Description, "Outer Inner") {
		t.Fatalf("missing visible descriptions: %+v", entries)
	}
	checkArtifactHooks(t, source, images, entries)
	fragment := Rich([]byte(source), images)
	for _, private := range []string{"hidden (title)", "ui/front", "/p.png", "ignored.svg", "unused.svg", image.SHA256(), `data-artifact-start="777"`} {
		if strings.Contains(fragment, private) {
			t.Fatalf("private or forged metadata in document hooks: %q", private)
		}
	}
	if strings.Contains(Comment([]byte(strings.Join(refs, " "))), "data-artifact-start") {
		t.Fatal("discussion created a document hook")
	}
}

func TestArtifactHintBoundaries(t *testing.T) {
	const ref = "![Plan](a.png)"
	const src = "<!-- id: first -->\n" + ref + "\n<!-- id: second -->\n" + ref + "\n\n" +
		"<!-- id: old -->\n\n" + ref + "\n\n<!-- id: one -->\n<!-- id: two -->\n" + ref + "\n\n" +
		"<!-- id: shared -->\n" + ref + " " + ref + "\n\n<!-- id: bad name -->\n" + ref + "\n\n" +
		"<!-- id: wrong -->\n~~~mermaid\ngraph TD\n%% id: good\nA --> B\n~~~\n"
	entries, complete := Artifacts([]byte(src), nil)
	if !complete || len(entries) != 8 {
		t.Fatalf("unexpected inventory: %+v", entries)
	}
	for i, name := range []string{"first", "second", "", "", "", "", "", "good"} {
		if entries[i].Name != name {
			t.Errorf("wrong hint on %d: %+v", i, entries[i])
		}
	}
	if !slices.Equal(entries[3].Names, []string{"one", "two"}) || entries[3].Reason == "" || entries[4].Reason == "" || entries[6].Reason == "" {
		t.Fatalf("lost conflicting hints: %+v", entries)
	}
	checkArtifactHooks(t, src, nil, entries)
}

func TestArtifactWrappedImageHints(t *testing.T) {
	const ref = "![Plan](a.png)"
	const link = "[" + ref + "](details.md)"
	const hint = "<!-- id: panel -->\r\n"
	for _, tc := range []struct {
		body, name string
	}{
		{link, "panel"},
		{ref + "\r\n===", "panel"},
		{link + "\r\n---", "panel"},
		{"# " + ref + " #", "panel"},
		{"### " + link, "panel"},
		{"__" + link + "__ caption\r\n---", "panel"},
		{"## [*" + ref + "*](details.md)", "panel"},
		{"*" + ref + "*", "panel"},
		{"**" + link + "** caption", "panel"},
		{"[**" + ref + "**][more]\r\n\r\n[more]: details.md", "panel"},
		{link + "\r\n" + ref, "panel"},
		{"\r\n" + link, ""},
		{"See " + link, ""},
		{"## See " + link, ""},
		{"See " + ref + "\r\n---", ""},
		{"> " + link + "\r\n> ---", ""},
		{"# ~~" + ref + "~~", ""},
		{"[See " + ref + "](details.md)", ""},
		{"**See " + link + "**", ""},
		{"[\r\n" + ref + "](details.md)", ""},
	} {
		src := hint + tc.body
		entries, complete := Artifacts([]byte(src), nil)
		if !complete || len(entries) == 0 || entries[0].Name != tc.name || entries[0].Start != strings.Index(src, ref) || src[entries[0].Start:entries[0].End] != ref {
			t.Errorf("wrong hint or image range in %q: %+v", src, entries)
		}
		checkArtifactHooks(t, src, nil, entries)
	}
	for _, body := range []string{
		link + " **" + link + "**",
		"# " + link + " " + ref,
		"__" + link + " " + ref + "__\r\n===",
		"[" + ref + " *" + ref + "*](details.md)",
		"[" + ref + "\r\n*" + ref + "*](details.md)",
		"**" + link + " " + ref + "**",
	} {
		entries, complete := Artifacts([]byte(hint+body), nil)
		if !complete || len(entries) != 2 || entries[0].Name != "" || entries[1].Name != "" ||
			entries[0].Reason == "" || !slices.Equal(entries[0].Names, []string{"panel"}) {
			t.Errorf("lost competing hint in %q: %+v", body, entries)
		}
	}
}

func TestArtifactFallbackAndLimits(t *testing.T) {
	const valid = "~~~mermaid\nflowchart LR\nA --> B\n~~~\n"
	const invalid = "~~~mermaid\nflowchart LR\n%% id: incomplete\nA --> B\nB -->\n~~~\n"
	large := "~~~mermaid\ngraph LR\nA --> B\n%% " + strings.Repeat("x", diagram.MaxSource) + "\n%% id: late\n~~~\n"
	src := invalid + large + strings.Repeat(valid, maxDiagrams) + "\n~~~text\n![not an image](a.png)\n~~~"
	entries, complete := Artifacts([]byte(src), nil)
	if !complete || len(entries) != maxDiagrams+3 || entries[0].Name != "incomplete" || entries[1].Name != "late" || len(entries[2].Elements) == 0 || entries[maxDiagrams+2].Kind != "code" {
		t.Fatal("preview fallback lost names, neighboring drawing or example")
	}
	for _, i := range []int{0, 1, maxDiagrams, maxDiagrams + 1} {
		e := entries[i]
		if e.Reason == "" || len(e.Elements) != 0 || e.Signature != "" || e.Overflow != (i >= maxDiagrams) {
			t.Fatalf("partial drawing at %d: %+v", i, e)
		}
	}
	checkArtifactHooks(t, src, nil, entries)
	tooMany := strings.Repeat("![](a.png) ", MaxArtifacts+1)
	if _, complete := Artifacts([]byte(tooMany), nil); complete {
		t.Fatal("truncated inventory could establish false uniqueness")
	}
}

func TestArtifactImageBudgetsAndContext(t *testing.T) {
	const ref = "![Panel](a.svg)"
	src := "# " + strings.Repeat("é界", 100) + "\n\n" + strings.Repeat(ref+" ", maxPlacements+1)
	images := asset.Set{"a.svg": panel(t)}
	entries, complete := Artifacts([]byte(src), images)
	if !complete || len(entries) != maxPlacements+1 || entries[maxPlacements-1].SHA256 == "" || entries[maxPlacements].SHA256 != "" {
		t.Fatal("region evidence did not stop at the final image placement")
	}
	for _, e := range entries {
		if !utf8.ValidString(e.Description) || len(e.Description) > 240 {
			t.Fatalf("unsafe excerpt %q", e.Description)
		}
	}
	checkArtifactHooks(t, src, images, entries)
}

func TestArtifactBlockEnds(t *testing.T) {
	for _, quote := range []string{"| A | B |\r\n|---|---|", "~~~\n~~~", "```go", "```go\r\nx", "```go\r\n\r\n```  "} {
		source := "α\r\n\r\n" + quote + "\r\n"
		entries, complete := Artifacts([]byte(source), nil)
		if !complete || len(entries) != 1 || source[entries[0].Start:entries[0].End] != quote {
			t.Errorf("wrong boundaries for %q: %+v", quote, entries)
		}
	}
}
