package markdown

import (
	"bytes"
	"iter"
	"strconv"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	maxImageBytes    = 24 << 20 // encoded data URLs, including repeat placements
	maxImagePixels   = 64 << 20
	maxPlacements    = 128
	maxImageCaptions = 4096 // bound even repeated empty, ungranted images
)

func localImage(destination []byte) bool {
	return len(destination) <= 1024 && asset.ValidPath(string(destination))
}

// imageDestinations walks outer images just as renderImage does. Keep even
// references beyond the display budget; a checkpoint stores each file once.
func imageDestinations(source []byte) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		doc := review.markdown(source).Parser().Parse(text.NewReader(source))
		_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			img, ok := node.(*ast.Image)
			if !entering || !ok {
				return ast.WalkContinue, nil
			}
			if len(img.Destination) <= 1024 && !yield(img.Destination) {
				return ast.WalkStop, nil
			}
			return ast.WalkSkipChildren, nil
		})
	}
}

// ImageReferences yields local image paths in source order, including
// repeats. A reference does not establish that a file exists or was granted.
func ImageReferences(source []byte) iter.Seq[string] {
	return func(yield func(string) bool) {
		for dest := range imageDestinations(source) {
			if localImage(dest) && !yield(string(dest)) {
				break
			}
		}
	}
}

// ReferencedImages restricts an admitted grant set to exact image references.
// Look up the parser's bytes directly: a long reference definition can be
// reused many times without copying or revalidating its path each time.
func ReferencedImages(source []byte, grants asset.Set) asset.Set {
	if len(grants) == 0 {
		return nil
	}
	found := make(asset.Set)
	for dest := range imageDestinations(source) {
		if img, ok := grants[string(dest)]; ok {
			if _, seen := found[string(dest)]; !seen {
				found[string(dest)] = img
				if len(found) == len(grants) {
					break
				}
			}
		}
	}
	return found
}

// The second result distinguishes a preview limit from a missing grant.
func (p *preview) imageSource(destination []byte) (image asset.Image, limited bool) {
	// Exact portable grant keys only. Never resolve, decode, normalize or
	// probe destinations. Bound hashing of a repeated reference definition.
	p.references++
	if p.references > maxImageCaptions {
		return asset.Image{}, true
	}
	if len(p.images) == 0 || len(destination) > 1024 {
		return asset.Image{}, false
	}
	image = p.images[string(destination)]
	url := image.DataURL()
	if url == "" {
		return asset.Image{}, false
	}
	pixels := image.Pixels()
	if p.placements == maxPlacements || len(url) > maxImageBytes-p.imageBytes || pixels > maxImagePixels-p.pixels {
		return asset.Image{}, true
	}
	p.placements++
	p.imageBytes += len(url)
	p.pixels += pixels
	return image, false
}

func renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	out := w.(*documentWriter)
	if out.image != nil && out.image != node {
		return ast.WalkContinue, nil // nested alt text, not another image request
	}
	p := out.preview
	if !entering {
		out.image = nil
		if p == nil {
			w.WriteString("</span>")
		} else if p.references <= maxImageCaptions {
			w.WriteString("</span></span>")
		}
		return ast.WalkContinue, nil
	}
	out.image = node
	if p == nil {
		w.WriteString(`<span class="document-image"`)
		if out.terminal != nil {
			out.terminalImage(source, node.(*ast.Image))
		}
		w.WriteByte('>')
		return ast.WalkContinue, nil
	}
	destination := node.(*ast.Image).Destination
	image, _ := p.imageSource(destination)
	if p.references > maxImageCaptions {
		if !imageAlt(nil, source, node) {
			w.WriteString("[Image]")
		}
		return ast.WalkContinue, nil
	}
	w.WriteString(`<span class="document-image`)
	if image.DataURL() == "" {
		w.WriteString(` unavailable`)
	}
	w.WriteByte('"')
	if localImage(destination) {
		out.hook(node.Pos())
	}
	if url := image.DataURL(); url != "" {
		// Passage navigation measures the page before even a data URL has loaded.
		width, height := image.Dimensions()
		w.WriteString(`><span class="image-plane"><img src="`)
		w.WriteString(url)
		w.WriteString(`" width="`)
		w.WriteString(strconv.Itoa(width))
		w.WriteString(`" height="`)
		w.WriteString(strconv.Itoa(height))
		w.WriteString(`" alt="`)
		if !imageAlt(w, source, node) {
			w.WriteString("Image")
		}
		w.WriteString(`"></span><span class="image-description">`)
	} else {
		w.WriteString(`><span class="image-description">`)
		if !imageAlt(nil, source, node) {
			w.WriteString("Image unavailable")
		}
	}
	return ast.WalkContinue, nil // render the original mapped description in place
}

// Write just escaped label text to the alt attribute, never markup, link
// targets or titles. With no image, stop as soon as a description is found.
// The visible, mapped children are not subject to this attribute limit.
func imageAlt(w util.BufWriter, source []byte, node ast.Node) bool {
	left, found := 4096, false
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var label []byte
		var raw, space bool
		switch child := n.(type) {
		case *ast.Text:
			label = source[child.Segment.Start:child.Segment.Stop]
			raw = child.IsRaw() || child.Parent().Kind() == ast.KindCodeSpan
			space = child.SoftLineBreak() || child.HardLineBreak()
		case *ast.AutoLink:
			label, raw = child.Label(source), true
		default:
			return ast.WalkContinue, nil
		}
		if w == nil {
			if len(bytes.TrimSpace(label)) > 0 {
				found = true
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		}
		if len(label) > left {
			if found {
				w.WriteString("…")
			}
			return ast.WalkStop, nil
		}
		left -= len(label)
		found = found || len(bytes.TrimSpace(label)) > 0
		if raw {
			html.DefaultWriter.RawWrite(w, label)
		} else {
			html.DefaultWriter.Write(w, label)
		}
		if space {
			w.WriteByte(' ')
		}
		return ast.WalkContinue, nil
	})
	return found
}
