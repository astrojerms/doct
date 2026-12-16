package asset

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func snapshot(t *testing.T, data []byte, media string, pixels int) []byte {
	t.Helper()
	original := bytes.Clone(data)
	img, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("modified input")
	}
	clear(data)
	if img.Digest() != fmt.Sprintf("sha256:%x", sha256.Sum256(original)) || img.Pixels() != pixels {
		t.Fatalf("wrong file digest or dimensions: %s, %d", img.Digest(), img.Pixels())
	}
	encoded, ok := strings.CutPrefix(img.DataURL(), "data:"+media+";base64,")
	if !ok {
		t.Fatalf("expected %s data URL", media)
	}
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func reject(t *testing.T, data []byte) {
	t.Helper()
	img, err := Decode(data)
	if err == nil || img != (Image{}) {
		t.Fatal("published an invalid grant")
	}
	if strings.Contains(err.Error(), "private") {
		t.Fatal("diagnostic includes input content")
	}
}

func raster(t *testing.T, format string, w int) []byte {
	t.Helper()
	im := image.NewGray(image.Rect(0, 0, w, 2))
	for i := range im.Pix {
		im.Pix[i] = byte(i * 31)
	}
	var b bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&b, im)
	} else {
		err = jpeg.Encode(&b, im, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRasterSnapshot(t *testing.T) {
	for _, format := range []string{"png", "jpeg"} {
		t.Run(format, func(t *testing.T) {
			data := raster(t, format, maxSide)
			got := snapshot(t, bytes.Clone(data), "image/"+format, maxSide*2)
			if !bytes.Equal(got, data) {
				t.Fatal("lost original image data")
			}
			reject(t, raster(t, format, maxSide+1))
			reject(t, data[:len(data)/2])
			reject(t, data[:len(data)-1])
			reject(t, append(bytes.Clone(data), data...))
		})
	}
}

func TestOrientedDimensions(t *testing.T) {
	for _, format := range []string{"jpeg", "png"} {
		for _, tc := range []struct {
			order         binary.ByteOrder
			orientation   uint16
			width, height int
		}{
			{binary.BigEndian, 3, 13, 2},
			{binary.LittleEndian, 5, 2, 13},
			{binary.BigEndian, 6, 2, 13},
			{binary.LittleEndian, 8, 2, 13},
		} {
			t.Run(fmt.Sprintf("%s/%d", format, tc.orientation), func(t *testing.T) {
				exif := make([]byte, 26)
				tc.order.PutUint16(exif, 0x4949)
				if tc.order == binary.BigEndian {
					copy(exif, "MM")
				}
				tc.order.PutUint16(exif[2:], 42)
				tc.order.PutUint32(exif[4:], 8)
				tc.order.PutUint16(exif[8:], 1)
				tc.order.PutUint16(exif[10:], 0x112)
				tc.order.PutUint16(exif[12:], 3)
				tc.order.PutUint32(exif[14:], 1)
				tc.order.PutUint16(exif[18:], tc.orientation)
				data := raster(t, format, 13)
				if format == "png" {
					data = pngChunk(data, "eXIf", string(exif))
				} else {
					app1 := []byte{0xff, 0xe1, 0, byte(8 + len(exif)), 'E', 'x', 'i', 'f', 0, 0}
					data = bytes.Join([][]byte{data[:2], app1, exif, data[2:]}, nil)
				}
				img, err := Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if w, h := img.Dimensions(); w != tc.width || h != tc.height {
					t.Fatalf("got %dx%d, want %dx%d", w, h, tc.width, tc.height)
				}
				if got := snapshot(t, bytes.Clone(data), "image/"+format, 26); !bytes.Equal(got, data) {
					t.Fatal("lost original image orientation")
				}
			})
		}
	}
}

// Insert a checksummed chunk after IHDR, before the pixel data.
func pngChunk(data []byte, kind, text string) []byte {
	return bytes.Join([][]byte{data[:33], pngChunkBytes(kind, text), data[33:]}, nil)
}

func pngChunkBytes(kind, text string) []byte {
	chunk := make([]byte, 12+len(text))
	binary.BigEndian.PutUint32(chunk, uint32(len(text)))
	copy(chunk[4:], kind)
	copy(chunk[8:], text)
	binary.BigEndian.PutUint32(chunk[8+len(text):], crc32.ChecksumIEEE(chunk[4:8+len(text)]))
	return chunk
}

func TestPNGFraming(t *testing.T) {
	data := raster(t, "png", 10)
	gamma := pngChunkBytes("gAMA", "\x00\x00\xb1\x8f")
	text := pngChunkBytes("tEXt", "Comment\x00private")
	end := len(data) - 12 // IEND
	withGamma := bytes.Join([][]byte{data[:33], gamma, data[33:]}, nil)
	if got := snapshot(t, bytes.Clone(withGamma), "image/png", 20); !bytes.Equal(got, withGamma) {
		t.Fatal("lost valid color metadata")
	}
	for name, malformed := range map[string][]byte{
		"before header":       bytes.Join([][]byte{data[:8], gamma, data[8:]}, nil),
		"after pixels":        bytes.Join([][]byte{data[:end], gamma, data[end:]}, nil),
		"duplicate gamma":     bytes.Join([][]byte{withGamma[:33], gamma, withGamma[33:]}, nil),
		"nonconsecutive IDAT": bytes.Join([][]byte{data[:end], text, pngChunkBytes("IDAT", ""), data[end:]}, nil),
		"invalid chunk name":  pngChunk(data, "a1Cd", ""),
	} {
		t.Run(name, func(t *testing.T) { reject(t, malformed) })
	}
	text[len(text)-1] ^= 1
	reject(t, bytes.Join([][]byte{data[:33], text, data[33:]}, nil)) // even stripped chunks need a valid CRC
}

func TestPNGTransparency(t *testing.T) {
	encode := func(im image.Image) []byte {
		t.Helper()
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	rect := image.Rect(0, 0, 2, 1)
	pal := image.NewPaletted(rect, color.Palette{color.Black, color.White})
	pal.SetColorIndex(1, 0, 1)
	indexed := encode(pal)
	i := bytes.Index(indexed, []byte("IDAT")) - 4
	withAlpha := func(alpha string) []byte {
		return bytes.Join([][]byte{indexed[:i], pngChunkBytes("tRNS", alpha), indexed[i:]}, nil)
	}
	rgb := image.NewRGBA(rect)
	rgb.Set(0, 0, color.White)
	rgb.Set(1, 0, color.Black)
	gray := encode(image.NewGray(rect))
	for _, data := range [][]byte{
		withAlpha("\x00"), withAlpha("\x00\xff"),
		pngChunk(gray, "tRNS", "\x00\xff"),
		pngChunk(encode(rgb), "tRNS", "\x00\xff\x00\xff\x00\xff"),
	} {
		if got := snapshot(t, bytes.Clone(data), "image/png", 2); !bytes.Equal(got, data) {
			t.Fatal("lost valid transparency")
		}
	}
	for name, data := range map[string][]byte{
		"empty":         withAlpha(""),
		"extra alpha":   withAlpha("\x00\xff\xff"),
		"missing color": bytes.Join([][]byte{indexed[:33], pngChunkBytes("PLTE", "\x00\x00\x00"), indexed[i:]}, nil),
		"gray overflow": pngChunk(gray, "tRNS", "\x01\x00"),
		"blue overflow": pngChunk(encode(rgb), "tRNS", "\x00\x00\x00\x00\x01\x00"),
		"already alpha": pngChunk(encode(image.NewRGBA(rect)), "tRNS", "\x00\x00\x00\x00\x00\x00"),
	} {
		t.Run(name, func(t *testing.T) { reject(t, data) })
	}
}

func TestPNGChunkBudget(t *testing.T) {
	data := raster(t, "png", 1) // IHDR, IDAT, IEND
	chunk := pngChunkBytes("tEXt", "K\x00a")
	metadata := bytes.Repeat(chunk, 8192-3)
	atLimit := bytes.Join([][]byte{data[:33], metadata, data[33:]}, nil)
	reject(t, pngChunk(atLimit, "tEXt", "K\x00b"))
	if got := snapshot(t, atLimit, "image/png", 2); !bytes.Equal(got, data) {
		t.Fatal("did not strip metadata at chunk limit")
	}
}

func TestJPEGQuantizationTables(t *testing.T) {
	photo := raster(t, "jpeg", 10)
	dqt := bytes.Index(photo, []byte{0xff, 0xdb})
	end := dqt + 2 + int(binary.BigEndian.Uint16(photo[dqt+2:]))
	sof := bytes.Index(photo, []byte{0xff, 0xc0})
	missing := bytes.Clone(photo)
	missing[dqt+1] = 0xfe // the tables are now just a comment
	wrong := bytes.Clone(photo)
	wrong[sof+12] = 3 // component references an undeclared table
	zero := bytes.Clone(photo)
	zero[dqt+5] = 0 // invalid quantization step
	for name, malformed := range map[string][]byte{
		"missing":        missing,
		"wrong selector": wrong,
		"zero step":      zero,
		"after scan":     bytes.Join([][]byte{photo[:dqt], photo[end : len(photo)-2], photo[dqt:end], photo[len(photo)-2:]}, nil),
	} {
		t.Run(name, func(t *testing.T) { reject(t, malformed) })
	}

	// Color JPEGs use both tables in a single DQT, which can follow SOF.
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3)), nil); err != nil {
		t.Fatal(err)
	}
	color := buf.Bytes()
	dqt = bytes.Index(color, []byte{0xff, 0xdb})
	end = dqt + 2 + int(binary.BigEndian.Uint16(color[dqt+2:]))
	sos := bytes.Index(color, []byte{0xff, 0xda})
	late := bytes.Join([][]byte{color[:dqt], color[end:sos], color[dqt:end], color[sos:]}, nil)
	if got := snapshot(t, bytes.Clone(late), "image/jpeg", 12); !bytes.Equal(got, late) {
		t.Fatal("lost valid color JPEG")
	}
	color[dqt+4+65] = 2 // replace table 1, still needed by the chroma components
	reject(t, color)
}

