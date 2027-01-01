// Package asset validates image bytes for isolated, offline display. It does
// not open files or resolve references in Markdown.
package asset

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"

	"github.com/astrojerms/doct/internal/portable/pathcheck"
)

const (
	MaxBytes  = 8 << 20
	maxSide   = 8192
	maxPixels = 16 << 20
)

// ValidPath checks the spelling of a potential local image reference. It
// neither opens the path nor grants access to its contents.
func ValidPath(name string) bool {
	return pathcheck.Paths(nil).Image(name, nil)
}

// Set maps explicitly granted document-relative names to immutable snapshots.
type Set map[string]Image

type Image struct {
	url, digest, svgAlt string
	width, height       int
}

func (i Image) DataURL() string { return i.url }
func (i Image) Digest() string  { return i.digest }
func (i Image) Pixels() int     { return i.width * i.height }

// SHA256 returns the lowercase hex digest of the original admitted bytes,
// not of the passive display payload. An absent snapshot has no digest.
func (i Image) SHA256() string { return strings.TrimPrefix(i.digest, "sha256:") }

// Dimensions returns the display size after applying image orientation.
func (i Image) Dimensions() (int, int) { return i.width, i.height }

// SVGAlt returns the admitted root SVG title, or its description if untitled.
func (i Image) SVGAlt() string { return i.svgAlt }

func dimensions(w, h int) bool {
	return w > 0 && h > 0 && w <= maxSide && h <= maxSide && w*h <= maxPixels
}

// Decode snapshots one image without retaining the caller's buffer. The digest
// identifies the file, not the display representation. Never forward a parser
// error: it can include parts of the file.
func Decode(data []byte) (Image, error) {
	if len(data) == 0 || len(data) > MaxBytes {
		return Image{}, errInvalid
	}
	var payload []byte
	var media string
	var img Image
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		media = "image/png"
		payload = img.decodePNG(data)
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		media = "image/jpeg"
		var headers jpegHeaders
		if !headers.frame(data) {
			return Image{}, errInvalid
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err == nil && dimensions(cfg.Width, cfg.Height) {
			if _, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
				payload = headers.display(data)
				img.width, img.height = cfg.Width, cfg.Height
				if headers.orientation >= 5 {
					img.width, img.height = img.height, img.width
				}
			}
		}
	default:
		media = "image/svg+xml"
		payload = img.decodeSVG(data)
	}
	if len(payload) == 0 {
		return Image{}, errInvalid
	}
	var url strings.Builder
	prefix := "data:" + media + ";base64,"
	url.Grow(len(prefix) + base64.StdEncoding.EncodedLen(len(payload)))
	url.WriteString(prefix)
	enc := base64.NewEncoder(base64.StdEncoding, &url)
	enc.Write(payload)
	enc.Close()
	img.url = url.String()
	img.digest = fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	return img, nil
}

var errInvalid = errors.New("invalid or unsupported image")

