package technical

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestChartRecordEvidence(t *testing.T) {
	for _, tc := range []struct {
		format string
		body   string
		quotes []string
	}{
		{
			format: ChartCSV,
			body:   "id,label,value\r\n\r\n\"café,1\",\"two\r\nlines, \"\"quoted\"\"\",+01.50\r\n\na,duplicate label,-0\r\n{b,duplicate label,1e+2",
			quotes: []string{"\"café,1\",\"two\r\nlines, \"\"quoted\"\"\",+01.50", "a,duplicate label,-0", "{b,duplicate label,1e+2"},
		},
		{
			format: ChartJSON,
			body:   " \r\n[\n  { \"value\": 1.50,\r\n \"label\":\"caf\\u00e9\", \"id\":\"café,1\" },\r\n\t{\"id\":\"a\",\"label\":\"duplicate label\",\"value\":-0},\n  {\"label\":\"duplicate label\",\"id\":\"{b\",\"value\":1e+2}\n]\r\n",
			quotes: []string{`{ "value": 1.50,` + "\r\n" + ` "label":"caf\u00e9", "id":"café,1" }`, `{"id":"a","label":"duplicate label","value":-0}`, `{"label":"duplicate label","id":"{b","value":1e+2}`},
		},
	} {
		t.Run(tc.format, func(t *testing.T) {
			p, err := Parse(tc.format, tc.body)
			if err != nil || len(p.Elements) != len(tc.quotes) {
				t.Fatalf("Parse: %#v, %v", p.Elements, err)
			}
			for i, id := range []string{"café,1", "a", "{b"} {
				quote := tc.quotes[i]
				start := strings.Index(tc.body, quote)
				e := p.Elements[i]
				if e.Start != start || e.End != start+len(quote) || e.Kind != ChartValue || e.Key != id || e.Reason != "" {
					t.Errorf("element %d: %#v, want ID %q at [%d:%d]", i, e, id, start, start+len(quote))
				}
				if !MatchesMember(e.Kind, id, quote) || MatchesMember(e.Kind, id+"x", quote) || MatchesMember(e.Kind, id, quote+"\r\n") {
					t.Errorf("incorrect evidence matching for %q", quote)
				}
				if !strings.Contains(p.Markup, fmt.Sprintf(`data-element="%d"`, i)) {
					t.Errorf("no preview hook for element %d", i)
				}
			}
		})
	}
}

func TestChartDuplicateIDsAreAmbiguous(t *testing.T) {
	for _, tc := range []struct{ format, body string }{
		{ChartCSV, "id,label,value\nx,first,1\ny,second,2\n\"x\",third,3"},
		{ChartJSON, `[{"id":"x","label":"first","value":1},{"id":"y","label":"second","value":2},{"id":"\u0078","label":"third","value":3}]`},
	} {
		t.Run(tc.format, func(t *testing.T) {
			p, err := Parse(tc.format, tc.body)
			if err != nil || len(p.Elements) != 3 {
				t.Fatalf("Parse: %#v, %v", p.Elements, err)
			}
			if p.Elements[0].Reason != "ambiguous" || p.Elements[1].Reason != "" || p.Elements[2].Reason != "ambiguous" {
				t.Fatalf("duplicate ID evidence: %#v", p.Elements)
			}
		})
	}
}

