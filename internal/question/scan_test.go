package question

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func fence(id, kind, extra string) string {
	return "```doct-question\nversion: 1\nid: " + id + "\nkind: " + kind + "\nprompt: Which?\n" + extra + "```"
}

func TestQuestionInventory(t *testing.T) {
	const choices = "option: a Same\noption: b Same\noption: c Other\n"
	cases := []struct{ id, kind, fields, value string }{
		{"item", "single", choices + "recommend: b\n", `"b"`},
		{"subset", "multiple", choices + "recommend: a, c\n", `["a","c"]`},
		{"order", "rank", choices + "recommend: c, a, b\n", `["c","a","b"]`},
		{"ok", "approve", "recommend: no\n", `false`},
		{"count", "parameter", "type: integer\nmin: -2147483648\nmax: 2147483647\nrecommend: 0\n", `0`},
		{"name", "parameter", "type: text\nrecommend: 0\n", `"0"`},
		{"done", "checklist", "option: a One\nrecommend: []\n", `[]`},
		{"more", "clarify", "recommend: café: \"a\" \\b\n", `"café: \"a\" \\b"`},
	}
	var source strings.Builder
	for _, c := range cases {
		source.WriteString(fence(c.id, c.kind, c.fields) + "\n")
	}
	got := Scan("plan.md", []byte(source.String()))
	if got.QuestionScan != Complete || len(got.Questions) != len(cases) {
		t.Fatalf("got %+v", got)
	}
	for i, c := range cases {
		q := got.Questions[i]
		if q.Version != 1 || q.ID != c.id || q.Kind != c.kind || q.Prompt != "Which?" || q.Quote != source.String()[q.Start:q.End] {
			t.Errorf("question %d: %+v", i, q)
		}
		if val, err := json.Marshal(q.Recommend); err != nil || string(val) != c.value {
			t.Errorf("recommendation for %s is %s, %v; want %s", c.id, val, err, c.value)
		}
		if (q.Type != "") != (c.kind == "parameter") || (q.Min != nil) != (c.id == "count") || (q.Max != nil) != (c.id == "count") ||
			(q.Options != nil) != strings.HasPrefix(c.fields, "option:") {
			t.Errorf("unexpected kind-specific fields: %+v", q)
		}
	}
	if opts := got.Questions[0].Options; len(opts) != 3 || opts[0] != (Option{"a", "Same"}) || opts[1] != (Option{"b", "Same"}) {
		t.Errorf("changed repeated labels or their option IDs: %+v", opts)
	}
	wire, err := json.Marshal(got)
	var roundTrip Inventory
	if err != nil || json.Unmarshal(wire, &roundTrip) != nil || !reflect.DeepEqual(got, roundTrip) {
		t.Fatalf("inventory changed in transit: %s, %v", wire, err)
	}
}

func TestExactQuestionEvidence(t *testing.T) {
	const before = "# Café 界\r\n\r\n   "
	const quote = "~~~~ \tdoct-question\t \r\nversion: 1\r\nid: gate\r\nkind: approve\r\nprompt: Sí?\r\n   ~~~~~\t "
	for _, suffix := range []string{"", "\n", "\r\n"} {
		src := []byte(before + quote + suffix)
		got := Scan("plan.md", src)
		if len(got.Questions) != 1 {
			t.Fatalf("missing question: %+v", got)
		}
		q := got.Questions[0]
		if q.Start != len(before) || q.End != len(before+quote) || q.Quote != quote || q.Recommend != nil ||
			q.Digest != fmt.Sprintf("sha256:%x", sha256.Sum256(src[len(before):len(before+quote)])) {
			t.Fatalf("incorrect coordinates or digest: %+v", q)
		}
		lf, err := Parse(strings.ReplaceAll(quote, "\r\n", "\n"))
		if err != nil || lf.Digest == q.Digest {
			t.Errorf("interior line separators changed without changing digest: %+v, %v", lf, err)
		}
	}
	for _, bad := range []string{" " + quote, quote + "\n", quote + "\r\n", quote + "\nmore", quote + "\n" + quote, strings.TrimSuffix(quote, "~~~~~\t ")} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted inexact quote %q", bad)
		}
	}
}

