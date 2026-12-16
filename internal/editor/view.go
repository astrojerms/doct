package editor

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/rivo/uniseg"
)

const (
	bold    = "\x1b[1m"
	inverse = "\x1b[7;1m"
	plain   = "\x1b[0m"
)

func (m *model) tooSmall() bool  { return m.width < 32 || m.height < 7 }
func (m *model) bodyHeight() int { return m.height - 5 }

// Clip only plain, already escaped labels; never cut the active source row.
func label(s string, width int) string {
	if width < 1 {
		return ""
	}
	used, last := 0, 0
	for g := graphemes.FromString(s); g.Next(); {
		used += uniseg.StringWidth(g.Value())
		if used > width {
			return s[:last] + "…"
		}
		if used < width {
			last = g.End()
		}
	}
	return s
}

func (m *model) view() string {
	w := m.width
	if m.tooSmall() {
		return label("Resize to 32x7 to edit", w)
	}
	if m.page != nil {
		return m.page.view(w, m.height)
	}
	state := "Clean"
	if m.draft.dirty() {
		state = "Unsaved"
	}
	var out strings.Builder
	title := " Markdown  " + state + " "
	name := m.path
	if uniseg.StringWidth(name) > w-len(title)-1 {
		name = filepath.Base(name)
	}
	out.WriteString(inverse + title + plain + " " + label(name, w-len(title)-1) + "\n")
	v := m.draft.view(w-2, m.bodyHeight())
	position := fmt.Sprintf("Ln %d/%d  Col %d", v.line, v.total, v.column)
	if len(position)+14 <= w {
		position += "   Ctrl+G Help"
	} else {
		position = fmt.Sprintf("%d:%d  ^G Help", v.line, v.column)
	}
	out.WriteString(position + "\n")
	for i := range m.bodyHeight() {
		if i < len(v.rows) {
			row := v.rows[i]
			if i == v.y {
				end := v.offset + v.size
				out.WriteString(bold + "› " + plain + row[:v.offset] + inverse + row[v.offset:end] + plain + row[end:])
			} else {
				out.WriteString("  " + row)
			}
		}
		out.WriteByte('\n')
	}
	if m.prompt != "" {
		out.WriteString(inverse + " " + m.prompt + " " + plain + "\n")
		out.WriteString("y Yes   n / Esc Cancel\n")
		out.WriteString("No changes will be saved.")
		return out.String()
	}
	status := m.status
	if status == "" && m.problem != "" {
		status = "Draft kept   Ctrl+G Details"
	}
	if status == "" {
		status = "Arrows move   Enter new line   Backspace / Delete erase"
	}
	out.WriteString(bold + label(status, w) + plain + "\n")
	note := "Save keeps private history"
	if m.problem != "" && w >= 56 {
		note = "Draft kept   Ctrl+G Details   " + note
	} else if w >= 74 {
		note += " of both versions and referenced granted images."
	}
	out.WriteString(label(note, w) + "\n")
	keys := "Ctrl+S Save   Ctrl+D Compare   Ctrl+R Reload   Ctrl+Q Quit"
	if len(keys) > w {
		keys = "^S Save  ^D Diff  ^R Load  ^Q Quit"
		if len(keys) > w {
			keys = "^S Save ^D Diff ^R Load ^Q Quit"
		}
	}
	out.WriteString(inverse + keys + plain)
	return out.String()
}

// A comparison can have millions of rows. Index one byte offset per block
// as we scroll; End scans to the last row without storing all the lines.
const blockRows = 128

type pager struct {
	title, text string
	blocks      []int
	width, top  int
}

func (m *model) show(title, text string) {
	m.page = &pager{title: title, text: strings.TrimSuffix(text, "\n"), blocks: []int{0}, width: m.width}
}

func (p *pager) next(at int) int {
	used := 0
	for g := graphemes.FromString(p.text[at:]); g.Next(); {
		if g.Value() == "\n" {
			return at + g.End()
		}
		if len(g.Value()) == 1 {
			used++
		} else {
			used += uniseg.StringWidth(g.Value())
		}
		if used > p.width && g.Start() != 0 {
			return at + g.Start()
		}
	}
	return len(p.text)
}

// Seek to the requested row or byte, whichever comes first. After a resize
// the byte at the top of the old screen stays on the first new row.
func (p *pager) seek(row, limit int) (int, int) {
	block := min(row/blockRows, len(p.blocks)-1)
	i, at := block*blockRows, p.blocks[block]
	for i < row && at < limit {
		next := p.next(at)
		if next > limit {
			break
		}
		i, at = i+1, next
		if i == len(p.blocks)*blockRows {
			p.blocks = append(p.blocks, at)
		}
	}
	return i, at
}

func (p *pager) scroll(kind tea.KeyType, height int) {
	switch kind {
	case tea.KeyHome:
		p.top = 0
	case tea.KeyEnd:
		p.top = len(p.text)
	case tea.KeyUp:
		p.top--
	case tea.KeyDown:
		p.top++
	case tea.KeyPgUp:
		p.top -= height
	case tea.KeyPgDown:
		p.top += height
	}
	bottom, _ := p.seek(max(0, p.top)+height, len(p.text))
	p.top = max(0, bottom-height)
}

func (p *pager) view(w, h int) string {
	if w != p.width {
		_, at := p.seek(p.top, len(p.text))
		p.width, p.blocks = w, p.blocks[:1]
		p.top, _ = p.seek(len(p.text), at)
	}
	p.scroll(tea.KeyNull, h-2)
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s %s  Row %d\n", inverse, p.title, plain, p.top+1)
	_, at := p.seek(p.top, len(p.text))
	for range h - 2 {
		if at < len(p.text) {
			next := p.next(at)
			row := strings.TrimSuffix(p.text[at:next], "\n")
			at = next
			if strings.HasPrefix(row, "+") || strings.HasPrefix(row, "-") {
				row = bold + row + plain
			}
			out.WriteString(row)
		}
		out.WriteByte('\n')
	}
	out.WriteString(inverse + label("Esc Back   ↑ ↓   PgUp PgDn   Home End", w) + plain)
	return out.String()
}
