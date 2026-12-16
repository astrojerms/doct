package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/session"
)

// Walk the authorized inventory in source order. Member zero is the whole
// construct. No display label, byte offset or ordinal becomes a target key.
type targetPicker struct {
	entry, member, top int
	region, stale      bool
	input, problem     string
	oversized          bool
}

func (m *model) openTargets() {
	switch {
	case m.mark != nil:
		m.notice = "Esc to cancel selection first"
	case len(m.view.Artifacts) == 0:
		m.notice = "No artifact targets"
	default:
		m.targets = &targetPicker{}
	}
}

func (p *targetPicker) move(entries []artifact.Entry, key string) {
	prev := key == "p" || key == "left"
	switch {
	case prev && p.member > 0:
		p.member--
	case (key == "n" || key == "right") && p.member < len(entries[p.entry].Elements):
		p.member++
	case prev || key == "[":
		p.entry, p.member = (p.entry+len(entries)-1)%len(entries), 0
		if prev {
			p.member = len(entries[p.entry].Elements)
		}
	default:
		p.entry, p.member = (p.entry+1)%len(entries), 0
	}
}

func (p *targetPicker) choice(e *artifact.Entry) artifact.Element {
	if p.member != 0 {
		return e.Elements[p.member-1]
	}
	return artifact.Element{Kind: "artifact", Key: e.Key, Description: e.Description, Reason: e.Reason,
		Start: e.Start, End: e.End, Target: e.Target}
}

// Never truncate pasted coordinates into a valid rectangle.
func (p *targetPicker) typeRegion(s string) {
	if p.oversized || len(s)+len(p.input) > 64 {
		p.oversized, p.problem = true, "Invalid region · Ctrl+U clear"
		return
	}
	p.input += s
	p.problem = ""
}

func (p *targetPicker) rectangle(e *artifact.Entry) (artifact.Target, bool) {
	fields := strings.Split(p.input, ",")
	if p.oversized || len(fields) != 4 {
		return artifact.Target{}, false
	}
	t := artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image}
	for i, dst := range []*int{&t.Rect.X, &t.Rect.Y, &t.Rect.Width, &t.Rect.Height} {
		n, err := strconv.ParseUint(strings.Trim(fields[i], " "), 10, 16)
		if err != nil {
			return artifact.Target{}, false
		}
		*dst = int(n)
	}
	return t, t.Validate() == nil
}

func (m *model) targetKey(key string) {
	p := m.targets
	if key == "esc" {
		if p.region {
			*p = targetPicker{entry: p.entry}
		} else {
			m.targets = nil
		}
		return
	}
	if p.stale {
		return
	}
	entries := m.view.Artifacts
	e := &entries[p.entry]
	if p.region {
		switch key {
		case "ctrl+u":
			p.input, p.problem, p.oversized = "", "", false
		case "backspace", "ctrl+h":
			_, n := utf8.DecodeLastRuneInString(p.input)
			p.input = p.input[:len(p.input)-n]
		case " ":
			p.typeRegion(" ")
		}
	} else {
		switch key {
		case "n", "p", "right", "left", "[", "]":
			p.move(entries, key)
			p.top, p.problem = 0, ""
			return
		case "R":
			if !m.readOnly() && p.member == 0 && e.Image.Path != "" && !e.Target.IsZero() {
				p.region, p.top, p.problem = true, 0, ""
			} else {
				// A following Enter must not comment on the whole instead.
				p.problem = "Region unavailable · Esc back"
			}
			return
		}
	}
	switch key {
	case "j", "k", "g", "G", "up", "down", "home", "end":
		p.top = scroll(key, p.top, max(0, len(m.targetLines())-m.targetHeight()))
		return
	case "enter":
	default:
		return
	}
	c := p.choice(e)
	if m.readOnly() || c.Target.IsZero() || !p.region && p.problem != "" {
		return
	}
	if p.region {
		var ok bool
		c.Target, ok = p.rectangle(e)
		if !ok {
			p.problem = "Invalid region · Ctrl+U clear"
			return
		}
	}
	if m.batch != nil {
		m.privateTarget(c.Start, m.view.Markdown[c.Start:c.End], c.Target)
		if m.draft == nil && !m.batch.preview {
			p.problem, m.notice = m.notice, ""
			return
		}
	} else {
		a := m.action("comment")
		a.Target = c.Target
		m.beginDraft(a)
	}
	m.targets = nil
	if m.draft != nil {
		m.seekSource(c.Start, c.End, true)
	}
}

func artifactTargetLabel(t artifact.Target) string {
	label := "Target: " + t.Kind
	if t.Kind == "region" {
		r := t.Rect
		return fmt.Sprintf("%s %d,%d,%d,%d", label, r.X, r.Y, r.Width, r.Height)
	}
	if t.Element != "" {
		label += " " + t.Element
	}
	return label
}

func artifactLabel(t artifact.Target) string {
	return "Artifact: " + t.Artifact.Kind + " " + t.Artifact.Key
}

