package markdown

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
)

func panel(t *testing.T) asset.Image {
	t.Helper()
	image, err := asset.Decode([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40"><rect x="1" y="2" width="50" height="30" fill="#abcdef"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func TestRichImageDescriptionAndExactGrant(t *testing.T) {
	img := panel(t)
	grants := asset.Set{"ui/front panel.svg": img}
	const source = `Before ![A **café** &amp; ` + "`<x>`" + ` &quot; onerror=&quot;no](<ui/front panel.svg> "private title") after.

![Again][panel]

[panel]: <ui/front panel.svg>
`
	fragment := Rich([]byte(source), grants)
	root := previewDOM(t, source, fragment)
	images := elements(root, "img")
	if len(images) != 2 || len(elements(root, "svg")) != 0 || strings.Contains(fragment, "private title") || strings.Contains(fragment, "ui/") {
		t.Fatal("expected just the two isolated images without titles or paths")
	}
	for i, alt := range []string{`A café & <x> " onerror="no`, "Again"} {
		image := images[i]
		if len(image.Attr) != 4 || attr(image, "src") != img.DataURL() || attr(image, "alt") != alt ||
			attr(image, "width") != "80" || attr(image, "height") != "40" ||
			attr(image.Parent, "class") != "image-plane" || image.Parent.NextSibling == nil || contents(image.Parent.NextSibling) != alt {
			t.Fatalf("image %d has unsafe attributes or lost its dimensions or description", i)
		}
	}
	bold := elements(root, "strong")
	if len(bold) != 1 || attr(bold[0].FirstChild, "data-start") != strconv.Itoa(strings.Index(source, "café")) {
		t.Fatal("image description no longer selects the formatted source bytes")
	}
	ungranted := Rich([]byte(source), nil)
	if strings.Contains(ungranted, img.DataURL()) || !strings.Contains(ungranted, ">café</span>") {
		t.Fatal("a later render inherited an image or lost its alternative")
	}
}

func TestRichImageFallbackDoesNotResolveOrProbe(t *testing.T) {
	img := panel(t)
	const key = "ui/front.svg"
	grants := asset.Set{key: img}
	destinations := []string{
		"front.svg", "ui/Front.svg", "./ui/front.svg", "ui//front.svg", "ui/../ui/front.svg", "../ui/front.svg",
		"/ui/front.svg", `ui\front.svg`, "ui/%66ront.svg", "ui/front.svg#x", "ui/front.svg?x", "ui/missing.svg",
		"//remote.invalid/ui/front.svg", "https://remote.invalid/ui/front.svg", "file:///ui/front.svg", img.DataURL(),
	}
	var md strings.Builder
	for _, destination := range destinations {
		md.WriteString("![Panel](" + destination + ")\n\n")
	}
	md.WriteString("![](other.svg) ![<i></i>](other.svg) [Link](ui/front.svg)\n\n")
	md.WriteString(`<img src="ui/front.svg" onerror="no">` + "\n\n")
	md.WriteString("![Outer ![Inner](ui/front.svg)](other.svg)\n\n~~~\n![Example](ui/front.svg)\n~~~\n")
	source := md.String()
	fragment := Rich([]byte(source), grants)
	root := previewDOM(t, source, fragment)
	if len(elements(root, "img")) != 0 || strings.Contains(fragment, img.DataURL()) || strings.Contains(fragment, "remote.invalid") || strings.Contains(fragment, "other.svg") || strings.Contains(fragment, "onerror") {
		t.Fatal("a non-matching destination, nested image, example, link or HTML accessed a grant or exposed its destination")
	}
	visible := contents(root)
	if strings.Count(visible, "Panel") != len(destinations) || strings.Count(visible, "Image unavailable") != 2 || !strings.Contains(visible, "Outer Inner") || !strings.Contains(visible, "![Example](ui/front.svg)") {
		t.Fatalf("lost ungranted descriptions: %q", visible)
	}
}

func TestImageReferencesBeyondPreview(t *testing.T) {
	img := panel(t)
	source := []byte(strings.Repeat("![Map][m] ", maxImageCaptions) + `
![Outer ![Nested](hidden.svg)](<last panel.svg>)
![Remote](https://example.invalid/img) ![](../alias.svg) ![](unknown.svg)

[m]: map.svg
`)
	paths := slices.Collect(ImageReferences(source))
	if len(paths) != maxImageCaptions+2 || paths[0] != "map.svg" || paths[maxImageCaptions] != "last panel.svg" || paths[maxImageCaptions+1] != "unknown.svg" {
		t.Fatal("missing or extraneous local image references")
	}
	grants := asset.Set{"map.svg": img, "last panel.svg": img, "hidden.svg": img}
	got := ReferencedImages(source, grants)
	if len(got) != 2 || got["map.svg"] != img || got["last panel.svg"] != img {
		t.Fatal("granted references should not depend on preview limits or nested alt text")
	}
}

func TestRichRepeatedImageBudgets(t *testing.T) {
	img := panel(t)
	const ref = "![Panel](mock.svg)\n\n"
	for name, p := range map[string]*preview{
		"encoded bytes":   {imageBytes: maxImageBytes - len(img.DataURL())},
		"pixel budget":    {pixels: maxImagePixels - img.Pixels()},
		"placement count": {placements: maxPlacements - 1},
		"caption count":   {references: maxImageCaptions - 1},
	} {
		t.Run(name, func(t *testing.T) {
			p.images = asset.Set{"mock.svg": img}
			const source = ref + ref + "After"
			fragment := review.render([]byte(source), p)
			root := previewDOM(t, source, fragment)
			if strings.Count(fragment, img.DataURL()) != 1 || strings.Count(fragment, ">Panel</span>") != 2 || !strings.Contains(fragment, ">After</span>") || len(elements(root, "img")) != 1 {
				t.Fatalf("expected one complete image and both mapped descriptions: %s", fragment)
			}
		})
	}
}
