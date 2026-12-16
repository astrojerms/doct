package markdown

import (
	"bytes"
	"strconv"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

const (
	maxImageBytes    = 24 << 20 // encoded data URLs, including repeat placements
	maxImagePixels   = 64 << 20
	maxPlacements    = 128
	maxImageCaptions = 4096 // bound even repeated empty, ungranted images
)

func (p *preview) imageSource(destination []byte) (url string, width, height int) {
	// Exact portable grant keys only. Never resolve, decode, normalize or
	// probe destinations. Bound hashing of a repeated reference definition.
	if len(p.images) == 0 || p.placements == maxPlacements || len(destination) > 1024 {
		return "", 0, 0
	}
	image := p.images[string(destination)]
	url = image.DataURL()
	pixels := image.Pixels()
	if url == "" || len(url) > maxImageBytes-p.imageBytes || pixels > maxImagePixels-p.pixels {
		return "", 0, 0
	}
	p.placements++
	p.imageBytes += len(url)
	p.pixels += pixels
	width, height = image.Dimensions()
	return url, width, height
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
		w.WriteString(`<span class="document-image">`)
		return ast.WalkContinue, nil
	}
	p.references++
	if p.references > maxImageCaptions {
		if !imageAlt(nil, source, node) {
			w.WriteString("[Image]")
		}
		return ast.WalkContinue, nil
	}
	if url, width, height := p.imageSource(node.(*ast.Image).Destination); url != "" {
		// Passage navigation measures the page before even a data URL has loaded.
		w.WriteString(`<span class="document-image"><img src="`)
		w.WriteString(url)
		w.WriteString(`" width="`)
		w.WriteString(strconv.Itoa(width))
		w.WriteString(`" height="`)
		w.WriteString(strconv.Itoa(height))
		w.WriteString(`" alt="`)
		if !imageAlt(w, source, node) {
			w.WriteString("Image")
		}
		w.WriteString(`"><span class="image-description">`)
	} else {
		w.WriteString(`<span class="document-image unavailable"><span class="image-description">`)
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
