package thumbnail

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
)

func prepare(t *testing.T, data []byte) *Picture {
	t.Helper()
	img, err := asset.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	p := Prepare(img)
	if p == nil {
		t.Fatal("no picture for admitted snapshot")
	}
	return p
}

func encodePNG(t *testing.T, src image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestTransparentPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	src.SetNRGBA(0, 1, color.NRGBA{0, 0, 255, 255})
	src.SetNRGBA(1, 0, color.NRGBA{0, 255, 0, 0})
	src.SetNRGBA(1, 1, color.NRGBA{255, 255, 255, 128})
	p := prepare(t, encodePNG(t, src))
	got := p.Render(2)
	// Invisible green must contribute nothing. Half-white lightens the
	// neutral backing rather than turning gray against black.
	if len(got) != 1 || len(got[0]) != 2 || got[0][0] != (Cell{'▀', 196, 21}) || got[0][1] != (Cell{'▀', 250, 253}) {
		t.Fatalf("wrong halves or alpha: %+v", got)
	}
}

func TestSnapshotOrientation(t *testing.T) {
	// Use solid quadrants aligned to JPEG blocks, in reading order.
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for y := range 32 {
		for x := range 64 {
			src.SetRGBA(x, y, colors[2*(y/16)+x/32])
		}
	}
	var j bytes.Buffer
	if err := jpeg.Encode(&j, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	pngData := encodePNG(t, src)
	const red, green, blue, white = 196, 46, 21, 231
	for i, want := range [][4]uint8{
		{red, green, blue, white}, {green, red, white, blue},
		{white, blue, green, red}, {blue, white, red, green},
		{red, blue, green, white}, {blue, red, white, green},
		{white, green, blue, red}, {green, white, red, blue},
	} {
		// Little-endian TIFF. Admission writes a fresh big-endian JPEG
		// tag, but rotates PNG pixels and removes the tag altogether.
		orientation := byte(i + 1)
		tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, orientation, 0, 0, 0, 0, 0, 0, 0}
		var jpg bytes.Buffer
		jpg.WriteString("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00")
		jpg.Write(tiff)
		jpg.Write(j.Bytes()[2:])
		chunk := binary.BigEndian.AppendUint32(nil, uint32(len(tiff)))
		chunk = append(chunk, "eXIf"...)
		chunk = append(chunk, tiff...)
		chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
		var pngImage bytes.Buffer
		pngImage.Write(pngData[:33])
		pngImage.Write(chunk)
		pngImage.Write(pngData[33:])
		for format, data := range map[string][]byte{"JPEG": jpg.Bytes(), "PNG": pngImage.Bytes()} {
			rows := prepare(t, data).Render(8)
			h := 2
			if orientation >= 5 {
				h = 8
			}
			if len(rows) != h || len(rows[0]) != 8 {
				t.Fatalf("%s orientation %d: expected 8×%d; got %v", format, orientation, h, rows)
			}
			got := [4]uint8{rows[0][0].FG, rows[0][7].FG, rows[h-1][0].BG, rows[h-1][7].BG}
			if got != want {
				t.Errorf("%s orientation %d: corners %v, want %v", format, orientation, got, want)
			}
		}
	}
}

func TestReduceAndResize(t *testing.T) {
	if Prepare(asset.Image{}) != nil {
		t.Fatal("absent snapshot accepted")
	}
	// Cover both width and height bounds and reduction before quantization.
	src := image.NewGray(image.Rect(0, 0, 272, 112))
	for i := 0; i < len(src.Pix); i += 2 {
		src.Pix[i] = 255
	}
	p := prepare(t, encodePNG(t, src))
	for _, width := range []int{1000000, 34, 0, 68} {
		rows := p.Render(width)
		if len(rows) != min(width, 68)*14/68 {
			t.Fatalf("width %d: %d rows", width, len(rows))
		}
		for _, row := range rows {
			if len(row) != min(width, 68) {
				t.Fatalf("width %d: %d columns", width, len(row))
			}
			for _, cell := range row {
				if cell.BG != 244 || cell.FG != 244 {
					t.Fatalf("width %d: lost fine stripes: %+v", width, cell)
				}
			}
		}
	}
	portrait := prepare(t, encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 120))))
	rows := portrait.Render(68)
	if len(rows) != 14 || len(rows[0]) != 14 {
		t.Fatalf("portrait proportions: %v", rows)
	}
}
