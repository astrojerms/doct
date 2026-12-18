// Package revisionhtml publishes an offline comparison of two selected designs.
package revisionhtml

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/reading"
	"github.com/astrojerms/doct/internal/revision"
)

//go:embed page.html
var page string

//go:embed style.css
var style string

// Write publishes a complete private file, never replacing a prior copy or
// a concurrent writer's destination. Don't reopen the source or its images.
func Write(dest string, c revision.Comparison) error {
	return publish(dest, "comparison", func(w io.Writer) error { return render(w, c) })
}

func publish(dest, what string, render func(io.Writer) error) error {
	if ext := strings.ToLower(filepath.Ext(dest)); ext != ".html" && ext != ".htm" {
		return fmt.Errorf("%s output must be a new .html or .htm file", what)
	}
	// Check the supplied components before cleaning, including any before /../.
	dir, name := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return fmt.Errorf("choose a real local output directory without links: %w", err)
	}
	defer root.Close()
	abs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	if err := boundfs.OutsideStorage(abs); err != nil {
		return err
	}
	if err := root.Absent(name); err != nil {
		return fmt.Errorf("choose a new %s file: %w", what, err)
	}
	var out bytes.Buffer
	if err := render(&out); err != nil {
		return err
	}
	stage, err := root.Stage(name, out.Bytes(), 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	_, err = stage.Publish(nil)
	return err
}

func hash(s string) string {
	digest := sha256.Sum256([]byte(strings.ReplaceAll(s, "\r\n", "\n")))
	return "sha256-" + base64.StdEncoding.EncodeToString(digest[:])
}

// Reveal a fragment target inside collapsed source, such as a change mark.
const reveal = `
function reveal() {
  const target = document.getElementById(decodeURIComponent(location.hash.slice(1)));
  if (!target) return;
  for (let d = target.closest('details'); d; d = d.parentElement.closest('details')) d.open = true;
  target.scrollIntoView({ block: 'center' });
}
addEventListener('hashchange', reveal);
reveal();`

var (
	pageStyle  = style + "\n" + reading.Style
	pageScript = reading.Script + "\nfor (const article of document.querySelectorAll('article')) prepareDiagrams(article);" + reveal
)

// assets carries the hashed style and script every report embeds.
type assets struct {
	Style                 template.CSS
	Script                template.JS
	StyleHash, ScriptHash string
}

func pageAssets() assets {
	return assets{template.CSS(pageStyle), template.JS(pageScript), hash(pageStyle), hash(pageScript)}
}

// parse adds the shared inline comparison partials. Rich emits inert
// fragments with no document IDs or external references; each call has its
// own drawing and image budgets and only that side's grants.
func parse(name, body string) (*template.Template, error) {
	t, err := template.New(name).Funcs(template.FuncMap{
		"preview": func(side revision.Side) template.HTML {
			return template.HTML(markdown.Rich(side.Markdown, side.Assets))
		},
		"marked":  marked,
		"changes": func(text string) string { return visible(text, true) },
	}).Parse(body)
	if err != nil {
		return nil, err
	}
	return t.Parse(inlinePartial)
}

func render(w io.Writer, c revision.Comparison) error {
	t, err := parse("comparison", page)
	if err != nil {
		return err
	}
	return t.Execute(w, struct {
		revision.Comparison
		Inline inline
		assets
	}{c, inlineComparison(c), pageAssets()})
}

// Keep long runs as text, not a DOM element per line or whitespace character.
// In the diff show even tabs, trailing spaces and a missing final line break.
func visible(text string, diff bool) string {
	var out strings.Builder
	start := 0
	flush := func(end int, lineEnd bool) {
		run := text[start:end]
		if diff && lineEnd {
			run = strings.TrimRight(run, " ")
		}
		out.WriteString(run)
		for range end - start - len(run) {
			out.WriteString(`\s`)
		}
	}
	for i, r := range text {
		if r >= ' ' && r <= '~' && r != '\\' {
			continue
		}
		switch {
		case r == '\n' && diff:
			flush(i, true)
			out.WriteString("\\n\n")
		case r == '\t' && diff:
			flush(i, false)
			out.WriteString(`\t`)
		case r == '\t' || r == '\n':
			continue
		case r == '\\':
			flush(i, false)
			out.WriteString(`\\`)
		case r == '\r':
			flush(i, strings.HasPrefix(text[i:], "\r\n"))
			out.WriteString(`\r`)
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029':
			flush(i, false)
			var buf [12]byte
			quoted := strconv.AppendQuoteRune(buf[:0], r)
			out.Write(quoted[1 : len(quoted)-1])
		default:
			continue
		}
		start = i + utf8.RuneLen(r)
	}
	if start == 0 && !diff {
		return text
	}
	flush(len(text), true)
	if diff && !strings.HasSuffix(text, "\n") {
		out.WriteString(" [no final newline]")
	}
	return out.String()
}
