// Package technical reads bounded, passive previews from Markdown fence bodies.
// Its spans address logical source bytes, never rendered positions.
package technical

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/diagram"
)

const (
	D2        = "d2"
	Math      = "math"
	ChartCSV  = "chart-csv"
	ChartJSON = "chart-json"
	OpenAPI   = "openapi"

	D2Node     = "d2-node"
	D2Edge     = "d2-edge"
	Equation   = "equation"
	ChartValue = "chart-value"
	Operation  = "api-operation"
	Request    = "api-request-example"
	Response   = "api-response-example"

	MaxSource   = 64 << 10
	MaxElements = 128
	MaxDepth    = 16
	MaxOutput   = 256 << 10
	maxKey      = 512
)

var (
	ErrUnsupported = errors.New("unsupported or malformed technical content")
	ErrLimit       = errors.New("technical preview limit exceeded")
)

// Preview contains generated passive markup and original member evidence.
// Each rendered member uses data-element with its zero-based Elements index.
// D2 returns an SVG; other formats return markup to place in the same figure.
type Preview struct {
	Markup   string
	Elements []diagram.Element
}

func Format(language string) string {
	switch format := strings.ToLower(language); format {
	case D2, Math, ChartCSV, ChartJSON, OpenAPI:
		return format
	}
	return ""
}

func Member(kind string) bool {
	switch kind {
	case D2Node, D2Edge, Equation, ChartValue, Operation, Request, Response:
		return true
	}
	return false
}

func ValidKey(kind, key string) bool {
	return Member(kind) && len(key) <= maxKey && strings.TrimSpace(key) != "" &&
		utf8.ValidString(key) && strings.IndexFunc(key, unicode.IsControl) < 0
}
