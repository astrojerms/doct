package asset

import (
	"bytes"
	"encoding/binary"
)

// jpeg.Decode reads ahead, recovers from some framing errors and checks
// Huffman symbols only as needed. Validate headers before letting it decode
// the coefficients. Bound both metadata and work building decoder tables.
const maxJPEGHeaders = 8192

type jpegSpan struct{ start, end int }

type jpegHeaders struct {
	orientation   uint16
	app1          []jpegSpan
	count, scans  int
	mode          byte
	components    []byte // SOF triples: ID, sampling factors, quantizer ID
	quant, dc, ac byte   // one bit per declared table in each class
	// DQT and DHT may precede SOF. Remember mode-specific requirements.
	extended, eobRuns bool
	// For each component and coefficient, zero means unseen; otherwise
	// store the low bit of the last scan plus one (T.81 G.1.1.1).
	position [4][64]byte
}

// Some browsers stop looking for EXIF at the first APP1, even if it's
// XMP. Publish just the orientation used for layout, without transcoding
// the scans or dropping color profiles in other application segments.
func (h *jpegHeaders) display(data []byte) []byte {
	if len(h.app1) == 0 {
		return data
	}
	var tag []byte
	if h.orientation > 1 {
		tag = []byte{
			0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
			'M', 'M', 0, 42, 0, 0, 0, 8, // TIFF header
			0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, // one SHORT: Orientation
			0, byte(h.orientation), 0, 0, 0, 0, 0, 0,
		}
	}
	size := len(data) + len(tag)
	for _, span := range h.app1 {
		size -= span.end - span.start
	}
	// A readable IFD may lack the final four-byte next-directory offset.
	if size > MaxBytes {
		return nil
	}
	out := make([]byte, 0, size)
	out = append(out, data[:2]...) // SOI
	out = append(out, tag...)
	keep := 2
	for _, span := range h.app1 {
		out = append(out, data[keep:span.start]...)
		keep = span.end
	}
	return append(out, data[keep:]...)
}

func (h *jpegHeaders) frame(data []byte) bool {
	size := len(data)
	data = data[2:] // SOI
	var inScan, hasData, restarts bool
	var nextRestart byte
	for len(data) > 0 {
		if inScan {
			i := bytes.IndexByte(data, 0xff)
			if i < 0 {
				return false
			}
			hasData = hasData || i > 0
			data = data[i:]
		}
		if data[0] != 0xff {
			return false
		}
		n := 1
		for n < len(data) && data[n] == 0xff {
			n++
		}
		if n == len(data) {
			return false
		}
		start := size - len(data)
		marker := data[n]
		data = data[n+1:]
		if marker == 0 { // byte-stuffed 0xff, not a marker
			if !inScan || n != 1 {
				return false
			}
			hasData = true
			continue
		}
		if inScan && !hasData {
			return false
		}
		if marker >= 0xd0 && marker <= 0xd7 {
			if !inScan || !restarts || marker != nextRestart {
				return false
			}
			nextRestart = 0xd0 + ((marker + 1) & 7)
			hasData = false
			continue
		}
		if marker == 0xd9 {
			return len(data) == 0 && h.complete()
		}
		h.count++
		if h.count > maxJPEGHeaders || len(data) < 2 {
			return false
		}
		n = int(binary.BigEndian.Uint16(data))
		if n < 2 || n > len(data) {
			return false
		}
		segment := data[2:n]
		data = data[n:]
		inScan = marker == 0xda
		switch marker {
		case 0xe1: // APP1
			h.app1 = append(h.app1, jpegSpan{start, size - len(data)})
			if h.scans == 0 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
				h.orientation = exifOrientation(segment[6:])
			}
		case 0xdb: // DQT
			if !h.quantizationTables(segment) {
				return false
			}
		case 0xc4: // DHT
			if !h.huffmanTables(segment) {
				return false
			}
		case 0xc0, 0xc1, 0xc2: // SOF: baseline, extended sequential, progressive
			if h.mode != 0 || len(segment) < 9 || segment[5] > 4 || len(segment) != 6+3*int(segment[5]) {
				return false
			}
			h.mode, h.components = marker, segment[6:]
		case 0xdd: // DRI
			if len(segment) != 2 {
				return false
			}
			restarts = binary.BigEndian.Uint16(segment) != 0
		case 0xda: // SOS
			if !h.scan(segment) {
				return false
			}
			hasData, nextRestart = false, 0xd0
		}
	}
	return false
}

