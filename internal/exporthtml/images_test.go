//go:build darwin || linux

package exporthtml

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/session"
	"golang.org/x/net/html"
)

func TestOfflineImageGrants(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const source = "![Screen](wire.svg)\n\n[Link](unused.svg)\n\n![Unavailable](remote.svg)"
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="60"><text x="5" y="30">Design</text></svg>`
	write("plan.md", source)
	write("wire.svg", svg)
	write("unused.svg", strings.Replace(svg, "Design", "Confidential", 1))
	write("plan.md.doct.json", "not a readable discussion")

	publish := func(name string, discussions bool, grants ...string) (string, []string) {
		t.Helper()
		if err := Export("plan.md", name, discussions, grants); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var policy string
		var images []string
		for n := range parse(t, data).Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			if n.Data == "article" && (!strings.Contains(text(n), "Unavailable") || strings.Contains(text(n), "Design")) {
				t.Error("lost image description or injected the supplied SVG")
			}
			for _, attr := range n.Attr {
				if n.Data == "meta" && attr.Key == "content" && strings.Contains(attr.Val, "default-src") {
					policy = attr.Val
				}
				if attr.Key == "src" {
					if n.Data != "img" || !strings.HasPrefix(attr.Val, "data:image/svg+xml;base64,") {
						t.Fatal("reading copy referenced a non-isolated resource")
					}
					images = append(images, attr.Val)
				}
			}
		}
		if strings.Count(string(data), "data:image/") != len(images) || strings.Contains(string(data), "unused.svg") {
			t.Error("reading copy disclosed unused grants or image data outside the document")
		}
		return policy, images
	}
	policy, images := publish("plain.html", false, "unused.svg")
	if len(images) != 0 || strings.Contains(policy, "img-src") {
		t.Error("ordinary link supplied image authority")
	}
	policy, images = publish("design.html", false, "wire.svg", "unused.svg")
	if len(images) != 1 || !strings.Contains(policy+";", "; img-src data:;") || strings.Count(policy, "data:") != 1 || !strings.Contains(policy, "default-src 'none'") {
		t.Fatalf("expected one isolated illustration with data-only image policy, got %d, %s", len(images), policy)
	}
	if err := os.Remove("plan.md.doct.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := session.LocalApply("plan.md", session.Action{Op: "comment", Author: "Jo", Quote: "Screen", Body: "![Private](unused.svg)"}); err != nil {
		t.Fatal(err)
	}
	_, discussed := publish("review.html", true, "wire.svg", "unused.svg")
	if len(discussed) != 1 || discussed[0] != images[0] {
		t.Fatal("comment disclosed a grant or projection changed the image")
	}
	write("hostile.svg", `<svg onload="privateContent()"/>`)
	err = Export("plan.md", "bad.html", false, []string{"wire.svg", "hostile.svg"})
	if err == nil || strings.Contains(err.Error(), "hostile") || strings.Contains(err.Error(), "privateContent") {
		t.Fatal("invalid unreferenced grant did not fail privately")
	}
	if _, err := os.Stat("bad.html"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("published a partial reading copy")
	}
}
