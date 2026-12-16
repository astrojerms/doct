package markdown

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
)

type coloredRun struct {
	class, text string
}

// Inspect browser text nodes, including the uncolored parts of the example.
// A wrapper must not move a mapped start or turn a literal into HTML.
func inspectCode(t *testing.T, source, want string) []coloredRun {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(Rich([]byte(source), nil)))
	if err != nil {
		t.Fatal(err)
	}
	var colors []coloredRun
	var visible strings.Builder
	offset := strings.IndexByte(source, '\n') + 1
	for code := range doc.Descendants() {
		if code.Type != html.ElementNode || code.Data != "code" {
			continue
		}
		for n := range code.Descendants() {
			if n.Type == html.TextNode {
				visible.WriteString(n.Data)
				for _, c := range n.Data {
					if c == '\n' && strings.HasPrefix(source[offset:], "\r\n") {
						offset++
					}
					offset += utf8.RuneLen(c)
				}
				continue
			}
			if n.Data != "span" || len(n.Attr) == 0 {
				t.Fatalf("unexpected element in code: %s", n.Data)
			}
			if n.Attr[0].Key == "class" {
				continue
			}
			start, err := strconv.Atoi(n.Attr[0].Val)
			if err != nil || n.Attr[0].Key != "data-start" || n.FirstChild == nil || n.FirstChild != n.LastChild || n.FirstChild.Type != html.TextNode {
				t.Fatalf("invalid mapped run: %+v", n)
			}
			value := n.FirstChild.Data
			if start != offset || !strings.HasPrefix(source[start:], value) {
				t.Fatalf("incorrect start %d for %q in %q", start, value, source)
			}
			if n.Parent != code {
				colors = append(colors, coloredRun{n.Parent.Attr[0].Val, value})
			}
		}
	}
	if visible.String() != want {
		t.Fatalf("visible code %q, want %q", visible.String(), want)
	}
	return colors
}

func TestHighlightedExamples(t *testing.T) {
	for _, tc := range []struct {
		languages, code string
		want            []coloredRun
	}{
		{"go Go golang", "func café() { return `a<&>` } // \"x\"", []coloredRun{{"tok-keyword", "func"}, {"tok-keyword", "return"}, {"tok-string", "`a<&>`"}, {"tok-comment", `// "x"`}}},
		{"python py python3", "def demo():\n\treturn '''#\npass''' # hi", []coloredRun{{"tok-keyword", "def"}, {"tok-keyword", "return"}, {"tok-string", "'''#"}, {"tok-string", "pass'''"}, {"tok-comment", "# hi"}}},
		{"javascript js jsx", "const x = `//` /*\nlet */", []coloredRun{{"tok-keyword", "const"}, {"tok-string", "`//`"}, {"tok-comment", "/*"}, {"tok-comment", "let */"}}},
		{"TypeScript ts tsx", "export interface A { n: number }", []coloredRun{{"tok-keyword", "export"}, {"tok-keyword", "interface"}, {"tok-keyword", "number"}}},
		{"json", `{"a\"b": [true, 4.5e-3]}`, []coloredRun{{"tok-string", `"a\"b"`}, {"tok-keyword", "true"}, {"tok-number", "4.5e-3"}}},
		{"sh bash shell zsh", `echo '# ok' # note`, []coloredRun{{"tok-keyword", "echo"}, {"tok-string", "'# ok'"}, {"tok-comment", "# note"}}},
		{"sql", `SeLeCt 'a--b' FROM t -- where`, []coloredRun{{"tok-keyword", "SeLeCt"}, {"tok-string", "'a--b'"}, {"tok-keyword", "FROM"}, {"tok-comment", "-- where"}}},
		{"yaml yml", "worker-id: 7\nready: true", []coloredRun{{"tok-keyword", "worker-id"}, {"tok-number", "7"}, {"tok-keyword", "ready"}, {"tok-keyword", "true"}}},
	} {
		for language := range strings.FieldsSeq(tc.languages) {
			t.Run(language, func(t *testing.T) {
				got := inspectCode(t, "~~~"+language+"\n"+tc.code+"\n~~~", tc.code+"\n")
				if !slices.Equal(got, tc.want) {
					t.Fatalf("colors %v, want %v", got, tc.want)
				}
			})
		}
	}
}

func TestHighlightExactSelection(t *testing.T) {
	code := "\t// Café e\u0301 👩‍💻\r\n\r\n  return worker\r\n  return worker\r\n1\ufe0f\u20e3 7\r\n"
	got := inspectCode(t, "```go\r\n"+code+"```", strings.ReplaceAll(code, "\r\n", "\n"))
	want := []coloredRun{{"tok-comment", "// Café e\u0301 👩‍💻"}, {"tok-keyword", "return"}, {"tok-keyword", "return"}, {"tok-number", "7"}}
	if !slices.Equal(got, want) {
		t.Fatalf("colored runs %v, want %v", got, want)
	}
}

func TestHighlightInertFallback(t *testing.T) {
	code := "\treturn \"</code><script>alert(1)</script>&amp;\"\n"
	for _, name := range []string{"", "unknown", `js"onload=evil`} {
		if got := inspectCode(t, "```"+name+"\n"+code+"```", code); len(got) != 0 {
			t.Fatalf("unexpected colors for %q: %v", name, got)
		}
	}
	if got := inspectCode(t, "```go\n"+code+"```", code); len(got) != 2 || got[1].text != strings.TrimSpace(strings.TrimPrefix(code, "\treturn ")) {
		t.Fatalf("unsafe literal changed: %v", got)
	}
}

func TestHighlightWholeBlockLimits(t *testing.T) {
	for _, tc := range []struct{ code, excess string }{
		{"return " + strings.Repeat("x", maxHighlightBytes-len("return ")), "x"},
		{strings.Repeat("1 ", maxHighlightTokens), "2"},
	} {
		lines := text.NewSegments()
		lines.Append(text.NewSegment(0, len(tc.code)))
		if len(highlight("go", []byte(tc.code), lines)) == 0 {
			t.Fatal("lost highlighting at the limit")
		}
		code := tc.code + tc.excess + "\n"
		if got := inspectCode(t, "```go\n"+code+"```", code); len(got) != 0 {
			t.Fatal("published a partial highlighted block")
		}
	}
}
