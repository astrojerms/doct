package revisionhtml

import (
	"bytes"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/revision"
	"golang.org/x/net/html"
)

func document(t *testing.T, c revision.Comparison) *html.Node {
	t.Helper()
	var page bytes.Buffer
	if err := render(&page, c); err != nil {
		t.Fatal(err)
	}
	if c.Path != "" && bytes.Contains(page.Bytes(), []byte(c.Path)) {
		t.Fatal("local document path disclosed")
	}
	doc, err := html.Parse(&page)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func text(n *html.Node) string {
	var out strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			out.WriteString(child.Data)
		}
	}
	return out.String()
}

func id(n *html.Node) string {
	for _, attr := range n.Attr {
		if attr.Key == "id" {
			return attr.Val
		}
	}
	return ""
}

func TestSourceAndPlacement(t *testing.T) {
	before := []byte("old\tplan  \r\n\\n\n")
	after := []byte("new plan\n\x00\u202eend")
	start, end := 0, 3
	c := revision.Comparison{
		Before: revision.Side{Markdown: before}, After: revision.Side{Markdown: after},
		Hunks: revision.Diff(before, after),
		Placements: []revision.Placement{{
			ThreadID: "thread-a", Status: "resolved", Unhighlighted: true, Change: "lost", Kind: "text", Quote: "old",
			Before: anchor.Location{State: "attached", Start: &start, End: &end},
			After:  anchor.Location{State: "detached", Reason: "no longer present"},
		}},
	}
	sections := make(map[string]string)
	for n := range document(t, c).Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for _, attr := range n.Attr {
			if attr.Key == "id" && (attr.Val == "source" || attr.Val == "threads") {
				sections[attr.Val] = text(n)
			}
		}
	}
	for _, want := range []string{`Removed`, `old\tplan\s\s\r\n`, `\\n\n`, `Added`, `new plan\n`, `\x00\u202eend [no final newline]`} {
		if !strings.Contains(sections["source"], want) {
			t.Errorf("missing %q in changes: %s", want, sections["source"])
		}
	}
	for _, want := range []string{"thread-a", "resolved", "Highlight removed", "lost", "Before · attached · bytes [0, 3)", "After · detached · no longer present"} {
		if !strings.Contains(sections["threads"], want) {
			t.Errorf("missing %q in placements: %s", want, sections["threads"])
		}
	}
}

func TestOnlySelectedPicturesAndInertSource(t *testing.T) {
	picture, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><text x="5" y="30">Plan</text></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	const injection = `</code></pre><script>bad()</script><img src="file:///etc/passwd">`
	const question = "~~~doct-question\nversion: 1\nid: publish\nkind: approve\nprompt: <form><input></form>" + injection + "\n~~~"
	md := []byte("![Panel](panel.svg)\n\n![Other](https://invalid.test/img)\n\n" + injection + "\n\n" + question)
	c := revision.Comparison{
		Meta:   revision.Meta{Path: "/private/author/project/plan.md"},
		Before: revision.Side{Markdown: md}, After: revision.Side{Markdown: md, Assets: asset.Set{"panel.svg": picture}},
		ImageChanges: []revision.ImageChange{{Path: "panel.svg", Change: "unavailable", Before: "unavailable", After: "verified"}},
		Placements:   []revision.Placement{{ThreadID: "thread-b", Kind: "text", Quote: injection}},
	}
	var images, scripts int
	for n := range document(t, c).Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		switch n.Data {
		case "input", "form":
			t.Fatal("passive comparison activated a question")
		case "script":
			scripts++
			if strings.Contains(text(n), "bad()") {
				t.Error("script from input executed as markup")
			}
		case "img":
			images++
			var src, side string
			for _, attr := range n.Attr {
				if attr.Key == "src" {
					src = attr.Val
				}
			}
			for parent := range n.Ancestors() {
				if parent.Data != "article" {
					continue
				}
				for _, attr := range parent.Attr {
					if attr.Key == "id" {
						side = attr.Val
					}
				}
			}
			if side != "after" && side != "inline" || src != picture.DataURL() {
				t.Errorf("unverified image on side %q", side)
			}
		case "article":
			if id(n) != "inline" && !strings.Contains(text(n), injection) {
				t.Error("escaped source inaccessible")
			}
		}
	}
	if images != 2 || scripts > 1 {
		t.Fatalf("unexpected resources: %d images, %d scripts", images, scripts)
	}
}
