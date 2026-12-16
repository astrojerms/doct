package asset

import (
	"bytes"
	"strings"
	"testing"
)

func TestWireframePaths(t *testing.T) {
	for _, d := range []string{
		"M 18 48 L 310 48 M 18 62 L 154 62",
		"m10,20 30-5 2,4h7 8V12v-4H6z m1.5 3.5l.5-.5Z",
		"M0 0 Q10 5 16 5 T32 5 64 8 q2 4 5 8 t1 0",
		"M1 2C3 4 5 6 7 8S9 10 11 12c1 2 3 4 5 6s3 4 5 6",
		"M2,8 A6 6 0 0 1 8,2 a6,6,45,10-6,6 z",
	} {
		t.Run(d, func(t *testing.T) {
			src := `<svg width="320" height="80"><path d="` + d + `" stroke="#9a9895" stroke-width="4" fill="none"/></svg>`
			got := snapshot(t, []byte(src), "image/svg+xml", 320*80)
			if !bytes.Contains(got, []byte(`<path d="`+d+`" stroke="#9a9895" stroke-width="4" fill="none">`)) {
				t.Fatal("lost path geometry or stroke")
			}
		})
	}
}

func TestRejectInvalidPaths(t *testing.T) {
	for _, d := range []string{
		"", "  ", "L0 0", "Z", "M1", "M0 0 1", "M0 0 L", "M0 0 Q1 2 3", "M0 0 C1 2 3 4 5",
		"M,0 1", "M0,,1", "M0 1,", "M0 1,L3 4", "M0 1 l 2,,3", "M0 1 Z 2 3", "M1 2 X3 4",
		"M1 2 A -1 2 0 0 1 3 4", "M1 2 A 1 2 0 2 0 3 4", "M1 2 a 1 2 0 1 8 3 4", "M1 2 A1 2 0 1 1 3",
		"M0 0 A.0001 1 0 0 0 100 0",
		"M0 0 NaN 0", "M1e50 2", "M32769 0", "M32000 0 h500 500", "M0 0 l1 1 32768 0",
		"M32000 0 L1 1 Z m1000 0", "M32000 0 c1000 0 0 1 0 0", "M0 0 Q-20000 0 10000 0 T0 0",
		"M1 2 url(private)", "M1 2;fill:red", "M1 2&#x22; onload=&#x22;private",
	} {
		t.Run(d, func(t *testing.T) { reject(t, []byte(`<svg><path d="`+d+`"/></svg>`)) })
	}
	for _, src := range []string{
		`<path/>`, `<line d="M1 2"/>`, `<path d="M0 0" style="fill:red"/>`, `<path d="M0 0" fill="url(#private)"/>`,
		`<path d="M0 0" onload="private"/>`, `<path d="M0 0"><animate attributeName="d"/></path>`,
	} {
		reject(t, []byte(`<svg>`+src+`</svg>`))
	}
}

func TestPathBudgetsCountImplicitLines(t *testing.T) {
	path := `<path d="M0 0` + strings.Repeat(" 1 1", 1023) + `"/>`
	full := strings.Repeat(path, 8)
	snapshot(t, []byte(`<svg width="10" height="20">`+full+`</svg>`), "image/svg+xml", 200)
	reject(t, []byte(`<svg>`+full+`<path d="M0 1"/></svg>`))
	reject(t, []byte(`<svg><path d="M0 0`+strings.Repeat(" 1 1", 1024)+`"/></svg>`))
}
