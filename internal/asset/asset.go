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
	"image/jpeg"
	"image/png"
	"strings"
)

const (
	MaxBytes  = 8 << 20
	maxSide   = 8192
	maxPixels = 16 << 20
)

// Set maps explicitly granted document-relative names to immutable snapshots.
type Set map[string]Image

type Image struct {
	url, digest string
	pixels      int
}

func (i Image) DataURL() string { return i.url }
func (i Image) Digest() string  { return i.digest }
func (i Image) Pixels() int     { return i.pixels }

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
	var pixels int
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		media = "image/png"
		payload, pixels = decodePNG(data)
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		media = "image/jpeg"
		if !jpegFrame(data) {
			return Image{}, errInvalid
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err == nil && dimensions(cfg.Width, cfg.Height) {
			if _, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
				payload, pixels = data, cfg.Width*cfg.Height
			}
		}
	default:
		media = "image/svg+xml"
		payload, pixels = decodeSVG(data)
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
	return Image{url: url.String(), digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), pixels: pixels}, nil
}

var errInvalid = errors.New("invalid or unsupported image")

func decodePNG(data []byte) ([]byte, int) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || !dimensions(cfg.Width, cfg.Height) {
		return nil, 0
	}
	// image/png checks chunk framing and checksums, but ignores unknown
	// chunks. Reject animation and unsupported critical chunks, and leave
	// compressed profiles and text out of the browser's decoding workload.
	var filtered []byte
	keep := 0
	for pos, chunks := 8, 0; pos < len(data); chunks++ {
		if chunks >= 8192 || len(data)-pos < 12 {
			return nil, 0
		}
		n := binary.BigEndian.Uint32(data[pos:])
		if n > uint32(len(data)-pos-12) {
			return nil, 0
		}
		end := pos + 12 + int(n)
		kind := data[pos+4 : pos+8]
		switch string(kind) {
		case "IHDR", "PLTE", "IDAT", "IEND", "tRNS", "eXIf", "gAMA", "cHRM", "sRGB", "pHYs":
		case "acTL", "fcTL", "fdAT":
			return nil, 0
		default:
			if kind[0] < 'a' || kind[0] > 'z' {
				return nil, 0
			}
			if filtered == nil {
				filtered = make([]byte, 0, len(data)-(end-pos))
			}
			filtered = append(filtered, data[keep:pos]...)
			keep = end
		}
		pos = end
	}
	r := bytes.NewReader(data)
	if _, err := png.Decode(r); err != nil || r.Len() != 0 {
		return nil, 0
	}
	if filtered != nil {
		data = append(filtered, data[keep:]...)
	}
	return data, cfg.Width * cfg.Height
}

// jpeg.Decode reads ahead and tolerates trailing data. Walk the marker lengths
// (including arbitrary binary metadata) to require a single complete stream
// and cap the number of passes over a progressive image before decoding.
func jpegFrame(data []byte) bool {
	data = data[2:] // SOI
	scans := 0
	inScan := false
	for len(data) > 0 {
		if inScan {
			i := bytes.IndexByte(data, 0xff)
			if i < 0 {
				return false
			}
			data = data[i:]
		}
		if data[0] != 0xff {
			return false
		}
		for len(data) > 0 && data[0] == 0xff {
			data = data[1:]
		}
		if len(data) == 0 {
			return false
		}
		marker := data[0]
		data = data[1:]
		if marker == 0 || marker >= 0xd0 && marker <= 0xd7 {
			if !inScan {
				return false
			}
			continue // stuffed byte or restart marker
		}
		if marker == 0xd9 {
			return scans > 0 && len(data) == 0
		}
		if len(data) < 2 {
			return false
		}
		n := int(binary.BigEndian.Uint16(data))
		if n < 2 || n > len(data) {
			return false
		}
		data = data[n:]
		inScan = marker == 0xda
		if inScan {
			scans++
			if scans > 32 {
				return false
			}
		}
	}
	return false
}
