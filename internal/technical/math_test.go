package technical

import (
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

func TestMathPreviewUsesPassiveMathML(t *testing.T) {
	expression := `x^2_i + \frac{\alpha}{\sqrt[3]{β}} - \sqrt{.5} < 7 & z'`
	p, err := Parse(Math, expression+"\n"+`{a+b}^2 + y_1 > \Gamma`)
	if err != nil {
		t.Fatal(err)
	}
	var rendered struct {
		Equations []struct {
			XMLName xml.Name
			Index   string `xml:"data-element,attr"`
			Display string `xml:"display,attr"`
			Label   string `xml:"aria-label,attr"`
			Markup  string `xml:",innerxml"`
		} `xml:"math"`
	}
	if err := xml.Unmarshal([]byte("<preview>"+p.Markup+"</preview>"), &rendered); err != nil {
		t.Fatal(err)
	}
	if len(rendered.Equations) != 2 {
		t.Fatalf("got %+v", rendered.Equations)
	}
	first, second := rendered.Equations[0], rendered.Equations[1]
	if first.XMLName.Space != "http://www.w3.org/1998/Math/MathML" || first.Index != "0" || second.Index != "1" ||
		first.Display != "block" || first.Label != "Equation: "+expression {
		t.Fatalf("unexpected rendered equations: %+v", rendered.Equations)
	}
	wantFirst := `<mrow><msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup><mo>+</mo><mfrac><mrow><mi>α</mi></mrow><mrow><mroot><mrow><mi>β</mi></mrow><mrow><mn>3</mn></mrow></mroot></mrow></mfrac><mo>-</mo><msqrt><mrow><mn>.5</mn></mrow></msqrt><mo>&lt;</mo><mn>7</mn><mo>&amp;</mo><mi>z</mi><mo>&#39;</mo></mrow>`
	wantSecond := `<mrow><msup><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow><mn>2</mn></msup><mo>+</mo><msub><mi>y</mi><mn>1</mn></msub><mo>&gt;</mo><mi>Γ</mi></mrow>`
	if first.Markup != wantFirst || second.Markup != wantSecond {
		t.Errorf("got %s\n%s; want %s\n%s", first.Markup, second.Markup, wantFirst, wantSecond)
	}
}

func TestMathEvidenceKeepsExactLinesAndRejectsAmbiguousChoices(t *testing.T) {
	const a, b = "\tα + e\u0301  ", "α+é"
	body := " \r\n" + a + "\r\n\t\r\n" + b + "\r\n" + a
	p, err := Parse(Math, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Elements) != 3 {
		t.Fatalf("members: %+v", p.Elements)
	}
	for i, want := range []string{a, b, a} {
		m := p.Elements[i]
		if m.Kind != Equation || body[m.Start:m.End] != want || !MatchesMember(m.Kind, m.Key, want) {
			t.Fatalf("member %d does not identify exact evidence: %+v", i, m)
		}
		if (i != 1) != (m.Reason == "ambiguous") {
			t.Errorf("member %d: %q", i, m.Reason)
		}
	}
	if p.Elements[0].Start != len(" \r\n") || p.Elements[2].End != len(body) {
		t.Errorf("unexpected boundary offsets: %+v", p.Elements)
	}
	first, second, third := p.Elements[0], p.Elements[1], p.Elements[2]
	if first.Key != third.Key || first.Key == second.Key {
		t.Fatalf("unexpected content identities: %+v", p.Elements)
	}
	for _, changed := range []string{strings.TrimSpace(a), a + "\r\n", a + "\n" + b, "\tα + é  ", b} {
		if MatchesMember(first.Kind, first.Key, changed) {
			t.Errorf("different evidence accepted: %q", changed)
		}
	}
	reordered, err := Parse(Math, b+"\n"+a+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(reordered.Elements) != 2 || reordered.Elements[0].Key != second.Key || reordered.Elements[1].Key != first.Key || reordered.Elements[1].Reason != "" {
		t.Fatalf("reordering moved or invalidated an unchanged unique expression: %+v", reordered.Elements)
	}
}

func TestMathNoPartialPreviewOrForgedEvidence(t *testing.T) {
	for _, bad := range []string{
		`\alphax`, `\def{x}{y}`, `\frac{a}`, `\sqrt[]{b}`, `\sqrt[x^]]{y}`, `{a`, `a}`, `a}`, `a^`, `a_b_b`, `a^{}`, `a_^b`,
		`<math><mi>x</mi></math>`, `a <!--x--> b`, `<!DOCTYPE math>`, `<?xml?>`,
		"x\ry", "x\x00y", "\xff",
	} {
		p, err := Parse(Math, "valid\n"+bad)
		if !errors.Is(err, ErrUnsupported) || p.Markup != "" || len(p.Elements) != 0 {
			t.Errorf("unsupported input %q returned %+v, %v", bad, p, err)
		}
		if MatchesMember(Equation, mathKey(bad), bad) {
			t.Errorf("unsupported evidence accepted: %q", bad)
		}
	}
	for _, blank := range []string{"", " \t\r\n"} {
		if _, err := Parse(Math, blank); !errors.Is(err, ErrUnsupported) {
			t.Errorf("blank fence returned %v", err)
		}
	}
	long := strings.Repeat("α", 600)
	p, err := Parse(Math, long)
	if err != nil || len(p.Elements) != 1 || !MatchesMember(Equation, p.Elements[0].Key, long) {
		t.Fatalf("long supported expression lost its evidence: %v", err)
	}
}

func TestMathPreviewLimitsApplyToWholeFence(t *testing.T) {
	nested := func(depth int) string { return strings.Repeat("{", depth) + "x" + strings.Repeat("}", depth) }
	if _, err := Parse(Math, nested(MaxDepth)); err != nil {
		t.Fatalf("expression at max depth: %v", err)
	}
	for _, tc := range []struct{ name, body string }{
		{"nesting", "a\n" + nested(MaxDepth+1)},
		{"members", strings.Repeat("x\n", MaxElements+1)},
		{"source", strings.Repeat("a", MaxSource+1)},
		{"markup", "a\n" + strings.Repeat("+", MaxOutput/10)},
		{"parser work", "a\n" + strings.Repeat("+", MaxOutput/9+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Parse(Math, tc.body)
			if !errors.Is(err, ErrLimit) || p.Markup != "" || len(p.Elements) != 0 {
				t.Errorf("over-limit preview returned markup size %d, %d members, %v", len(p.Markup), len(p.Elements), err)
			}
		})
	}
	for _, quote := range []string{nested(MaxDepth + 1), strings.Repeat("+", MaxOutput/10)} {
		if MatchesMember(Equation, mathKey(quote), quote) {
			t.Errorf("over-limit evidence accepted (%d bytes)", len(quote))
		}
	}
}
