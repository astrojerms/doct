package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/rivo/uniseg"
)

// Rows are composed before the theme is applied, and may be cached across a
// theme change. Keep the usual SGRs for attributes. The 1000-series tags are
// internal role IDs, expanded to ordinary SGRs (or nothing) by paint.
const (
	reset          = "\x1b[0m"
	title          = "\x1b[1m"
	dim            = "\x1b[3m" // Italics, never faint.
	cursorStyle    = "\x1b[7;1m"
	selectionStyle = "\x1b[7m"
	selectCursor   = "\x1b[7;1;4m"
	activeStyle    = "\x1b[7;4m"
	highlightStyle = "\x1b[4m"
	removedStyle   = "\x1b[9m"
	inlineCode     = "\x1b[1;3m"

	bannerStyle    = "\x1b[1001m"
	focusStyle     = "\x1b[1002m"
	paneStyle      = "\x1b[1003m"
	statusStyle    = "\x1b[1004m"
	hintStyle      = "\x1b[1005m"
	keyStyle       = "\x1b[1006m"
	accentStyle    = "\x1b[1007m"
	mutedStyle     = "\x1b[1008m"
	ruleStyle      = "\x1b[1009m"
	markStyle      = "\x1b[1010m"
	bindingTitle   = "\x1b[1011m"
	draftStyle     = "\x1b[1012m"
	matchStyle     = "\x1b[1013m"
	blockCode      = "\x1b[1014m"
	discussionCode = "\x1b[1015m"
)

var textStyle = map[string]string{
	"h1": "\x1b[1021m", "h2": "\x1b[1022m", "h3": "\x1b[1023m",
	"h4": "\x1b[1024m", "h5": "\x1b[1025m", "h6": "\x1b[1026m",
	"strong": title, "em": dim, "link": "\x1b[3;4m", "marker": accentStyle,
	"quote": "\x1b[1027m", "rule": ruleStyle, "th": "\x1b[1028m",
	"code": inlineCode, "pre": blockCode, "art": blockCode,
	"label": "\x1b[1029m", "edge": "\x1b[1030m",
	"keyword": "\x1b[1031m", "string": "\x1b[1032m", "number": "\x1b[1033m",
	"comment": "\x1b[1034m",
}

// Pixels have no text role. Pack two palette indices, never a supplied
// terminal sequence. Only visible image cells need to become SGRs.
func pixelStyle(fg, bg uint8) string {
	return string([]byte{0, fg, bg})
}

// surface takes an already fitted, single-line run. Restore the enclosing
// surface after Markdown spans, nested cards and the composer caret.
func surface(style, text string, width int) string {
	var b strings.Builder
	b.Grow(max(len(text), width) + len(style) + len(reset))
	b.WriteString(style)
	for {
		plain, control := splitRun(&text)
		width -= uniseg.StringWidth(plain)
		b.WriteString(plain)
		if control == "" {
			break
		}
		b.WriteString(control)
		if control == reset {
			if text == "" && width <= 0 {
				return b.String()
			}
			b.WriteString(style)
		}
	}
	if width > 0 {
		b.WriteString(strings.Repeat(" ", width))
	}
	b.WriteString(reset)
	return b.String()
}

// Safe keeps supplied controls out of the frame. Its only zero-width runs
// are our styles and the private, unchanged display receipt (CSI … z).
func splitRun(row *string) (string, string) {
	i := strings.Index(*row, "\x1b[")
	if i < 0 {
		return *row, ""
	}
	j := i + strings.IndexAny((*row)[i:], "mz") + 1
	plain, control := (*row)[:i], (*row)[i:j]
	*row = (*row)[j:]
	return plain, control
}

type palette struct {
	base string
	runs map[string]string
}

var (
	mono         = theme("system", false)
	darkIndexed  = theme("dark", false)
	lightIndexed = theme("light", false)
	darkRGB      = theme("dark", true)
	lightRGB     = theme("light", true)
)

func fullColor(name string) bool { return appearance(name) != mono }

// Never probe the terminal or assume an unknown background is dark. On a
// 16-color terminal, use attributes on the user's own pair of colors.
func appearance(name string) *palette {
	if name != "dark" && name != "light" || os.Getenv("NO_COLOR") != "" {
		return mono
	}
	term := strings.ToLower(os.Getenv("TERM"))
	switch term {
	case "", "dumb", "linux", "vt100", "ansi":
		return mono
	}
	depth := strings.ToLower(os.Getenv("COLORTERM"))
	if depth == "truecolor" || depth == "24bit" || strings.Contains(term, "-direct") {
		if name == "light" {
			return lightRGB
		}
		return darkRGB
	}
	if strings.Contains(term, "256color") {
		if name == "light" {
			return lightIndexed
		}
		return darkIndexed
	}
	return mono
}

