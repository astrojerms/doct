package exporthtml

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/anchor"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/markup"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"golang.org/x/net/html"
)

func parse(t *testing.T, data []byte) *html.Node {
	t.Helper()
	n, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func text(n *html.Node) string {
	var s strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			s.WriteString(child.Data)
		}
	}
	return s.String()
}

func TestProject(t *testing.T) {
	for _, tc := range []struct {
		name, path, source string
		quotes             []string
		want               []string
	}{
		{"repeated unicode", "plan.md", "λ go *go*", []string{"go"}, []string{"go"}},
		{"formatting and overlaps", "plan.md", "abcd *ef* ghi", []string{"bc", "cd *ef* g", "ef* gh"}, []string{"b", "c", "d ", "ef", " g", "h"}},
		{"escaped code", "plan.md", "`</mark><script>!`", []string{"</mark><script>"}, []string{"</mark><script>"}},
		{"skip invisible syntax", "plan.md", "[label](private)", []string{"private"}, nil},
		{"do not split glyphs", "plan.md", "e\u0301 plus", []string{"e", "plus"}, []string{"plus"}},
		{"skip split endpoints in overlaps", "plan.md", "Cafe\u0301 is open", []string{"Cafe", "\u0301 is", "Cafe\u0301 is open", "open"}, []string{"Cafe\u0301 is ", "open"}},
		{"HTML entities and markup", "plan.html", "<em>α &amp; β</em> <b>ok</b>", []string{"α &amp; β", "ok"}, []string{"α ", " β", "ok"}},
		{"source start zero", "plan.md", "one & two", []string{"one", "&", "two"}, []string{"one", "&", "two"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var threads []session.Thread
			for _, quote := range tc.quotes {
				start := strings.LastIndex(tc.source, quote)
				end := start + len(quote)
				threads = append(threads, session.Thread{Location: anchor.Location{State: "attached", Start: &start, End: &end}})
			}
			fragment := markup.Render(tc.path, []byte(tc.source))
			cuts, _ := boundaries(tc.source, threads)
			root := parse(t, []byte(project(fragment, tc.source, cuts)))
			if text(root) != text(parse(t, []byte(fragment))) {
				t.Fatalf("highlighting changed visible text: %q", text(root))
			}
			var got []string
			for node := range root.Descendants() {
				if node.Type == html.ElementNode && node.Data == "mark" {
					got = append(got, text(node))
					if tc.name == "repeated unicode" && node.Parent.Parent.Data != "em" {
						t.Fatal("projected onto the wrong occurrence")
					}
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("projected %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExportIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "<image onerror=evil>.html"
	const source = `<script>unsafeSource()</script><h1 id="threads">Topic</h1><p>Discuss Topic <img src="https://invalid.test"></p>`
	const payload = `</script><script>unsafeReply()</script><img src="file:///private">`
	doc := document.Snapshot{Path: path, Markdown: []byte(source)}
	if err := os.WriteFile(path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	file := review.NewFile()
	a, err := anchor.Select(doc.Markdown, doc.Revision(), "Discuss", nil)
	if err != nil {
		t.Fatal(err)
	}
	thread, err := file.Add(a, "<i>Alice</i>", "First message")
	if err != nil {
		t.Fatal(err)
	}
	if err := thread.Reply("Bob", payload); err != nil {
		t.Fatal(err)
	}
	if _, err := thread.Suggest(a, "Sue", "<iframe>replacement</iframe>"); err != nil {
		t.Fatal(err)
	}
	thread.Assignee = "sam"
	thread.SetResolved(true)
	thread.OriginalQuote = "deleted-secret"
	thread.ID = `id-private"><img src=x>`
	previous := document.Snapshot{Markdown: []byte("Topic and missing passage")}
	for _, quote := range []string{"Topic", "missing passage"} {
		old, err := anchor.Select(previous.Markdown, previous.Revision(), quote, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Add(old, "earlier reviewer", ""); err != nil {
			t.Fatal(err)
		}
	}
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".doct.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, optIn := range []bool{false, true} {
		out := "plain.html"
		if optIn {
			out = "review.html"
		}
		if err := Export(path, out, optIn); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"unsafeSource", "invalid.test", file.DocumentID, "id-private", a.Revision} {
			if bytes.Contains(b, []byte(forbidden)) {
				t.Errorf("%s leaks %s", out, forbidden)
			}
		}
		var policy, article, discussion string
		var marks []string
		var scripts, styles int
		for n := range parse(t, b).Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			for _, attr := range n.Attr {
				if strings.HasPrefix(attr.Key, "on") || attr.Key == "src" || attr.Key == "href" && !strings.HasPrefix(attr.Val, "#") {
					t.Errorf("unsafe attribute %v on %s", attr, n.Data)
				}
				if n.Data == "meta" && attr.Key == "content" && strings.Contains(attr.Val, "default-src") {
					policy = attr.Val
				}
			}
			switch n.Data {
			case "img", "iframe", "object", "base", "link", "form", "i":
				t.Errorf("untrusted element %s", n.Data)
			case "script", "style":
				if n.Data == "script" {
					scripts++
				} else {
					styles++
				}
				sum := sha256.Sum256([]byte(text(n)))
				if !strings.Contains(policy, n.Data+"-src 'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") || strings.Contains(text(n), "unsafeReply") {
					t.Errorf("unexpected %s or CSP mismatch", n.Data)
				}
			case "mark":
				marks = append(marks, text(n))
			case "article":
				article = text(n)
			case "aside":
				discussion = text(n)
			}
		}
		if scripts != 1 || styles != 1 || !strings.Contains(policy, "default-src 'none'") || !strings.Contains(article, "Discuss") {
			t.Errorf("%s: expected inert document and hash-restricted reader, got policy %q and article %q", out, policy, article)
		}
		if optIn {
			if !slices.Equal(marks, []string{"Discuss"}) {
				t.Errorf("projected %q; expected only the attached resolved thread", marks)
			}
			for _, value := range []string{"resolved", "attached", "open", "ambiguous", "detached"} {
				if !strings.Contains(discussion, value) {
					t.Errorf("missing thread status or placement %q", value)
				}
			}
		} else if len(marks) != 0 || discussion != "" {
			t.Error("default export included discussion highlights or panel")
		}
		for _, field := range []string{"<i>Alice</i>", "deleted-secret", "First message", "Bob", payload, "@sam", "<iframe>replacement</iframe>", "Sue", "pending", "missing passage", "earlier reviewer"} {
			if optIn && !strings.Contains(discussion, field) || !optIn && bytes.Contains(b, []byte(html.EscapeString(field))) {
				t.Errorf("%s: unexpected inclusion or omission of %q", out, field)
			}
		}
	}
}
