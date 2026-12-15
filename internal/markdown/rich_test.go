package markdown

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/diagram"
	"golang.org/x/net/html"
)

func elements(root *html.Node, tag string) []*html.Node {
	var nodes []*html.Node
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.Data == tag {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func contents(root *html.Node) string {
	var text strings.Builder
	for n := range root.Descendants() {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
	}
	return text.String()
}

// Inspect the parsed fragment, including HTML entity and newline handling.
// Projection also relies on the first attribute and on source order.
func previewDOM(t *testing.T, source, fragment string) *html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(fragment))
	if err != nil {
		t.Fatal(err)
	}
	end := 0
	for n := range root.Descendants() {
		if value := attr(n, "data-start"); value != "" {
			child := n.FirstChild
			if n.Data != "span" || n.Attr[0].Key != "data-start" || child == nil || child.Type != html.TextNode || child.Data == "" || child.NextSibling != nil {
				t.Fatalf("not a single mapped run at %s", value)
			}
			start, err := strconv.Atoi(value)
			if err != nil || start < end || start > len(source) || !strings.HasPrefix(source[start:], child.Data) {
				t.Fatalf("invalid or reordered source run %s: %q", value, child.Data)
			}
			end = start + len(child.Data)
		}
	}
	return root
}

func TestRichMermaidFences(t *testing.T) {
	const body = "flowchart LR\n%% a note\nA[Run] --> B[Run]\n"
	const source = "Note: café\r\n\r\n> ~~~~ mermaid\toptional\r\n> flowchart LR\r\n> %% a note\r\n> A[Run] --> B[Run]\r\n> ~~~~\r\n\r\n```mermaid\n" + body + "```\n"
	input := []byte(source)
	root := previewDOM(t, source, Rich(input, nil))
	figures := elements(root, "figure")
	if len(figures) != 2 || string(input) != source {
		t.Fatal("expected two independent previews without changing source")
	}
	for i, figure := range figures {
		svg, details := elements(figure, "svg"), elements(figure, "details")
		if len(svg) != 1 || len(details) != 1 || len(elements(svg[0], "span")) != 0 || attr(svg[0].Parent, "tabindex") != "0" {
			t.Fatalf("drawing %d not independently reachable or mixes source with SVG", i)
		}
		pre := elements(details[0], "pre")
		if len(elements(details[0], "summary")) != 1 || len(pre) != 1 || contents(pre[0]) != body {
			t.Fatalf("source %d missing or changed: %q", i, contents(details[0]))
		}
		spans := elements(pre[0], "span")
		want := []int{strings.Index(source, "A[Run]"), strings.LastIndex(source, "A[Run]")}
		if len(spans) != 3 || attr(spans[2], "data-start") != strconv.Itoa(want[i]) {
			t.Fatalf("wrong source for drawing %d", i)
		}
	}
}

func TestRichMermaidRejectedWholeOrPlain(t *testing.T) {
	for _, body := range []string{
		"flowchart LR\nA --> B\nB -->",
		"flowchart LR\nA --> B\nclick A \"https://invalid.test\"",
		"flowchart LR\nA --> B\n%%" + strings.Repeat("x", diagram.MaxSource),
		"<img src=x onerror=evil()>\n</code><script>run()</script>",
	} {
		source := "```mermaid\n" + body + "\n```\n\n```mermaid\ngraph TD\nA --> B\n```\n"
		root := previewDOM(t, source, Rich([]byte(source), nil))
		pre := elements(root, "pre")
		if len(pre) != 2 || contents(pre[0]) != body+"\n" || pre[0].Parent.Data == "details" || pre[1].Parent.Data != "details" || len(elements(root, "svg")) != 1 {
			t.Fatal("rejected example must remain visible in full without suppressing the next drawing")
		}
		if len(elements(root, "img"))+len(elements(root, "script")) != 0 {
			t.Fatal("executing markup in fallback")
		}
	}
}