// The binding has its own ink; the remaining roles share contrast across
// the reading field and margin. Indexed themes avoid configurable slots 0–15.
func theme(name string, rgb bool) *palette {
	color := name != "system"
	tone := func(darkIndex, lightIndex int, darkHex, lightHex uint32) string {
		if !color {
			return ""
		}
		index, hex := darkIndex, darkHex
		if name == "light" {
			index, hex = lightIndex, lightHex
		}
		if rgb {
			return fmt.Sprintf("2;%d;%d;%d", hex>>16, byte(hex>>8), byte(hex))
		}
		return fmt.Sprintf("5;%d", index)
	}
	body := tone(254, 234, 0xf2e9f4, 0x241c2b)
	bright := tone(255, 233, 0xfdf5ff, 0x24112b)
	muted := tone(182, 59, 0xd2bdd7, 0x635268)
	rule := tone(182, 59, 0xbda5c3, 0x685570)
	plum := tone(218, 89, 0xf1b7e8, 0x793d74)
	violet := tone(183, 54, 0xdcc4fa, 0x633780)
	warning := tone(222, 88, 0xffd18b, 0x763a18)
	green := tone(151, 22, 0xabe5b2, 0x245b3c)

	page := tone(233, 231, 0x211724, 0xf7f3fa)
	pane := tone(235, 255, 0x2d2031, 0xeee6f2)
	panel := tone(236, 254, 0x38283d, 0xe6dceb)
	binding := tone(53, 53, 0x3b2240, 0x321a35)
	bindingInk := tone(255, 255, 0xf7f3fa, 0xf7f3fa)
	focus := tone(53, 225, 0x4b2b50, 0xe7ccea)

	sgr := func(fg, bg string) string {
		if !color {
			return ""
		}
		if bg != "" {
			return "\x1b[38;" + fg + ";48;" + bg + "m"
		}
		return "\x1b[38;" + fg + "m"
	}
	base := sgr(body, page)
	active := activeStyle
	if color {
		active = sgr(plum, focus) + "\x1b[1;4m"
	}
	return &palette{base, map[string]string{
		reset: reset + base,
		title: sgr(bright, "") + title,
		dim:   dim,

		bannerStyle:  sgr(bindingInk, binding),
		bindingTitle: title, // Inherit the binding's ink.
		focusStyle:   sgr(plum, focus) + title,
		paneStyle:    sgr(body, pane),
		statusStyle:  sgr(bright, pane),
		hintStyle:    sgr(muted, pane),
		draftStyle:   sgr(bright, focus),
		keyStyle:     sgr(plum, "") + title,
		accentStyle:  sgr(plum, "") + title,
		mutedStyle:   sgr(muted, ""),
		ruleStyle:    sgr(rule, ""),
		markStyle:    sgr(warning, "") + title,

		cursorStyle:    sgr(plum, page) + cursorStyle,
		selectCursor:   sgr(plum, page) + selectCursor,
		selectionStyle: sgr(violet, page) + selectionStyle,
		activeStyle:    active,
		highlightStyle: sgr(plum, "") + highlightStyle,
		removedStyle:   removedStyle,
		matchStyle:     sgr(violet, page) + "\x1b[7;3m",

		textStyle["h1"]:      sgr(bright, "") + title,
		textStyle["h2"]:      sgr(plum, "") + title,
		textStyle["h3"]:      sgr(violet, "") + inlineCode,
		textStyle["h4"]:      sgr(bright, "") + title,
		textStyle["h5"]:      sgr(plum, "") + dim,
		textStyle["h6"]:      sgr(muted, "") + inlineCode,
		textStyle["link"]:    sgr(plum, "") + textStyle["link"],
		textStyle["quote"]:   sgr(muted, "") + dim,
		textStyle["th"]:      sgr(plum, panel) + title,
		inlineCode:           sgr(violet, panel) + inlineCode,
		blockCode:            sgr(body, panel),
		discussionCode:       sgr(violet, panel) + title,
		textStyle["label"]:   sgr(plum, panel) + title,
		textStyle["edge"]:    sgr(violet, panel),
		textStyle["keyword"]: sgr(violet, panel) + title,
		textStyle["string"]:  sgr(green, panel),
		textStyle["number"]:  sgr(warning, panel),
		textStyle["comment"]: sgr(muted, panel) + dim,
	}}
}

// Paint through the last column, including empty rows. Reset at each line
// boundary: the renderer can repaint nonadjacent rows independently.
func paint(view string, width int, p *palette) string {
	var b strings.Builder
	b.Grow(len(view))
	var spaces string
	if p.base != "" {
		spaces = strings.Repeat(" ", width)
	}
	for {
		row, rest, more := strings.Cut(view, "\n")
		b.WriteString(p.base)
		remaining := width
		for {
			plain, control := splitRun(&row)
			b.WriteString(plain)
			if p.base != "" {
				remaining -= uniseg.StringWidth(plain)
			}
			if control == "" {
				break
			}
			if styled, ok := p.runs[control]; ok {
				b.WriteString(styled)
			} else if strings.HasPrefix(control, frameStart) || p.base != "" && strings.HasPrefix(control, "\x1b[38;5;") {
				b.WriteString(control)
			}
		}
		if p.base != "" {
			if remaining > 0 {
				b.WriteString(spaces[:remaining])
			}
			b.WriteString(reset)
		}
		if !more {
			return b.String()
		}
		b.WriteByte('\n')
		view = rest
	}
}