func TestRasterContent(t *testing.T) {
	data := raster(t, "png", 10)
	got := snapshot(t, pngChunk(data, "tEXt", "Comment\x00private"), "image/png", 20)
	if !bytes.Equal(got, data) {
		t.Fatal("did not strip metadata independently of digest")
	}
	reject(t, pngChunk(data, "acTL", "\x00\x00\x00\x02\x00\x00\x00\x00"))
	reject(t, pngChunk(data, "ABCD", "private"))
	data[len(data)-15] ^= 1 // bad IDAT checksum
	reject(t, data)

	photo := raster(t, "jpeg", 100)
	scan := bytes.Index(photo, []byte{0xff, 0xda})
	start := scan + 2 + int(binary.BigEndian.Uint16(photo[scan+2:]))
	reject(t, append(bytes.Clone(photo[:start]), 0xff, 0xd9)) // valid dimensions, no scan data
	// A marker inside a length-delimited comment is not the end of the file.
	comment := []byte{0xff, 0xfe, 0, 4, 0xff, 0xd9}
	withComment := bytes.Join([][]byte{photo[:2], comment, photo[2:]}, nil)
	if got := snapshot(t, bytes.Clone(withComment), "image/jpeg", 200); !bytes.Equal(got, withComment) {
		t.Fatal("truncated JPEG")
	}
	reject(t, append(withComment, 0xff, 0xd9))
	reject(t, []byte("GIF89a private"))
	reject(t, nil)
}

