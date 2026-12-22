package exporthtml

import (
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/session"
	"github.com/clipperhouse/uax29/v2/graphemes"
	xhtml "golang.org/x/net/html"
)

// Only the current snapshot's start and member number are DOM coordinates.
// Never send the inventory, a sidecar ID or the original offsets as a mark.
type targetSite struct {
	Start       int
	Element     *int
	Description string
	Member      string
}

func targetSites(view session.View) map[int]*targetSite {
	var sites map[int]*targetSite
	var hosts map[artifact.Ref]*artifact.Entry
	for i := range view.Threads {
		t := &view.Threads[i]
		if t.Target.IsZero() || t.Location.State != "attached" {
			continue
		}
		if hosts == nil {
			sites = make(map[int]*targetSite)
			hosts = make(map[artifact.Ref]*artifact.Entry, len(view.Artifacts))
			for j := range view.Artifacts {
				entry := &view.Artifacts[j]
				if !entry.Target.IsZero() {
					hosts[entry.Target.Artifact] = entry
				}
			}
		}
		entry := hosts[t.Target.Artifact]
		if entry == nil {
			continue
		}
		// A verified region uses its unique reference as the host. Preview
		// members need their own ordinal within the placed artifact.
		site := targetSite{Start: entry.Start, Description: entry.Description}
		if t.Target.Element != "" {
			for j := range entry.Elements {
				if entry.Elements[j].Target == t.Target {
					site.Element = &j
					site.Member = entry.Elements[j].Description
					break
				}
			}
			if site.Element == nil {
				continue
			}
		}
		sites[i] = &site
	}
	return sites
}

// Each boundary starts a piece on which the set of covering threads is
// constant. Remember only the furthest end, rather than nesting highlights or
// repeating potentially thousands of overlapping IDs on every piece.
type boundary struct {
	at, end, thread int
}

// Keep the excluded thread numbers for the reader too: a mark from another
// thread may still start inside an excluded range.
func boundaries(source string, threads []session.Thread) (cuts []boundary, split map[int]bool) {
	for i := range threads {
		loc := threads[i].Location
		if threads[i].Target.IsZero() && loc.State == "attached" && !threads[i].Unhighlighted {
			cuts = append(cuts, boundary{*loc.Start, *loc.End, i + 1}, boundary{*loc.End, *loc.End, i + 1})
		}
	}
	if len(cuts) == 0 {
		return nil, nil
	}
	slices.SortFunc(cuts, func(a, b boundary) int { return a.at - b.at })

	// CLI selections may split a joined character. Don't turn a fragment of
	// a glyph into a clickable target or round the selection to other bytes.
	g := graphemes.FromString(source)
	end := 0
	for _, c := range cuts {
		for end < c.at && g.Next() {
			end = g.End()
		}
		if end != c.at {
			if split == nil {
				split = make(map[int]bool)
			}
			split[c.thread] = true
		}
	}
	return slices.DeleteFunc(cuts, func(c boundary) bool { return split[c.thread] }), split
}

type projector struct {
	cuts   []boundary
	active boundary
}

func (p *projector) advance(at int) {
	for len(p.cuts) > 0 && p.cuts[0].at <= at {
		if p.cuts[0].end > p.active.end {
			p.active = p.cuts[0]
		}
		p.cuts = p.cuts[1:]
	}
}

func (p *projector) writeRun(out *strings.Builder, source string, start, end int) {
	for start < end {
		next := end
		if len(p.cuts) > 0 {
			next = min(end, p.cuts[0].at)
		}
		if start < p.active.end {
			out.WriteString(`<mark data-thread="`)
			out.WriteString(strconv.Itoa(p.active.thread))
			out.WriteString(`" data-offset="`)
			out.WriteString(strconv.Itoa(start))
			out.WriteString(`">`)
		}
		out.WriteString(html.EscapeString(source[start:next]))
		if start < p.active.end {
			out.WriteString("</mark>")
		}
		start = next
		p.advance(start)
	}
}

// Project only through the renderer's exact, source-ordered text spans. Copy
// structural markup and unmapped gaps verbatim from the inert fragment. In
// particular never re-emit decoded text without escaping it again.
func project(fragment, source string, cuts []boundary) string {
	if len(cuts) == 0 {
		return fragment
	}
	p := projector{cuts: cuts}
	var out strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(fragment))
	copied, pos, start := 0, 0, -1
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			break
		}
		rawStart := pos
		pos += len(z.Raw())
		at := start
		start = -1
		if kind == xhtml.StartTagToken {
			if tag, attrs := z.TagName(); string(tag) == "span" && attrs {
				if key, value, _ := z.TagAttr(); string(key) == "data-start" {
					start, _ = strconv.Atoi(string(value))
				}
			}
		}
		if kind != xhtml.TextToken || at < 0 {
			continue
		}
		p.advance(at)
		if p.active.end <= at && len(p.cuts) == 0 {
			break
		}
		text := z.Text()
		end := at + len(text)
		if p.active.end <= at && p.cuts[0].at >= end {
			continue
		}
		if end > len(source) || source[at:end] != string(text) {
			continue
		}
		if copied == 0 {
			// A later span may follow several large embedded images.
			out.Grow(len(fragment))
		}
		out.WriteString(fragment[copied:rawStart])
		p.writeRun(&out, source, at, end)
		copied = pos
	}
	if copied == 0 {
		return fragment
	}
	out.WriteString(fragment[copied:])
	return out.String()
}
