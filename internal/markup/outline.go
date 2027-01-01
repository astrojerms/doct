package markup

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

type htmlOutline struct {
	menus   []menuRange
	targets map[int]int // source byte of a unique ID claim → entry index
	entries []outlineEntry
}

type menuRange struct{ start, end int }

type outlineEntry struct {
	Label  string `json:"label"`
	Target string `json:"target"`
	Depth  int    `json:"depth"`
}

// Most documents need neither an ID inventory nor a navigation pass. Only the
// tokenizer can establish whether a marker actually belongs to a visible nav.
var outlineMarker = regexp.MustCompile(`(?i)data-doct-outline`)

func readOutline(source []byte) htmlOutline {
	var o htmlOutline
	if !outlineMarker.Match(source) {
		return o
	}
	ids := make(map[string]int)
	var markers, start, navs, lists int
	var links []outlineEntry
	var link outlineEntry
	var label strings.Builder
	for t := range htmlTokens(source, ids, false, nil) {
		if t.tag == "nav" {
			if t.menu {
				markers++
			}
			if navs == 0 {
				if !t.menu {
					continue
				}
				start = t.start
			}
			if t.end {
				navs--
				if navs == 0 {
					// Never swallow the rest of a report for an unclosed menu.
					o.menus = append(o.menus, menuRange{start, t.start})
				}
			} else {
				navs++
			}
			continue
		}
		if navs == 0 || markers != 1 {
			continue
		}
		switch t.tag {
		case "ul", "ol":
			if t.end {
				lists = max(0, lists-1)
			} else {
				lists++
			}
		case "a":
			if !t.end {
				// A second start abandons a malformed, unclosed link.
				link = outlineEntry{Target: fragmentID(t.href), Depth: max(1, lists)}
				label.Reset()
			} else if link.Target != "" {
				link.Label = strings.Join(strings.Fields(label.String()), " ")
				if link.Label != "" {
					links = append(links, link)
				}
				link = outlineEntry{}
			}
		case "br":
			if link.Target != "" {
				label.WriteByte(' ')
			}
		default:
			if link.Target != "" && t.text != nil {
				label.WriteString(html.UnescapeString(string(t.text)))
			}
		}
	}
	if markers != 1 || len(o.menus) != 1 || len(links) == 0 {
		return o
	}
	// Keep the first labeled link for each unique claim, in menu order. Clear
	// the authored ID: only the renderer can confirm a target was emitted.
	o.targets = make(map[int]int)
	o.entries = links[:0]
	for _, entry := range links {
		pos, ok := ids[entry.Target]
		if !ok || pos < 0 {
			continue
		}
		delete(ids, entry.Target)
		o.targets[pos] = len(o.entries)
		entry.Target = ""
		o.entries = append(o.entries, entry)
	}
	return o
}

func fragmentID(href string) string {
	raw, ok := strings.CutPrefix(href, "#")
	if !ok || strings.Contains(raw, "#") {
		return ""
	}
	id, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(id) || strings.Contains(id, " ") || strings.IndexFunc(id, unicode.IsControl) >= 0 {
		return ""
	}
	return id
}

func (o *htmlOutline) writeTarget(out *strings.Builder, start int) {
	if i, ok := o.targets[start]; ok {
		target := "doct-html-" + strconv.Itoa(start)
		o.entries[i].Target = target
		out.WriteString(` id="`)
		out.WriteString(target)
		out.WriteByte('"')
	}
}

func (o *htmlOutline) write(out *strings.Builder) {
	entries := slices.DeleteFunc(o.entries, func(e outlineEntry) bool { return e.Target == "" })
	if len(entries) == 0 {
		return
	}
	data, _ := json.Marshal(entries) // strings and integers only
	out.WriteString(`<span hidden data-doct-outline="`)
	out.WriteString(html.EscapeString(string(data)))
	out.WriteString(`"></span>`)
}