func TestChartRejectsInvalidOrOverBudgetInput(t *testing.T) {
	for _, tc := range []struct {
		name, format, body string
		want               error
	}{
		{"header order", ChartCSV, "label,id,value\nA,a,1", ErrUnsupported},
		{"header whitespace", ChartCSV, "id,label, value\na,A,1", ErrUnsupported},
		{"missing header", ChartCSV, "a,A,1", ErrUnsupported},
		{"extra field", ChartCSV, "id,label,value\na,A,1,b", ErrUnsupported},
		{"unclosed quote", ChartCSV, "id,label,value\na,\"A,1", ErrUnsupported},
		{"bare CR", ChartCSV, "id,label,value\na,A,1\r", ErrUnsupported},
		{"nonfinite CSV", ChartCSV, "id,label,value\na,A,NaN", ErrUnsupported},
		{"CSV hex float", ChartCSV, "id,label,value\na,A,0x1p1", ErrUnsupported},
		{"CSV overflow", ChartCSV, "id,label,value\na,A,1e309", ErrUnsupported},
		{"empty ID", ChartCSV, "id,label,value\n,A,1", ErrUnsupported},
		{"malformed duplicate", ChartCSV, "id,label,value\na,A,1\na,B,not-a-number", ErrUnsupported},
		{"not an array", ChartJSON, `{"id":"a","label":"A","value":1}`, ErrUnsupported},
		{"duplicate field", ChartJSON, `[{"id":"a","label":"A","value":1,"\u0076alue":2}]`, ErrUnsupported},
		{"unsupported field", ChartJSON, `[{"id":"a","label":"A","value":1,"$ref":"other.json"}]`, ErrUnsupported},
		{"missing field", ChartJSON, `[{"id":"a","value":1}]`, ErrUnsupported},
		{"quoted number", ChartJSON, `[{"id":"a","label":"A","value":"1"}]`, ErrUnsupported},
		{"nested value", ChartJSON, `[{"id":"a","label":"A","value":{"value":1}}]`, ErrUnsupported},
		{"JSON overflow", ChartJSON, `[{"id":"a","label":"A","value":1e309}]`, ErrUnsupported},
		{"null label", ChartJSON, `[{"id":"a","label":null,"value":1}]`, ErrUnsupported},
		{"trailing content", ChartJSON, `[{"id":"a","label":"A","value":1}] []`, ErrUnsupported},
		{"trailing comma", ChartJSON, `[{"id":"a","label":"A","value":1},]`, ErrUnsupported},
		{"too many records", ChartCSV, "id,label,value\n" + strings.Repeat("a,A,1\n", MaxElements+1), ErrLimit},
		{"too much escaped output", ChartCSV, "id,label,value\na," + strings.Repeat("'", 60<<10) + ",1", ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Parse(tc.format, tc.body)
			if err != tc.want || p.Markup != "" || len(p.Elements) != 0 {
				t.Errorf("Parse returned %v and %d members, want %v and no preview", err, len(p.Elements), tc.want)
			}
		})
	}
}

func TestChartJSONUnicodeEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, quote, id string
		want            bool
	}{
		{"literal replacement character", `{"id":"�","label":"A","value":1}`, "�", true},
		{"escaped replacement and surrogate pair", `{"\u0069d":"\ufffd\ud83d\ude00","label":"A","value":1}`, "�😀", true},
		{"escaped backslash", `{"id":"�\\ud800","label":"A","value":1}`, `�\ud800`, true},
		{"unpaired high surrogate", `{"id":"\ud800","label":"A","value":1}`, "�", false},
		{"unpaired low surrogate", `{"id":"\udc00","label":"A","value":1}`, "�", false},
		{"high surrogate followed by non-surrogate", `{"id":"\ud800\u0041","label":"A","value":1}`, "�A", false},
		{"unpaired surrogate in label", `{"id":"a", "label" : "\udc00","value":1}`, "a", false},
		{"unpaired surrogate in key", `{"id":"a","label":"A","val\udc00ue":1}`, "a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const prefix = "[\n  "
			p, err := Parse(ChartJSON, prefix+tc.quote+"\n]")
			if tc.want {
				if err != nil || len(p.Elements) != 1 {
					t.Fatalf("Parse = %v and %d members, want one member", err, len(p.Elements))
				}
				if e := p.Elements[0]; e.Key != tc.id || e.Start != len(prefix) || e.End != len(prefix)+len(tc.quote) {
					t.Errorf("incorrect identity or source span: %#v", e)
				}
			} else if err != ErrUnsupported || p.Markup != "" || len(p.Elements) != 0 {
				t.Errorf("Parse = %v and %d members, want unsupported and no preview", err, len(p.Elements))
			}
			if got := MatchesMember(ChartValue, tc.id, tc.quote); got != tc.want {
				t.Errorf("MatchesMember = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestChartDecimalZeroAndSubnormalEvidence(t *testing.T) {
	for _, format := range []string{ChartCSV, ChartJSON} {
		t.Run(format, func(t *testing.T) {
			for _, tc := range []struct {
				number string
				bars   int // -1 means unsupported.
			}{
				{"1e-1000", -1},
				{"-2e-324", -1},
				{"0e+1000", 0},
				{"-0.00E-1000", 0},
				{"3e-324", 1},
				{"-5e-324", 1},
				{"+1e-1000", -1},
				{"+0e-1000", 0},
			} {
				if format == ChartJSON && strings.HasPrefix(tc.number, "+") {
					continue // An explicit leading plus is CSV-only.
				}
				t.Run(tc.number, func(t *testing.T) {
					quote := "a,A," + tc.number
					body := "id,label,value\n" + quote
					if format == ChartJSON {
						quote = `{"id":"a","label":"A","value":` + tc.number + `}`
						body = "[" + quote + "]"
					}
					p, err := Parse(format, body)
					if tc.bars < 0 {
						if err != ErrUnsupported || p.Markup != "" || len(p.Elements) != 0 {
							t.Errorf("Parse = %v and %d members, want unsupported and no preview", err, len(p.Elements))
						}
					} else {
						if err != nil || len(p.Elements) != 1 {
							t.Fatalf("Parse = %v and %d members, want one member", err, len(p.Elements))
						}
						if strings.Count(p.Markup, "<rect ") != tc.bars || !strings.Contains(p.Markup, ">"+tc.number+"<") {
							t.Errorf("want %d bars and the exact number %q, got %s", tc.bars, tc.number, p.Markup)
						}
					}
					if got := MatchesMember(ChartValue, "a", quote); got != (tc.bars >= 0) {
						t.Errorf("incorrect evidence matching for %q: %t", quote, got)
					}
				})
			}
		})
	}
}

func TestChartSignedExtremeValues(t *testing.T) {
	p, err := Parse(ChartCSV, "id,label,value\nlo,<lower>,-1.7976931348623157e308\nzero,Zero,-0\nhi,&upper,1.7976931348623157e308")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"&lt;lower&gt;", "&amp;upper", "-1.7976931348623157e308", "1.7976931348623157e308", ">-0<"} {
		if !strings.Contains(p.Markup, text) {
			t.Errorf("missing exact chart text %q", text)
		}
	}
	bars := regexp.MustCompile(`<rect x="([^"]+)"[^>]* width="([^"]+)"`).FindAllStringSubmatch(p.Markup, -1)
	axes := regexp.MustCompile(`<line x1="([^"]+)" x2="([^"]+)"`).FindAllStringSubmatch(p.Markup, -1)
	if len(bars) != 2 || len(axes) != 3 {
		t.Fatalf("want two nonzero bars and a common zero reference for all rows, got %d bars and %d reference lines", len(bars), len(axes))
	}
	coordinate := func(s string) float64 {
		t.Helper()
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
			t.Fatalf("invalid chart coordinate %q: %v", s, err)
		}
		return v
	}
	zero := coordinate(axes[0][1])
	for _, axis := range axes {
		if coordinate(axis[1]) != zero || coordinate(axis[2]) != zero {
			t.Error("rows use different zero references")
		}
	}
	left, leftWidth := coordinate(bars[0][1]), coordinate(bars[0][2])
	right, rightWidth := coordinate(bars[1][1]), coordinate(bars[1][2])
	if left >= zero || leftWidth <= 0 || left+leftWidth != zero || right != zero || rightWidth != leftWidth {
		t.Errorf("invalid bars: negative = [%.2f, %.2f], positive = [%.2f, %.2f], zero = %.2f", left, left+leftWidth, right, right+rightWidth, zero)
	}
}