func targetDetails(t artifact.Target) []string {
	lines := []string{artifactTargetLabel(t), artifactLabel(t)}
	if t.Kind == "region" {
		lines = append(lines, "x,y,width,height · basis points from top left", "Image: "+t.Image.Path, "SHA-256: "+t.Image.SHA256)
	}
	return lines
}

func targetExcerpt(s string) string {
	const limit = 160
	if len(s) <= limit {
		return strconv.Quote(s)
	}
	n := limit
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return strconv.Quote(s[:n]) + "…"
}

// Use only neighbors of a verified current range, not the saved position.
func (m *model) surrounding(start, end int) string {
	s := m.view.Markdown
	lo, hi := max(0, start-96), min(len(s), end+96)
	for lo < start && !utf8.RuneStart(s[lo]) {
		lo++
	}
	for hi < len(s) && !utf8.RuneStart(s[hi]) {
		hi--
	}
	if lo == start && end == hi {
		return ""
	}
	return fmt.Sprintf("Around: %q … %q", s[lo:start], s[end:hi])
}

func (m *model) panelTarget(t *session.Thread, add func(string)) {
	if t.Target.IsZero() {
		return
	}
	for _, detail := range targetDetails(t.Target) {
		add(detail)
	}
	l := t.Location
	if l.State == "attached" {
		add("Current: attached")
		add(fmt.Sprintf("Current bytes [%d,%d)", *l.Start, *l.End))
		add(targetExcerpt(m.view.Markdown[*l.Start:*l.End]))
		if near := m.surrounding(*l.Start, *l.End); near != "" {
			add(near)
		}
	} else {
		add("Current: " + l.State + " · " + l.Reason)
	}
	add("Current revision " + m.view.Revision)
	a := t.Anchor
	add(fmt.Sprintf("Original bytes [%d,%d)", a.Start, a.Start+len(a.Quote)))
	add("Original revision " + a.Revision)
	add(strconv.Quote(a.Quote))
}

func (m *model) targetHeight() int {
	// Keep the entire canonical rectangle and caret visible on narrow screens.
	extra := 0
	if m.targets.region {
		extra = 23 / m.width
	}
	return max(0, m.height-3-extra)
}

func (m *model) targetLines() []string {
	p := m.targets
	e := &m.view.Artifacts[p.entry]
	c := p.choice(e)
	var lines []string
	add := func(s string) { lines = wrap(lines, s, m.width) }
	if p.region {
		add("x,y,width,height · basis points from top left (0–10000)")
		add("Positive size within image · Ctrl+U clear")
		add("Image: " + e.Image.Path)
	} else if c.Target.IsZero() {
		add("Unavailable: " + c.Reason)
		add(c.Kind + " " + c.Key)
	} else {
		add(artifactTargetLabel(c.Target))
	}
	add(Safe(c.Description))
	add("Artifact: " + e.Kind + " " + e.Key)
	if p.member != 0 {
		add(Safe(e.Description))
	}
	if e.Kind == "image" {
		if e.Image.Path == "" {
			add("Region unavailable · image not verified")
		} else {
			add("SHA-256: " + e.Image.SHA256)
		}
	}
	if c.End > c.Start {
		add(fmt.Sprintf("Source bytes [%d,%d)", c.Start, c.End))
		add(targetExcerpt(m.view.Markdown[c.Start:c.End]))
		if near := m.surrounding(c.Start, c.End); near != "" {
			add(near)
		}
	}
	add("Revision " + m.view.Revision)
	return lines
}

func (m *model) targetScreen() string {
	p := m.targets
	rows := make([]string, m.height)
	if p.stale {
		rows[0] = line("Targets stale · Esc to close", m.width)
		return strings.Join(rows, "\n")
	}
	position, total := 1+p.member, 0
	for i := range m.view.Artifacts {
		count := 1 + len(m.view.Artifacts[i].Elements)
		if i < p.entry {
			position += count
		}
		total += count
	}
	rows[0] = heading(fmt.Sprintf("Targets %d/%d · Esc back", position, total), m.width, true, false)
	lines := m.targetLines()
	n := m.targetHeight()
	top := min(p.top, max(0, len(lines)-n))
	copy(rows[1:1+n], lines[top:])
	e := &m.view.Artifacts[p.entry]
	hint := "n/p next · j/k scroll · [ ] artifact · Esc back"
	status := "Enter comment"
	switch {
	case m.readOnly():
		status = "Read-only · reader access"
	case p.problem != "":
		status = p.problem
	case p.choice(e).Target.IsZero():
		status = "Unavailable"
	default:
		if m.batch != nil {
			status = "Enter private comment"
			if m.batch.reselect {
				status = "Enter reselect"
			}
		}
		if p.region {
			status += " · Esc back · ↑↓ scroll"
		} else if e.Image.Path != "" {
			status = "R region · " + status
		}
	}
	if m.height >= 3 {
		rows[n+1] = line(Safe(status), m.width)
		if p.region {
			input := wrap(nil, Safe(p.input)+"▏", m.width)
			room := m.height - n - 2
			copy(rows[n+2:], input[max(0, len(input)-room):])
		} else {
			rows[m.height-1] = line(hint, m.width)
		}
	}
	return strings.Join(rows, "\n")
}