func TestOnlyTopLevelQuestions(t *testing.T) {
	block := fence("gate", "approve", "")
	for _, example := range []string{
		"````md\n" + block + "\n````",
		"> " + strings.ReplaceAll(block, "\n", "\n> "),
		"- item\n\n  " + strings.ReplaceAll(block, "\n", "\n  "),
		"    " + strings.ReplaceAll(block, "\n", "\n    "),
		"<pre>\n" + block + "\n</pre>",
		strings.Replace(block, "doct-question", "doct-question-other", 1),
		strings.Replace(block, "doct-question", "doct-queſtion", 1),
		strings.Replace(block, "doct-question", "doct-question\u00a0", 1),
	} {
		got := Scan("plan.md", []byte(example+"\n\n"+block))
		if len(got.Questions) != 1 || got.Questions[0].Start != len(example)+2 {
			t.Errorf("example competed for an ID: %q, %+v", example, got)
		}
	}
	for _, path := range []string{"plan.html", "plan.HTM"} {
		got := Scan(path, []byte(block))
		if got.QuestionScan != Unsupported || got.Questions == nil || len(got.Questions) != 0 {
			t.Errorf("treated %s as Markdown: %+v", path, got)
		}
	}
	if wire, err := json.Marshal(Scan("plan.md", nil)); err != nil || string(wire) != `{"question_scan":"complete","questions":[]}` {
		t.Errorf("empty Markdown: %s, %v", wire, err)
	}
}

func TestQuestionClaimsBeyondErrors(t *testing.T) {
	prefix := fence("gate", "approve", "") + "\n" + fence("other", "clarify", "") + "\n"
	for _, suffix := range []string{"id: gate\r", "id: gate\u00a0other", "id: gate!", "id: gaté"} {
		if got := Scan("plan.md", []byte(prefix+"~~~doct-question\n"+suffix)); len(got.Questions) != 2 {
			t.Errorf("treated a malformed token %q as a claim", suffix)
		}
	}
	for _, rival := range []string{
		fence("gate", "approve", ""), fence("gate", "future", ""),
		"~~~DOCT-QUESTION\textra\nversion: 2\n \tID \t:  Gate\tmore\n~~~",
		"~~~doct-question\nunknown: value\nid: bad\nid:gate\n~~~",
		"~~~doct-question\r\nID: GATE\r\n",
		"```doct-question\nid: gate\n``", "~~~doct-question\nid: gate",
	} {
		got := Scan("plan.md", []byte(prefix+rival))
		if got.QuestionScan != Complete || len(got.Questions) != 1 || got.Questions[0].ID != "other" {
			t.Errorf("missed competing ID in %q: %+v", rival, got)
		}
	}
}

func TestQuestionGrammar(t *testing.T) {
	base := fence("ok", "approve", "")
	const options = "option: a One\noption: b Two\n"
	invalid := []string{
		strings.Replace(base, "version: 1\n", "", 1), strings.Replace(base, "version: 1", "version: 2", 1),
		strings.Replace(base, "id: ok", "id:  ok", 1), strings.Replace(base, "id: ok", " id: ok", 1),
		strings.Replace(base, "id: ok\nkind: approve", "kind: approve\nid: ok", 1),
		strings.Replace(base, "prompt: ", "prompt:\t", 1), strings.Replace(base, "doct-question", "doct-question extra", 1),
		strings.Replace(base, "doct-question", "Doct-Question", 1), strings.Replace(base, "doct-question", "doct-question\v", 1),
		fence("ok", "approve", "prompt: More\n"), fence("ok", "approve", "action: go\n"), fence("ok", "approve", "\n"),
		fence("ok", "approve", "recommend: true\n"), fence("ok", "approve", "recommend: yes\nrecommend: no\n"),
		fence("ok", "clarify", "option: a One\n"), fence("ok", "single", "option: a One\n"),
		fence("ok", "single", options+"option: a Again\n"), fence("ok", "single", options+"recommend: c\n"),
		fence("ok", "single", strings.Replace(options, "a One", "a  One", 1)), fence("ok", "checklist", ""),
		fence("ok", "rank", options+"recommend: a\n"), fence("ok", "multiple", options+"recommend: []\n"),
		fence("ok", "multiple", options+"recommend: b, a\n"), fence("ok", "multiple", options+"recommend: a,b\n"),
		fence("ok", "parameter", "type: text\nmin: 0\nmax: 1\n"), fence("ok", "parameter", "type: integer\nmin: 1\nmax: 0\n"),
		fence("ok", "parameter", "type: integer\nmin: 1\nmax: 2\nrecommend: 0\n"),
	}
	for _, id := range []string{"", "9x", "-id", "a_b", "x.y", "É", "Upper", strings.Repeat("a", 49)} {
		invalid = append(invalid, fence(id, "approve", ""), fence("ok", "checklist", "option: "+id+" Label\n"))
	}
	for _, n := range []string{"-0", "+1", "01", "1.0", "1e0", "-2147483649", "2147483648"} {
		invalid = append(invalid, fence("ok", "parameter", "type: integer\nmin: "+n+"\nmax: 2147483647\n"),
			fence("ok", "parameter", "type: integer\nmin: 0\nmax: 10\nrecommend: "+n+"\n"))
	}
	for _, bad := range invalid {
		got := Scan("plan.md", []byte(bad+"\n"+fence("unrelated", "clarify", "")))
		if got.QuestionScan != Complete || len(got.Questions) != 1 || got.Questions[0].ID != "unrelated" {
			t.Errorf("incorrect admission for %q: %+v", bad, got)
		}
	}
}