func TestWireframe(t *testing.T) {
	data := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" width="240px" height="80" viewBox="0 0 120 40">
  <!-- private -->
  <title>Queue</title><desc>Next work</desc>
  <g stroke="#008" stroke-width="1.5" fill="none">
    <rect x="2" y="2" rx="4" width="116" height="36" fill="#abc123" />
    <circle cx="8" cy="10" r="2"/><ellipse cx="18" cy="10" rx="3" ry="4"/>
    <line x1="22" y1="10" x2="42" y2="10"/>
    <polyline points="1,1 2,3 8,9"/><polygon points="0 0, 15 0, 7.5 4"/>
  </g>
  <text x="60" y="30" font-size="12" font-family="sans-serif" text-anchor="middle">Café &amp; <tspan font-weight="bold"><![CDATA[<script>]]></tspan></text>
</svg>`)
	got := snapshot(t, data, "image/svg+xml", 240*80)
	if bytes.Contains(got, []byte("private")) || bytes.Contains(got, []byte("<script>")) || bytes.Contains(got, []byte("<?")) {
		t.Fatal("passed through file markup")
	}
	var drawing struct {
		XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
		Rect    struct {
			Fill string `xml:"fill,attr"`
		} `xml:"g>rect"`
		Label struct {
			Text string `xml:",chardata"`
			Part string `xml:"tspan"`
		} `xml:"text"`
	}
	if err := xml.Unmarshal(got, &drawing); err != nil {
		t.Fatal(err)
	}
	if drawing.Rect.Fill != "#abc123" || drawing.Label.Text != "Café & " || drawing.Label.Part != "<script>" {
		t.Fatal("lost shape, formatting or label")
	}
}

func TestRejectActiveAndMalformedSVG(t *testing.T) {
	for _, src := range []string{
		`<svg><script>alert(1)</script></svg>`, `<svg onload="private"/>`,
		`<svg><g><animate attributeName="href"/></g></svg>`, `<svg><set/></svg>`,
		`<svg><a href="https://private"><text>x</text></a></svg>`,
		`<svg><image href="data:image/png;base64,AA=="/></svg>`, `<svg><use href="#x"/></svg>`,
		`<svg><foreignObject/></svg>`, `<svg><style>@import 'private';</style></svg>`,
		`<svg style="fill:red"/>`, `<svg><g fill="u&#114;l(https://private)"/></svg>`,
		`<svg stroke="url(#x)"/>`, `<svg fill="red;display:none"/>`, `<svg font-family="url(private)"/>`,
		`<svg xmlns="urn:private"/>`, `<svg><g xmlns=""/></svg>`, `<svg xml:base="private"/>`,
		`<x:svg xmlns:x="http://www.w3.org/2000/svg"/>`, `<svg><x:rect/></svg>`, `<svg x:fill="red"/>`,
		`<svg xmlns:xlink="http://www.w3.org/1999/xlink"/>`, `<!DOCTYPE svg [<!ENTITY x SYSTEM "private">]><svg/>`,
		`<?xml-stylesheet href="private"?><svg/>`, `<?xml version="1.0" src="private"?><svg/>`,
		`<svg><?xml version="1.0"?></svg>`, `<svg><text>&private;</text></svg>`,
		`<svg><rect fill="red" fill="blue"/></svg>`, `<svg width="10"height="20"/>`,
		`<svg><text><rect/></text></svg>`, `<svg><g></svg>`, `<svg><svg/></svg>`, `<svg/><svg/>`,
		`<svg/>private`, `<svg>private</svg>`, `<!-- private -->`, `<svg><g>`,
		"<svg><!--\xff--></svg>",
		`<svg width="NaN"/>`, `<svg viewBox="0 0 1 1 2"/>`, `<svg width="0"/>`,
		`<svg><line x1="1e9999"/></svg>`, `<svg><circle r="-1"/></svg>`, `<svg><polygon points="1,,2 3,4 5,6"/></svg>`,
	} {
		t.Run(src, func(t *testing.T) { reject(t, []byte(src)) })
	}
}

func TestSVGViewport(t *testing.T) {
	for _, tc := range []struct {
		attrs         string
		width, height int
	}{
		{`viewBox="0 0 1 1024"`, 1, 1024},
		{`xmlns="http://www.w3.org/2000/svg" width="30px" viewBox="0 0 2 3"`, 30, 45},
		{`height="10" viewBox="0 0 2 3"`, 7, 10},
		{`width="18.5"`, 19, 150},
		{`height="20"`, 300, 20},
		{``, 300, 150},
	} {
		t.Run(tc.attrs, func(t *testing.T) {
			data := snapshot(t, []byte(`<svg `+tc.attrs+`/>`), "image/svg+xml", tc.width*tc.height)
			var root struct {
				Width  int `xml:"width,attr"`
				Height int `xml:"height,attr"`
			}
			if err := xml.Unmarshal(data, &root); err != nil || root.Width != tc.width || root.Height != tc.height {
				t.Fatalf("wanted %dx%d viewport, got %s (%v)", tc.width, tc.height, data, err)
			}
		})
	}
}

func TestImageBudgets(t *testing.T) {
	data := snapshot(t, []byte(`<svg viewBox="0 0 4096 4096"/>`), "image/svg+xml", maxPixels)
	if !bytes.Contains(data, []byte(`xmlns="http://www.w3.org/2000/svg"`)) {
		t.Fatal("missing SVG namespace")
	}
	for _, src := range []string{
		`<svg width="4097" height="4096"/>`, `<svg viewBox="0 0 8193 1"/>`,
		`<svg width="2" viewBox="0 0 1 8192"/>`, `<svg width="1" height="1" viewBox="0 0 8192 8192"/>`,
		`<svg>` + strings.Repeat(`<g/>`, maxElements) + `</svg>`,
		`<svg>` + strings.Repeat(`<g>`, maxDepth) + strings.Repeat(`</g>`, maxDepth) + `</svg>`,
		`<svg><polyline points="` + strings.Repeat("1,2 ", 1025) + `"/></svg>`,
		`<svg><text>` + strings.Repeat("a", (64<<10)+1) + `</text></svg>`, strings.Repeat(" ", maxSVG) + `<svg/>`,
	} {
		reject(t, []byte(src))
	}
	pngData := raster(t, "png", 1)
	reject(t, pngChunk(pngData, "tEXt", "K\x00"+strings.Repeat("a", MaxBytes-len(pngData)-13)))
}
