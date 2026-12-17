package doclinks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	renderer "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
)

func TestDocsLinks(t *testing.T) {
	root, err := os.OpenRoot("../..")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := checkDocs(root.FS()); err != nil {
		t.Fatal(err)
	}
}

type link struct {
	target string
	image  bool
}

type page struct {
	links   []link
	anchors map[string]bool
}

type checker struct {
	repo  fs.FS
	pages map[string]page
}

func markdown(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

func checkDocs(repo fs.FS) error {
	c := checker{repo, make(map[string]page)}
	var problems []error
	err := fs.WalkDir(repo, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path.Dir(name) == "." {
				switch name {
				case ".", "docs", "skills", ".agents", "coordination":
				default:
					return fs.SkipDir
				}
			}
			return nil
		}
		if !markdown(name) {
			return nil
		}
		p, err := c.load(name)
		if err != nil {
			return err
		}
		for _, l := range p.links {
			if err := c.check(name, l); err != nil {
				problems = append(problems, fmt.Errorf("%s: %q: %w", name, l.target, err))
			}
		}
		return nil
	})
	return errors.Join(append(problems, err)...)
}

func (c checker) check(from string, l link) error {
	u, err := url.Parse(l.target)
	if err != nil {
		return err
	}
	if u.IsAbs() || u.Host != "" {
		return nil
	}
	if l.target == "" || (l.image && u.Path == "") {
		return errors.New("empty destination")
	}
	name := from
	if path.IsAbs(u.Path) {
		name = path.Clean(strings.TrimPrefix(u.Path, "/"))
	} else if u.Path != "" {
		name = path.Join(path.Dir(from), u.Path)
	}
	info, err := fs.Stat(c.repo, name)
	if err != nil {
		return err
	}
	if l.image && !info.Mode().IsRegular() {
		return errors.New("image must be a file")
	}
	if u.Fragment == "" {
		return nil
	}
	if info.IsDir() {
		name = path.Join(name, "README.md")
	}
	if markdown(name) {
		p, err := c.load(name)
		if err != nil {
			return err
		}
		if !p.anchors[u.Fragment] {
			return fmt.Errorf("no anchor #%s in %s", u.Fragment, name)
		}
	}
	return nil
}

// Inspect rendered markup, never display it. This includes authored HTML anchors
// and images, but treats literal Markdown in code spans and fences as text.
var gfm = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(renderer.WithUnsafe()))

func (c checker) load(name string) (page, error) {
	if p, ok := c.pages[name]; ok {
		return p, nil
	}
	source, err := fs.ReadFile(c.repo, name)
	if err != nil {
		return page{}, err
	}
	var buf bytes.Buffer
	if err := gfm.Convert(source, &buf); err != nil {
		return page{}, err
	}
	doc, err := html.Parse(&buf)
	if err != nil {
		return page{}, err
	}
	p := page{anchors: make(map[string]bool)}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for _, a := range n.Attr {
			switch {
			case n.Data == "a" && a.Key == "href", n.Data == "img" && a.Key == "src":
				p.links = append(p.links, link{a.Val, n.Data == "img"})
			case a.Key == "id", n.Data == "a" && a.Key == "name":
				p.anchors[a.Val] = true
			}
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			base := headingID(n)
			id := base
			for i := 1; p.anchors[id]; i++ {
				id = base + "-" + strconv.Itoa(i)
			}
			p.anchors[id] = true
		}
	}
	c.pages[name] = p
	return p, nil
}

// GitHub keeps each space as a hyphen, including spaces around removed
// punctuation. Use visible text, not link destinations or formatting marks.
func headingID(heading *html.Node) string {
	var id strings.Builder
	for n := range heading.Descendants() {
		if n.Type != html.TextNode {
			continue
		}
		for _, r := range n.Data {
			switch {
			case r == ' ' || r == '\n':
				id.WriteByte('-')
			case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
				id.WriteRune(unicode.ToLower(r))
			}
		}
	}
	return id.String()
}

func TestDocsLinkTargets(t *testing.T) {
	repo := fstest.MapFS{
		"README.md": {Data: []byte(`[review](docs/guide\(2\).md#caf%C3%A9--doct_cli)
[duplicate](docs/guide%282%29.md#review-2)
[explicit](docs/guide%282%29.md#note)
[external](https://example.org/#missing) ![remote](//example.org/image.png)

~~~markdown
[not a link](missing.md)
~~~
`)},
		"docs/guide(2).md": {Data: []byte("> ###### [**Café**](../README.md) &amp; `doct`\\_cli!\n\n" +
			"Review\n------\n\n# Review-1\n\n## Review\n\n<a name=\"note\"></a>\n\n" +
			"[here](#review) ![shot][image] `![not an image](bad.png)`\n\n[image]: img/a%20b.png\n")},
		"docs/img/a b.png": {},
	}
	if err := checkDocs(repo); err != nil {
		t.Fatal(err)
	}
	delete(repo, "docs/img/a b.png")
	repo["skills/doct/SKILL.md"] = &fstest.MapFile{Data: []byte("[missing](../../docs/gone.md)")}
	repo[".agents/skills/a/SKILL.md"] = &fstest.MapFile{Data: []byte("[bad](#fenced)\n\n```\n# Fenced\n```\n")}
	repo["coordination/README.md"] = &fstest.MapFile{Data: []byte("[stale](/README.md#old)")}
	err := checkDocs(repo)
	for _, want := range []string{"a%20b.png", "gone.md", "no anchor #fenced", "no anchor #old"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing diagnostic for %q: %v", want, err)
		}
	}
}
