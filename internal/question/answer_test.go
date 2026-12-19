package question

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func answerFor(q Question, data any) Answer {
	return Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: Value{data}}
}

func TestAnswerValueRules(t *testing.T) {
	const choices = "option: a Alpha\noption: b Beta\noption: c Gamma\n"
	const limits = "type: integer\nmin: -3\nmax: 0\n"
	for _, tc := range []struct {
		kind, fields string
		valid, bad   []any
	}{
		{"single", choices, []any{"a", "c"}, []any{"A", "Alpha", "d", []string{"a"}}},
		{"multiple", choices, []any{[]string{"b"}, []string{"a", "c"}}, []any{[]string{}, []string{"b", "a"}, []string{"a", "a"}, []string{"d"}, "a"}},
		{"rank", choices, []any{[]string{"c", "a", "b"}}, []any{[]string{"c", "a"}, []string{"a", "a", "c"}, []string{"a", "b", "d"}}},
		{"checklist", choices, []any{[]string{}, []string{"a", "b"}}, []any{[]string(nil), []string{"b", "a"}, []string{"a", "a"}, false}},
		{"approve", "", []any{true, false}, []any{"false", 0, 1}},
		{"parameter", limits, []any{-3, -2, 0}, []any{-4, 1, "0", float64(0), int64(0), true}},
		{"parameter", "type: text\n", []any{"0", "e\u0301", strings.Repeat("é", 512)}, []any{0, false, "", strings.Repeat("é", 512) + "x"}},
		{"clarify", "", []any{"false", "literal: @a `code` <b> \\\"", strings.Repeat("x", 4096)}, []any{"", false, strings.Repeat("x", 4097)}},
	} {
		q, err := Parse(fence("item", tc.kind, tc.fields))
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range tc.valid {
			a := answerFor(q, v)
			wire, err := json.Marshal(a)
			var decoded Answer
			if err != nil || json.Unmarshal(wire, &decoded) != nil || !reflect.DeepEqual(decoded, a) || ValidateOriginal(q.Quote, &decoded) != nil {
				t.Errorf("%s answer did not round-trip: %+v, %s, %v", tc.kind, decoded, wire, err)
			}
		}
		for _, v := range append(tc.bad, nil) {
			if q.ValidateValue(Value{v}) == nil {
				t.Errorf("%s accepted %T: %v", tc.kind, v, v)
			}
		}
	}
}

func TestAnswerStrictJSON(t *testing.T) {
	for _, n := range []int{math.MinInt32, 0, math.MaxInt32} {
		raw, err := json.Marshal(Value{n})
		var v Value
		if err != nil || json.Unmarshal(raw, &v) != nil || v.Data != n {
			t.Errorf("changed integer %d to %+v, %v", n, v, err)
		}
	}
	digest := "sha256:" + strings.Repeat("a", 64)
	approve := `{"question_id":"go","digest":"` + digest + `","kind":"approve","value":false}`
	for _, bad := range []string{
		`{}`, `null`, strings.Replace(approve, `,"value":false`, "", 1), strings.Replace(approve, `"value"`, `"Value"`, 1),
		strings.Replace(approve, `false`, `true,"val\u0075e":false`, 1), strings.Replace(approve, `false`, `true,"body":"x"`, 1),
		strings.Replace(approve, `false`, `null`, 1), strings.Replace(approve, `false`, `"false"`, 1), strings.Replace(approve, `false`, `0`, 1),
		strings.Replace(approve, `"go"`, `"Go"`, 1), strings.Replace(approve, `"go"`, `null`, 1), strings.Replace(approve, digest, strings.ToUpper(digest), 1),
		strings.Replace(approve, `approve`, `future`, 1), strings.Replace(approve, `"kind":"approve",`, "", 1),
	} {
		var a Answer
		if err := json.Unmarshal([]byte(bad), &a); err == nil || !reflect.DeepEqual(a, Answer{}) {
			t.Errorf("decoded invalid answer %s: %+v, %v", bad, a, err)
		}
	}
	for _, bad := range []string{`null`, `{}`, `-0`, `00`, `-01`, `1.0`, `1e0`, `2147483648`, `-2147483649`, `"\ud800"`, `"\udfff"`, "\"\xff\"",
		`[null]`, `[0]`, `[false]`, `[["a"]]`, `["a","a"]`, `["a","A"]`, `["a","\ud800"]`, `[` + strings.Repeat(`"a",`, 32) + `"b"]`} {
		var v Value
		if err := json.Unmarshal([]byte(bad), &v); err == nil || v.Data != nil {
			t.Errorf("decoded invalid JSON value %q as %+v", bad, v)
		}
	}
	for _, data := range []any{nil, []string(nil), math.NaN(), 1.0, json.Number("0"), []any{"a"}, "\xff"} {
		if _, err := json.Marshal(Value{data}); err == nil {
			t.Errorf("encoded invalid value %T: %v", data, data)
		}
	}
	var v Value
	if err := json.Unmarshal([]byte(`"\ud834\udd1e\ufffd"`), &v); err != nil || v.Data != "\U0001d11e\ufffd" {
		t.Fatalf("failed to preserve Unicode scalars: %+v, %v", v, err)
	}
}

