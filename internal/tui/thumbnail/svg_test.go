package thumbnail

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/asset"
)

func svgPicture(t *testing.T, data []byte) *Picture {
	t.Helper()
	img, err := asset.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	p := Prepare(img)
	if p == nil {
		t.Fatal("missing passive SVG")
	}
	return p
}

func svgRow(row []Cell) string {
	var text strings.Builder
	for _, c := range row {
		text.WriteRune(c.Rune)
	}
	return text.String()
}

func TestSVGPanel(t *testing.T) {
	data, err := os.ReadFile("../../../docs/examples/img/queue.svg")
	if err != nil {
		t.Fatal(err)
	}
	p := svgPicture(t, data)
	panel := palette(color.RGBA{0x14, 0x23, 0x38, 255})
	badge := palette(color.RGBA{0xa3, 0xf0, 0xda, 255})
	dot := palette(color.RGBA{0x11, 0x64, 0x50, 255})
	bar := palette(color.RGBA{0x5e, 0xe1, 0xc4, 255})
	track := palette(color.RGBA{0x42, 0x55, 0x6f, 255})
	for _, width := range []int{48, 60, 68} {
		cells := p.Render(width)
		var title, status, timer, caption bool
		for _, row := range cells {
			text := svgRow(row)
			if strings.Contains(text, "Worker queue") {
				title = row[width/2].BG == panel
			}
			if strings.Contains(text, "Job 42") && strings.Contains(text, "Attempt 2") {
				var indicator bool
				for _, c := range row {
					indicator = indicator || c.FG == dot || c.BG == dot
					if c.Rune == 'R' {
						status = indicator && strings.Contains(text, "Running") && c.BG == badge && c.FG != badge
					}
				}
			}
			// The filled portion must lead into the remaining track on
			// the same scan line, in approximately the authored 3:2 ratio.
			for _, upper := range []bool{true, false} {
				filled, remaining := 0, 0
				for _, c := range row {
					ink := c.BG
					if upper {
						ink = c.FG
					}
					if ink == bar && remaining == 0 {
						filled++
					} else if ink == track && filled > 0 {
						remaining++
					}
				}
				if filled+remaining > width*4/5 && filled > remaining && filled < remaining*2 {
					timer = true
				}
			}
			if strings.Contains(text, "Claim expires in 18 seconds") && strings.Contains(text, "30 s total") {
				caption = true
			}
		}
		if !title || !status || !timer || !caption {
			t.Errorf("width %d: panel title %v, status badge %v, timer %v, caption %v", width, title, status, timer, caption)
		}
	}
}

func TestSVGViewportAndText(t *testing.T) {
	p := svgPicture(t, []byte(`<svg width="120" height="40" viewBox="10,20,40,40">
		<title>Not a label</title>
		<rect x="10" y="20" width="40" height="40" fill="navy"/>
		<g fill="#f00">
			<ellipse cx="30" cy="30" rx="8" ry="6"/>
			<text x="25" y="51" dx="5" dy="2" text-anchor="middle" fill="white" font-size="8">Café &amp; 1</text>
		</g>
		<line x1="10" x2="50" y1="40" y2="40" stroke="yellow"/>
	</svg>`))
	cells := p.Render(60)
	if len(cells) != 10 || len(cells[0]) != 60 {
		t.Fatal("expected a centered 20-pixel square in a 60 × 20 viewport")
	}
	navy := palette(color.RGBA{0, 0, 128, 255})
	if cells[0][19].BG == navy || cells[0][20].BG != navy || cells[0][39].BG != navy || cells[0][40].BG == navy {
		t.Error("viewBox stretched or misplaced")
	}
	if cells[2][30].FG != palette(color.RGBA{255, 0, 0, 255}) || cells[4][25].BG != palette(color.RGBA{255, 255, 0, 255}) {
		t.Error("lost inherited ellipse fill or hairline")
	}
	if text := svgRow(cells[7][26:34]); text != "Café & 1" || cells[7][26].BG != navy {
		t.Errorf("misplaced or obscured label %q", text)
	}
}

func TestSVGNoPartialDrawing(t *testing.T) {
	const label = `<text x="5" y="20">status</text>`
	for name, extra := range map[string]string{
		"path":            `<path d="M 0 0 L 2 3"/>`,
		"outline":         `<rect width="5" height="5" stroke="red"/>`,
		"unsampled":       `<line x2=".1" stroke="blue"/>`,
		"opacity":         `<g opacity="0.5">` + label + `</g>`,
		"alpha":           `<circle r="5" fill="#f008"/>`,
		"tspan":           `<text y="20">ready<tspan>?</tspan></text>`,
		"control":         `<text y="20">&#x9b;31m</text>`,
		"bidi":            `<text y="20">&#x202e;ok</text>`,
		"wide":            `<text y="20">界</text>`,
		"clipped":         `<text x="90" y="20">too long</text>`,
		"crowded":         label + label,
		"covered":         label + `<rect width="100" height="50"/>`,
		"complex":         strings.Repeat(`<circle cx="5" cy="5" r="2"/>`, 200),
		"oversized label": `<text y="20">` + strings.Repeat(" ", 1024) + `ok</text>`,
	} {
		t.Run(name, func(t *testing.T) {
			p := svgPicture(t, []byte(`<svg width="100" height="50"><rect width="100" height="50" fill="white"/>`+extra+`</svg>`))
			if cells := p.Render(50); cells != nil {
				t.Error("unsupported SVG produced a partial thumbnail")
			}
		})
	}
}
