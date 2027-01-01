// Package artifact identifies reviewable objects independently of their layout
// and original source coordinates. It never opens an image or a document.
package artifact

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/diagram"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/strictjson"
	"github.com/astrojerms/doct/internal/technical"
)

// Target is a single comparable choice. Its zero value denotes a text
// discussion only when the entire target field was absent.
type Target struct {
	Kind     string `json:"kind"`
	Artifact Ref    `json:"artifact"`
	Element  string `json:"element,omitempty"`
	Image    Image  `json:"image,omitzero"`
	Rect     Rect   `json:"rect,omitzero"`
}

type Ref struct {
	Kind string `json:"kind"`
	Key  string `json:"key"`
}

// Image identifies the admitted bytes, not the display representation.
type Image struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Rect uses basis points on the oriented image, from its upper left corner.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (t Target) IsZero() bool { return t == Target{} }

func (t Target) String() string {
	if t.IsZero() {
		return ""
	}
	id := t.Artifact.Kind + " " + t.Artifact.Key + " " + t.Kind
	switch t.Kind {
	case "artifact":
		return id
	case "region":
		r := t.Rect
		return fmt.Sprintf("%s x=%d y=%d width=%d height=%d (basis points) %s sha256:%s", id, r.X, r.Y, r.Width, r.Height, t.Image.Path, t.Image.SHA256)
	default:
		return id + " " + t.Element
	}
}

func digest(s string) bool {
	return len(s) == 2*sha256.Size && strings.Trim(s, "0123456789abcdef") == ""
}

func hash(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }

func (ref Ref) valid() bool {
	isHTML := IsHTML(ref.Kind)
	switch ref.Kind {
	case "flowchart", "sequence", "state", "er", "table", "code", "image":
	default:
		if !isHTML {
			return false
		}
	}
	if name, named := strings.CutPrefix(ref.Key, "id:"); named {
		return diagram.ValidName(name)
	}
	key, ok := strings.CutPrefix(ref.Key, "sha256:")
	return !isHTML && ok && digest(key)
}

func (r Rect) valid() bool {
	return r.X >= 0 && r.X < 10000 && r.Y >= 0 && r.Y < 10000 && r.Width > 0 && r.Width <= 10000-r.X && r.Height > 0 && r.Height <= 10000-r.Y
}

func (t Target) Validate() error {
	if !t.Artifact.valid() {
		return errors.New("invalid artifact reference")
	}
	if t.Kind == "region" {
		if t.Artifact.Kind != "image" || t.Element != "" || !asset.ValidPath(t.Image.Path) || !digest(t.Image.SHA256) || !t.Rect.valid() {
			return errors.New("invalid image region")
		}
		if strings.HasPrefix(t.Artifact.Key, "sha256:") && t.Artifact.Key != hash([]byte(t.Image.Path)) {
			return errors.New("image path does not match artifact")
		}
		return nil
	}
	if t.Image != (Image{}) || t.Rect != (Rect{}) {
		return errors.New("unexpected image region")
	}
	switch t.Kind {
	case "artifact":
		if t.Element == "" {
			return nil
		}
	case "node", "edge", "participant":
		if diagram.ValidElement(t.Artifact.Kind, t.Kind, t.Element) {
			return nil
		}
	default:
		if t.Artifact.Kind == "code" && technical.ValidKey(t.Kind, t.Element) {
			return nil
		}
	}
	return errors.New("invalid artifact target")
}

// ValidateAnchor checks the evidence available without the original snapshot.
// Neither an external name nor a reference definition can be recovered
// from a statement alone. Index.ValidateOriginal checks the full snapshot.
func (t Target) ValidateAnchor(a anchor.Anchor) error {
	if err := t.Validate(); err != nil {
		return err
	}
	if err := a.Validate(); err != nil {
		return err
	}
	if rev, ok := strings.CutPrefix(a.Revision, "sha256:"); !ok || !digest(rev) {
		return errors.New("invalid artifact revision")
	}
	if a.Context != "" {
		return errors.New("unexpected text relocation context on artifact")
	}
	ref := t.Artifact
	named := strings.HasPrefix(ref.Key, "id:")
	switch {
	case IsHTML(ref.Kind):
		if !quotedHTMLArtifact(ref, a.Quote) {
			return errors.New("HTML artifact does not match original quote")
		}
	case ref.Kind == "image":
		path, ok := markdown.QuotedImage(a.Quote)
		if !ok {
			return errors.New("expected original image syntax")
		}
		if path != "" && (t.Kind == "region" && t.Image.Path != path || t.Kind == "artifact" && !named && ref.Key != hash([]byte(path))) {
			return errors.New("image path does not match original destination")
		}
	case technical.Member(t.Kind):
		if !markdown.QuotedTechnicalMember(t.Kind, t.Element, a.Quote) {
			return errors.New("technical member does not match original quote")
		}
	case t.Kind != "artifact":
		if !markdown.QuotedMember(ref.Kind, t.Kind, t.Element, a.Quote) {
			return errors.New("diagram member does not match original statement")
		}
	case ref.Kind == "table":
		if !named && ref.Key != hash([]byte(a.Quote)) || !markdown.QuotedTable(a.Quote) {
			return errors.New("table does not match original quote")
		}
	default:
		b, ok := markdown.QuotedFence(a.Quote, ref.Kind == "code")
		if !ok || b.Kind != ref.Kind {
			return errors.New("expected original fence")
		}
		if ref.Kind == "code" {
			if !named && ref.Key != hash([]byte(a.Quote)) {
				return errors.New("code does not match original quote")
			}
		} else if b.Name != "" && ref.Key != "id:"+b.Name || b.Name == "" && ref.Key != "sha256:"+b.Signature {
			return errors.New("diagram does not match original quote")
		}
	}
	return nil
}

func (t *Target) UnmarshalJSON(data []byte) error {
	type wire Target
	var v wire
	err := strictjson.Decode(data, &v, func(field string, value any) error {
		switch field {
		case "rect":
			if len(value.(map[string]bool)) != 4 {
				return errors.New("missing rectangle coordinate")
			}
		case "":
			keys := value.(map[string]bool)
			if keys["element"] != (v.Element != "") || keys["image"] != (v.Kind == "region") || keys["rect"] != (v.Kind == "region") {
				return errors.New("unexpected or missing target fields")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := Target(v).Validate(); err != nil {
		return err
	}
	*t = Target(v)
	return nil
}
