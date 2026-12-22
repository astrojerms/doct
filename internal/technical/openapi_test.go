package technical

import (
	"errors"
	"fmt"
	"html"
	"strings"
	"testing"
)

func TestOpenAPIOriginalSpansAndMarkup(t *testing.T) {
	const operationPrefix = `"p\u006fst" : {`
	const example = `"example" :` + "\r\n          " + `{"β":1e+02, "html":"<script>&\"x\"</script>"}`
	const named = `"example" : { "summary":"still source only", "value" : [true, "\ud83d\ude80", "\ufffd", null] }`
	source := "{\r\n" + `"openapi":"3.1.0","servers":[{"url":"https://example.invalid"}],` + "\r\n" +
		`"paths":{"/β/<pets>":{` + operationPrefix + "\r\n" +
		`"requestBody":{"content":{"application/json":{` + example + `}}},` + "\r\n" +
		`"responses":{"2XX":{"content":{"application/json":{"examples":{` + named + `}}}}}` + "\r\n" +
		`}}}}`
	p, err := Parse(OpenAPI, source)
	if err != nil {
		t.Fatal(err)
	}
	wants := []struct {
		kind, key, quote string
	}{
		{Operation, `["POST","/β/\u003cpets\u003e"]`, source[strings.Index(source, operationPrefix) : len(source)-3]},
		{Request, `["POST","/β/\u003cpets\u003e","request","","application/json"]`, example},
		{Response, `["POST","/β/\u003cpets\u003e","response","2XX","application/json","example"]`, named},
	}
	if len(p.Elements) != len(wants) {
		t.Fatalf("elements = %#v", p.Elements)
	}
	for i, want := range wants {
		got := p.Elements[i]
		start := strings.Index(source, want.quote)
		if got.Start != start || got.End != start+len(want.quote) || got.Kind != want.kind || got.Key != want.key {
			t.Fatalf("element %d = %#v; want %s %s at %d..%d", i, got, want.kind, want.key, start, start+len(want.quote))
		}
		if !MatchesMember(got.Kind, got.Key, want.quote) {
			t.Fatalf("original element %d quote failed standalone validation: %q", i, want.quote)
		}
		if !strings.Contains(p.Markup, fmt.Sprintf(`data-element="%d"`, i)) {
			t.Fatalf("missing markup hook for element %d in %s", i, p.Markup)
		}
	}
	decoded := html.UnescapeString(p.Markup)
	if !strings.Contains(decoded, `POST /β/<pets> — request example (application/json)`) ||
		!strings.Contains(decoded, `response 2XX example (application/json): example`) ||
		!strings.Contains(decoded, `<code>{"β":1e+02, "html":"<script>&\"x\"</script>"}</code>`) ||
		!strings.Contains(decoded, `<code>[true, "\ud83d\ude80", "\ufffd", null]</code>`) {
		t.Fatalf("markup lost accessible context or changed the original example JSON: %s", p.Markup)
	}
	for _, active := range []string{`<pets>`, `<script`, `src=`, `href=`, `https://example.invalid`, `still source only`} {
		if strings.Contains(p.Markup, active) {
			t.Fatalf("markup includes uninterpreted author input %q: %s", active, p.Markup)
		}
	}
}

func TestOpenAPIRepeatedBytesKeepScopedIdentityOnReorder(t *testing.T) {
	const quote = `"sample|:\"" : {"value": [0, null]}`
	request := `"requestBody":{"content":{"application/json":{"examples":{` + quote + `}}}}`
	response := `"responses":{"default":{"content":{"application/json":{"examples":{` + quote + `}}}}}`
	get := `"get":{` + request + `,` + response + `}`
	post := `"post":{` + response + `}`
	paths := func(first, second string) string {
		return `{"openapi":"3.0.4","paths":{"/one":{` + first + `,` + second + `}}}`
	}
	first, second := paths(get, post), paths(post, get)
	keySpans := func(source string) map[string]int {
		t.Helper()
		p, err := Parse(OpenAPI, source)
		if err != nil {
			t.Fatal(err)
		}
		keys := make(map[string]int)
		from := 0
		for _, e := range p.Elements {
			if e.Kind == Operation {
				continue
			}
			want := from + strings.Index(source[from:], quote)
			if e.Start != want || e.End != want+len(quote) || !MatchesMember(e.Kind, e.Key, source[e.Start:e.End]) {
				t.Fatalf("wrong origin for %s: %#v; want bytes at %d", e.Key, e, want)
			}
			keys[e.Key] = e.Start
			from = e.End
		}
		return keys
	}
	before, after := keySpans(first), keySpans(second)
	want := []string{
		`["GET","/one","request","","application/json","sample|:\""]`,
		`["GET","/one","response","default","application/json","sample|:\""]`,
		`["POST","/one","response","default","application/json","sample|:\""]`,
	}
	if len(before) != len(want) || len(after) != len(want) {
		t.Fatalf("duplicate, dropped, or invented keys: %v, %v", before, after)
	}
	for _, key := range want {
		if before[key] == 0 || after[key] == 0 || before[key] == after[key] {
			t.Fatalf("want same key with a moved span for %s: %v, %v", key, before, after)
		}
	}
}

