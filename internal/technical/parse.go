package technical

import (
	"strings"
	"unicode/utf8"
)

// Parse uses one admission decision for discovery and preview. Malformed or
// over-budget fences never return partial markup or selectable members.
func Parse(format, body string) (Preview, error) {
	if len(body) > MaxSource {
		return Preview{}, ErrLimit
	}
	if !utf8.ValidString(body) || strings.IndexByte(body, 0) >= 0 {
		return Preview{}, ErrUnsupported
	}
	var p Preview
	var err error
	switch format {
	case D2:
		p, err = parseD2(body)
	case Math:
		p, err = parseMath(body)
	case ChartCSV, ChartJSON:
		p, err = parseChart(body, format == ChartCSV)
	case OpenAPI:
		p, err = parseOpenAPI(body)
	default:
		return Preview{}, ErrUnsupported
	}
	if err != nil {
		return Preview{}, err
	}
	if len(p.Elements) > MaxElements || len(p.Markup) > MaxOutput {
		return Preview{}, ErrLimit
	}
	if p.Markup == "" {
		return Preview{}, ErrUnsupported
	}
	for _, member := range p.Elements {
		if !ValidKey(member.Kind, member.Key) || member.Start < 0 || member.End <= member.Start ||
			member.End > len(body) || !utf8.ValidString(body[member.Start:member.End]) {
			return Preview{}, ErrUnsupported
		}
	}
	return p, nil
}

// MatchesMember validates evidence recoverable from a stored quote. Full
// original-snapshot validation is still required at the write boundary.
func MatchesMember(kind, key, quote string) bool {
	if !ValidKey(kind, key) || len(quote) > MaxSource || !utf8.ValidString(quote) {
		return false
	}
	switch kind {
	case D2Node, D2Edge:
		return d2Member(kind, key, quote)
	case Equation:
		return mathMember(key, quote)
	case ChartValue:
		return chartMember(key, quote)
	case Operation, Request, Response:
		return openAPIMember(kind, key, quote)
	}
	return false
}