func (img *Image) decodePNG(data []byte) []byte {
	// Even DecodeConfig skips arbitrary ancillary chunks. Read dimensions
	// only from the mandatory first IHDR and bound the stream before decoding.
	if len(data) < 33 || binary.BigEndian.Uint32(data[8:]) != 13 || string(data[12:16]) != "IHDR" {
		return nil
	}
	w, h := int(binary.BigEndian.Uint32(data[16:])), int(binary.BigEndian.Uint32(data[20:]))
	if !dimensions(w, h) {
		return nil
	}
	depth, mode := data[24], data[25]
	indexed := mode == 3
	var paletteSize int
	var orientation uint16
	// Only fixed-size, singleton display declarations survive re-encoding.
	declarations := make([][]byte, 0, 5)
	seen := make(map[string]bool)
	var filtered []byte
	keep, idatEnd := 0, 0
	for pos, chunks := 33, 1; pos < len(data); chunks++ {
		if chunks >= 8192 || len(data)-pos < 12 {
			return nil
		}
		n := binary.BigEndian.Uint32(data[pos:])
		if n > uint32(len(data)-pos-12) {
			return nil
		}
		end := pos + 12 + int(n)
		kind := data[pos+4 : pos+8]
		switch string(kind) {
		case "IDAT":
			if idatEnd != 0 && pos != idatEnd || indexed && !seen["PLTE"] {
				return nil
			}
			idatEnd = end
		case "IEND":
			if idatEnd == 0 || n != 0 || end != len(data) {
				return nil
			}
			if filtered != nil {
				data = append(filtered, data[keep:]...)
			}
			decoded, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				return nil
			}
			// image/png extends the palette for out-of-range pixel indices.
			if pal, ok := decoded.(*image.Paletted); ok && len(pal.Palette) != paletteSize {
				return nil
			}
			img.width, img.height = w, h
			if orientation <= 1 {
				return data
			}
			if orientation >= 5 {
				img.width, img.height = h, w
			}
			return encodeOrientedPNG(decoded, image.Rect(0, 0, img.width, img.height), orientation, declarations)
		default:
			if !orderedPNGChunk(kind, seen, indexed, idatEnd != 0) {
				return nil
			}
		}

		switch string(kind) {
		case "IDAT":
		case "PLTE":
			paletteSize = int(n) / 3
		case "tRNS":
			if !validTransparency(data[pos+8:end-4], mode, depth, paletteSize) {
				return nil
			}
		case "gAMA", "cHRM", "sRGB", "cICP", "pHYs":
			if !validPNGDeclaration(string(kind), data[pos+8:end-4]) {
				return nil
			}
			declarations = append(declarations, data[pos:end])
		case "eXIf":
			orientation = exifOrientation(data[pos+8 : end-4])
			// PNG decoders disagree about EXIF. Apply it exactly once here.
			fallthrough
		default:
			// Strip text, compressed profiles and other ancillary data.
			// image/png will only verify checksums on the retained chunks.
			if crc32.ChecksumIEEE(data[pos+4:end-4]) != binary.BigEndian.Uint32(data[end-4:]) {
				return nil
			}
			if filtered == nil {
				filtered = make([]byte, 0, len(data)-(end-pos))
			}
			filtered = append(filtered, data[keep:pos]...)
			keep = end
		}
		pos = end
	}
	return nil
}

func validTransparency(value []byte, mode, depth byte, paletteSize int) bool {
	switch mode {
	case 3: // indexed: one alpha per entry; omitted trailing entries are opaque
		return len(value) > 0 && len(value) <= paletteSize
	case 0, 2: // grayscale or RGB: one transparent color at the IHDR depth
		if mode == 0 && len(value) != 2 || mode == 2 && len(value) != 6 {
			return false
		}
		for len(value) > 0 {
			if binary.BigEndian.Uint16(value)>>depth != 0 {
				return false
			}
			value = value[2:]
		}
		return true
	default: // images with an alpha channel cannot carry tRNS
		return false
	}
}

// EXIF stores the primary image orientation in TIFF IFD0. Read only that
// directory, not thumbnails or nested offsets. Zero means absent or invalid.
func exifOrientation(data []byte) uint16 {
	if len(data) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(data[:4]) {
	case "II\x2a\x00":
		order = binary.LittleEndian
	case "MM\x00\x2a":
		order = binary.BigEndian
	default:
		return 0
	}
	offset := order.Uint32(data[4:])
	if offset < 8 || offset > uint32(len(data)-2) {
		return 0
	}
	dir := data[offset:]
	count := int(order.Uint16(dir))
	dir = dir[2:]
	if count > len(dir)/12 {
		return 0
	}
	for range count {
		if order.Uint16(dir) == 0x112 && order.Uint16(dir[2:]) == 3 && order.Uint32(dir[4:]) == 1 {
			orientation := order.Uint16(dir[8:])
			if orientation <= 8 {
				return orientation
			}
			return 0
		}
		dir = dir[12:]
	}
	return 0
}

// Check placement in the original stream, before filtering can hide an
// ordering error. Only known singletons need an entry in seen.
func orderedPNGChunk(kind []byte, seen map[string]bool, indexed, afterIDAT bool) bool {
	switch string(kind) {
	case "acTL", "fcTL", "fdAT":
		return false
	case "PLTE":
		if seen["tRNS"] || seen["bKGD"] {
			return false
		}
	case "cHRM", "cICP", "gAMA", "iCCP", "mDCV", "cLLI", "sBIT", "sRGB":
		if seen["PLTE"] {
			return false
		}
	case "bKGD", "tRNS", "hIST":
		if (indexed || string(kind) == "hIST") && !seen["PLTE"] {
			return false
		}
	case "eXIf", "pHYs", "tIME":
	case "sPLT":
		return !afterIDAT
	default:
		// Unsupported critical chunks (including a second IHDR) and
		// malformed type codes are not ignorable ancillary data.
		for _, c := range kind {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				return false
			}
		}
		return kind[0] >= 'a' && kind[2] <= 'Z'
	}
	if afterIDAT && string(kind) != "tIME" || seen[string(kind)] {
		return false
	}
	seen[string(kind)] = true
	return true
}