func TestRichCodeAndTable(t *testing.T) {
	const line = "\treturn worker"
	const source = "~~~go\r\n// café 👩‍💻\r\n" + line + "\r\n\r\n" + line + "\r\n~~~\r\n\r\n" +
		"~~~go\"onload=bad\nreturn worker <&>\n~~~\n\n" +
		"| Key | Blank | Value |\n| --- | --- | --- |\n| x | | `é` |\n"
	fragment := Rich([]byte(source), nil)
	root := previewDOM(t, source, fragment)
	pre := elements(root, "pre")
	if len(pre) != 2 || contents(pre[0]) != "// café 👩‍💻\n"+line+"\n\n"+line+"\n" || contents(pre[1]) != "return worker <&>\n" || strings.Contains(fragment, "onload") {
		t.Fatal("lost blank lines, indentation or literal unknown-language code")
	}
	var keywords []string
	for _, span := range elements(root, "span") {
		if attr(span, "class") == "tok-keyword" && contents(span) == "return" {
			keywords = append(keywords, attr(span.FirstChild, "data-start"))
		}
	}
	if !slices.Equal(keywords, []string{strconv.Itoa(strings.Index(source, line) + 1), strconv.Itoa(strings.LastIndex(source, line) + 1)}) {
		t.Fatalf("expected separate original byte starts across syntax colors, got %v", keywords)
	}
	tables, headers, cells := elements(root, "table"), elements(root, "th"), elements(root, "td")
	if len(tables) != 1 || attr(tables[0].Parent, "tabindex") != "0" || len(headers) != 3 || len(cells) != 3 || contents(headers[2]) != "Value" || contents(cells[1]) != "" || contents(cells[2]) != "é" {
		t.Fatal("table overflow or empty middle cell broke column relationships")
	}
}

func TestPlainAndDiscussionViewsDoNotDraw(t *testing.T) {
	source := []byte("~~~mermaid\nsequenceDiagram\nA->>B: Test\n~~~\n\n~~~mermaid\ninvalid\n~~~\n\n~~~go\nreturn worker\n~~~\n\n![Panel](secret.png)")
	plain, comment := Render(source), Comment(source)
	for _, view := range []string{plain, comment} {
		if strings.Contains(view, "<svg") || strings.Contains(view, "<img") || strings.Contains(view, "secret.png") || strings.Contains(view, "tok-") || !strings.Contains(view, "Panel") || !strings.Contains(view, "A-&gt;&gt;B: Test") {
			t.Fatalf("unexpected plain view: %s", view)
		}
	}
	if !strings.Contains(plain, `data-diagram="Sequence diagram"`) || !strings.Contains(plain, `data-diagram="Mermaid"`) || !strings.Contains(plain, `class="document-image"`) || strings.Contains(comment, "data-") || strings.Contains(comment, "class=") {
		t.Fatal("terminal kind or image context missing, or discussion gained document hooks")
	}
}

func TestWholeBlockBudgetsKeepSource(t *testing.T) {
	const flow = "~~~mermaid\nflowchart LR\nA --> B\n~~~\n"
	const code = "~~~go\nreturn 123\n~~~\n"
	const source = flow + code + "\nLast paragraph"
	// Put the document one unit below each limit without a multi-MiB fixture.
	p := &preview{svgBytes: maxSVGBytes - 1, coloredTokens: maxColoredTokens - 1}
	fragment := review.render([]byte(source), p)
	root := previewDOM(t, source, fragment)
	if strings.Contains(fragment, "tok-") || len(elements(root, "svg"))+len(elements(root, "details")) != 0 || !strings.Contains(contents(root), "A --> B") || !strings.Contains(contents(root), "return 123") || !strings.Contains(fragment, ">Last paragraph</span>") {
		t.Fatalf("budget truncated or partially enhanced a block: %s", fragment)
	}
	many := strings.Repeat(flow, maxDiagrams+1) + "\nAfter"
	root = previewDOM(t, many, Rich([]byte(many), nil))
	if len(elements(root, "svg")) != maxDiagrams || len(elements(root, "pre")) != maxDiagrams+1 || !strings.Contains(contents(root), "After") {
		t.Fatal("excess fences should remain as code without hiding subsequent prose")
	}
}
