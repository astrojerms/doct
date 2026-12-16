package asset

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"
)

func jpegSegment(marker byte, body ...byte) []byte {
	header := []byte{0xff, marker, 0, 0}
	binary.BigEndian.PutUint16(header[2:], uint16(len(body)+2))
	return append(header, body...)
}

func TestJPEGDisplayOrientation(t *testing.T) {
	photo := raster(t, "jpeg", 13)
	icc := jpegSegment(0xe2, []byte("ICC_PROFILE\x00\x01\x01profile")...)
	xmp := jpegSegment(0xe1, []byte("http://ns.adobe.com/xap/1.0/\x00private")...)
	exif := func(value uint16) []byte {
		tag := append([]byte("Exif\x00\x00"), exifTag(binary.LittleEndian, value)...)
		return jpegSegment(0xe1, append(tag, "private"...)...)
	}
	// Only the last EXIF before the scan determines the display orientation.
	// Keep profile and scan bytes intact, including when stripping a late APP1.
	for value := uint16(1); value <= 8; value++ {
		data := bytes.Join([][]byte{
			photo[:2], xmp, exif(3), icc, exif(value), photo[2 : len(photo)-2], exif(7), photo[len(photo)-2:],
		}, nil)
		got := snapshot(t, data, "image/jpeg", 26)
		want := bytes.Join([][]byte{photo[:2], icc, photo[2:]}, nil)
		if value != 1 {
			tag := append([]byte("Exif\x00\x00"), exifTag(binary.BigEndian, value)...)
			want = bytes.Join([][]byte{photo[:2], jpegSegment(0xe1, tag...), icc, photo[2:]}, nil)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("orientation %d: want only the display orientation, profile and original JPEG data", value)
		}
	}
}

func TestJPEGHuffmanTables(t *testing.T) {
	// Only DC category 0 and AC end-of-block are used. A decoder that
	// checks symbols only when encountered misses corrupt table entries.
	gray := image.NewGray(image.Rect(0, 0, 8, 8))
	for i := range gray.Pix {
		gray.Pix[i] = 128
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gray, nil); err != nil {
		t.Fatal(err)
	}
	photo := buf.Bytes()
	dht := bytes.Index(photo, []byte{0xff, 0xc4})
	sos := bytes.Index(photo, []byte{0xff, 0xda})
	change := func(at int, value byte) []byte {
		data := bytes.Clone(photo)
		data[at] = value
		return data
	}
	// Add a definition before SOF, even if a later DHT replaces it.
	insert := func(table []byte) []byte {
		return bytes.Join([][]byte{photo[:2], jpegSegment(0xc4, table...), photo[2:]}, nil)
	}
	table := func(id, oneBit, twoBit byte, symbols ...byte) []byte {
		header := make([]byte, 17)
		header[0], header[1], header[2] = id, oneBit, twoBit
		return insert(append(header, symbols...))
	}
	for name, malformed := range map[string][]byte{
		"unused DC symbol":      change(dht+32, 0x8b),
		"DC category":           change(dht+32, 12),
		"duplicate symbol":      change(dht+32, 10),
		"AC magnitude":          change(sos-1, 0xfb),
		"sequential EOB run":    change(sos-1, 0x10),
		"missing DC":            change(sos+6, 0x10),
		"missing AC":            change(sos+6, 0x01),
		"empty segment":         insert(nil),
		"empty table":           insert(make([]byte, 17)),
		"truncated table":       insert([]byte{0, 1}),
		"missing symbol":        table(0, 1, 0),
		"invalid class":         table(0x20, 1, 0, 0),
		"nonbaseline ID":        table(2, 1, 0, 0),
		"all ones code":         table(0, 1, 2, 0, 1, 2),
		"oversubscribed":        table(0, 1, 3, 0, 1, 2, 3),
		"sequential start":      change(sos+7, 1),
		"sequential end":        change(sos+8, 0),
		"sequential refinement": change(sos+9, 1),
		"repeated scan":         bytes.Join([][]byte{photo[:len(photo)-2], photo[sos:]}, nil),
	} {
		t.Run(name, func(t *testing.T) { reject(t, malformed) })
	}
}

func TestJPEGExtendedQuantizer(t *testing.T) {
	photo := raster(t, "jpeg", 8)
	dqt := bytes.Index(photo, []byte{0xff, 0xdb})
	sof := bytes.Index(photo, []byte{0xff, 0xc0})
	// Expand table 0 to 16-bit entries without changing its values.
	wide := make([]byte, 129)
	wide[0] = 0x10
	for i, value := range photo[dqt+5 : dqt+5+64] {
		wide[2+2*i] = value
	}
	segment := jpegSegment(0xdb, wide...)
	data := bytes.Join([][]byte{photo[:dqt], segment, photo[sof:]}, nil)
	reject(t, data) // not a baseline table
	data[dqt+len(segment)+1] = 0xc1
	snapshot(t, data, "image/jpeg", 16)
}

