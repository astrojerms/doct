package tui

import (
	"os"
	"strings"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/tui/thumbnail"
)

// The launch grants bound this cache. Keep just one layout per digest,
// including an unsupported result, not one per width or source revision.
type thumbnailCache map[string]*cachedThumbnail

type cachedThumbnail struct {
	picture      *thumbnail.Picture
	width, cells int
	rows         [][]Cell
}

// Markdown already limits encoded bytes, placements and admitted pixels.
// Separately limit generated terminal cells, counting repeat placements too.
const maxThumbnailCells = 16 << 10

type pagePreviews struct {
	images      asset.Set
	cache       thumbnailCache
	unavailable string
	used        int
}

func (m *model) previews() *pagePreviews {
	switch {
	case m.raw:
		return nil
	case m.remote:
		return &pagePreviews{unavailable: "Preview: unavailable over URL"}
	case m.work != nil:
		return &pagePreviews{unavailable: "Preview: unavailable in workspaces"}
	case len(m.images) == 0:
		return nil
	}
	p := &pagePreviews{images: m.images}
	switch {
	case m.hidePreviews:
		p.unavailable = "Preview: hidden"
	case m.reader.Theme == "system" || m.reader.Theme == "":
		p.unavailable = "Preview: choose light or dark"
	case !fullColor(m.reader.Theme):
		p.unavailable = "Preview: needs 256 colors"
	case !unicodeTerminal():
		p.unavailable = "Preview: needs UTF-8"
	default:
		if m.thumbnails == nil {
			m.thumbnails = make(thumbnailCache)
		}
		p.cache = m.thumbnails
	}
	return p
}

// An explicit character encoding takes precedence over terminal color
// capability. As for the rest of the reader, assume UTF-8 when unspecified.
func unicodeTerminal() bool {
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		locale := os.Getenv(key)
		if locale == "" {
			continue
		}
		locale, _, _ = strings.Cut(locale, "@")
		if _, encoding, ok := strings.Cut(locale, "."); ok {
			return strings.EqualFold(encoding, "UTF-8") || strings.EqualFold(encoding, "UTF8")
		}
		return locale != "C" && locale != "POSIX"
	}
	return true
}

func (p *pagePreviews) assets() asset.Set {
	if p == nil {
		return nil
	}
	return p.images
}

func (p *pagePreviews) preview(ref markdown.TerminalImage, width int) (string, [][]Cell) {
	const limited = "Preview: page limit reached"
	key := ref.Image.SHA256()
	switch {
	case ref.Limited:
		return limited, nil
	case !ref.Local:
		return "Preview: not a local image", nil
	case p == nil || len(p.images) != 0 && key == "":
		return "Preview: needs --asset", nil
	case p.unavailable != "":
		return p.unavailable, nil
	case width < 8:
		return "Preview: pane too narrow", nil
	case p.used == maxThumbnailCells:
		return limited, nil
	}
	entry := p.cache[key]
	if entry == nil {
		entry = &cachedThumbnail{picture: thumbnail.Prepare(ref.Image)}
		p.cache[key] = entry
	}
	if entry.picture == nil {
		return "Preview: unsupported image", nil
	}
	if entry.width != width {
		entry.render(width)
	}
	if len(entry.rows) == 0 {
		return "Preview: unsupported image or layout", nil
	}
	if entry.cells > maxThumbnailCells-p.used {
		return limited, nil
	}
	p.used += entry.cells
	return "Preview: local snapshot", entry.rows
}

func (c *cachedThumbnail) render(width int) {
	art := c.picture.Render(width)
	c.width, c.cells = width, 0
	c.rows = make([][]Cell, len(art))
	for y, line := range art {
		row := make([]Cell, len(line))
		for x, pixel := range line {
			row[x] = Cell{Text: Safe(string(pixel.Rune)), Width: 1, Style: pixelStyle(pixel.FG, pixel.BG), Start: -1, End: -1}
		}
		c.rows[y] = row
		c.cells += len(row)
	}
}
