package artifact

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
)

func TestWireTargetRequiresExactVariant(t *testing.T) {
	const whole = `{"kind":"artifact","artifact":{"kind":"image","key":"id:panel"}}`
	const rect = `"rect":{"x":0,"y":0,"width":10000,"height":10000}`
	region := `{"kind":"region","artifact":{"kind":"image","key":"id:panel"},"image":{"path":"panel.svg","sha256":"` + strings.Repeat("a", 64) + `"},` + rect + `}`
	for _, text := range []string{whole, region} {
		var v Target
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(v)
		if err != nil || string(encoded) != text {
			t.Fatalf("target changed: %s (%v)", encoded, err)
		}
	}
	for _, text := range []string{
		`null`, `{}`, `{"kind":"artifact","artifact":null}`,
		strings.Replace(whole, `"artifact":`, `"artifact":{},"artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"element":"","artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"image":{},"artifact":`, 1),
		strings.Replace(whole, `"artifact":`, `"rect":{},"artifact":`, 1),
		strings.Replace(whole, `"key":`, `"unknown":true,"key":`, 1),
		strings.Replace(whole, `"key":`, `"Key":`, 1),
		strings.Replace(whole, "id:panel", "id:9panel", 1),
		strings.Replace(whole, "id:panel", "id:"+strings.Repeat("a", 65), 1),
		strings.Replace(region, `"x":0,`, "", 1),
		strings.Replace(region, `"y":0,`, `"y":null,`, 1),
		strings.Replace(region, `"x":0`, `"x":0.5`, 1),
		strings.Replace(region, `"x":0`, `"x":0,"x":0`, 1),
		strings.Replace(region, `"y":0`, `"y":1`, 1),
		strings.Replace(region, "10000", "0", 1),
		strings.Replace(region, "panel.svg", "../panel.svg", 1),
		strings.Replace(region, "panel.svg", "https://host/panel.svg", 1),
		strings.Replace(region, "aaaa", "AAaa", 1),
		strings.Replace(region, "region", "artifact", 1),
		strings.Replace(region, `"kind":"image"`, `"kind":"code"`, 1),
	} {
		var v Target
		if err := json.Unmarshal([]byte(text), &v); err == nil {
			t.Errorf("accepted %s as %v", text, v)
		}
	}
}

func TestInvalidTargetCombinations(t *testing.T) {
	image := Image{Path: "panel.png", SHA256: strings.Repeat("e", 64)}
	for _, v := range []Target{
		{Kind: "node", Artifact: Ref{Kind: "sequence", Key: "id:example"}, Element: "A"},
		{Kind: "participant", Artifact: Ref{Kind: "state", Key: "id:example"}, Element: "A"},
		{Kind: "artifact", Artifact: Ref{Kind: "state", Key: "id:example"}, Element: "A"},
		{Kind: "edge", Artifact: Ref{Kind: "code", Key: "id:example"}, Element: "id:ok"},
		{Kind: "region", Artifact: Ref{Kind: "image", Key: "id:example"}, Image: image, Rect: Rect{X: 1, Width: math.MaxInt, Height: 1}},
		{Kind: "region", Artifact: Ref{Kind: "image", Key: hash([]byte("other.png"))}, Image: image, Rect: Rect{Width: 1, Height: 1}},
	} {
		if v.Validate() == nil {
			t.Fatalf("invalid choice accepted: %+v", v)
		}
	}
}

func TestSelectionBindsReviewedSnapshot(t *testing.T) {
	source := "![Panel](panel.png)"
	idx := index(source)
	target := idx.Entries()[0].Target
	other := document.Snapshot{Markdown: []byte("changed")}.Revision()
	if _, err := idx.Select(target, other); err == nil {
		t.Fatal("stale revision accepted")
	}
	if err := target.ValidateAnchor(anchor.Anchor{Revision: other, Quote: "changed"}); err == nil {
		t.Fatal("arbitrary text treated as an image")
	}
	region := Target{Kind: "region", Artifact: Ref{Kind: "image", Key: "id:p"}, Image: Image{Path: "a.svg", SHA256: strings.Repeat("0", 64)}, Rect: Rect{Width: 1, Height: 1}}
	if err := region.ValidateAnchor(anchor.Anchor{Revision: other, Quote: source}); err == nil {
		t.Fatal("different inline image accepted")
	}
	if err := region.ValidateAnchor(anchor.Anchor{Revision: other, Quote: "![Panel][reference]"}); err != nil {
		t.Fatal(err)
	}
}
