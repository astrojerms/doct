package markup

import (
	"bytes"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/diagram"
	"github.com/astrojerms/doct/internal/markdown"
	"golang.org/x/net/html"
)

const (
	htmlArtifactAttr = "data-doct-artifact"
	maxHTMLClaims    = 4096
)

var htmlArtifactMarker = regexp.MustCompile(`(?i:data-doct-artifact)`)

// HTMLArtifact identifies a complete whole element in the original bytes. A
// competing claim makes it unselectable even if the other element is omitted.
type HTMLArtifact struct {
	Kind, Name string
	Start, End int
	Ambiguous  bool
}

// HTMLArtifacts shares the renderer's tokenizer and fragment rules without
// writing HTML. Incomplete inventories cannot establish any unique identity.
func HTMLArtifacts(source []byte) ([]HTMLArtifact, bool) {
	if !htmlArtifactMarker.Match(source) {
		return nil, true
	}
	return scanHTMLArtifacts(source, readOutline(source))
}

func htmlArtifactStarts(source []byte, outline htmlOutline) map[int]struct{} {
	if !htmlArtifactMarker.Match(source) {
		return nil
	}
	artifacts, complete := scanHTMLArtifacts(source, outline)
	if !complete {
		return nil
	}
	var starts map[int]struct{}
	for _, a := range artifacts {
		if !a.Ambiguous {
			if starts == nil {
				starts = make(map[int]struct{}, len(artifacts))
			}
			starts[a.Start] = struct{}{}
		}
	}
	return starts
}

func scanHTMLArtifacts(source []byte, outline htmlOutline) ([]HTMLArtifact, bool) {
	if !utf8.Valid(source) {
		return nil, true
	}
	s := htmlArtifactScan{complete: true}
	f := fragment{scan: &s}
	f.walk(source, &outline)
	s.entries = slices.DeleteFunc(s.entries, func(a HTMLArtifact) bool { return a.End == 0 })
	for i := range s.entries {
		s.entries[i].Ambiguous = s.names[s.entries[i].Name]
	}
	return s.entries, s.complete
}

var htmlArtifactKinds = [...]string{"html-figure", "html-table", "html-code"}

type htmlArtifactTag int

func artifactTag(tag string) (htmlArtifactTag, bool) {
	switch tag {
	case "figure":
		return 0, true
	case "table":
		return 1, true
	case "pre":
		return 2, true
	}
	return 0, false
}

// Lexical depth also counts starts the fragment cannot emit, so an end tag
// for a suppressed inner element can never complete an emitted outer element.
// The fragment stack independently identifies implied or crossed closures.
type artifactDepth [len(htmlArtifactKinds)]int

type openHTMLArtifact struct {
	entry, level int
	tag          string
	depth        artifactDepth
}

type htmlArtifactScan struct {
	entries  []HTMLArtifact
	open     []openHTMLArtifact
	current  htmlToken
	depth    artifactDepth
	names    map[string]bool // presence is a claim; true means ambiguous
	claims   int
	complete bool
}

func (s *htmlArtifactScan) tag(t *htmlToken, kind html.TokenType, raw []byte, end int) {
	if t.end {
		if _, ok := artifactTag(t.tag); ok && len(raw) >= len(t.tag)+3 &&
			len(bytes.Trim(raw[2+len(t.tag):len(raw)-1], " \t\r\n\f")) == 0 {
			t.artifactEnd = end
		}
		return
	}
	if !htmlArtifactMarker.Match(raw) {
		return
	}
	name := s.readClaims(raw[1 : len(raw)-1])
	if kind == html.StartTagToken {
		t.artifactName = name
	}
}

func (s *htmlArtifactScan) token(t htmlToken) {
	s.current = t
	if k, ok := artifactTag(t.tag); ok {
		if t.end {
			s.depth[k] = max(0, s.depth[k]-1)
		} else {
			s.depth[k]++
		}
	}
}

func (s *htmlArtifactScan) start(t htmlToken, level int) {
	k, ok := artifactTag(t.tag)
	if !ok || t.artifactName == "" {
		return
	}
	if len(s.entries) == markdown.MaxArtifacts {
		s.complete = false
		return
	}
	depth := s.depth
	depth[k]--
	s.open = append(s.open, openHTMLArtifact{entry: len(s.entries), level: level, tag: t.tag, depth: depth})
	s.entries = append(s.entries, HTMLArtifact{Kind: htmlArtifactKinds[k], Name: t.artifactName, Start: t.start})
}

func (s *htmlArtifactScan) closeTo(n int) {
	for len(s.open) != 0 {
		i := len(s.open) - 1
		a := s.open[i]
		if a.level < n {
			return
		}
		s.open = s.open[:i]
		if a.level == n && a.tag == s.current.tag && s.current.artifactEnd != 0 && a.depth == s.depth {
			s.entries[a.entry].End = s.current.artifactEnd
		}
	}
}

func htmlSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f'
}

// The tokenizer discards repeated attribute keys. Walk the already-tokenized
// opening tag to preserve those claims, without treating marker-like text in
// other attributes, comments, or raw-text elements as claims.
func (s *htmlArtifactScan) readClaims(raw []byte) string {
	i := 0
	for i < len(raw) && !htmlSpace(raw[i]) && raw[i] != '/' {
		i++
	}
	var first string
	seen, wellFormed := false, true
	for i < len(raw) {
		if htmlSpace(raw[i]) {
			i++
			continue
		}
		if raw[i] == '/' {
			// Preserve claims in malformed tags, but do not attach to one.
			wellFormed = false
			i++
			continue
		}
		start := i
		i++ // An initial '=' is part of a malformed attribute key.
		for i < len(raw) && !htmlSpace(raw[i]) && raw[i] != '/' && raw[i] != '=' {
			i++
		}
		key := raw[start:i]
		if bytes.IndexAny(key, "\"'<\x00=") >= 0 {
			wellFormed = false
		}
		for i < len(raw) && htmlSpace(raw[i]) {
			i++
		}
		var value []byte
		if i < len(raw) && raw[i] == '=' {
			i++
			for i < len(raw) && htmlSpace(raw[i]) {
				i++
			}
			start = i
			if i < len(raw) && (raw[i] == '\'' || raw[i] == '"') {
				quote := raw[i]
				i++
				start = i
				for i < len(raw) && raw[i] != quote {
					i++
				}
				value = raw[start:i]
				if i < len(raw) {
					i++
				}
				if i < len(raw) && !htmlSpace(raw[i]) {
					wellFormed = false
				}
			} else {
				for i < len(raw) && !htmlSpace(raw[i]) {
					i++
				}
				value = raw[start:i]
				if len(value) == 0 || bytes.IndexAny(value, "\"'=<`\x00") >= 0 {
					wellFormed = false
				}
			}
		}
		if !bytes.EqualFold(key, []byte(htmlArtifactAttr)) {
			continue
		}
		s.claims++
		if s.claims > maxHTMLClaims {
			s.complete = false
			return ""
		}
		name := html.UnescapeString(string(value))
		if diagram.ValidName(name) {
			if s.names == nil {
				s.names = make(map[string]bool)
			}
			_, duplicate := s.names[name]
			s.names[name] = duplicate || seen
		} else {
			name = ""
		}
		if !seen {
			first, seen = name, true
		} else if first != "" {
			s.names[first] = true
			first = ""
		}
	}
	if !wellFormed {
		return ""
	}
	return first
}