func TestJPEGScanComponents(t *testing.T) {
	// Three full-resolution components, each a single zero block using
	// the default luminance codes: DC 00, EOB 1010, two padding bits.
	photo := raster(t, "jpeg", 8)
	sof := bytes.Index(photo, []byte{0xff, 0xc0})
	dht := bytes.Index(photo, []byte{0xff, 0xc4})
	sos := bytes.Index(photo, []byte{0xff, 0xda})
	frame := jpegSegment(0xc1, 8, 0, 8, 0, 8, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0)
	header := bytes.Join([][]byte{photo[:sof], frame, photo[dht:sos]}, nil)
	single := func(id byte) []byte {
		return append(jpegSegment(0xda, 1, id, 0, 0, 63, 0), 0x2b)
	}
	eoi := []byte{0xff, 0xd9}
	valid := bytes.Join([][]byte{header, single(1), single(2), single(3), eoi}, nil)
	snapshot(t, valid, "image/jpeg", 64)
	reject(t, bytes.Join([][]byte{header, single(1), single(2), eoi}, nil))
	// The interleaved selectors must follow frame order, even when all
	// three blocks are identical and the entropy decoder can't tell.
	swapped := jpegSegment(0xda, 3, 2, 0, 1, 0, 3, 0, 0, 63, 0)
	reject(t, bytes.Join([][]byte{header, swapped, {0x28, 0xa2, 0xbf}, eoi}, nil))
}

func TestJPEGMarkerFraming(t *testing.T) {
	photo := raster(t, "jpeg", 16)
	sos := bytes.Index(photo, []byte{0xff, 0xda})
	// Two independently coded gray blocks, restart interval one.
	dri := jpegSegment(0xdd, 0, 1)
	scan := photo[sos : sos+10]
	blocks := []byte{0x2b, 0xff, 0xd0, 0x2b, 0xff, 0xd9}
	valid := bytes.Join([][]byte{photo[:sos], dri, scan, blocks}, nil)
	snapshot(t, valid, "image/jpeg", 32)
	reject(t, bytes.Join([][]byte{photo[:len(photo)-2], {0xff, 0xd0, 0xff, 0xd9}}, nil))
	comments := bytes.Repeat(jpegSegment(0xfe), 8192)
	reject(t, bytes.Join([][]byte{photo[:2], comments, photo[2:]}, nil))
	// A single marker can require thousands of decoder table builds.
	table := make([]byte, 18)
	table[0], table[1] = 1, 1
	packed := jpegSegment(0xc4, bytes.Repeat(table, 3000)...)
	reject(t, bytes.Join([][]byte{photo[:2], packed, packed, packed, photo[2:]}, nil))
}

func TestJPEGProgressiveScans(t *testing.T) {
	// Two gray blocks. Use the one-bit code 0 for DC category 0, then
	// for an EOB run of two blocks (extra bit 0), then for single EOBs.
	// Every scan has two zero bits, padded with six ones.
	photo := raster(t, "jpeg", 16)
	sof := bytes.Index(photo, []byte{0xff, 0xc0})
	dht := bytes.Index(photo, []byte{0xff, 0xc4})
	photo[sof+1] = 0xc2
	table := func(id, symbol byte) []byte {
		body := make([]byte, 18)
		body[0], body[1], body[17] = id, 1, symbol
		return jpegSegment(0xc4, body...)
	}
	scan := func(selector, start, end, bits byte) []byte {
		return append(jpegSegment(0xda, 1, 1, selector, start, end, bits), 0x3f)
	}
	dc, ac := table(2, 0), table(0x13, 0x10)
	first := scan(0x20, 0, 0, 1)
	band := scan(3, 1, 63, 1)
	refineDC := scan(0, 0, 0, 0x10) // no table 0, no Huffman codes
	refineAC := scan(3, 1, 63, 0x10)
	stream := func(parts ...[]byte) []byte {
		data := bytes.Clone(photo[:dht])
		for _, part := range parts {
			data = append(data, part...)
		}
		return append(data, 0xff, 0xd9)
	}
	valid := stream(dc, first, ac, band, refineDC, table(0x13, 0), refineAC)
	if got := snapshot(t, bytes.Clone(valid), "image/jpeg", 32); !bytes.Equal(got, valid) {
		t.Fatal("lost progressive JPEG")
	}
	for name, malformed := range map[string][]byte{
		"late DC": stream(first, dc),
		"late AC": stream(dc, first, band, ac),
		// An overlong EOB run can make Go skip Huffman decoding in the
		// next band. Its selected AC table must still have been declared.
		"missing AC after run":  stream(dc, first, table(0x13, 0x20), scan(3, 1, 5, 0), scan(0, 6, 63, 0)),
		"AC before DC":          stream(ac, band, dc, first),
		"repeated initial scan": stream(dc, first, first),
		"missing first pass":    stream(refineDC),
		"wrong refinement":      stream(dc, first, scan(0, 0, 0, 0x21)),
		"excessive shift":       stream(dc, scan(0x20, 0, 0, 14)),
		"corrupt replacement":   stream(dc, first, ac, band, table(0x13, 0x0f), table(0x13, 0), refineAC),
	} {
		t.Run(name, func(t *testing.T) { reject(t, malformed) })
	}

	// Many small, disjoint bands are legal but each costs a decoder pass.
	parts := [][]byte{dc, first, ac}
	for k := byte(1); k < 32; k++ {
		parts = append(parts, scan(3, k, k, 0))
	}
	snapshot(t, stream(parts...), "image/jpeg", 32)
	reject(t, stream(append(parts, scan(3, 32, 63, 0))...))
}
