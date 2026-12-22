package technical

import (
	"strings"

	"github.com/astrojerms/doct/internal/diagram"
)

func parseD2(body string) (Preview, error) {
	d, err := diagram.ParseD2(body)
	if err == diagram.ErrD2Limit {
		return Preview{}, ErrLimit
	}
	if err != nil {
		return Preview{}, ErrUnsupported
	}
	markup := diagram.SVG(d)
	if markup == "" {
		return Preview{}, ErrLimit
	}
	_, elements := diagram.Identity(d)
	for i := range elements {
		switch elements[i].Kind {
		case "node":
			elements[i].Kind = D2Node
		case "edge":
			elements[i].Kind = D2Edge
			elements[i].Description = strings.Replace(elements[i].Description, " --> ", " -> ", 1)
		}
	}
	return Preview{Markup: markup, Elements: elements}, nil
}

func d2Member(kind, key, quote string) bool {
	switch kind {
	case D2Node:
		return diagram.MatchesD2Statement("node", key, quote)
	case D2Edge:
		return diagram.MatchesD2Statement("edge", key, quote)
	}
	return false
}
