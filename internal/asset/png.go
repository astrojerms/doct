package asset

import (
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
)

func validPNGDeclaration(kind string, data []byte) bool {
	switch kind {
	case "gAMA":
		return len(data) == 4 && binary.BigEndian.Uint32(data) != 0
	case "cHRM":
		return len(data) == 32
	case "sRGB":
		return len(data) == 1 && data[0] <= 3
	case "pHYs":
		return len(data) == 9 && data[8] <= 1
	case "cICP":
		// PNG 3 §11.3.2.6: H.273 primaries and transfer codes, RGB
		// (identity matrix) and a narrow/full range flag.
		if len(data) != 4 || data[2] != 0 || data[3] > 1 {
			return false
		}
		p, t := data[0], data[1]
		return (p == 1 || p == 2 || p >= 4 && p <= 12 || p == 22) &&
			(t == 1 || t == 2 || t >= 4 && t <= 18)
	}
	return false
}

// Present the already bounded decoded pixels to the encoder in display
// order. Don't allocate a second full raster or convert through 8-bit RGBA.
type orientedPNG struct {
	image.Image
	bounds      image.Rectangle
	orientation uint16
}

func (p orientedPNG) Bounds() image.Rectangle { return p.bounds }

// Map a display position back to the original row and column (TIFF 274).
func (p orientedPNG) source(x, y int) (int, int) {
	switch p.orientation {
	case 2, 3, 6, 7:
		x = p.bounds.Dx() - 1 - x
	}
	switch p.orientation {
	case 3, 4, 7, 8:
		y = p.bounds.Dy() - 1 - y
	}
	if p.orientation >= 5 {
		return y, x
	}
	return x, y
}

func (p orientedPNG) At(x, y int) color.Color { return p.Image.At(p.source(x, y)) }

// Forward the decoded image's opacity check to avoid a second At scan.
func (p orientedPNG) Opaque() bool {
	return p.Image.(interface{ Opaque() bool }).Opaque()
}

// image/png needs the palette indices as well as the color model.
type orientedPalette struct {
	orientedPNG
	palette *image.Paletted
}

func (p orientedPalette) ColorIndexAt(x, y int) uint8 {
	return p.palette.ColorIndexAt(p.source(x, y))
}

type pngBuffer []byte

func (b *pngBuffer) Write(p []byte) (int, error) {
	if len(p) > MaxBytes-len(*b) {
		return 0, errInvalid
	}
	*b = append(*b, p...)
	return len(p), nil
}

func encodeOrientedPNG(decoded image.Image, bounds image.Rectangle, orientation uint16, declarations [][]byte) []byte {
	view := orientedPNG{decoded, bounds, orientation}
	var pixels image.Image = view
	if pal, ok := decoded.(*image.Paletted); ok {
		pixels = orientedPalette{view, pal}
	}
	// Reserve space inside the output limit, then move only the signature
	// and IHDR so the declarations precede any palette and pixel data.
	reserved := 0
	for _, chunk := range declarations {
		reserved += len(chunk)
	}
	out := make(pngBuffer, reserved)
	if err := png.Encode(&out, pixels); err != nil {
		return nil
	}
	copy(out[:33], out[reserved:])
	pos := 33
	for _, chunk := range declarations {
		dst := out[pos : pos+len(chunk)]
		copy(dst, chunk)
		if orientation >= 5 && string(chunk[4:8]) == "pHYs" {
			// Pixel densities follow the new axes.
			copy(dst[8:12], chunk[12:16])
			copy(dst[12:16], chunk[8:12])
			binary.BigEndian.PutUint32(dst[17:], crc32.ChecksumIEEE(dst[4:17]))
		}
		pos += len(chunk)
	}
	return out
}
