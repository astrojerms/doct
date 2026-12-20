package tui

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"testing"
)

var sgrPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plainView(s string) string { return sgrPattern.ReplaceAllString(s, "") }

func TestTerminalColorPrecedence(t *testing.T) {
	for _, tc := range []struct {
		term, depth, noColor, want string
	}{
		{"xterm-256color", "", "", "38;5;"},
		{"tmux-256color", "truecolor", "", "38;2;"},
		{"xterm", "24bit", "", "38;2;"},
		{"xterm-direct", "", "", "38;2;"},
		{"xterm-256color", "truecolor", "0", ""},
		{"dumb", "truecolor", "", ""},
		{"linux", "", "", ""},
		{"xterm", "", "", ""},
		{"", "", "", ""},
	} {
		t.Setenv("TERM", tc.term)
		t.Setenv("COLORTERM", tc.depth)
		t.Setenv("NO_COLOR", tc.noColor)
		m := localModel(t, "# Heading\n\nA [link](here) and `code`.")
		for _, theme := range []string{"light", "dark", "system"} {
			m.command("theme:" + theme)
			view := m.View()
			if theme == "system" || tc.want == "" {
				if strings.Contains(view, "38;") || strings.Contains(view, "48;") || !strings.Contains(view, "\x1b[3;4mlink") {
					t.Fatalf("%+v theme %s: terminal colors or link cue lost: %q", tc, theme, view)
				}
			} else if !strings.Contains(view, tc.want) || !strings.Contains(view, "48;") {
				t.Fatalf("%+v theme %s: no full-color surface: %q", tc, theme, view)
			}
		}
	}
}

func TestSearchAndSelectionOverrideSyntax(t *testing.T) {
	m := localModel(t, "```go\nreturn false\nreturn false\n```")
	enterField(t, m, "/return false")
	deliver(t, m, runes("n"))
	view := m.View()
	if !strings.Contains(view, cursorStyle+"r") || strings.Count(view, "\x1b[7;3meturn false") != 1 {
		t.Fatalf("expected cursor and one continuous match across token boundaries: %q", view)
	}
	deliver(t, m, runes("vll"))
	if view := m.View(); !strings.Contains(view, selectionStyle+"re") || !strings.Contains(view, selectCursor+"t") {
		t.Fatalf("the search match obscured the selection: %q", view)
	}
}

func TestNestedPaintPreservesReceiptAndColumns(t *testing.T) {
	receipt := fmt.Sprintf(frameFormat, 17, 10, 2, 0, 5, 1)
	draft := surface(draftStyle, "界"+inlineCode+"x"+reset+"y", 6)
	view := surface(paneStyle, receipt+draft+"Z", 9) + "\n"
	painted := paint(view, 10, darkRGB)
	if got := plainView(painted); got != receipt+"界xy  Z   \n          " {
		t.Fatalf("receipt or column drift: %q", got)
	}
	if !strings.Contains(painted, darkRGB.runs[draftStyle]+"y  ") || !strings.Contains(painted, darkRGB.runs[paneStyle]+"Z  ") {
		t.Fatalf("a span reset lost its enclosing background: %q", painted)
	}
}

// Decode the actual SGR pairs so contrast regressions in either the RGB
// palette or its indexed approximation fail without a particular emulator.
func paintLuminance(t *testing.T, params string) float64 {
	t.Helper()
	var r, g, b, index int
	switch {
	case strings.HasPrefix(params, "5;"):
		if _, err := fmt.Sscanf(params, "5;%d", &index); err != nil || index < 16 || index > 255 {
			t.Fatalf("invalid or user-configurable color: %s", params)
		}
		if index >= 232 {
			r = 8 + (index-232)*10
			g, b = r, r
		} else {
			cube := [...]int{0, 95, 135, 175, 215, 255}
			n := index - 16
			r, g, b = cube[n/36], cube[n/6%6], cube[n%6]
		}
	default:
		if _, err := fmt.Sscanf(params, "2;%d;%d;%d", &r, &g, &b); err != nil {
			t.Fatal(err)
		}
	}
	linear := func(channel int) float64 {
		s := float64(channel) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

func TestTerminalTextContrast(t *testing.T) {
	// A color channel can itself be 48. Consume the whole foreground
	// before looking for a background parameter.
	const color = `(5;\d+|2;\d+;\d+;\d+)`
	pair := regexp.MustCompile(`\x1b\[38;` + color + `(?:;48;` + color + `)?m`)
	for _, p := range []*palette{darkRGB, lightRGB, darkIndexed, lightIndexed} {
		for _, surface := range []string{reset, paneStyle, bannerStyle, focusStyle, draftStyle, blockCode} {
			base := pair.FindStringSubmatch(p.runs[surface])
			if base == nil || base[2] == "" {
				t.Fatalf("missing surface background: %q", p.runs[surface])
			}
			for role, run := range p.runs {
				if !strings.Contains(run, "\x1b[38;") {
					continue // Attribute-only runs inherit both colors.
				}
				colors := pair.FindStringSubmatch(run)
				if colors == nil {
					t.Fatalf("invalid foreground/background pair: %q", run)
				}
				fg, backdrop := colors[1], colors[2]
				if backdrop == "" {
					if surface == bannerStyle {
						continue // The binding's text inherits its own ink.
					}
					backdrop = base[2]
				}
				a, b := paintLuminance(t, fg), paintLuminance(t, backdrop)
				if ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05); ratio < 4.5 {
					t.Errorf("role %q on %q: %s vs %s contrast %.2f:1", role, surface, fg, backdrop, ratio)
				}
			}
		}
	}
}