func TestQuestionDefinitionLimits(t *testing.T) {
	var options strings.Builder
	for i := range 32 {
		fmt.Fprintf(&options, "option: v%d Label\n", i)
	}
	block := fence(strings.Repeat("a", 48), "rank", options.String())
	prompt := strings.Repeat("é", 512)
	label := strings.Repeat("é", 128)
	block = strings.Replace(strings.Replace(block, "Which?", prompt, 1), "Label", label, 1)
	if q, err := Parse(block); err != nil || len(q.Options) != 32 || q.Prompt != prompt || q.Options[0].Label != label {
		t.Fatalf("valid exact limits rejected: %v", err)
	}
	for _, bad := range []string{strings.Replace(block, prompt, prompt+"x", 1), strings.Replace(block, label, label+"x", 1),
		fence("ok", "rank", options.String()+"option: last Too many\n")} {
		got := Scan("plan.md", []byte(bad))
		if got.QuestionScan != Complete || len(got.Questions) != 0 {
			t.Fatalf("invalid definition affected scan status: %+v", got)
		}
	}
}

func TestQuestionDiscoveryBudgets(t *testing.T) {
	good := fence("ok", "approve", "")
	pad := func(block string, n int) string {
		first, _, _ := strings.Cut(block, "\n")
		return first + strings.Repeat(" ", n-len(block)) + block[len(first):]
	}
	const other = "~~~DOCT-QUESTION future\n~~~"
	full := pad(good, 8192)
	total := strings.Repeat(pad(other, 8192)+"\r\n", 15)
	count := strings.Repeat(other+"\n", 63)
	for _, valid := range []string{count + good, total + full + "\r\n", good + "\n" + pad("~~~doct-question", 8192) + "\r\n"} {
		if got := Scan("plan.md", []byte(valid)); got.QuestionScan != Complete || len(got.Questions) != 1 {
			t.Errorf("refused an inclusive scan limit: %s", got.QuestionScan)
		}
	}
	for _, invalid := range []string{count + good + "\n" + other, total + full + " ", full + " ",
		good + "\n" + pad("~~~doct-question", 8193), good + "\n" + strings.Repeat("~~~\n~~~\n", 5200) + other,
		total + pad(good, 8176) + "\n~~~doct-question "} {
		got := Scan("plan.md", []byte(invalid))
		if got.QuestionScan != Incomplete || got.Questions == nil || len(got.Questions) != 0 {
			t.Errorf("trusted a truncated inventory from %d bytes: %s (%d questions)", len(invalid), got.QuestionScan, len(got.Questions))
		}
	}
	source := bytes.Repeat([]byte{' '}, (16<<20)+1)
	copy(source, good+"\n")
	if got := Scan("plan.md", source[:16<<20]); got.QuestionScan != Complete || len(got.Questions) != 1 {
		t.Errorf("16 MiB source: %+v", got)
	}
	if got := Scan("plan.md", source); got.QuestionScan != Incomplete || len(got.Questions) != 0 {
		t.Errorf("overlong source: %+v", got)
	}
}
