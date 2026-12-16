// Package thumbnail converts admitted local image snapshots to ordinary terminal
// cells. Its output is for display only, never for selecting an image region.
package thumbnail

import (
	"bufio"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"

	"github.com/astrojerms/doct/internal/asset"
)

const (
	maxCols = 68
	maxRows = 14
)

// Cell is one column wide. FG and BG are fixed xterm palette indices, never
// the first 16 colors which terminals commonly redefine.
type Cell struct {
	Rune   rune
	FG, BG uint8
}

func newCells(cols, rows int) [][]Cell {
	cells := make([]Cell, cols*rows)
	lines := make([][]Cell, rows)
	for y := range lines {
		lines[y] = cells[:cols:cols]
		cells = cells[cols:]
	}
	return lines
}

func halfBlock(upper, lower uint8) Cell {
	r := '▀'
	if upper == lower {
		r = ' '
	}
	return Cell{r, upper, lower}
}

// Picture retains only a small oriented sample grid or the passive SVG, so
// resizing never needs another full-size raster decode.
type Picture struct {
	width, height int
	pixels        *image.RGBA
	svg           []byte
}

// Prepare accepts only the immutable display representation from asset.Decode.
// Admission already bounds bytes, pixels and decoder work and excludes animation.
func Prepare(img asset.Image) *Picture {
	media, payload, ok := strings.Cut(img.DataURL(), ",")
	if !ok {
		return nil
	}
	p := &Picture{}
	p.width, p.height = img.Dimensions()
	r := base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload))
	var src image.Image
	var err error
	var orientation byte
	switch media {
	case "data:image/svg+xml;base64":
		p.svg, err = io.ReadAll(r)
	case "data:image/png;base64":
		// The passive PNG has already had its EXIF orientation applied.
		src, err = png.Decode(r)
	case "data:image/jpeg;base64":
		// asset.jpegHeaders.display removes all APP1 segments and writes
		// just one canonical orientation tag immediately after SOI if needed.
		br := bufio.NewReader(r)
		header, peekErr := br.Peek(32)
		if peekErr != nil {
			return nil
		}
		if header[3] == 0xe1 {
			orientation = header[31]
		}
		src, err = jpeg.Decode(br)
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	if src != nil {
		p.sample(src, orientation)
	}
	return p
}

// A neutral opaque backing keeps both white and black artwork visible and
// makes a transparent image look the same in either appearance.
const matte = 188

func (p *Picture) sample(src image.Image, orientation byte) {
	// Keep up to four samples per axis per output half cell. Sample at
	// pixel centers and map display coordinates back through TIFF tag 274.
	w, h := min(p.width, 4*maxCols), min(p.height, 8*maxRows)
	p.pixels = image.NewRGBA(image.Rect(0, 0, w, h))
	// RGBA64At avoids boxing a color for each sample on standard rasters.
	pixels, _ := src.(image.RGBA64Image)
	for y := range h {
		sy := (2*y + 1) * p.height / (2 * h)
		if orientation == 3 || orientation == 4 || orientation == 7 || orientation == 8 {
			sy = p.height - 1 - sy
		}
		for x := range w {
			sx := (2*x + 1) * p.width / (2 * w)
			if orientation == 2 || orientation == 3 || orientation == 6 || orientation == 7 {
				sx = p.width - 1 - sx
			}
			u, v := sx, sy
			if orientation >= 5 {
				u, v = v, u
			}
			var r, g, b, a uint32
			if pixels != nil {
				r, g, b, a = pixels.RGBA64At(u, v).RGBA()
			} else {
				r, g, b, a = src.At(u, v).RGBA()
			}
			// RGBA returns premultiplied 16-bit channels.
			bg := (65535 - a) * matte / 255
			p.pixels.SetRGBA(x, y, color.RGBA{uint8((r + bg) >> 8), uint8((g + bg) >> 8), uint8((b + bg) >> 8), 255})
		}
	}
}

// Render fits the image to width, treating a cell as two square samples.
// Return nil rather than stretching an extreme aspect ratio to fill a cell.
func (p *Picture) Render(width int) [][]Cell {
	cols := min(width, maxCols)
	if cols < 1 {
		return nil
	}
	if p.pixels != nil {
		cols = min(cols, 2*p.width)
	}
	rows := (cols*p.height + p.width) / (2 * p.width)
	if rows > maxRows {
		rows = maxRows
		cols = (2*rows*p.width + p.height/2) / p.height
	}
	if cols == 0 || rows == 0 {
		return nil
	}
	if p.svg != nil {
		cells, ok := drawSVG(p.svg, cols, rows, color.RGBA{matte, matte, matte, 255})
		if !ok {
			return nil
		}
		return cells
	}
	lines := newCells(cols, rows)
	for y, line := range lines {
		for x := range line {
			line[x] = halfBlock(p.average(x, 2*y, cols, 2*rows), p.average(x, 2*y+1, cols, 2*rows))
		}
	}
	return lines
}

// Average before quantizing to avoid losing fine features during reduction.
func (p *Picture) average(x, y, cols, lines int) uint8 {
	w, h := p.pixels.Rect.Dx(), p.pixels.Rect.Dy()
	x0, y0 := x*w/cols, y*h/lines
	x1, y1 := max(x0+1, (x+1)*w/cols), max(y0+1, (y+1)*h/lines)
	var r, g, b int
	for j := y0; j < y1; j++ {
		for i := x0; i < x1; i++ {
			c := p.pixels.RGBAAt(i, j)
			r += int(c.R)
			g += int(c.G)
			b += int(c.B)
		}
	}
	n := (x1 - x0) * (y1 - y0)
	return palette(color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255})
}

// The nearest xterm color is either the nearest point in the 6×6×6 RGB
// cube or the nearest gray to the channel mean. Compare squared distances.
func palette(c color.RGBA) uint8 {
	cube := func(v int) (int, int) {
		if v < 48 {
			return 0, 0
		}
		i := max(1, (v-55+20)/40)
		return i, 55 + 40*i
	}
	r, g, b := int(c.R), int(c.G), int(c.B)
	ri, rc := cube(r)
	gi, gc := cube(g)
	bi, bc := cube(b)
	i := min(23, max(0, (r+g+b-3*8+15)/30))
	gray := 8 + 10*i
	sq := func(n int) int { return n * n }
	if sq(r-gray)+sq(g-gray)+sq(b-gray) < sq(r-rc)+sq(g-gc)+sq(b-bc) {
		return uint8(232 + i)
	}
	return uint8(16 + 36*ri + 6*gi + bi)
}
