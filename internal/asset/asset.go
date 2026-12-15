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
	// Even DecodeConfig skips arbitrary ancillary chunks. Read dimensions
	// only from the mandatory first IHDR and bound the stream before decoding.
	if len(data) < 33 || binary.BigEndian.Uint32(data[8:]) != 13 || string(data[12:16]) != "IHDR" {
		return nil, 0
	}
	w, h := int(binary.BigEndian.Uint32(data[16:])), int(binary.BigEndian.Uint32(data[20:]))
	if !dimensions(w, h) {
		return nil, 0
	}
	indexed := data[25] == 3
	seen := make(map[string]bool)
	var filtered []byte
	keep, idatEnd := 0, 0
	for pos, chunks := 33, 1; pos < len(data); chunks++ {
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
		case "IDAT":
			if idatEnd != 0 && pos != idatEnd || indexed && !seen["PLTE"] {
				return nil, 0
			}
			idatEnd = end
		case "IEND":
			if idatEnd == 0 || n != 0 || end != len(data) {
				return nil, 0
			}
			if filtered != nil {
				data = append(filtered, data[keep:]...)
			}
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				return nil, 0
			}
			return data, w * h
		default:
			if !orderedPNGChunk(kind, seen, indexed, idatEnd != 0) {
				return nil, 0
			}
		}

		switch string(kind) {
		case "PLTE", "IDAT", "tRNS", "eXIf":
		case "gAMA":
			if n != 4 || binary.BigEndian.Uint32(data[pos+8:]) == 0 {
				return nil, 0
			}
		case "cHRM":
			if n != 32 {
				return nil, 0
			}
		case "sRGB":
			if n != 1 || data[pos+8] > 3 {
				return nil, 0
			}
		case "pHYs":
			if n != 9 || data[pos+16] > 1 {
				return nil, 0
			}
		default:
			// Strip text, compressed profiles and other ancillary data.
			// image/png will only verify checksums on the retained chunks.
			if crc32.ChecksumIEEE(data[pos+4:end-4]) != binary.BigEndian.Uint32(data[end-4:]) {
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
	return nil, 0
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

// jpeg.Decode reads ahead and tolerates trailing data. Walk the marker lengths
// (including arbitrary binary metadata) to require a single complete stream
// and cap the number of passes over a progressive image before decoding.
func jpegFrame(data []byte) bool {
	data = data[2:] // SOI
	// Each component selects one of four quantization tables. Go can
	// reconstruct pixels with an undeclared (all-zero) table.
	var componentTable [256]byte
	var tables byte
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
		segment := data[2:n]
		data = data[n:]
		inScan = marker == 0xda
		switch marker {
		case 0xdb: // DQT
			declared := jpegQuantizationTables(segment)
			if declared == 0 {
				return false
			}
			tables |= declared
		case 0xc0, 0xc1, 0xc2: // SOF: baseline, extended sequential, progressive
			if len(segment) < 9 || segment[5] > 4 || len(segment) != 6+3*int(segment[5]) {
				return false
			}
			for i := 6; i < len(segment); i += 3 {
				id, selector := segment[i], segment[i+2]
				if selector > 3 {
					return false
				}
				componentTable[id] = 1 << selector
			}
		case 0xda: // SOS: tables may be defined after SOF, but not after use.
			scans++
			if scans > 32 || len(segment) < 6 || len(segment) != 4+2*int(segment[0]) {
				return false
			}
			for i := range int(segment[0]) {
				if tables&componentTable[segment[1+2*i]] == 0 {
					return false
				}
			}
		}
	}
	return false
}

// A DQT segment contains one or more 64-entry tables. Return a bit per
// declared table, or zero for a malformed segment.
func jpegQuantizationTables(segment []byte) byte {
	var tables byte
	for len(segment) > 0 {
		precision, id := segment[0]>>4, segment[0]&15
		segment = segment[1:]
		if precision > 1 || id > 3 {
			return 0
		}
		size := 64 << precision
		if len(segment) < size {
			return 0
		}
		if precision == 0 {
			if bytes.IndexByte(segment[:size], 0) >= 0 {
				return 0
			}
		} else {
			for i := 0; i < size; i += 2 {
				if binary.BigEndian.Uint16(segment[i:]) == 0 {
					return 0
				}
			}
		}
		tables |= 1 << id
		segment = segment[size:]
	}
	return tables
}
