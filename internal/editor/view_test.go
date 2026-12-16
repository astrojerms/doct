package editor

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestPagerWrapKeepsDiffSide(t *testing.T) {
	for _, tc := range []struct{ side, tail string }{
		{"+", "- avoid blocking."},
		{"-", "+ avoid blocking."},
		{"+", "ordinary words"},
		{"-", "@@ Before line 3 @@"},
		{" ", "+ not an addition"},
		{" ", "- not a removal"},
		{" ", "Before (-): current"},
	} {
		m := model{width: 32, height: 7}
		first := tc.side + " Use an asynchronous job queue "
		tail := tc.tail + " [LF]"
		m.show("Disk vs draft", first+tail+"\n  one\n  two\n  three\n  four")
		want := tc.side + "↳" + tail
		if tc.side != " " {
			first, want = bold+first+plain, bold+want+plain
		}
		rows := strings.Split(m.view(), "\n")
		if rows[1] != first || rows[2] != want {
			t.Errorf("wrapped %q / %q; want %q / %q", rows[1], rows[2], first, want)
		}
		m.handle(key{kind: tea.KeyDown})
		if got := strings.Split(m.view(), "\n")[1]; got != want {
			t.Errorf("after scrolling got %q; want %q", got, want)
		}
	}
}

func TestPagerWrapReflowsLongDiff(t *testing.T) {
	// Each piece fills 30 cells, so widening from 32 to 62 should pair
	// them without splitting clusters or losing the old top of the page.
	piece := func(i int) string {
		return fmt.Sprintf("%04d: ", i) + strings.Repeat("界e\u0301", 8)
	}
	var line strings.Builder
	line.WriteString("- ")
	for i := range 150 {
		line.WriteString(piece(i))
	}
	line.WriteString(" [CRLF]")
	m := model{width: 32, height: 7}
	m.show("Disk vs draft", line.String())
	check := func(row int, text string) {
		t.Helper()
		if got, want := strings.Split(m.view(), "\n")[row], bold+text+plain; got != want {
			t.Fatalf("row %d at width %d: got %q; want %q", row, m.width, got, want)
		}
	}
	m.handle(key{kind: tea.KeyEnd})
	check(5, "-↳ [CRLF]")
	m.handle(key{kind: tea.KeyPgUp})
	check(1, "-↳"+piece(141))
	m.width = 62
	check(1, "-↳"+piece(140)+piece(141))
	m.handle(key{kind: tea.KeyDown})
	check(1, "-↳"+piece(142)+piece(143))
	m.width = 32
	check(1, "-↳"+piece(142))
	m.handle(key{kind: tea.KeyPgDown})
	check(5, "-↳ [CRLF]")
	m.handle(key{kind: tea.KeyHome})
	check(1, "- "+piece(0))
}