func TestOpenAPIRejectsMismatchedStoredEvidence(t *testing.T) {
	const request = `["GET","/test","request","","application/json"]`
	const named = `["GET","/test","response","200","application/json","first"]`
	for _, tt := range []struct{ kind, key, quote string }{
		{Operation, `["GET","/test"]`, `"post":{"description":"get"}`},
		{Operation, `["GET","/test"]`, `"get":{"responses":{"200":{"content":[]}}}`},
		{Operation, `["GET","test"]`, `"get":{}`},
		{Operation, `["get","/test"]`, `"get":{}`},
		{Request, request, `"other":{"example": true}`},
		{Request, request, `"example": true, "other":42`},
		{Request, request, `"example": {"\u0024ref":"#/local"}`},
		{Request, request, `"example": {"a":1,"\u0061":2}`},
		{Request, request, `"example":false `},
		{Request, request, `{"example":false}`},
		{Request, `["GET","/test","request",null,"application/json"]`, `"example": null`},
		{Request, `["GET","/test","request","","invalid-type"]`, `"example":null`},
		{Response, request, `"example":true`},
		{Response, named, `"other":{"value":{"first":1}}`},
		{Response, named, `"first":{"summary":"value"}`},
		{Response, named, `"first":{"value":1,"externalValue":"https://example.invalid"}`},
		{Response, `["GET","/test","response","6XX","application/json","first"]`, `"first":{"value":1}`},
	} {
		if MatchesMember(tt.kind, tt.key, tt.quote) {
			t.Errorf("accepted %s %s with mismatched evidence %s", tt.kind, tt.key, tt.quote)
		}
	}
}

func TestOpenAPIAtomicFallback(t *testing.T) {
	const prefix = `{"openapi":"3.1.0","paths":{"/valid":{"get":{"responses":{"200":{}}}}`
	withOperation := func(op string) string { return prefix + `,"/other":{"post":` + op + `}}}` }
	withMedia := func(media string) string {
		return withOperation(`{"requestBody":{"content":{"application/json":` + media + `}}}`)
	}
	for _, tt := range []struct {
		name, source string
		want         error
	}{
		{"YAML", "openapi: 3.0.0\npaths: {}", ErrUnsupported},
		{"other version", `{"openapi":"3.2.0","paths":{}}`, ErrUnsupported},
		{"trailing JSON", prefix + `}} {}`, ErrUnsupported},
		{"duplicate path", prefix + `,"\/valid":{"get":{}}}}`, ErrUnsupported},
		{"unknown method", prefix + `,"/other":{"connect":{}}}}`, ErrUnsupported},
		{"malformed operation", withOperation(`[]`), ErrUnsupported},
		{"malformed request body", withOperation(`{"requestBody":{"summary":"not a content map"}}`), ErrUnsupported},
		{"malformed response code", withOperation(`{"responses":{"2xx":{}}}`), ErrUnsupported},
		{"malformed media", withMedia(`[]`), ErrUnsupported},
		{"conflicting examples", withMedia(`{"example":null,"examples":{}}`), ErrUnsupported},
		{"malformed named example", withMedia(`{"examples":{"a":{"summary":"no value"}}}`), ErrUnsupported},
		{"duplicate named example", withMedia(`{"examples":{"a":{"value":1},"\u0061":{"value":2}}}`), ErrUnsupported},
		{"nested duplicate", withMedia(`{"example":[{"nested":{"x":1,"x":2}}]}`), ErrUnsupported},
		{"external example", withMedia(`{"examples":{"a":{"externalValue":"file:///elsewhere"}}}`), ErrUnsupported},
		{"local reference", withOperation(`{"requestBody":{"\u0024ref":"#/components/requestBodies/X"}}`), ErrUnsupported},
		{"passive reference", prefix + `},"components":{"schemas":{"a":{"$dynamicRef":"https://example.invalid"}}}}`, ErrUnsupported},
		{"nested external value", withMedia(`{"example":[{"externalValue":"https://example.invalid"}]}`), ErrUnsupported},
		{"unpaired surrogate", withMedia(`{"examples":{"\ud800":{"value":0}}}`), ErrUnsupported},
		{"nesting limit", withMedia(`{"example":` + strings.Repeat("[", MaxDepth) + `0` + strings.Repeat("]", MaxDepth) + `}`), ErrLimit},
		{"output limit", withMedia(`{"example":"` + strings.Repeat("&", MaxOutput/5) + `"}`), ErrLimit},
		{"oversized source", withMedia(`{"example":"` + strings.Repeat("a", MaxSource) + `"}`), ErrLimit},
		{"oversized identity", prefix + `,"/` + strings.Repeat("a", maxKey) + `":{"get":{}}}}`, ErrLimit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(OpenAPI, tt.source)
			if !errors.Is(err, tt.want) || got.Markup != "" || len(got.Elements) != 0 {
				t.Fatalf("got error %v, %d bytes and %d members, want %v and no partial preview", err, len(got.Markup), len(got.Elements), tt.want)
			}
		})
	}
	t.Run("member limit", func(t *testing.T) {
		var paths []string
		for i := range MaxElements + 1 {
			paths = append(paths, fmt.Sprintf(`"/path-%d":{"get":{}}`, i))
		}
		parse := func(paths []string) (Preview, error) {
			return Parse(OpenAPI, `{"openapi":"3.0.0","paths":{`+strings.Join(paths, ",")+`}}`)
		}
		got, err := parse(paths[:MaxElements])
		if err != nil || len(got.Elements) != MaxElements {
			t.Fatalf("at limit: got %d members, %v", len(got.Elements), err)
		}
		got, err = parse(paths)
		if !errors.Is(err, ErrLimit) || got.Markup != "" || len(got.Elements) != 0 {
			t.Fatalf("above limit: got error %v, %d bytes and %d members", err, len(got.Markup), len(got.Elements))
		}
	})
}