func (h *jpegHeaders) complete() bool {
	if h.scans == 0 || h.mode == 0xc0 && h.extended || h.mode != 0xc2 && h.eobRuns {
		return false
	}
	for i := range len(h.components) / 3 {
		if h.position[i][0] == 0 { // every component needs at least a DC scan
			return false
		}
	}
	return true
}

func (h *jpegHeaders) scan(segment []byte) bool {
	h.scans++
	if h.scans > 32 || len(segment) < 6 || len(segment) != 4+2*int(segment[0]) {
		return false
	}
	params := segment[len(segment)-3:]
	start, end, high, low := params[0], params[1], params[2]>>4, params[2]&15
	if h.mode != 0xc2 {
		// Go ignores these fields entirely in sequential scans.
		if start != 0 || end != 63 || high != 0 || low != 0 {
			return false
		}
	} else {
		if start > end || end > 63 || start == 0 && end != 0 || start != 0 && segment[0] != 1 {
			return false
		}
		if low > 13 || high != 0 && high != low+1 {
			return false
		}
	}

	// Interleaved components must follow frame order (T.81 B.2.3).
	i := 0
	for j := 1; j < len(segment)-3; j += 2 {
		for i < len(h.components)/3 && h.components[3*i] != segment[j] {
			i++
		}
		if i == len(h.components)/3 || h.quant&(1<<h.components[3*i+2]) == 0 {
			return false
		}
		// DC refinement uses raw bits; AC scans never need a DC table.
		dc, ac := segment[j+1]>>4, segment[j+1]&15
		if start == 0 && high == 0 && h.dc&(1<<dc) == 0 || end != 0 && h.ac&(1<<ac) == 0 {
			return false
		}
		positions := &h.position[i]
		if start != 0 && positions[0] == 0 {
			return false
		}
		for k := start; k <= end; k++ {
			if high == 0 && positions[k] != 0 || high != 0 && positions[k] != high+1 {
				return false
			}
			positions[k] = low + 1
		}
		i++
	}
	return true
}

// Each DHT definition consists of a class and ID, 16 counts by code
// length, then exactly that many symbols (T.81 B.2.4.2 and Annex C).
func (h *jpegHeaders) huffmanTables(segment []byte) bool {
	if len(segment) == 0 {
		return false
	}
	for len(segment) > 0 {
		h.count++
		if h.count > maxJPEGHeaders || len(segment) < 17 {
			return false
		}
		class, id := segment[0]>>4, segment[0]&15
		if class > 1 || id > 3 {
			return false
		}
		free, count := 1, 0
		for _, n := range segment[1:17] {
			// Each free prefix has two children. The all-ones code
			// is reserved for padding, so even an exact fill is invalid.
			free = 2*free - int(n)
			if free <= 0 {
				return false
			}
			count += int(n)
		}
		segment = segment[17:]
		if count == 0 || count > 256 || count > len(segment) {
			return false
		}
		// Only 8-bit JPEG is supported. DC categories are 0..11; AC
		// magnitudes are 1..10, with zero reserved for EOB and ZRL.
		var seen [256]bool
		for _, symbol := range segment[:count] {
			if seen[symbol] || class == 0 && symbol > 11 || class == 1 && symbol&15 > 10 {
				return false
			}
			seen[symbol] = true
			if class == 1 && symbol&15 == 0 && symbol != 0 && symbol != 0xf0 {
				h.eobRuns = true // progressive EOB runs (T.81 G.1.2.2)
			}
		}
		h.extended = h.extended || id > 1
		if class == 0 {
			h.dc |= 1 << id
		} else {
			h.ac |= 1 << id
		}
		segment = segment[count:]
	}
	return true
}

// A DQT segment contains one or more 64-entry tables. Go can reconstruct
// pixels with an undeclared (all-zero) table or zero quantization steps.
func (h *jpegHeaders) quantizationTables(segment []byte) bool {
	if len(segment) == 0 {
		return false
	}
	for len(segment) > 0 {
		h.count++
		precision, id := segment[0]>>4, segment[0]&15
		segment = segment[1:]
		if h.count > maxJPEGHeaders || precision > 1 || id > 3 {
			return false
		}
		size := 64 << precision
		if len(segment) < size {
			return false
		}
		if precision == 0 {
			if bytes.IndexByte(segment[:size], 0) >= 0 {
				return false
			}
		} else {
			h.extended = true
			for i := 0; i < size; i += 2 {
				if binary.BigEndian.Uint16(segment[i:]) == 0 {
					return false
				}
			}
		}
		h.quant |= 1 << id
		segment = segment[size:]
	}
	return true
}