func TestQuestionFreeText(t *testing.T) {
	for _, invalid := range []string{" leading", "trailing\u2003", "\u00a0space", "a\x00b", "a\tb", "a\rb", "a\nb", "a\x7fb", "a\u009fb", "a\u2028b", "a\u2029b", "a\u061cb", "a\u200eb", "a\u202eb", "a\u2069b", "a\xffb"} {
		if (Question{Kind: "clarify"}).ValidateValue(Value{invalid}) == nil {
			t.Errorf("accepted answer %q", invalid)
		}
		for _, bad := range []string{strings.Replace(fence("q", "clarify", ""), "Which?", invalid, 1),
			fence("q", "checklist", "option: id "+invalid+"\n"), fence("q", "clarify", "recommend: "+invalid+"\n")} {
			if _, err := Parse(bad); err == nil {
				t.Errorf("accepted unsafe definition %q", bad)
			}
		}
	}
}

func TestAnswerOriginalAndCurrentEvidence(t *testing.T) {
	quote := fence("gate", "approve", "")
	got := Scan("x.md", []byte("Start\n"+quote))
	q := got.Questions[0]
	a := answerFor(q, false)
	if got.ValidateAnswer(q.Start, quote, &a) != nil || ValidateOriginal(quote, &a) != nil {
		t.Fatal("lost exact standalone or current evidence")
	}
	if got.ValidateAnswer(0, quote, &a) == nil || got.ValidateAnswer(q.Start, quote+"\n", &a) == nil ||
		Scan("x.md", []byte(quote+"\n"+quote)).ValidateAnswer(0, quote, &a) == nil ||
		ValidateOriginal(strings.ReplaceAll(quote, "\n", "\r\n"), &a) == nil {
		t.Fatal("accepted redirected evidence")
	}
	for _, change := range []func(*Answer){
		func(a *Answer) { a.Digest = "sha256:" + strings.Repeat("f", 64) },
		func(a *Answer) { a.Kind = "parameter" }, func(a *Answer) { a.QuestionID = "other" }, func(a *Answer) { a.Value = Value{"false"} },
	} {
		bad := a
		change(&bad)
		if ValidateOriginal(quote, &bad) == nil || got.ValidateAnswer(q.Start, quote, &bad) == nil {
			t.Errorf("accepted incorrect answer: %+v", bad)
		}
	}
}

func TestAnswerSummary(t *testing.T) {
	for _, tc := range []struct {
		kind string
		data any
		want string
	}{
		{"single", "log", `"log"`}, {"approve", false, `false`}, {"checklist", []string{}, `[]`}, {"parameter", 0, `0`},
		{"rank", []string{"c", "a", "b"}, `["c","a","b"]`},
		{"clarify", "Café <&> ` @name \" \\", `"Café <&> \u0060 \u0040name \" \\"`},
	} {
		a := Answer{QuestionID: "gate", Kind: tc.kind, Value: Value{tc.data}}
		if got, want := a.Summary(), "Answer to `gate` ("+tc.kind+"): `"+tc.want+"`"; got != want {
			t.Errorf("summary: %q, want %q", got, want)
		}
	}
}
