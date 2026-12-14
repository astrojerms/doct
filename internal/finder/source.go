// Package finder searches the source and visible discussions of one review.
package finder

import (
	"iter"
	"unicode"
	"unicode/utf8"
)

// Span is a half-open byte range in the original UTF-8 text.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Source returns non-overlapping literal occurrences in source order. Case
// folding changes neither the coordinates nor the text. An empty query has no hits.
func Source(text, query string) []Span {
	var hits []Span
	for span := range compile(query).spans(text) {
		hits = append(hits, span)
	}
	return hits
}

// Use the least rune in each Unicode simple case-folding class. In particular,
// a match for k may be a three-byte Kelvin sign in the source.
func fold(r rune) rune {
	if r < utf8.RuneSelf {
		if 'a' <= r && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}

// A KMP prefix table keeps repeated prefixes linear without making a folded
// copy of the document or a byte-offset map. Only the query needs storage.
type literal []struct {
	char   rune
	prefix int
}

func compile(query string) literal {
	p := make(literal, utf8.RuneCountInString(query))
	i := 0
	for _, r := range query {
		p[i].char = fold(r)
		if i > 0 {
			p[i].prefix = p.advance(p[i-1].prefix, p[i].char)
		}
		i++
	}
	return p
}

func (p literal) advance(n int, char rune) int {
	for n > 0 && p[n].char != char {
		n = p[n-1].prefix
	}
	if p[n].char == char {
		n++
	}
	return n
}

func (p literal) spans(text string) iter.Seq[Span] {
	return func(yield func(Span) bool) {
		if len(p) == 0 || len(p) > len(text) {
			return
		}
		n := 0
		for i, r := range text {
			n = p.advance(n, fold(r))
			if n != len(p) {
				continue
			}
			// Walk back over just the matched runes, not the query's bytes.
			start := i
			for n > 1 {
				_, size := utf8.DecodeLastRuneInString(text[:start])
				start -= size
				n--
			}
			if !yield(Span{start, i + utf8.RuneLen(r)}) {
				return
			}
			n = 0
		}
	}
}
